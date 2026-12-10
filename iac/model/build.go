// Copyright 2026 Coralogix Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package model

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"go.yaml.in/yaml/v4"
)

const (
	componentPrefix = "#/components/schemas/"
	jsonMedia       = "application/json"
	updateMaskField = "updateMask" // contract: PATCH has an updateMask query parameter
	// updateMaskProtoField is the proto name of the update mask. The OpenAPI
	// fork names query parameters with the proto name, and the gateway accepts
	// both names.
	updateMaskProtoField = "update_mask"
	extPresence          = "x-coralogix-presence"
	extCollection        = "x-coralogix-collection"

	// validateOnlyField and validateOnlyProtoField are the names of the AIP-163 validate-only query
	// parameter of Create and Update, as for the update mask.
	validateOnlyField      = "validateOnly"
	validateOnlyProtoField = "validate_only"
)

// Load parses an OpenAPI 3 document.
func Load(data []byte) (*v3.Document, error) {
	// Some specs have a $ref loop through an array (README.md, finding F11). An empty
	// array ends the loop, so it is valid. By default libopenapi rejects it.
	config := datamodel.NewDocumentConfiguration()
	config.IgnoreArrayCircularReferences = true
	doc, err := libopenapi.NewDocumentWithConfiguration(data, config)
	if err != nil {
		return nil, fmt.Errorf("new document: %w", err)
	}
	built, err := doc.BuildV3Model()
	if err != nil {
		return nil, fmt.Errorf("build v3 model: %w", err)
	}
	return &built.Model, nil
}

// Build reads the resource whose schema is the component name. It finds the
// operations by operationId suffix: "_Create<name>", "_Get<name>",
// "_Update<name>" or "_Replace<name>", and "_Delete<name>". An Update with
// PATCH has an update mask. An Update with PUT, or a Replace, is a full
// replace (E11).
func Build(doc *v3.Document, name string) (*Resource, error) {
	return BuildWithOperationIDs(doc, name, OperationIDs{})
}

// BuildWithOperationIDs builds a resource with optional explicit lifecycle operation IDs.
func BuildWithOperationIDs(doc *v3.Document, name string, ids OperationIDs) (*Resource, error) {
	return BuildWithPolicy(doc, name, ids, Policy{})
}

// BuildWithPolicy builds a resource under the given rule set.
func BuildWithPolicy(doc *v3.Document, name string, ids OperationIDs, policy Policy) (*Resource, error) {
	r, listErr, err := build(doc, name, ids, policy)
	if err != nil {
		return nil, err
	}
	if listErr != nil {
		return nil, listErr
	}
	return r, nil
}

// build builds a resource. listErr is the error of a List that ids names. It is apart from err,
// so that Validate also reports the issues of the resource that build made.
func build(doc *v3.Document, name string, ids OperationIDs, policy Policy) (r *Resource, listErr, err error) {
	if ids, err = policy.operationIDs(ids); err != nil {
		return nil, nil, err
	}
	ops, err := findOperations(doc, name, ids, policy)
	if err != nil {
		return nil, nil, err
	}
	policy.CreateUnwrapped = policy.unwrappedCreate(ops)
	policy.UpdateUnwrapped = policy.unwrappedUpdate(ops)
	policy = policy.withBodyMask(ops)
	// The write of an overwrite resource replaces every item, also when it is a POST. An Update
	// that the policy states as a POST is no replace: the model records the method and that the
	// call has no update mask, and the tool decides which fields to send.
	r = &Resource{Name: name, Replace: ops[opUpdate].method == "PUT" || policy.Overwrite, UpdateMethod: policy.UpdateMethod, Policy: policy, shapeUsed: map[string]bool{}, requestUnwrapUsed: map[string]bool{}}
	r.UpdateIDOutsideWrapper = policy.updateIDOutsideWrapper()
	if err := r.readCreateValues(ops[opCreate]); err != nil {
		return nil, nil, err
	}
	r.readValidateOnly(ops)
	if err := r.readOperations(ops); err != nil {
		return nil, nil, err
	}
	if !r.Singleton {
		r.IDField = r.IDParam
		if policy.IDProperty != "" {
			r.IDField = policy.IDProperty
		}
	}
	r.readBodyTitles(doc, ops)
	if err := r.readFields(doc, ops); err != nil {
		// A requestAs path that no request has leaves the field out of both requests; say that,
		// not what the merge then finds.
		if missing := r.Policy.missingNestedNames(r.Name, r.shapeUsed); missing != nil {
			return nil, nil, missing
		}
		return nil, nil, err
	}
	if err := r.Policy.unusedNestedShapes(r.Name, r.shapeUsed); err != nil {
		return nil, nil, err
	}
	r.readRequestComponents(ops)
	if r.Overwrite {
		if err := r.readOverwrite(doc, ops[opGet]); err != nil {
			return nil, nil, err
		}
	}
	if !r.Singleton {
		index := slices.IndexFunc(r.Fields, func(field *ResourceField) bool { return field.Name == r.IDField })
		if index < 0 {
			return nil, nil, fmt.Errorf("%s: no field %q for the id path parameter", r.Name, r.IDField)
		}
	}
	r.pruneSkipped()
	if err := r.unwrap(); err != nil {
		return nil, nil, err
	}
	// The id type is the value after unwrap: an id inside a wrapper is the value inside it.
	if !r.Singleton {
		index := slices.IndexFunc(r.Fields, func(field *ResourceField) bool { return field.Name == r.IDField })
		if index < 0 {
			return nil, nil, fmt.Errorf("%s: the policy skips the id field %q", r.Name, r.IDField)
		}
		r.IDType = r.Fields[index].Type
		if policy.GetByIDs != "" && r.IDType.Kind != String {
			return nil, nil, fmt.Errorf("api.getByIDs needs a string resource id")
		}
		if err := r.checkCreateResponseID(); err != nil {
			return nil, nil, err
		}
	}
	if err := r.readListFilters(ops[opGet]); err != nil {
		return nil, nil, err
	}
	r.zeroDefaults()
	if r.GetFromList {
		if ids.List != "" && ids.List != r.Get.OperationID {
			return r, fmt.Errorf("api.getFromList reads the List with Get %s, and the List is %s", r.Get.OperationID, ids.List), nil
		}
		return r, nil, nil
	}
	return r, r.readList(doc, ops[opGet], ids.List), nil
}

type verb string

const (
	opCreate  verb = "Create"
	opGet     verb = "Get"
	opUpdate  verb = "Update"
	opReplace verb = "Replace" // a full-replace Update; findOperations stores it as opUpdate
	opDelete  verb = "Delete"
	opList    verb = "List" // not a lifecycle step; Build reads it after the resource
)

var verbs = []verb{opCreate, opGet, opUpdate, opDelete}

var verbMethods = map[verb][]string{
	opCreate: {"POST"}, opGet: {"GET"}, opUpdate: {"PATCH", "PUT"}, opReplace: {"PUT"}, opDelete: {"DELETE"},
}

type foundOp struct {
	path   string
	method string
	item   *v3.PathItem
	op     *v3.Operation
	// implied is true for a lifecycle step that the contract does not have and that the model
	// implies (see impliedLifecycle). Its other fields are those of the call that stands in for it.
	implied bool
}

// parameters returns the effective parameters of the operation: those of the path item, with each
// one that the operation declares again (same name and location) replaced by the operation's own.
// OpenAPI reads an operation parameter as an override of the path item parameter.
func (f foundOp) parameters() []*v3.Parameter {
	if f.op == nil {
		return nil
	}
	var params []*v3.Parameter
	if f.item != nil {
		for _, p := range f.item.Parameters {
			if !slices.ContainsFunc(f.op.Parameters, func(o *v3.Parameter) bool { return o.Name == p.Name && o.In == p.In }) {
				params = append(params, p)
			}
		}
	}
	return append(params, f.op.Parameters...)
}

// Survey builds the type of the component schema name, as Build does for
// the resource fields, but it collects every error and goes on. Each error
// starts with its path. It is for measuring which shapes a spec uses that
// the model does not support.
func Survey(doc *v3.Document, name string) (*Type, []error) {
	return SurveyWithPolicy(doc, name, Policy{})
}

// SurveyWithPolicy is Survey under the given rule set.
func SurveyWithPolicy(doc *v3.Document, name string, policy Policy) (*Type, []error) {
	if doc.Components == nil || doc.Components.Schemas == nil {
		return nil, []error{errors.New("spec has no component schemas")}
	}
	proxy := doc.Components.Schemas.GetOrZero(name)
	if proxy == nil {
		return nil, []error{fmt.Errorf("component %s not found", name)}
	}
	var issues []error
	w := walk{stack: []string{"#/components/schemas/" + name}, issues: &issues, policy: &policy}
	t, err := typeOf(proxy, name, w)
	if err != nil {
		return nil, append(issues, err)
	}
	t.Schema = name // the component itself is not a $ref
	return t, issues
}

func findOperations(doc *v3.Document, name string, ids OperationIDs, p Policy) (map[verb]foundOp, error) {
	found := map[verb]foundOp{}
	if doc.Paths == nil {
		return nil, errors.New("spec has no paths")
	}
	ids, err := p.operationIDs(ids)
	if err != nil {
		return nil, err
	}
	explicit := map[verb]string{opCreate: ids.Create, opGet: ids.Get, opUpdate: ids.Update, opDelete: ids.Delete}
	candidates, hints := discoverOperations(doc, name, explicit, p)
	for _, v := range verbs {
		matches := candidates[v]
		if len(matches) > 1 {
			var names []string
			for _, match := range matches {
				names = append(names, match.op.OperationId)
			}
			slices.Sort(names)
			return nil, fmt.Errorf("%s: multiple operations: %s", v, strings.Join(names, ", "))
		}
		if len(matches) == 1 {
			found[v] = matches[0]
		}
	}
	impliedLifecycle(found, explicit, p)
	get, singleton := found[opGet]
	singleton = singleton && len(pathParams(get)) == 0 && !p.GetFromList
	for _, v := range verbs {
		f, ok := found[v]
		suffix := "_" + string(v) + name
		if v == opUpdate {
			suffix += " or _" + string(opReplace) + name
		}
		if !ok && singleton {
			return nil, fmt.Errorf("%s: a singleton (Get has no path parameter) needs Create, Get, Update, and Delete on one path; no operation with operationId suffix %s%s", v, suffix, hintSentence(hints[v]))
		}
		if !ok {
			return nil, fmt.Errorf("%s: no operation with operationId suffix %s%s", v, suffix, hintSentence(hints[v]))
		}
		if f.implied {
			continue // the call that stands in for this step was checked as its own step
		}
		if !slices.Contains(p.methods(v), f.method) {
			return nil, fmt.Errorf("%s: %s is %s, want %s", v, f.op.OperationId, f.method, strings.Join(p.methods(v), " or "))
		}
		if params := unsupportedRequiredParameters(v, f, p); len(params) != 0 {
			return nil, fmt.Errorf("%s: required %s parameter %q is not supported", v, params[0].In, params[0].Name)
		}
		if err := validateOnlyIssue("paths."+strings.ToLower(string(v)), v, f, p); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func unsupportedRequiredParameters(role verb, op foundOp, policy Policy) []*v3.Parameter {
	var params []*v3.Parameter
	for _, p := range slices.Concat(op.item.Parameters, op.op.Parameters) {
		if role == opGet && policy.Existing && policy.GetByIDs != "" && p.In == "query" && p.Name == policy.GetByIDs {
			continue // readBatchOperations checks the query type and identity.
		}
		if role == opUpdate && p.In == "query" && isUpdateMaskName(p.Name) {
			continue
		}
		if isWriteRole(role) && isValidateOnlyName(p.Name) {
			continue // validateOnlyIssue reports a required one as VALIDATE_ONLY_INVALID.
		}
		if _, sent := policy.GetQuery[p.Name]; role == opGet && p.In == "query" && sent {
			continue
		}
		if p.In != "path" && p.Required != nil && *p.Required {
			params = append(params, p)
		}
	}
	return params
}

func matchingOperations(doc *v3.Document, name string, role verb, explicit string) []foundOp {
	var matches []foundOp
	for path, item := range doc.Paths.PathItems.FromOldest() {
		for method, operation := range item.GetOperations().FromOldest() {
			match := operation.OperationId == explicit && explicit != ""
			if explicit == "" {
				match = strings.HasSuffix(operation.OperationId, "_"+string(role)+name)
				if role == opUpdate {
					match = match || strings.HasSuffix(operation.OperationId, "_"+string(opReplace)+name)
				}
			}
			if match {
				matches = append(matches, foundOp{path: path, method: strings.ToUpper(method), item: item, op: operation})
			}
		}
	}
	return matches
}

func (r *Resource) readOperations(ops map[verb]foundOp) error {
	if r.Policy.GetFromList {
		return r.readListOperations(ops)
	}
	if len(r.Policy.GetQuery) != 0 && !r.Policy.Overwrite {
		return errors.New("api.getFromList.query needs api.getFromList")
	}
	if r.Policy.DeleteIDs != "" {
		return errors.New("api.delete.ids is for a resource that is read from its List (api.getFromList)")
	}
	if r.Policy.GetByIDs != "" {
		return r.readBatchOperations(ops)
	}
	if r.Policy.Overwrite {
		if err := checkOverwrite(ops); err != nil {
			return err
		}
		r.Singleton, r.Overwrite = true, true
		return r.readTargets(ops)
	}
	if len(pathParams(ops[opGet])) == 0 {
		if err := checkSingleton(ops, r.Policy); err != nil {
			return err
		}
		r.Singleton = true
		r.AlwaysExists = ops[opDelete].implied
		return r.readTargets(ops)
	}
	id, err := idParam(ops[opGet])
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}
	r.IDParam = id
	item, err := r.itemOperations(ops)
	if err != nil {
		return err
	}
	for _, v := range item {
		other, err := idParam(ops[v])
		if err != nil {
			return fmt.Errorf("%s: %w", v, err)
		}
		if other != id {
			return fmt.Errorf("%s: id path parameter %q, want %q (as in get)", v, other, id)
		}
	}
	if params := pathParams(ops[opCreate]); len(params) != 0 {
		return fmt.Errorf("create: %d path parameters, want none", len(params))
	}
	itemPath := ops[opGet].path
	if !r.Policy.CustomMethods {
		if want := ops[opCreate].path + "/{" + id + "}"; itemPath != want {
			return fmt.Errorf("get: path %s, want %s", itemPath, want)
		}
	}
	for _, v := range item {
		if v == opDelete && r.Policy.DeleteOperation != "" {
			if !deleteActionPath(itemPath, ops[v].path) {
				return fmt.Errorf("%s: path %s, want %s/<action>", v, ops[v].path, itemPath)
			}
			continue
		}
		if r.Policy.CustomMethods && v == opDelete {
			continue
		}
		if ops[v].path != itemPath {
			return fmt.Errorf("%s: path %s, want %s (as in get)", v, ops[v].path, itemPath)
		}
	}

	return r.readTargets(ops)
}

// deleteActionPath reports whether path is the item path plus one literal
// segment, for example /things/{id}/archive. A Delete override uses this path.
func deleteActionPath(itemPath, path string) bool {
	segment, ok := strings.CutPrefix(path, itemPath+"/")
	return ok && segment != "" && !strings.ContainsAny(segment, "/{}")
}

// itemOperations returns the operations besides Get that must have the id in
// the path. Body-only Update ids exist in older APIs, but are outside the first
// generator PR. Migration support can add that contract separately.
func (r *Resource) itemOperations(ops map[verb]foundOp) ([]verb, error) {
	upd := ops[opUpdate]
	if r.Policy.UpdateIDInBody {
		if n := len(pathParams(upd)); n != 0 {
			return nil, fmt.Errorf("%s: the id is in the request body, but the path has %d parameters", opUpdate, n)
		}
		if !r.Policy.CustomMethods && upd.path != ops[opCreate].path {
			return nil, fmt.Errorf("%s: path %s, want %s (as in create)", opUpdate, upd.path, ops[opCreate].path)
		}
		return []verb{opDelete}, nil
	}
	if len(pathParams(upd)) == 0 {
		return nil, fmt.Errorf("%s: the id must be a required path parameter; an id in the request body is not supported", opUpdate)
	}
	return []verb{opUpdate, opDelete}, nil
}

// checkSingleton checks a singleton (D18): Create, Get, Update, and Delete on one path, with no
// path parameters. A Delete override is the exception: its operation is a POST on the Get path plus
// one segment, such as /things/disable, and it has no path parameter either.
func checkSingleton(ops map[verb]foundOp, p Policy) error {
	path := ops[opGet].path
	for _, v := range verbs {
		switch {
		case v == opDelete && p.DeleteOperation != "":
			if !deleteActionPath(path, ops[v].path) {
				return fmt.Errorf("%s: path %s, want %s/<action> (the Get path plus one segment)", v, ops[v].path, path)
			}
		case ops[v].path != path:
			return fmt.Errorf("%s: a singleton has one path; %s is not %s (as in get)", v, ops[v].path, path)
		}
		if n := len(pathParams(ops[v])); n != 0 {
			return fmt.Errorf("%s: a singleton has no path parameters, this one has %d", v, n)
		}
	}
	return nil
}

// checkOverwrite checks an Overwrite resource: Get has no path parameters, and Create, Update, and
// Delete are one write operation without path parameters.
func checkOverwrite(ops map[verb]foundOp) error {
	write := ops[opCreate].op.OperationId
	for _, v := range verbs {
		if n := len(pathParams(ops[v])); n != 0 {
			return &contractError{
				code:        "OVERWRITE_SHAPE_UNSUPPORTED",
				location:    "paths." + strings.ToLower(string(v)) + "." + ops[v].op.OperationId,
				message:     fmt.Sprintf("An overwrite resource has no path parameters; the %s operation has %d.", v, n),
				remediation: "Name a Get that lists every item, and a write that replaces them, both without path parameters.",
			}
		}
		if v != opGet && ops[v].op.OperationId != write {
			return &contractError{
				code:        "OVERWRITE_SHAPE_UNSUPPORTED",
				location:    "behavior-overrides.yaml:api.operations." + strings.ToLower(string(v)),
				message:     fmt.Sprintf("An overwrite resource uses one write for Create, Update, and Delete; %s names %s, and Create names %s.", v, ops[v].op.OperationId, write),
				remediation: "Name the write operation as create, update, and delete.",
			}
		}
	}
	return nil
}

// readTargets reads the method, path, body, and response of each operation.
func (r *Resource) readTargets(ops map[verb]foundOp) error {
	var err error
	targets := map[verb]*Operation{opCreate: &r.Create, opGet: &r.Get, opUpdate: &r.Update, opDelete: &r.Delete}
	for _, v := range verbs {
		f := ops[v]
		if f.implied && v == opDelete {
			continue // an always-exists singleton has no Delete call
		}
		o := targets[v]
		o.Method, o.Path, o.OperationID = f.method, f.path, f.op.OperationId
		if o.Body, err = bodyName(f.op); err != nil {
			return fmt.Errorf("%s: %w", v, err)
		}
	}
	if err := r.readBatchBodies(ops); err != nil {
		return err
	}
	for _, v := range verbs {
		if ops[v].implied && v == opDelete {
			continue
		}
		if targets[v].Response, err = r.response(ops[v].op, v); err != nil {
			return fmt.Errorf("%s: %w", v, err)
		}
	}
	for _, v := range []verb{opCreate, opUpdate} {
		if targets[v].Body == "" {
			return fmt.Errorf("%s: no request body", v)
		}
	}
	if r.Policy.DeleteOperation != "" && r.Policy.DeleteIDs == "" && ops[opDelete].op.RequestBody != nil {
		return fmt.Errorf("%s: %s has a request body, want none", opDelete, r.Delete.OperationID)
	}
	return nil
}

// readBodyTitles reads the title of each inline request body. openapi-generator
// adds "1" when a component schema in the same generated package has that name.
// The Go SDK is one package per tag, and unused components are dropped, so a
// component that only another tag references does not collide.
func (r *Resource) readBodyTitles(doc *v3.Document, ops map[verb]foundOp) {
	referenced := schemasReferencedByTags(doc, operationTags(ops))
	targets := map[verb]*Operation{opCreate: &r.Create, opUpdate: &r.Update}
	if r.Overwrite || r.Policy.DeleteIDs != "" {
		targets[opDelete] = &r.Delete // the write of an overwrite resource, or a remove through a body
	}
	for v, o := range targets {
		proxy := bodyProxy(ops[v].op)
		if o.Body != "inline" || proxy == nil || proxy.Schema() == nil {
			continue
		}
		o.BodyTitle = proxy.Schema().Title
		o.BodyTitleIsComponent = o.BodyTitle != "" && referenced[o.BodyTitle]
	}
	r.Update.BodyAsCreate = sameInlineBodies(r.Policy.bodyOf(ops[opCreate].op), r.Policy.bodyOf(ops[opUpdate].op))
}

// sameInlineBodies reports whether two inline bodies without a title are the same schema.
// openapi-generator then generates one type for both. A body with a title is named after it.
func sameInlineBodies(create, update *base.SchemaProxy) bool {
	if create == nil || update == nil || create.IsReference() || update.IsReference() {
		return false
	}
	c, u := create.Schema(), update.Schema()
	if c == nil || u == nil || c.Title != "" || u.Title != "" {
		return false
	}
	cr, cerr := c.Render()
	ur, uerr := u.Render()
	return cerr == nil && uerr == nil && bytes.Equal(cr, ur)
}

func operationTags(ops map[verb]foundOp) map[string]bool {
	tags := map[string]bool{}
	for _, f := range ops {
		if f.op == nil {
			continue
		}
		for _, tag := range f.op.Tags {
			tags[tag] = true
		}
	}
	return tags
}

// schemasReferencedByTags is the set of component names reachable from
// operations that carry one of tags. That is the set that remains in the
// per-tag Go package after unused components are removed.
func schemasReferencedByTags(doc *v3.Document, tags map[string]bool) map[string]bool {
	out := map[string]bool{}
	if doc == nil || doc.Paths == nil || doc.Paths.PathItems == nil || len(tags) == 0 {
		return out
	}
	seen := map[*base.SchemaProxy]bool{}
	var walk func(*base.SchemaProxy)
	walk = func(proxy *base.SchemaProxy) {
		if proxy == nil || seen[proxy] {
			return
		}
		seen[proxy] = true
		if ref := proxy.GetReference(); ref != "" {
			name, err := componentName(ref)
			if err != nil || out[name] {
				return
			}
			out[name] = true
			if doc.Components != nil && doc.Components.Schemas != nil {
				walk(doc.Components.Schemas.GetOrZero(name))
			}
			return
		}
		s := proxy.Schema()
		if s == nil {
			return
		}
		if s.Properties != nil {
			for _, p := range s.Properties.FromOldest() {
				walk(p)
			}
		}
		if s.Items != nil && s.Items.IsA() {
			walk(s.Items.A)
		}
		if s.AdditionalProperties != nil && s.AdditionalProperties.IsA() {
			walk(s.AdditionalProperties.A)
		}
		for _, p := range slices.Concat(s.AllOf, s.OneOf, s.AnyOf) {
			walk(p)
		}
		walk(s.Not)
	}
	for _, item := range doc.Paths.PathItems.FromOldest() {
		if item == nil {
			continue
		}
		for _, op := range item.GetOperations().FromOldest() {
			if op == nil || !sharesTag(op.Tags, tags) {
				continue
			}
			walk(bodyProxy(op))
			// openapi-generator also keeps the components that parameters use.
			for _, param := range slices.Concat(item.Parameters, op.Parameters) {
				if param != nil {
					walk(param.Schema)
				}
			}
			if op.Responses == nil || op.Responses.Codes == nil {
				continue
			}
			for _, resp := range op.Responses.Codes.FromOldest() {
				if resp == nil || resp.Content == nil {
					continue
				}
				if media := resp.Content.GetOrZero(jsonMedia); media != nil {
					walk(media.Schema)
				}
			}
		}
	}
	return out
}

func sharesTag(opTags []string, tags map[string]bool) bool {
	for _, tag := range opTags {
		if tags[tag] {
			return true
		}
	}
	return false
}

func pathParams(f foundOp) []*v3.Parameter {
	var params []*v3.Parameter
	for _, p := range slices.Concat(f.item.Parameters, f.op.Parameters) {
		if p.In == "path" {
			params = append(params, p)
		}
	}
	return params
}

func idParam(f foundOp) (string, error) {
	params := pathParams(f)
	if len(params) != 1 {
		return "", fmt.Errorf("%d path parameters, want 1", len(params))
	}
	p := params[0]
	if p.Required == nil || !*p.Required {
		return "", fmt.Errorf("path parameter %q is not required", p.Name)
	}
	return p.Name, nil
}

func bodyProxy(op *v3.Operation) *base.SchemaProxy {
	if op == nil || op.RequestBody == nil || op.RequestBody.Content == nil {
		return nil
	}
	media := op.RequestBody.Content.GetOrZero(jsonMedia)
	if media == nil {
		return nil
	}
	return media.Schema
}

func bodyName(op *v3.Operation) (string, error) {
	proxy := bodyProxy(op)
	switch {
	case proxy == nil && op != nil && op.RequestBody != nil:
		return "", fmt.Errorf("request body has no %s schema", jsonMedia)
	case proxy == nil:
		return "", nil
	case proxy.IsReference():
		return componentName(proxy.GetReference())
	}
	return "inline", nil
}

// emptyResponse sets Empty when the response schema has no fields.
func emptyResponse(out Response, proxy *base.SchemaProxy) (Response, error) {
	rs, err := schemaOf(proxy)
	if err != nil {
		return Response{}, err
	}
	out.Empty = rs.Properties == nil || rs.Properties.Len() == 0
	return out, nil
}

// emptyInlineObject reports whether proxy is an inline object with no fields
// and no composition, as the OpenAPI fork writes google.protobuf.Empty.
func emptyInlineObject(proxy *base.SchemaProxy) bool {
	s, err := schemaOf(proxy)
	if err != nil || proxy.IsReference() {
		return false
	}
	return (len(s.Type) == 0 || slices.Equal(s.Type, []string{"object"})) &&
		(s.Properties == nil || s.Properties.Len() == 0) &&
		s.AdditionalProperties == nil && len(s.AllOf) == 0 && len(s.OneOf) == 0 && len(s.AnyOf) == 0
}

// okSchema returns the JSON schema of the 200 response.
func okSchema(op *v3.Operation) (*base.SchemaProxy, error) {
	if op == nil || op.Responses == nil || op.Responses.Codes == nil {
		return nil, errors.New("no responses")
	}
	resp := op.Responses.Codes.GetOrZero("200")
	if resp == nil || resp.Content == nil || resp.Content.GetOrZero(jsonMedia) == nil || resp.Content.GetOrZero(jsonMedia).Schema == nil {
		return nil, fmt.Errorf("no 200 %s response schema", jsonMedia)
	}
	return resp.Content.GetOrZero(jsonMedia).Schema, nil
}

// response reads the 200 response. Except for Delete, it must return the resource: the
// resource itself (Direct), or one field that wraps it. An existing resource can also have a
// Create response that holds only the id (Policy.CreateResponseOnlyIDProperty), and an Update response with
// no fields. An existing singleton can also have a Create response that is an inline object with
// no fields: its Get needs no id. A tool then reads the resource with Get.
func (r *Resource) response(op *v3.Operation, v verb) (Response, error) {
	wrapped := v != opDelete
	if v == opCreate && r.Policy.CreateResponseOnlyIDProperty != "" && r.Policy.CreateResult != nil {
		return Response{}, errors.New("api.batchWrite.createResult and api.createResponseOnlyIDProperty both say what the Create response holds: keep one")
	}
	schema, err := okSchema(op)
	if err != nil {
		return Response{}, err
	}
	proxy := responseRef(schema)
	if r.Policy.Overwrite && v != opGet {
		// The write of an overwrite resource returns what it created, in its own shape. A tool
		// reads the resource with Get instead.
		if proxy == nil {
			if !emptyInlineObject(schema) {
				// The SDK names an inline response after the operation; the model has no name
				// for it, so a tool could not check or call it.
				return Response{}, &contractError{
					code:        "OVERWRITE_SHAPE_UNSUPPORTED",
					location:    "paths." + strings.ToLower(string(v)) + "." + op.OperationId + ".responses.200",
					message:     fmt.Sprintf("The write %s of an overwrite resource returns an inline object with fields; the model reads a component or an empty object.", op.OperationId),
					remediation: "Return a component schema, or an empty object, from the write.",
				}
			}
			return Response{Empty: true}, nil
		}
		name, err := componentName(proxy.GetReference())
		if err != nil {
			return Response{}, err
		}
		return Response{Schema: name}, nil
	}
	emptyAllowed := !wrapped || r.Policy.Existing && (v == opUpdate || v == opCreate && r.Singleton)
	if proxy == nil && emptyAllowed && emptyInlineObject(schema) {
		if v == opCreate && r.Policy.CreateResponseOnlyIDProperty != "" {
			return Response{}, fmt.Errorf("the response has no fields, so it has no property %q for the id (api.createResponseOnlyIDProperty)", r.Policy.CreateResponseOnlyIDProperty)
		}
		// google.protobuf.Empty is an inline object with no fields. The SDK
		// returns map[string]interface{}, the same as for an empty component.
		return Response{Empty: true}, nil
	}
	if proxy == nil {
		return Response{}, errors.New("200 response schema is inline, want a $ref")
	}
	name, err := componentName(proxy.GetReference())
	if err != nil {
		return Response{}, err
	}
	out := Response{Schema: name}
	if v == opCreate && r.Policy.CreateResponseOnlyIDProperty != "" {
		return r.idResponse(out, proxy)
	}
	if v == opCreate && r.Policy.CreateResult != nil {
		return r.resultResponse(out, proxy)
	}
	if !wrapped {
		return emptyResponse(out, proxy)
	}
	if v == opUpdate && r.Policy.Existing {
		if out, err = emptyResponse(out, proxy); err != nil || out.Empty {
			return out, err
		}
	}
	if name == r.Name {
		out.Direct = true
		return out, nil
	}
	s, err := schemaOf(proxy)
	if err != nil {
		return Response{}, err
	}
	arrays := r.Policy.itemsResponse(v)
	keys := r.wrapperKeys(s, arrays)
	if len(keys) != 1 {
		return Response{}, fmt.Errorf("response %s has properties %v, want one that wraps %s", name, propertyNames(s), r.Name)
	}
	innerProxy := propertyOf(s, keys[0])
	if arrays {
		items := arrayItems(innerProxy)
		if items == nil && v == opGet {
			return Response{}, fmt.Errorf("%s needs a response array of %s", r.Policy.readKey(), r.Name)
		}
		if items != nil {
			out.Items, innerProxy = true, items
		}
	}
	inner, err := componentName(unwrapRef(innerProxy))
	if err != nil {
		return Response{}, fmt.Errorf("response %s.%s: %w", name, keys[0], err)
	}
	if inner != r.Name {
		return Response{}, fmt.Errorf("response %s.%s is %s, want %s", name, keys[0], inner, r.Name)
	}
	out.Field = keys[0]
	return out, nil
}

// idResponse reads a Create response that holds only the id of the new resource, in the property
// that the behavior-overrides file names.
func (r *Resource) idResponse(out Response, proxy *base.SchemaProxy) (Response, error) {
	s, err := schemaOf(proxy)
	if err != nil {
		return Response{}, err
	}
	key := r.Policy.CreateResponseOnlyIDProperty
	if out.Schema == r.Name {
		return Response{}, fmt.Errorf("response %s is the resource, so api.createResponseOnlyIDProperty has nothing to read back", out.Schema)
	}
	for _, name := range propertyNames(s) {
		if inner, err := componentName(unwrapRef(propertyOf(s, name))); err == nil && inner == r.Name {
			return Response{}, fmt.Errorf("response %s.%s holds the resource, so api.createResponseOnlyIDProperty has nothing to read back", out.Schema, name)
		}
	}
	var property *base.SchemaProxy
	if s != nil && s.Properties != nil {
		property = propertyOf(s, key)
	}
	if property == nil {
		return Response{}, fmt.Errorf("response %s has no property %q for the id (api.createResponseOnlyIDProperty)", out.Schema, key)
	}
	ps, err := schemaOf(property)
	if err != nil {
		return Response{}, fmt.Errorf("response %s.%s: %w", out.Schema, key, err)
	}
	// The id can be inside a one-property object that the policy unwraps, as the id field of the
	// resource is.
	if component := wrapperComponent(property); component != "" && r.Policy.unwraps(out.Schema, key, component) {
		at := "components.schemas." + out.Schema + "." + key
		t, err := typeOf(property, at, walk{policy: &r.Policy})
		if err != nil {
			return Response{}, err
		}
		if t, err = collapse(at, out.Schema, key, t); err != nil {
			return Response{}, err
		}
		if _, ok := supportedIDType(t); !ok {
			return Response{}, fmt.Errorf("response %s.%s holds %s in its wrapper, want a string, int32, or int64 id", out.Schema, key, typeLabel(t))
		}
		out.ID, out.idType = key, t
		return out, nil
	}
	// An id that is a plain integer, as the id of the resource is.
	if slices.Equal(ps.Type, []string{"integer"}) {
		at := "components.schemas." + out.Schema + "." + key
		t, err := typeOf(property, at, walk{policy: &r.Policy})
		if err != nil {
			return Response{}, err
		}
		if _, ok := supportedIDType(t); !ok {
			return Response{}, fmt.Errorf("response %s.%s holds %s, want a string, int32, or int64 id", out.Schema, key, typeLabel(t))
		}
		out.ID, out.idType = key, t
		return out, nil
	}
	if !slices.Equal(ps.Type, []string{"string"}) {
		return Response{}, fmt.Errorf("response %s.%s has type %v, want a string or integer id, or a wrapper of the id that the policy unwraps (api.createResponseOnlyIDProperty)", out.Schema, key, ps.Type)
	}
	out.ID = key
	return out, nil
}

// checkCreateResponseID checks that the id of a Create response that holds only the id has the
// shape of the id field: a string, or the same wrapper around the same property.
func (r *Resource) checkCreateResponseID() error {
	resp := r.Create.Response
	switch {
	case resp.ID == "":
		return nil
	case resp.idType != nil && len(resp.idType.Wrappers) == 0:
		if len(r.IDType.Wrappers) != 0 || r.IDType.Kind != resp.idType.Kind || r.IDType.Format != resp.idType.Format {
			return fmt.Errorf("%s: the Create response holds the id as %s, but the id field is %s", r.Name, typeLabel(resp.idType), typeLabel(r.IDType))
		}
		return nil
	case resp.idType == nil && (r.IDType.Kind != String || len(r.IDType.Wrappers) != 0):
		return fmt.Errorf("%s: the Create response holds the id as a string, but the id field is not a string", r.Name)
	case resp.idType != nil && !sameIDWrapper(resp.idType, r.IDType):
		w := resp.idType.Wrappers[0]
		return fmt.Errorf("%s: the Create response holds the id in %s.%s, but the id field is not the same id in a %s wrapper", r.Name, resp.ID, w.Field, w.Schema)
	}
	return nil
}

// sameIDWrapper reports whether two ids are the same value inside the same one wrapper.
func sameIDWrapper(a, b *Type) bool {
	return len(a.Wrappers) == 1 && len(b.Wrappers) == 1 && a.Wrappers[0].Schema == b.Wrappers[0].Schema &&
		a.Wrappers[0].Field == b.Wrappers[0].Field && a.Kind == b.Kind && a.Format == b.Format
}

// wrapperKeys returns the properties of a response that wraps the resource. A released API can
// return other values next to the resource, such as the ids of objects that the call also
// changed, so existing mode keeps only the properties that hold the resource. The generated
// code reads only the resource. With arrays, a property that holds an array of the resource holds it
// too.
func (r *Resource) wrapperKeys(s *base.Schema, arrays bool) []string {
	keys := propertyNames(s)
	if len(keys) == 1 || !r.Policy.wrapsResponses() {
		return keys
	}
	return slices.DeleteFunc(keys, func(key string) bool {
		proxy := propertyOf(s, key)
		if items := arrayItems(proxy); arrays && items != nil {
			proxy = items
		}
		inner, err := componentName(unwrapRef(proxy))
		return err != nil || inner != r.Name
	})
}

// itemsResponse reports whether the response of the lifecycle step v can hold the resource in an
// array: the batch Get of GetByIDs, and the Update of BatchWrite.
func (p Policy) itemsResponse(v verb) bool {
	return v == opGet && p.readsItems() || v == opUpdate && p.BatchWrite
}

// readsItems reports whether Get reads an array that holds the resource: a batch Get (GetByIDs), or
// the List (GetFromList).
func (p Policy) readsItems() bool { return p.GetByIDs != "" || p.GetFromList }

// readKey is the overrides key that makes Get read an array.
func (p Policy) readKey() string {
	if p.GetFromList {
		return "api.getFromList"
	}
	return "api.getByIDs"
}

// responseRef returns a 200 response schema that is "$ref: X", or the $ref
// inside "allOf: [$ref: X]". The OpenAPI fork writes the allOf form for a
// response_body field with a description, because OpenAPI 3.0 ignores the
// siblings of a $ref. It returns nil for any other schema.
func responseRef(proxy *base.SchemaProxy) *base.SchemaProxy {
	if proxy == nil || proxy.IsReference() {
		return proxy
	}
	s, err := schemaOf(proxy)
	if err != nil {
		return nil
	}
	if inner, err := singleAllOf(s, "200 response schema"); err == nil && inner.IsReference() {
		return inner
	}
	return nil
}

// unwrapRef returns the $ref of a property that is "$ref: X" or "allOf: [$ref: X]".
func unwrapRef(proxy *base.SchemaProxy) string {
	if proxy == nil {
		return ""
	}
	if proxy.IsReference() {
		return proxy.GetReference()
	}
	if s := proxy.Schema(); s != nil && len(s.AllOf) == 1 {
		return s.AllOf[0].GetReference()
	}
	return ""
}

func componentName(ref string) (string, error) {
	name, ok := strings.CutPrefix(ref, componentPrefix)
	if !ok || name == "" {
		return "", fmt.Errorf("$ref %q is not a local component schema", ref)
	}
	return name, nil
}

// refSiblingTarget returns the target of a $ref that has sibling keywords, such
// as a default next to an enum $ref, and nil for any other schema. sibling is
// the schema of proxy, which holds only the sibling keywords.
func refSiblingTarget(proxy *base.SchemaProxy, sibling *base.Schema) *base.Schema {
	if proxy == nil || len(sibling.Type) != 0 || !proxy.IsTransformedRefWithSiblings() {
		return nil
	}
	semantic, err := proxy.BuildTransformedRefSemanticSchema(sibling)
	if err != nil || semantic == nil || len(semantic.AllOf) != 2 || semantic.AllOf[1] == nil {
		return nil
	}
	target, err := schemaOf(semantic.AllOf[1])
	if err != nil {
		return nil
	}
	return target
}

// refSiblingAllowed are the keywords that can sit next to a $ref: the type comes from the
// target, so only a default and text that describes the value keep their meaning.
var refSiblingAllowed = map[string]bool{
	"$ref": true, "default": true, "description": true, "title": true, "readOnly": true,
	"deprecated": true, "example": true, "examples": true, "$comment": true,
}

// refSiblingConstraints returns the keywords next to a $ref outside refSiblingAllowed, foreign x-
// extensions, x-coralogix-presence, and x-coralogix-iac. The type comes from the target, so these
// would be lost.
func refSiblingConstraints(proxy *base.SchemaProxy) []string {
	node := proxy.GetValueNode()
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	// libopenapi writes a $ref with siblings as allOf: [siblings, $ref].
	if len(node.Content) == 2 && node.Content[0].Value == "allOf" && len(node.Content[1].Content) == 2 {
		node = node.Content[1].Content[0]
	}
	var out []string
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		// A foreign x- extension is never read. Of the Coralogix extensions, only presence and
		// the iac hints describe the field itself; the others describe the type, which comes
		// from the target.
		if !refSiblingAllowed[key] && (!strings.HasPrefix(key, "x-") || strings.HasPrefix(key, "x-coralogix-") && key != extPresence && key != extIac) {
			out = append(out, key)
		}
	}
	return out
}

func schemaOf(proxy *base.SchemaProxy) (*base.Schema, error) {
	if proxy == nil {
		return nil, errors.New("missing schema")
	}
	s := proxy.Schema()
	if s == nil {
		if err := proxy.GetBuildError(); err != nil {
			return nil, err
		}
		return nil, errors.New("empty schema")
	}
	return s, nil
}

func propertyNames(s *base.Schema) []string {
	if s == nil || s.Properties == nil {
		return nil
	}
	return slices.Collect(s.Properties.KeysFromOldest())
}

func propertyOf(s *base.Schema, name string) *base.SchemaProxy {
	if s == nil || s.Properties == nil {
		return nil
	}
	return s.Properties.GetOrZero(name)
}

// location is one of the three schemas where a resource field can appear.
type location struct {
	name   string
	schema *base.Schema
}

func (r *Resource) readFields(doc *v3.Document, ops map[verb]foundOp) error {
	createBody, updateBody, getSchema, err := r.fieldSchemas(doc, ops)
	if err != nil {
		return err
	}
	r.CreateRequestID, r.CreateRequestIDIn = r.Policy.createRequestIDKey(ops[opCreate], ops[opUpdate], getSchema)
	// Request-level fields of the body are no resource fields. A key in the query leaves a body
	// property of the same name a resource field.
	requestFields := r.Policy.validateOnlyFields(ops)
	if r.CreateRequestIDIn == RequestInBody {
		requestFields = append(requestFields, r.CreateRequestID)
	}
	if createBody, err = r.Policy.foldCreateBody(r.Name, createBody); err != nil {
		return err
	}
	if err := r.checkBodies(createBody, updateBody, getSchema, ops[opUpdate]); err != nil {
		return err
	}
	names := propertyNames(getSchema)
	for _, body := range []*base.Schema{createBody, updateBody} {
		for _, n := range propertyNames(body) {
			if slices.Contains(requestFields, n) {
				continue // the idempotency key and the validate-only flag are no resource fields
			}
			p, err := r.requestProperty(body, n)
			if err != nil {
				return fmt.Errorf("%s: %w", r.Name, err)
			}
			if p != nil && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	for _, n := range names {
		if slices.Contains(requestFields, n) {
			continue
		}
		if r.Policy.skips(r.Name, n) {
			// The resource does not manage the field, so its lifecycle does not matter.
			continue
		}
		f, err := r.resourceField(n, createBody, updateBody, getSchema)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Name, err)
		}
		f.RequestPath = r.Policy.requestNames(r.Name)[n]
		f.UpdateRequestPath = r.Policy.updateRequestNames(r.Name)[n]
		f.CreateNegated = r.Policy.createNegates(r.Name, n)
		if f.CreateNegated && f.Create != nil {
			// The default is in the terms of the resource field, like the Update and Get defaults.
			f.Create.Default = negatedBoolDefault(f.Create.Default)
		}
		if f.CreateNegated && (f.Create == nil || f.Type == nil || f.Type.Kind != Bool) {
			return fmt.Errorf("%s: CREATE_NEGATED_UNSUPPORTED: createNegate needs a boolean field that the Create body sends, and %s is not", r.Name, n)
		}
		r.Fields = append(r.Fields, f)
	}
	groups, err := r.rootGroups(createBody)
	if err != nil {
		return fmt.Errorf("%s: %w", r.Name, err)
	}
	r.Groups = groups
	return nil
}

// rootGroups returns the oneOf groups among the configurable top-level fields:
// the oneOf of the Create request and of its allOf entries. An arm is an optional
// top-level field, and a field is in at most one group.
func (r *Resource) rootGroups(requestSchema *base.Schema) ([]OneOfGroup, error) {
	if len(requestSchema.OneOf) == 0 && !groupsOnlyAllOf(requestSchema) {
		return nil, nil
	}
	schemas := []*base.Schema{requestSchema}
	for _, proxy := range requestSchema.AllOf {
		e, err := schemaOf(proxy)
		if err != nil {
			return nil, err
		}
		schemas = append(schemas, e)
	}
	used := map[string]bool{}
	var groups []OneOfGroup
	for _, e := range schemas {
		if len(e.OneOf) == 0 {
			continue
		}
		g, err := oneOfArms(e)
		if err != nil {
			return nil, err
		}
		// A skipped arm is never sent, so a group with one arm left is no group.
		if kept := r.Policy.withoutSkippedArms(r.Name, []OneOfGroup{g}); len(kept) == 0 {
			continue
		} else {
			g = kept[0]
		}
		for _, arm := range g.Arms {
			i := slices.IndexFunc(r.Fields, func(f *ResourceField) bool { return f.Name == arm })
			switch {
			case i < 0:
				return nil, fmt.Errorf("oneOf arm %s is not a field", arm)
			case used[arm]:
				return nil, fmt.Errorf("oneOf arm %s is in two groups", arm)
			case r.Fields[i].Create != nil && r.Fields[i].Create.Required:
				return nil, fmt.Errorf("oneOf arm %s is required in Create", arm)
			}
			used[arm] = true
		}
		groups = append(groups, g)
	}
	return groups, nil
}

// fieldSchemas returns the three schemas where a resource field can appear:
// the Create body, the Update body, and the resource component (Get).
func (r *Resource) fieldSchemas(doc *v3.Document, ops map[verb]foundOp) (createBody, updateBody, getSchema *base.Schema, err error) {
	if createBody, err = schemaOf(r.Policy.requestBody(ops[opCreate].op)); err != nil {
		return nil, nil, nil, fmt.Errorf("create body: %w", err)
	}
	if updateBody, err = schemaOf(r.Policy.requestBody(ops[opUpdate].op)); err != nil {
		return nil, nil, nil, fmt.Errorf("update body: %w", err)
	}
	if doc.Components == nil || doc.Components.Schemas == nil {
		return nil, nil, nil, errors.New("spec has no component schemas")
	}
	component := doc.Components.Schemas.GetOrZero(r.Name)
	if component == nil {
		return nil, nil, nil, fmt.Errorf("component %s not found", r.Name)
	}
	if getSchema, err = schemaOf(component); err != nil {
		return nil, nil, nil, fmt.Errorf("%s: %w", r.Name, err)
	}
	createBody, updateBody, report := r.Policy.shapeRequests(r.Name, r.ID(), ops, createBody, updateBody, getSchema)
	if len(report) != 0 {
		return nil, nil, nil, fmt.Errorf("%s: %s", report[0].Code, report[0].Message)
	}
	return createBody, updateBody, getSchema, nil
}

// checkBodies checks the update mask, the id fields, and the required lists.
func (r *Resource) checkBodies(createBody, updateBody, getSchema *base.Schema, update foundOp) error {
	if err := r.checkUpdateContract(updateBody, update); err != nil {
		return err
	}
	for _, loc := range []location{{"create body", createBody}, {r.Name, getSchema}} {
		if name := maskProperty(loc.schema); name != "" {
			return fmt.Errorf("%s: unexpected %s property", loc.name, name)
		}
	}
	if !r.Singleton && propertyOf(getSchema, r.IDField) == nil {
		return fmt.Errorf("%s: no field %q for the id path parameter", r.Name, r.IDField)
	}
	for _, loc := range []location{{"create body", createBody}, {"update body", updateBody}, {r.Name, getSchema}} {
		if err := checkRequired(loc.schema); err != nil {
			return fmt.Errorf("%s: %w", loc.name, err)
		}
	}
	return nil
}

// checkUpdateContract checks the PATCH updateMask query parameter. A full
// replace has no update mask.
func (r *Resource) checkUpdateContract(updateBody *base.Schema, update foundOp) error {
	return r.checkUpdateMask(updateBody, update)
}

func (r *Resource) checkUpdateMask(updateBody *base.Schema, update foundOp) error {
	bodyMask := maskProperty(updateBody)
	params := maskParameters(update)
	if r.UpdateMethod == "POST" {
		if r.Policy.UpdateMaskInBody {
			return errors.New("api.updateMaskInBody does not apply to an Update by POST, which has no update mask")
		}
		return checkNoUpdateMask("an Update by POST", bodyMask, params)
	}
	if r.Policy.UpdateMaskInBody {
		if r.Replace {
			return errors.New("api.updateMaskInBody does not apply to a full replace (PUT)")
		}
		return r.readBodyUpdateMask(updateBody, bodyMask, params)
	}
	if r.Replace {
		return checkNoUpdateMask("a full replace (PUT)", bodyMask, params)
	}
	if bodyMask != "" {
		if len(params) == 0 {
			return &UpdateMaskInBodyError{Property: bodyMask}
		}
		return fmt.Errorf("update body: %s must be a query parameter, not a body property", bodyMask)
	}
	if len(params) == 0 {
		return fmt.Errorf("update parameters: no %s or %s query parameter", updateMaskField, updateMaskProtoField)
	}
	if len(params) > 1 {
		return fmt.Errorf("update parameters: %d %s or %s parameters, want 1", len(params), updateMaskField, updateMaskProtoField)
	}
	return r.readUpdateMask(params[0])
}

// UpdateMaskInBodyError is the error of a build whose policy has the update mask in the query,
// while the Update body has a mask property and the operation has no mask parameter, so the
// contract can only mean a body mask. It
// tells a tool that builds a released resource without knowing where the mask is that the policy
// needs UpdateMaskInBody (api.updateMaskInBody). Use errors.As, not the message. A new resource
// never gets it: the model reads the body mask from the contract.
type UpdateMaskInBodyError struct {
	Property string // the body property, updateMask or update_mask
}

func (e *UpdateMaskInBodyError) Error() string {
	return fmt.Sprintf("update body: %s must be a query parameter, not a body property", e.Property)
}

func checkNoUpdateMask(what, bodyMask string, params []*v3.Parameter) error {
	if bodyMask != "" {
		return fmt.Errorf("update body: %s has no %s property", what, bodyMask)
	}
	if len(params) != 0 {
		return fmt.Errorf("update parameters: %s has no %s parameter", what, params[0].Name)
	}
	return nil
}

// readBodyUpdateMask accepts an optional updateMask string on the JSON body.
// The generated update sets it to the same changed-field mask a query
// parameter would send.
func (r *Resource) readBodyUpdateMask(body *base.Schema, name string, params []*v3.Parameter) error {
	if len(params) != 0 {
		return fmt.Errorf("update parameters: %s is both a body property and a parameter", params[0].Name)
	}
	if name == "" {
		return fmt.Errorf("update body: api.updateMaskInBody needs an optional %s or %s string property", updateMaskField, updateMaskProtoField)
	}
	proxy := propertyOf(body, name)
	s, err := schemaOf(proxy)
	if err != nil || !slices.Equal(s.Type, []string{"string"}) {
		return fmt.Errorf("update body: %s must have a string schema", name)
	}
	if slices.Contains(body.Required, name) {
		return fmt.Errorf("update body: %s must be optional", name)
	}
	r.MaskInBody = true
	r.UpdateMask = name
	r.UpdateMaskPattern = s.Pattern
	return nil
}

func (r *Resource) readUpdateMask(mask *v3.Parameter) error {
	if mask.In != "query" {
		return fmt.Errorf("update parameters: %s is in %q, want query", mask.Name, mask.In)
	}
	if mask.Required == nil || !*mask.Required {
		return fmt.Errorf("update parameters: %s must be required", mask.Name)
	}
	if mask.Schema == nil {
		return fmt.Errorf("update parameters: %s has no schema", mask.Name)
	}
	ms, err := schemaOf(mask.Schema)
	if err != nil || !slices.Equal(ms.Type, []string{"string"}) {
		return fmt.Errorf("update parameters: %s must have a string schema", mask.Name)
	}
	r.UpdateMask = mask.Name
	r.UpdateMaskPattern = ms.Pattern
	return nil
}

func isUpdateMaskName(name string) bool {
	return name == updateMaskField || name == updateMaskProtoField
}

// readValidateOnly records whether Create and Update have the validate-only flag, and where.
// findOperations has checked its shape.
func (r *Resource) readValidateOnly(ops map[verb]foundOp) {
	r.CreateValidateOnlyIn = r.Policy.validateOnlyLocation(ops[opCreate])
	r.UpdateValidateOnlyIn = r.Policy.validateOnlyLocation(ops[opUpdate])
	r.CreateValidateOnly = r.CreateValidateOnlyIn != ""
	r.UpdateValidateOnly = r.UpdateValidateOnlyIn != ""
}

// validateOnlyLocation returns where op has the validate-only flag, "" when it has none.
func (p Policy) validateOnlyLocation(op foundOp) RequestLocation {
	switch {
	case len(validateOnlyParameters(op)) != 0:
		return RequestInQuery
	case len(p.validateOnlyProperties(op)) != 0:
		return RequestInBody
	}
	return ""
}

// validateOnlyIssue checks the AIP-163 validate-only flag of a Create or Update operation. It is
// nil when the operation has no flag, or one optional boolean: a query parameter, or a property at
// the top level of the JSON body. Any other shape is VALIDATE_ONLY_INVALID: a tool cannot send it
// as a dry-run flag, and a required one would turn every write into a dry run. Generation
// (findOperations) and the check (operationCandidateIssues) both call it, so they accept the same
// contracts.
func validateOnlyIssue(location string, role verb, op foundOp, policy Policy) *contractError {
	if !isWriteRole(role) {
		return nil // only a write has a dry run; another operation ignores the flag
	}
	params, props := validateOnlyParameters(op), policy.validateOnlyProperties(op)
	invalid := func(where, name, problem string) *contractError {
		return &contractError{
			code:     "VALIDATE_ONLY_INVALID",
			location: fmt.Sprintf("%s.%s.%s.%s", location, op.op.OperationId, where, name),
			message: fmt.Sprintf("The validate-only flag %q %s. It must be one optional boolean: a query parameter, "+
				"or a property at the top level of the JSON body.", name, problem),
			remediation: `Declare validate_only once, as an optional bool field of the request. With body: "<resource>" it is a query parameter; with body: "*" it is a property of the JSON body.`,
		}
	}
	switch {
	case len(params) != 0 && len(props) != 0:
		return invalid("parameters."+params[0].In, params[0].Name, "is a query parameter and a property of the JSON body")
	case len(params) != 0:
		return validateOnlyParameterIssue(params, invalid)
	case len(props) != 0:
		return validateOnlyPropertyIssue(bodySchemaOrNil(policy.bodyOf(op.op)), props, invalid)
	}
	return nil
}

// validateOnlyParameterIssue checks the validate-only query parameters of an operation.
func validateOnlyParameterIssue(params []*v3.Parameter, invalid func(where, name, problem string) *contractError) *contractError {
	p := params[0]
	where := "parameters." + p.In
	if len(params) > 1 {
		return invalid(where, p.Name, fmt.Sprintf("appears %d times", len(params)))
	}
	if p.In != "query" {
		return invalid(where, p.Name, fmt.Sprintf("is in %q", p.In))
	}
	if p.Required != nil && *p.Required {
		return invalid(where, p.Name, "is required")
	}
	if p.Schema == nil {
		return invalid(where, p.Name, "has no schema")
	}
	if s, err := schemaOf(p.Schema); err != nil || !slices.Equal(s.Type, []string{"boolean"}) {
		return invalid(where, p.Name, "is not a boolean")
	}
	return nil
}

// validateOnlyPropertyIssue checks the validate-only properties at the top level of a JSON body.
func validateOnlyPropertyIssue(body *base.Schema, props []string, invalid func(where, name, problem string) *contractError) *contractError {
	name := props[0]
	if len(props) > 1 {
		return invalid("requestBody", name, fmt.Sprintf("appears %d times", len(props)))
	}
	if slices.Contains(body.Required, name) {
		return invalid("requestBody", name, "is required")
	}
	s, err := schemaOf(propertyOf(body, name))
	if err != nil || !slices.Equal(s.Type, []string{"boolean"}) {
		return invalid("requestBody", name, "is not a boolean")
	}
	if s.ReadOnly != nil && *s.ReadOnly {
		return invalid("requestBody", name, "is readOnly")
	}
	return nil
}

// validateOnlyParameters returns the validate-only parameters of op, under either name.
func validateOnlyParameters(op foundOp) []*v3.Parameter {
	if op.op == nil {
		return nil
	}
	var params []*v3.Parameter
	for _, p := range op.parameters() {
		if isValidateOnlyName(p.Name) {
			params = append(params, p)
		}
	}
	return params
}

// validateOnlyProperties returns the validate-only properties at the top level of the JSON body of
// op, under either name: among the fields of a body without a request wrapper, or beside the
// wrapper. A property inside the wrapper is a field of the resource. The name decides: a top-level
// property with this name and another meaning is the flag too, so name it differently.
func (p Policy) validateOnlyProperties(op foundOp) []string {
	if op.op == nil {
		return nil
	}
	body := bodySchemaOrNil(p.bodyOf(op.op))
	var names []string
	for _, name := range []string{validateOnlyField, validateOnlyProtoField} {
		if propertyOf(body, name) != nil {
			names = append(names, name)
		}
	}
	return names
}

// validateOnlyFields returns the validate-only properties of Create and Update that sit among the
// resource fields: those of a body without a request wrapper. The field checks and Build leave them
// out. A flag beside the wrapper is not in the body that they read.
func (p Policy) validateOnlyFields(ops map[verb]foundOp) []string {
	var names []string
	for _, role := range []verb{opCreate, opUpdate} {
		op := ops[role]
		if op.op == nil || p.RequestWrapper != "" && propertyOf(bodySchemaOrNil(p.bodyOf(op.op)), p.RequestWrapper) != nil {
			continue
		}
		names = append(names, p.validateOnlyProperties(op)...)
	}
	return names
}

func isValidateOnlyName(name string) bool {
	return name == validateOnlyField || name == validateOnlyProtoField
}

// isWriteRole reports whether the role writes the resource: Create, or Update (which also
// stands for Replace).
func isWriteRole(role verb) bool { return role == opCreate || role == opUpdate }

// maskProperty returns the name of the update mask property of s, or "".
func maskProperty(s *base.Schema) string {
	for _, name := range []string{updateMaskField, updateMaskProtoField} {
		if propertyOf(s, name) != nil {
			return name
		}
	}
	return ""
}

// maskParameters returns the update mask parameters of op, under either name.
func maskParameters(op foundOp) []*v3.Parameter {
	var params []*v3.Parameter
	for _, p := range slices.Concat(op.item.Parameters, op.op.Parameters) {
		if isUpdateMaskName(p.Name) {
			params = append(params, p)
		}
	}
	return params
}

// requestProperty returns the property name of a request body when it is a
// resource field, else nil. A PATCH update mask is a query parameter, not a
// body property. A readOnly property is not a request field.
// A readOnly property is set by the server (proto OUTPUT_ONLY). A full
// replace often sends the whole resource, so its body also has them, for
// example createTime.
func (r *Resource) requestProperty(body *base.Schema, name string) (*base.SchemaProxy, error) {
	if r.Policy.readOnly(r.Name, name) {
		return nil, nil // the server sets the field, so it is not in a request
	}
	if r.Policy.UpdateMaskInBody && isUpdateMaskName(name) {
		return nil, nil // the mask is not a resource field and is not sent
	}
	return requestProperty(body, name)
}

func requestProperty(body *base.Schema, name string) (*base.SchemaProxy, error) {
	p := propertyOf(body, name)
	if p == nil {
		return nil, nil
	}
	s, err := schemaOf(p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if s.ReadOnly != nil && *s.ReadOnly {
		return nil, nil
	}
	return p, nil
}

func (r *Resource) resourceField(name string, createBody, updateBody, getSchema *base.Schema) (*ResourceField, error) {
	cp, err := r.requestProperty(createBody, name)
	if err != nil {
		return nil, fmt.Errorf("create body: %w", err)
	}
	up, err := r.requestProperty(updateBody, name)
	if err != nil {
		return nil, fmt.Errorf("update body: %w", err)
	}
	gp := propertyOf(getSchema, name)
	behavior, err := classifyTopLevel(r.Policy, r.ID(), name, cp != nil, up != nil, gp != nil, r.Policy.withUpdateDefault(r.Name, name, schemaDefault(up)) != nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	f := &ResourceField{Name: name, Behavior: behavior, InGet: gp != nil}
	if f.Description, err = description(gp); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	// The Get type comes first: Classify ensures that the field is in Get.
	if f.Type, err = typeOf(gp, name, walk{policy: &r.Policy}); err == nil {
		err = r.Policy.projectItems(r.Name, name, f.Type)
	}
	if err == nil {
		r.Policy.asSet(r.Name, name, f.Type)
	}
	if err != nil {
		return nil, err
	}
	getAttrs, err := attrsOf(getSchema, name, gp)
	if err != nil {
		return nil, fmt.Errorf("%s: get: %w", name, err)
	}
	f.Get = &getAttrs
	var requests [2]*Type
	for i, loc := range []struct {
		name  string
		body  *base.Schema
		proxy *base.SchemaProxy
		attrs **Attrs
	}{
		{"create", createBody, cp, &f.Create},
		{"update", updateBody, up, &f.Update},
	} {
		if loc.proxy == nil {
			continue
		}
		if requests[i], err = typeOf(loc.proxy, name, walk{policy: &r.Policy}); err == nil {
			r.Policy.asSet(r.Name, name, requests[i])
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", loc.name, err)
		}
		a, err := attrsOf(loc.body, name, loc.proxy)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", name, loc.name, err)
		}
		a.Required = slices.Contains(r.Policy.requiredOf(r.Name, loc.body.Required), name)
		*loc.attrs = &a
	}
	if cp == nil && f.Update != nil && f.Update.Default == nil {
		// Create cannot send the field: an updateDefault line gives the value that it stores.
		f.Update.Default = r.Policy.updateDefault(r.Name, name)
	}
	for i := range requests {
		if requests[i], err = r.Policy.shapeNested(r.Name, fieldLocation(r.Name, name), f.Type, requests[i], r.shapeUsed); err != nil {
			return nil, err
		}
	}
	if r.Overwrite && requests[0] != nil {
		// Get lists the items of every resource that its query can select; the write limits one.
		f.Type.MinItems, f.Type.MaxItems = requests[0].MinItems, requests[0].MaxItems
	}
	wrapper, used, err := r.Policy.collapseRequestWrappers(r.Name, name, f.Type, &requests)
	if err != nil {
		return nil, err
	}
	if r.Policy.releasedLimits(r.Name, name) {
		// The field keeps its released behavior: its schemas carry different limits, and the
		// released resource enforces none — it sends what the configuration holds and stores
		// what the response echoes. The merge then compares the types without the limits.
		withoutLimits(f.Type)
		for i := range requests {
			withoutLimits(requests[i])
		}
	} else if r.Policy.releasedLimitsKind() && limitsDiffer(fieldLocation(r.Name, name), f.Type, requests, len(r.Policy.CreateAsOf(r.Name, name)) != 0) {
		// The kind states it for every field: the same behavior, for the fields whose limits differ.
		withoutLimits(f.Type)
		for i := range requests {
			withoutLimits(requests[i])
		}
	}
	if err := mergeFoldedRequests(fieldLocation(r.Name, name), f.Type, requests[0], requests[1], len(r.Policy.CreateAsOf(r.Name, name)) != 0); err != nil {
		return nil, err
	}
	if wrapper != nil {
		// The value that the response holds directly sits in a wrapper in a request.
		f.Type.RequestWrapper = wrapper
	}
	for line := range used {
		r.requestUnwrapUsed[line] = true
	}
	return f, nil
}

// fieldLocation is the issue location of a top-level field.
func fieldLocation(resource, field string) string {
	return "components.schemas." + resource + "." + field
}

// description is the description of a property schema, also when it wraps a
// $ref in allOf.
func description(proxy *base.SchemaProxy) (string, error) {
	s, err := schemaOf(proxy)
	if err != nil {
		return "", err
	}
	if target := refSiblingTarget(proxy, s); s.Description == "" && target != nil {
		// A $ref with a sibling default keeps the description of its target.
		return target.Description, nil
	}
	return s.Description, nil
}

// checkRequired checks that each name in "required" is a property.
func checkRequired(s *base.Schema) error {
	if s == nil {
		return errors.New("missing schema")
	}
	for _, n := range s.Required {
		if propertyOf(s, n) == nil {
			return fmt.Errorf("required %q is not a property", n)
		}
	}
	return nil
}

// attrsOf reads the attributes of property name of parent. The attributes are
// on the property schema, also when it wraps a $ref in allOf.
func attrsOf(parent *base.Schema, name string, proxy *base.SchemaProxy) (Attrs, error) {
	s, err := schemaOf(proxy)
	if err != nil {
		return Attrs{}, err
	}
	a := Attrs{Required: slices.Contains(parent.Required, name), ReadOnly: s.ReadOnly != nil && *s.ReadOnly}
	if n := s.Extensions.GetOrZero(extPresence); n != nil {
		switch n.Value {
		case "true":
			a.Presence = true
		case "false":
		default:
			return Attrs{}, fmt.Errorf("%s: %q, want true or false", extPresence, n.Value)
		}
	}
	if s.Default != nil {
		v := s.Default.Value
		a.Default = &v
	}
	a.IaC = iacOf(s)
	return a, nil
}

// typeOf builds the type of a schema. path is the field path for errors.
func typeOf(proxy *base.SchemaProxy, path string, w walk) (*Type, error) {
	w, err := pushRef(proxy, path, w)
	if err != nil {
		return nil, err
	}
	s, err := schemaOf(proxy)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if target := refSiblingTarget(proxy, s); target != nil {
		// OpenAPI 3.1 keeps a sibling such as default next to $ref. Schema()
		// returns only the siblings, so the type is the one of the target. A
		// sibling constraint would be lost, so it is an error.
		if keywords := refSiblingConstraints(proxy); len(keywords) != 0 {
			return nil, fmt.Errorf("%s: $ref has the sibling %s; only default and descriptive keywords can sit next to $ref", path, strings.Join(keywords, ", "))
		}
		s = target
	}
	if err := checkSupported(s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(s.AllOf) > 0 && !groupsOnlyAllOf(s) {
		inner, err := singleAllOf(s, path)
		switch {
		case err == nil:
			return typeOf(inner, path, w)
		case s.Properties == nil || !w.keep(err):
			return nil, err
		}
		// Survey: an object with fields and allOf (for example several oneOf
		// groups). Go on with the fields only.
	}
	var name string
	if ref := proxy.GetReference(); ref != "" {
		if name, err = componentName(ref); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if len(s.Type) != 1 {
		return nil, fmt.Errorf("%s: type %v, want exactly one type", path, s.Type)
	}
	t := &Type{Schema: name, Format: s.Format}
	if err := fillType(t, s, path, w); err != nil {
		return nil, err
	}
	t.WireKind = t.Kind
	t.Zero, t.ZeroValid = scalarZero(s)
	return t, nil
}

// walk is the state of one typeOf walk.
type walk struct {
	stack []string // the $refs being built, to find loops
	// issues collects the errors of Survey. With issues, the walk records an
	// error and goes on. Without, it stops at the first error.
	issues *[]error
	// policy is the rule set. nil is the strict rule set for new resources.
	policy *Policy
}

// keep records err when the walk collects errors, and reports whether the
// caller can go on.
func (w walk) keep(err error) bool {
	if w.issues == nil {
		return false
	}
	*w.issues = append(*w.issues, err)
	return true
}

// pushRef adds the $ref of proxy to the stack. A $ref that is already in the
// stack is a loop.
func pushRef(proxy *base.SchemaProxy, path string, w walk) (walk, error) {
	if proxy == nil {
		return w, nil
	}
	ref := proxy.GetReference()
	if ref == "" {
		return w, nil
	}
	if slices.Contains(w.stack, ref) {
		return w, fmt.Errorf("%s: recursive schema %s is not supported", path, ref)
	}
	w.stack = append(slices.Clone(w.stack), ref)
	return w, nil
}

// singleAllOf returns the only allOf entry of s. The generator uses allOf
// only to wrap one $ref.
func singleAllOf(s *base.Schema, path string) (*base.SchemaProxy, error) {
	if len(s.AllOf) != 1 {
		return nil, fmt.Errorf("%s: allOf with %d entries, want 1", path, len(s.AllOf))
	}
	if len(s.Type) != 0 || s.Properties != nil || len(s.OneOf) != 0 {
		return nil, fmt.Errorf("%s: allOf with sibling type keywords", path)
	}
	return s.AllOf[0], nil
}

// fillType sets the kind of t, and the parts of t that depend on the kind.
// Every error names the path.
func fillType(t *Type, s *base.Schema, path string, w walk) error {
	var err error
	switch s.Type[0] {
	case "object":
		// Errors from objectType and arrayType already name the path.
		return objectType(t, s, path, w)
	case "array":
		return arrayType(t, s, path, w)
	case "string":
		err = stringType(t, s, w)
	case "boolean":
		t.Kind = Bool
	case "number":
		t.Kind = Number
		t.Minimum, t.Maximum = s.Minimum, s.Maximum
	case "integer":
		t.Kind = Integer
		t.Minimum, t.Maximum = s.Minimum, s.Maximum
	default:
		err = fmt.Errorf("type %q is not supported", s.Type[0])
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// checkSupported rejects keywords that the model cannot express.
func checkSupported(s *base.Schema) error {
	switch {
	case len(s.AnyOf) != 0:
		return errors.New("anyOf is not supported")
	case s.Not != nil:
		return errors.New("not is not supported")
	case s.Const != nil:
		return errors.New("const is not supported")
	case s.Nullable != nil && *s.Nullable:
		return errors.New("nullable is not supported")
	}
	if err := checkUnsupportedSchemaKeywords(s); err != nil {
		return err
	}
	if s.Discriminator != nil && !discriminatorField(s) {
		return errors.New("discriminator is supported only as a string field beside a oneOf, with no mapping")
	}
	return nil
}

func checkUnsupportedSchemaKeywords(s *base.Schema) error {
	switch {
	case s.PatternProperties != nil && s.PatternProperties.Len() != 0:
		return errors.New("patternProperties is not supported")
	case (s.MinProperties != nil || s.MaxProperties != nil) && !isMapSchema(s):
		return errors.New("minProperties and maxProperties are supported only on a map")
	case s.ExclusiveMinimum != nil || s.ExclusiveMaximum != nil:
		return errors.New("exclusiveMinimum and exclusiveMaximum are not supported")
	case len(s.PrefixItems) != 0:
		return errors.New("prefixItems is not supported")
	}
	return nil
}

// discriminatorField reports whether the discriminator of s names a string
// field of s beside a oneOf, with no mapping. Then it is only a label: the
// model keeps the field as a normal field (F36).
func discriminatorField(s *base.Schema) bool {
	d := s.Discriminator
	if d.Mapping != nil && d.Mapping.Len() != 0 || s.Properties == nil || len(s.OneOf) == 0 {
		return false
	}
	p := propertyOf(s, d.PropertyName)
	if p == nil {
		return false
	}
	ps, err := schemaOf(p)
	return err == nil && slices.Equal(ps.Type, []string{"string"})
}

func objectType(t *Type, s *base.Schema, path string, w walk) error {
	if ap := s.AdditionalProperties; ap != nil && (ap.IsA() || ap.B) {
		return mapType(t, s, path, w)
	}
	if err := checkRequired(s); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	fields, err := objectFields(s, path, w, t.Schema)
	if err != nil {
		return err
	}
	t.Fields = fields
	if len(s.OneOf) == 0 && len(s.AllOf) == 0 {
		t.Kind = Object
		return nil
	}
	groups, err := oneOfGroups(s, path, fields)
	if err != nil {
		if !w.keep(err) {
			return err
		}
		t.Kind = Object // Survey: go on as an object, to see the fields
		return nil
	}
	// One group with every field as an arm is a oneOf. Else the object has
	// normal fields and groups.
	if s.Discriminator != nil {
		t.Discriminator = s.Discriminator.PropertyName
	}
	if len(groups) == 1 && sameSet(groups[0].Arms, propertyNames(s)) {
		t.Kind, t.AllowNone = OneOf, groups[0].AllowNone
		return nil
	}
	t.Kind, t.Groups = Object, groups
	return nil
}

// groupsOnlyAllOf reports whether s is an object whose allOf entries are
// only oneOf groups, like a proto message with more than one oneof.
func groupsOnlyAllOf(s *base.Schema) bool {
	if s.Properties == nil || len(s.AllOf) == 0 {
		return false
	}
	for _, proxy := range s.AllOf {
		e, err := schemaOf(proxy)
		if err != nil || proxy.IsReference() || len(e.OneOf) == 0 || e.Properties != nil || len(e.AllOf) != 0 {
			return false
		}
	}
	return true
}

// oneOfGroups returns the oneOf groups of s: its own oneOf, and the oneOf of
// each allOf entry. The arms must be fields with no attributes, except for
// presence (see armAttrs), and a field is in at most one group.
func oneOfGroups(s *base.Schema, path string, fields []*Field) ([]OneOfGroup, error) {
	schemas := []*base.Schema{s}
	for _, proxy := range s.AllOf {
		e, err := schemaOf(proxy)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		schemas = append(schemas, e)
	}
	byName := map[string]*Field{}
	for _, f := range fields {
		byName[f.Name] = f
	}
	used := map[string]bool{}
	var groups []OneOfGroup
	for _, e := range schemas {
		if len(e.OneOf) == 0 {
			continue
		}
		g, err := oneOfArms(e)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, arm := range g.Arms {
			f := byName[arm]
			switch {
			case f == nil:
				return nil, fmt.Errorf("%s: oneOf arm %s is not a field", path, arm)
			case used[arm]:
				return nil, fmt.Errorf("%s: oneOf arm %s is in two groups", path, arm)
			case armAttrs(f.Attrs) != (Attrs{}):
				return nil, fmt.Errorf("%s: oneOf arm %s has attributes %+v, want none", path, arm, f.Attrs)
			}
			used[arm] = true
		}
		groups = append(groups, g)
	}
	return groups, nil
}

// armAttrs returns the attributes of a oneOf arm that count against it. An arm is set or not
// set, so presence is what it already is: the OpenAPI fork marks a scalar arm (a wrapped bool,
// string, or number) with x-coralogix-presence, and that mark states nothing that the group does
// not. Any other attribute, such as a default or a required mark, would mean something else.
func armAttrs(a Attrs) Attrs {
	a.Presence = false
	a.IaC = nil // test hints, such as arm_fixed, say nothing about the group
	return a
}

func objectFields(s *base.Schema, path string, w walk, component string) ([]*Field, error) {
	required := w.policy.requiredOf(component, s.Required)
	var fields []*Field
	owner := component
	if owner == "" && len(w.stack) == 1 {
		owner = strings.TrimPrefix(w.stack[0], componentPrefix) // Survey: the root component has no name yet
	}
	for _, name := range propertyNames(s) {
		proxy := propertyOf(s, name)
		fw := w
		if w.policy.skips(owner, name) {
			// The resource does not manage the field, so a shape that the model cannot read inside
			// it is not an error. The walk goes on with a placeholder.
			fw.issues = new([]error)
		}
		ft, err := typeOf(proxy, path+"."+name, fw)
		w.policy.asSet(component, name, ft)
		if err != nil {
			if !fw.keep(err) {
				return nil, err
			}
			ft = &Type{Kind: String} // Survey: a placeholder, to go on
		}
		a, err := attrsOf(s, name, proxy)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", path, name, err)
		}
		a.Required = slices.Contains(required, name)
		a.Computed = w.policy.computed(component, name)
		a.KeepState = w.policy.keepsState(component, name)
		if w.policy != nil && w.policy.readOnly(component, name) {
			// A readOnly line states what the contract cannot: the request shares the component
			// with the response, and the server ignores the value that a request sends.
			a.ReadOnly = true
		}
		d, err := description(proxy)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", path, name, err)
		}
		fields = append(fields, &Field{Name: name, Description: d, Attrs: a, Type: ft})
	}
	return fields, nil
}

// oneOfArms reads the oneOf of s: one {required: [arm]} entry for each arm,
// and at most one "no arm" entry {not: {anyOf: [...]}} that lists every arm.
func oneOfArms(s *base.Schema) (OneOfGroup, error) {
	var arms []string
	allowNone := false
	var none []string
	for i, proxy := range s.OneOf {
		entry, err := schemaOf(proxy)
		if err != nil {
			return OneOfGroup{}, fmt.Errorf("oneOf[%d]: %w", i, err)
		}
		if entry.Properties != nil || len(entry.AllOf) != 0 || len(entry.OneOf) != 0 || len(entry.AnyOf) != 0 {
			return OneOfGroup{}, fmt.Errorf("oneOf[%d]: want only required or not", i)
		}
		if entry.Not == nil {
			if len(entry.Required) != 1 {
				return OneOfGroup{}, fmt.Errorf("oneOf[%d]: required %v, want one arm", i, entry.Required)
			}
			arms = append(arms, entry.Required[0])
			continue
		}
		if allowNone {
			return OneOfGroup{}, fmt.Errorf("oneOf[%d]: second \"no arm\" entry", i)
		}
		if none, err = noArmList(entry.Not); err != nil {
			return OneOfGroup{}, fmt.Errorf("oneOf[%d]: %w", i, err)
		}
		allowNone = true
	}
	if allowNone && !sameSet(none, arms) {
		return OneOfGroup{}, fmt.Errorf("oneOf: not.anyOf lists %v, want the arms %v", none, arms)
	}
	return OneOfGroup{Arms: arms, AllowNone: allowNone}, nil
}

func noArmList(not *base.SchemaProxy) ([]string, error) {
	s, err := schemaOf(not)
	if err != nil {
		return nil, err
	}
	var arms []string
	for _, proxy := range s.AnyOf {
		entry, err := schemaOf(proxy)
		if err != nil {
			return nil, err
		}
		if len(entry.Required) != 1 {
			return nil, fmt.Errorf("not.anyOf entry required %v, want one arm", entry.Required)
		}
		arms = append(arms, entry.Required[0])
	}
	return arms, nil
}

// sameSet reports whether a and b have the same names, each name once.
func sameSet(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return len(slices.Compact(slices.Clone(a))) == len(a) && slices.Equal(a, b)
}

// mapType builds a map: an object with only additionalProperties. The keys
// are strings. A free-form map (additionalProperties: true) has no value type,
// and an object with both properties and additionalProperties has two shapes,
// so both are rejected.
func mapType(t *Type, s *base.Schema, path string, w walk) error {
	ap := s.AdditionalProperties
	if !ap.IsA() || ap.A == nil {
		return fmt.Errorf("%s: a map without a value schema (additionalProperties: true) is not supported", path)
	}
	if s.Properties != nil && s.Properties.Len() != 0 || len(s.OneOf) != 0 {
		return fmt.Errorf("%s: an object with both properties and additionalProperties is not supported", path)
	}
	elem, err := typeOf(ap.A, path+"{}", w)
	if err != nil {
		if !w.keep(err) {
			return err
		}
		elem = &Type{Kind: String}
	}
	t.Kind, t.Elem = Map, elem
	t.MinItems, t.MaxItems = s.MinProperties, s.MaxProperties
	return nil
}

// isMapSchema reports whether s is a map: string keys with one value schema,
// and no fixed properties.
func isMapSchema(s *base.Schema) bool {
	return s.AdditionalProperties != nil && s.AdditionalProperties.IsA() &&
		(s.Properties == nil || s.Properties.Len() == 0) && len(s.OneOf) == 0
}

func arrayType(t *Type, s *base.Schema, path string, w walk) error {
	if s.Items == nil || !s.Items.IsA() || s.Items.A == nil {
		return fmt.Errorf("%s: array without an items schema", path)
	}
	unique := s.UniqueItems != nil && *s.UniqueItems
	var set bool
	if n := s.Extensions.GetOrZero(extCollection); n != nil {
		if n.Value != "set" {
			return fmt.Errorf("%s: %s: %q, want set", path, extCollection, n.Value)
		}
		set = true
	}
	if unique && !set {
		return fmt.Errorf("%s: uniqueItems alone does not define unordered collection semantics; %s must be set", path, extCollection)
	}
	elem, err := typeOf(s.Items.A, path+"[]", w)
	if err != nil {
		if !w.keep(err) {
			return err
		}
		elem = &Type{Kind: String}
	}
	t.Kind = List
	if set {
		t.Kind = Set
	}
	t.Elem = elem
	t.MinItems, t.MaxItems = s.MinItems, s.MaxItems
	return nil
}

func stringType(t *Type, s *base.Schema, w walk) error {
	t.MinLength, t.MaxLength = s.MinLength, s.MaxLength
	switch {
	case len(s.Enum) != 0:
		t.Kind = Enum
		t.MinLength, t.MaxLength = nil, nil
		anyPrefix := w.policy != nil && w.policy.enumAnyPrefix(t.Schema)
		zero, err := enumZero(s.Enum, anyPrefix)
		if err != nil {
			return err
		}
		start := 1
		if zero == "" {
			// No *_UNSPECIFIED sentinel. The first value is a business value.
			start = 0
		} else {
			t.EnumZero = zero
		}
		for _, n := range s.Enum[start:] {
			t.Values = append(t.Values, n.Value)
		}
		if len(t.Values) == 0 && !(anyPrefix && zero != "") {
			// An existing resource may have an enum with its zero value only (see enumZero).
			return errors.New("enum has no values")
		}
	case s.Format == "int64" || s.Format == "uint64":
		t.Kind = Integer
		t.WireString = true
	default:
		t.Kind = String
		if s.Format == "" && digitString(s.Pattern) {
			// protoc-gen-openapiv3 writes a 64-bit number as a digit string and drops its format.
			// The same schema can be a string that is validated as digits, so only the shape is
			// recorded. The pattern states the sign.
			t.DigitString = "int64"
			if s.Pattern == int64Patterns[0] {
				t.DigitString = "uint64"
			}
		}
		if s.Pattern != permissivePattern && (w.policy == nil || !w.policy.Existing) {
			t.Pattern = s.Pattern
		}
	}
	return nil
}

// enumZero returns the exact protobuf zero value. The zero value is first,
// ends in _UNSPECIFIED, and supplies the prefix of every business value.
// A later business value may also end in _UNSPECIFIED. With anyPrefix (existing
// resources), a business value need not use the prefix. A first value that is
// not *_UNSPECIFIED is a business value: the returned sentinel is empty, and
// the caller keeps every value. An empty sentinel is not the protobuf zero. With anyPrefix, an
// enum with the zero value only has that value as its zero.
func enumZero(values []*yaml.Node, anyPrefix bool) (string, error) {
	if len(values) < 1 {
		return "", errors.New("enum has no values")
	}
	zero := values[0].Value
	prefix, ok := strings.CutSuffix(zero, "_UNSPECIFIED")
	if !ok || prefix == "" {
		if !anyPrefix {
			return "", fmt.Errorf("first enum value %q must be <PREFIX>_UNSPECIFIED", zero)
		}
		seen := map[string]bool{}
		for _, value := range values {
			if seen[value.Value] {
				return "", fmt.Errorf("enum value %q is repeated", value.Value)
			}
			seen[value.Value] = true
		}
		return "", nil
	}
	if len(values) < 2 {
		if anyPrefix {
			// An existing resource can have an enum with one value, which the proto names
			// <PREFIX>_UNSPECIFIED because it is the first. It is the zero value, as the first value of
			// every other enum of an existing resource is, and the resource names how a tool shows it.
			// A new resource still needs a business value next to the zero value.
			return zero, nil
		}
		return "", errors.New("enum needs one zero value and at least one business value")
	}
	for _, value := range values[1:] {
		if value.Value == zero {
			return "", fmt.Errorf("enum zero value %q is repeated", zero)
		}
		if !anyPrefix && !strings.HasPrefix(value.Value, prefix+"_") {
			return "", fmt.Errorf("enum value %q does not use zero-value prefix %q", value.Value, prefix)
		}
	}
	return zero, nil
}

var topLevelMaskEntry = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// UpdateMaskRule returns the check for one mask path and whether the API
// accepts dotted paths. Validation and rendering use this one decision. The
// pattern describes the whole query value, and the generated code joins the
// changed paths with commas, so the pattern must accept a list such as a,b.
func UpdateMaskRule(pattern string) (valid func(string) bool, leaf bool, err error) {
	if pattern == "" {
		return topLevelMaskEntry.MatchString, false, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, false, fmt.Errorf("update mask pattern %q: %w", pattern, err)
	}
	if !re.MatchString("a") || !re.MatchString("a,b") || re.MatchString("*") {
		return nil, false, fmt.Errorf("update mask pattern %q must accept a field name and a comma-separated list of names, and reject *", pattern)
	}
	return re.MatchString, re.MatchString("a.b"), nil
}

// readOverwrite checks the fields and the Get query of an Overwrite resource. Delete sends every
// field that Update sends empty, so each is a list or a map, unless Delete makes no call
// (Policy.DeleteMakesNoCall). Each GetQuery parameter is a query
// parameter of Get, and its value is one that the parameter accepts.
func (r *Resource) readOverwrite(doc *v3.Document, get foundOp) error {
	r.DeleteMakesNoCall = r.Policy.DeleteMakesNoCall
	for _, f := range r.Fields {
		if f.Update == nil || f.Type == nil || r.DeleteMakesNoCall {
			continue
		}
		switch f.Type.Kind {
		case List, Set, Map:
		default:
			return &contractError{
				code:        "OVERWRITE_FIELD_NOT_COLLECTION",
				location:    fieldLocation(r.Name, f.Name),
				message:     fmt.Sprintf("The write of an overwrite resource sends %q, a %s. Delete sends every field empty, so each must be a list or a map.", f.Name, f.Type.Kind),
				remediation: "Model the resource as the lists that the write replaces, or skip the field.",
			}
		}
	}
	if r.Policy.WriteReturnsResource {
		if err := r.readWriteResponse(doc); err != nil {
			return err
		}
	}
	return r.readGetQuery(get, "behavior-overrides.yaml:api.overwrite.getQuery")
}

// readGetQuery reads the query parameters that Get always sends (Policy.GetQuery). Each is a query
// parameter of Get, and its value is one that the parameter accepts. key is the line of the
// behavior-overrides file that states them.
func (r *Resource) readGetQuery(get foundOp, key string) error {
	if len(r.Policy.GetQuery) == 0 {
		return nil
	}
	params := map[string]*v3.Parameter{}
	for _, p := range slices.Concat(get.item.Parameters, get.op.Parameters) {
		if p.In == "query" {
			params[p.Name] = p
		}
	}
	for _, name := range slices.Sorted(maps.Keys(r.Policy.GetQuery)) {
		value := r.Policy.GetQuery[name]
		location := key + "." + name
		p := params[name]
		if p == nil {
			return &contractError{code: "GET_QUERY_UNKNOWN", location: location, message: fmt.Sprintf("Get %s has no query parameter %q.", get.op.OperationId, name), remediation: "Name a query parameter of Get, or delete the line."}
		}
		if problem := queryValueProblem(p.Schema, value); problem != "" {
			return &contractError{code: "GET_QUERY_VALUE_INVALID", location: location, message: fmt.Sprintf("The value %q of the query parameter %q %s.", value, name, problem), remediation: "Use a value that the parameter accepts."}
		}
		t, err := typeOf(p.Schema, location, walk{policy: &r.Policy})
		if err != nil {
			return &contractError{code: "GET_QUERY_VALUE_INVALID", location: location, message: fmt.Sprintf("The query parameter %q has a type that the model cannot read: %s.", name, err), remediation: "Use a scalar or an enum query parameter."}
		}
		if !slices.Contains([]Kind{String, Bool, Integer, Number, Enum}, t.Kind) {
			return &contractError{code: "GET_QUERY_VALUE_INVALID", location: location, message: fmt.Sprintf("The query parameter %q is a %s, not a scalar or an enum.", name, t.Kind), remediation: "Use a scalar or an enum query parameter."}
		}
		r.GetQuery = append(r.GetQuery, QueryValue{Name: name, Value: value, Type: t})
	}
	return nil
}

// readWriteResponse checks that the write response has every property of the resource component,
// with the same shape, so a tool can take the state from it (Policy.WriteReturnsResource).
func (r *Resource) readWriteResponse(doc *v3.Document) error {
	location := "behavior-overrides.yaml:api.overwrite.writeReturnsResource"
	fail := func(message string) error {
		return &contractError{
			code:        "WRITE_RESPONSE_NOT_RESOURCE",
			location:    location,
			message:     message,
			remediation: "Delete the line: the resource is read with Get after the write.",
		}
	}
	name := r.Create.Response.Schema
	if r.Create.Response.Empty || name == "" {
		return fail(fmt.Sprintf("The write %s returns no fields, so it does not return the resource.", r.Create.OperationID))
	}
	if problem := writeResponseDifference(doc, &r.Policy, r.Name, name); problem != "" {
		return fail(problem)
	}
	r.WriteReturnsResource = true
	return nil
}

// writeResponseDifference says why the component written does not hold the resource component
// resource, so that a tool cannot copy each field of the resource from it, or "".
func writeResponseDifference(doc *v3.Document, policy *Policy, resource, written string) string {
	read := func(component string) (*Type, error) {
		if doc.Components == nil || doc.Components.Schemas == nil {
			return nil, errors.New("the contract has no components")
		}
		return typeOf(doc.Components.Schemas.GetOrZero(component), "components.schemas."+component, walk{policy: policy})
	}
	r, err := read(resource)
	if err != nil {
		return fmt.Sprintf("The resource %s: %s.", resource, err)
	}
	// typeOf rejects the keywords that the model cannot express, such as nullable.
	w, err := read(written)
	if err != nil {
		return fmt.Sprintf("The write response %s: %s.", written, err)
	}
	// An object whose properties are all arms of a oneOf is a OneOf. The SDK holds each arm as a
	// field, so it is copied like the fields of an object.
	if w.Kind != r.Kind || w.Kind != Object && w.Kind != OneOf {
		return fmt.Sprintf("The write response %s is a %s, and %s is a %s.", written, w.Kind, resource, r.Kind)
	}
	// The fields of a OneOf are its arms, so the response can have no other arm. An object can
	// have fields that the resource does not.
	if w.AllowNone != r.AllowNone || !sameGroups(w.Groups, r.Groups) || r.Kind == OneOf && !sameSet(fieldNames(w), fieldNames(r)) {
		return fmt.Sprintf("The write response %s has other oneOf rules than %s.", written, resource)
	}
	for _, f := range r.Fields {
		i := slices.IndexFunc(w.Fields, func(wf *Field) bool { return wf.Name == f.Name })
		// A required property is a value in the SDK, and an optional one a pointer, so both must agree
		// for a tool to copy it.
		if i < 0 || w.Fields[i].Attrs.Required != f.Attrs.Required || !sameWire(f.Type, w.Fields[i].Type) {
			return fmt.Sprintf("The write response %s does not have %s.%s with the same shape and requiredness.", written, resource, f.Name)
		}
	}
	return ""
}

// sameGroups reports whether two lists of oneOf groups have the same arms and the same "no arm" rule,
// in any order.
func sameGroups(a, b []OneOfGroup) bool {
	if !sameGroupArms(a, b) {
		return false
	}
	for _, g := range a {
		if matchingGroup(b, g).AllowNone != g.AllowNone {
			return false
		}
	}
	return true
}

// sameWire reports whether two types hold the same value in the SDK: the same kind on the wire, the
// same component, format, and string encoding, and elements of the same shape. An inline object
// with fields has no component, so the SDK gives each place its own type. A free-form inline object,
// without fields, is a map[string]interface{} in every place.
func sameWire(a, b *Type) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.WireKind != b.WireKind || a.Schema != b.Schema || a.Format != b.Format || a.WireString != b.WireString {
		return false
	}
	if a.Kind == Object && a.Schema == "" && (len(a.Fields) != 0 || len(b.Fields) != 0) {
		return false
	}
	return sameWire(a.Elem, b.Elem)
}

// queryValueProblem says why value is not a value of the query parameter schema proxy, or "".
func queryValueProblem(proxy *base.SchemaProxy, value string) string {
	s, err := schemaOf(proxy)
	if err != nil || s == nil {
		return "has no schema to check it against"
	}
	if len(s.AllOf) == 1 {
		if inner, err := schemaOf(s.AllOf[0]); err == nil && inner != nil {
			s = inner
		}
	}
	if len(s.Enum) != 0 {
		for _, e := range s.Enum {
			if e.Value == value {
				return ""
			}
		}
		return "is not a value of its enum"
	}
	switch {
	case slices.Contains(s.Type, "boolean"):
		if value != "true" && value != "false" {
			return "is not a boolean"
		}
	case slices.Contains(s.Type, "integer"):
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "is not an integer"
		}
		if s.Format == "int32" && (n < math.MinInt32 || n > math.MaxInt32) {
			return "is not an int32"
		}
		return numberRangeProblem(s, float64(n))
	case slices.Contains(s.Type, "number"):
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "is not a number"
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return "is not a finite number"
		}
		return numberRangeProblem(s, n)
	}
	return ""
}

// numberRangeProblem says why value is outside the range of the number schema s, or "".
func numberRangeProblem(s *base.Schema, value float64) string {
	switch {
	case s.Minimum != nil && value < *s.Minimum:
		return fmt.Sprintf("is below the minimum %v", *s.Minimum)
	case s.Maximum != nil && value > *s.Maximum:
		return fmt.Sprintf("is above the maximum %v", *s.Maximum)
	case s.ExclusiveMinimum != nil && s.ExclusiveMinimum.IsB() && value <= s.ExclusiveMinimum.B,
		s.ExclusiveMinimum != nil && s.ExclusiveMinimum.IsA() && s.ExclusiveMinimum.A && s.Minimum != nil && value == *s.Minimum:
		return "is not above the exclusive minimum"
	case s.ExclusiveMaximum != nil && s.ExclusiveMaximum.IsB() && value >= s.ExclusiveMaximum.B,
		s.ExclusiveMaximum != nil && s.ExclusiveMaximum.IsA() && s.ExclusiveMaximum.A && s.Maximum != nil && value == *s.Maximum:
		return "is not below the exclusive maximum"
	}
	return ""
}
