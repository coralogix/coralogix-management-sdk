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
	"fmt"
	"slices"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// Policy relaxes the eligibility rules for a resource that users already have
// (existing-resource mode). The zero value is the strict rule set for new
// resources.
//
// A relaxed rule does not hide a problem. The policy names the exact wrapper,
// enum, object, or field that differs from the new-resource contract. The
// generator builds a Policy from the behavior-overrides file, and it fails
// when a line of that file matches nothing.
type Policy struct {
	// ClientRequired lists fields that a released client requires even when Create leaves them optional.
	// Update can require them because the client always supplies them.
	ClientRequired []string
	// GetByIDs names the string-array Get query parameter used to read one resource through a
	// batch endpoint. Existing resources only; Delete supplies the id path parameter.
	GetByIDs string
	// GetFromList means that no operation reads one resource by its id: Get is the List, and a tool
	// selects the item whose IDProperty is the id. The key states a fact about the API, so a new
	// resource uses it too.
	GetFromList bool
	// ListFilters maps a query parameter of the List to the resource field that it narrows the List
	// by, for example {"username": "username"}. A filter is a hint: it can match more items, so a tool
	// still selects the item by its id. Only a GetFromList resource has it.
	ListFilters map[string]string
	// BatchWrite means that the Create and Update bodies are arrays of one request component, and a
	// tool sends one item. The model reads the item where it reads a body. The key states a fact
	// about the API, so a new resource uses it too.
	BatchWrite bool
	// CreateResult describes the Create response of a BatchWrite resource that answers with one
	// result per request item. nil means that Create returns the resource.
	CreateResult *CreateResultLine
	// CreateValues are the properties of the Create body beside the RequestWrapper that Create always
	// sends, with their values, for example {"onboardingMode": "ONBOARDING_MODE_NO_INVITE"}. They are
	// not fields of the resource. The key states a fact about the API, so a new resource uses it too.
	CreateValues map[string]string
	// Existing turns on the rules that are true for every released resource:
	//   - a response may wrap the resource in one property;
	//   - the request schema may be the resource schema (a shared payload), and
	//     the read-only fields of it are not sent;
	//   - a string pattern is not a generated validator, so it is not an error;
	//   - a nested field may declare a server default.
	Existing bool
	// RequestWrapper is the property of the Create and Update bodies that holds
	// the resource, for example "router". "" means that the body is the resource.
	RequestWrapper string
	// CreateUnwrapped is set by Build, not by a file: the Create body is the resource itself, and
	// only the Update body has the RequestWrapper property. A service can take the resource
	// directly in its Create request and wrapped in its Replace request.
	CreateUnwrapped bool
	// UpdateUnwrapped is set by Build, not by a file: the Update body is the resource itself, and
	// only the Create body has the RequestWrapper property. An API that moves its Update from a PUT
	// that wraps the resource to a PATCH that takes the fields (body: "thing" in the proto) keeps
	// the wrapper in Create.
	UpdateUnwrapped bool
	// UpdateIDInBody means that Update has no id in its path. The id is a field of
	// the resource in the body. Update uses the Create path, unless CustomMethods
	// names a different path.
	UpdateIDInBody bool
	// UpdateIDOutsideWrapper means that, with RequestWrapper and UpdateIDInBody, the Update body
	// carries the id property (named IDProperty, or like the path parameter of Get) beside the
	// wrapper property, not inside it.
	UpdateIDOutsideWrapper bool
	// RequestNames maps a property of the resource component ("Component.field", like Skip) to
	// the path of the property that holds it in the Create and Update bodies (after the request
	// wrapper), dot-separated through object properties, for example
	// {"Thing.definitionKey": "integrationKey", "Thing.parameters": "spec.parameters"}. The API
	// names a value in a request differently from the Get response.
	RequestNames map[string]string
	// UpdateNames is RequestNames for the Update body only: a field line with updateAs. The Create
	// body keeps the path of RequestNames, or the name of the field, for an API that names a value
	// in Update differently ("name" in Create, "newName" in Update).
	UpdateNames map[string]string
	// UpdateDefaults maps a top-level field of the resource component ("Component.field") that only
	// Update and Get have to the value that Create leaves in it (a field line with updateDefault).
	// The contract does not declare it: an omitted value in Update keeps the stored value. It
	// makes the field managed, with this value as the server default that Create stores.
	UpdateDefaults map[string]string
	// ItemNames maps a list or set field of the resource component ("Component.field") to the
	// string property of its items. The response holds each item as an object, and the requests
	// send the property as the item: the resource shows the strings.
	ItemNames map[string]string
	// RequestWrappers maps a nested component of the resource to the property of its request
	// component that holds its fields, for example {"Policy": "policy"} when a write sends each
	// item as {"policy": {"name": ...}, "logRules": {...}} and Get returns {"name": ..., "logRules": ...}.
	// A field of the request component beside the wrapper keeps its place. A nested RequestNames
	// path is then relative to the wrapper.
	RequestWrappers map[string]string
	// RequestNegated lists "Component.field" of boolean fields that a request sends negated, under
	// the name that RequestNames gives, for example enabled sent as disabled.
	RequestNegated []string
	// CreateNegated lists "Component.field" of boolean fields of the resource component that the
	// Create body sends negated, under the name that RequestNames gives, for example enabled sent
	// as disabled in Create while Update and Get hold enabled (a field line with createNegate).
	// Only a top-level field of the resource, with a RequestNames entry for it, in a resource that
	// users already have (Existing): a new resource fixes the contract instead. A nested request
	// object is one type for both bodies, and RequestNegated negates it in both.
	CreateNegated []string
	// CustomMethods means Get, Update, and Delete are not the Create path with an id.
	// Get and Delete each carry the same {id} path parameter. Update has no path
	// parameter. New resources leave this false.
	CustomMethods bool
	// CreateMethod is "PUT" for a Create that is a PUT of the collection path, as the released API
	// of some resources has it. "" means the standard POST.
	CreateMethod string
	// UpdateMethod is "POST" for an Update that is a POST of the resource path. Such an Update
	// has no update mask, and the model does not call it a replace: Resource.Replace stays false,
	// and Resource.UpdateMethod records the method. "" means the standard PATCH or PUT.
	UpdateMethod string
	// CreateResponseOnlyIDProperty is the property of the Create response that holds the id, when the
	// response does not return the resource (an existing resource only). Create reads the
	// resource with Get. "" means that the Create response holds the resource.
	CreateResponseOnlyIDProperty string
	// ClientSetID means that the client can send the id on Create, and the Get
	// response does not require it.
	ClientSetID bool
	// ServerSetID means that the server sets the id and returns it in every response, and
	// the Get response does not require it: the request shares the resource schema.
	ServerSetID bool
	// IDProperty is the property of the resource that holds the id when its name is not the name
	// of the path parameter. "" means the property named like the path parameter.
	IDProperty string
	// Bools are the "Component.field" objects without fields that the generated resource shows as
	// a bool: true when the object is present.
	Bools []string
	// Int64 lists "Component.field" of int32 fields that the generated resource keeps as 64-bit
	// integers, as its released version does.
	Int64 []string
	// DefaultArms are the "Component.field" oneOf arms that Create and Update send empty when the
	// configuration sets no arm of the group.
	DefaultArms []string
	// Operations names the lifecycle operationIds, and the List, from behavior-overrides.
	// Flags still override an empty slot. A flag and the file cannot name different ids.
	Operations OperationIDs
	// Overwrite means that the resource is the whole list that one write operation replaces (a
	// collection resource): Get has no path parameter and returns every item, and Create, Update,
	// and Delete are that one write, which Operations names three times. Delete sends every field
	// empty. The write response is not the resource, so a tool reads the resource with Get after
	// Create and Update. The write path can differ from the Get path.
	Overwrite bool
	// GetQuery are the query parameters that Get always sends, with their values, for a Get that
	// returns the items of several resources, such as one list per source type, or for the List read
	// of a GetFromList resource, such as the status of the resources that a remove has not
	// deactivated. The parameter is not a resource field. Only an Overwrite or a GetFromList
	// resource has it.
	GetQuery map[string]string
	// WriteReturnsResource means that the write of an Overwrite resource returns the resource: its
	// response has every field of the Get response, with the same shape. A tool then takes the
	// state from the write response, with no Get. Only an Overwrite resource has it.
	WriteReturnsResource bool
	// DeleteMakesNoCall means that a tool makes no API call to delete an Overwrite resource: the API
	// cannot remove the items, so they keep their last values. Delete then sends no field empty, and
	// a field of the write can be any type, not only a list or a map. Only an Overwrite resource has
	// it.
	DeleteMakesNoCall bool
	// DeleteOperation is the operationId of the operation that removes the resource
	// when the API has no DELETE. It is a POST on the Get path plus one segment, for
	// example /things/{id}/archive, with the id path parameter of Get, no request
	// body, and a response that the generated code ignores. A singleton has no id: Get has no
	// path parameter, the operation has none either, and it is a POST on the Get path plus one
	// segment, for example /things/disable. "" means a DELETE on the Get path.
	DeleteOperation string
	// DeleteIDs is the string-array property of the Delete body that carries the id, when the remove
	// operation has no path parameter and takes a batch of ids, for example "userIds". The body
	// accepts one id. Only a GetFromList resource has it.
	DeleteIDs string
	// DeleteValues are the other properties of the Delete body that a remove always sends, with
	// their values, for example {"status": "USER_STATUS_INACTIVE"}.
	DeleteValues map[string]string
	// UpdateMaskInBody: PATCH updateMask is an optional property of the JSON
	// body, not a query parameter. The generated update sets it to the same
	// changed-field mask a query parameter would send. A full replace (PUT)
	// has no mask, so the key is an error there.
	UpdateMaskInBody bool
	// EnumAnyPrefix lists the enum components whose business values do not use
	// the prefix of the zero value (ENTITY_TYPE_UNSPECIFIED, ALERTS).
	EnumAnyPrefix []string
	// Optional lists "Component.field" of fields that a request of the contract requires and the
	// released resource treats as optional.
	Optional []string
	// Computed lists "Component.field" of fields whose value the generated resource keeps from
	// the server when the user sets none.
	Computed []string
	// KeepState lists "Component.field" of fields whose last read value the generated resource
	// keeps while a change of another field leaves the field unknown.
	KeepState []string
	// Sets lists "Component.field" of ordered lists of the contract whose order does not matter:
	// the generated resource shows them as sets.
	Sets []string
	// Names maps "Component.field" to the name that the generated resource gives the field,
	// instead of the name that it derives from the contract.
	Names map[string]string
	// KeyedBy maps "Component.field" of a list of objects to the keyedBy line of the field.
	KeyedBy map[string]KeyedLine
	// EnumValues are the accepted values of each enum that has an enums line, with the names
	// that the generated resource gives them, in the order of the line.
	EnumValues map[string][]EnumValue
	// CreateAs maps "Component.field" of a top-level object field to the flat Create fields that
	// hold its properties: property name to Create field name.
	CreateAs map[string]map[string]string
	// Skip lists "Component.field" of fields that the resource does not manage.
	// The generator does not send them and does not store them.
	Skip []string
	// ReleasedLimits lists "Component.field" of fields whose Create, Update, and response
	// schemas carry different limits, and whose released resource holds them all: it sends
	// what the configuration holds and stores what the response echoes. The model drops the
	// limits of such a field before it compares the request types with the response type.
	ReleasedLimits []string
	// ReleasedLimitsAll says that every top-level field of a released resource whose Create, Update,
	// and response schemas carry different limits is a releasedLimits field. It is the kind-level
	// form of ReleasedLimits, for an API whose request and response are different messages that
	// need not agree on the limits. A field whose schemas already agree is untouched, and a line
	// in ReleasedLimits still reports itself unused when the limits agree.
	ReleasedLimitsAll bool
	// FixedRequest lists "Component.field" that Create and Update always send as a
	// fixed API value. A nested read-only field in this list is sent, so it is not
	// a server-only field the renderer has to drop.
	FixedRequest []string
	// Released lists "Component.field" of fields that keep their released behavior.
	// The behavior-overrides file states it, so the contract need not say whether
	// omission differs from an empty value. A field that is not listed follows the
	// contract, and the contract must state it.
	Released []string
	// Defaults lists "Component.field" of top-level fields whose line replaces the server default
	// of the contract: a static default or computed: false. A field that is not
	// listed uses the server default of the contract, also when it has another line.
	Defaults []string
	// ReadOnly lists "Component.field" of top-level fields that the server sets, although
	// the contract does not mark them readOnly yet. They are in Get only.
	ReadOnly []string
	// Unwrap lists the components with one property that the generated code shows as the value of that
	// property, in every place that has no field line.
	Unwrap []string
	// UnwrapFields maps "Component.field" to the choice of a field line: true shows the value
	// inside the wrapper of the field, or of its items, and false keeps the object.
	UnwrapFields map[string]bool
}

// unwraps reports whether the generated code shows the value inside component, the wrapper that holds
// the value of field of the owner component, or its items.
func (p Policy) unwraps(owner, field, component string) bool {
	if !p.Existing {
		return false
	}
	if on, ok := p.UnwrapFields[owner+"."+field]; ok {
		return on
	}
	return component != "" && slices.Contains(p.Unwrap, component)
}

// WrapperOf is the property that holds the resource in the Create body (create) or the Update
// body: "" when that body is the resource itself.
func (p Policy) WrapperOf(create bool) string {
	if create && p.CreateUnwrapped || !create && p.UpdateUnwrapped {
		return ""
	}
	return p.RequestWrapper
}

// unwrappedCreate reports whether only the Update body has the request wrapper property.
func (p Policy) unwrappedCreate(ops map[verb]foundOp) bool {
	return p.RequestWrapper != "" && !p.hasWrapper(ops, opCreate) && p.hasWrapper(ops, opUpdate)
}

// unwrappedUpdate reports whether only the Create body has the request wrapper property.
func (p Policy) unwrappedUpdate(ops map[verb]foundOp) bool {
	return p.RequestWrapper != "" && p.hasWrapper(ops, opCreate) && !p.hasWrapper(ops, opUpdate)
}

// hasWrapper reports whether the body of the operation v has the request wrapper property.
func (p Policy) hasWrapper(ops map[verb]foundOp, v verb) bool {
	s, err := schemaOf(p.bodyOf(ops[v].op))
	return err == nil && propertyOf(s, p.RequestWrapper) != nil
}

// withBodyMask reads an update mask that a PATCH Update has as a JSON body property, and no query
// parameter of that name, as UpdateMaskInBody. The contract says it, so a new resource needs no
// key: the facade keeps the mask in the body, because a named body would break gRPC clients.
// A released resource states it with api.updateMaskInBody. A full replace, an Update by POST and
// an overwrite have no mask, so the check that follows reports the property as before.
func (p Policy) withBodyMask(ops map[verb]foundOp) Policy {
	update, ok := ops[opUpdate]
	if !ok || p.UpdateMaskInBody || p.Existing || p.Overwrite || update.op == nil || update.method != "PATCH" || p.UpdateMethod != "" {
		return p
	}
	if len(maskParameters(update)) != 0 {
		return p
	}
	s, err := schemaOf(p.requestBody(update.op))
	if err != nil || maskProperty(s) == "" {
		return p
	}
	p.UpdateMaskInBody = true
	return p
}

// requestBody returns the schema that holds the resource in a Create or Update
// body. With a request wrapper it is the wrapper property.
func (p Policy) requestBody(op *v3.Operation) *base.SchemaProxy {
	proxy := p.bodyOf(op)
	if p.RequestWrapper == "" || proxy == nil {
		return referencedSchema(proxy)
	}
	s, err := schemaOf(proxy)
	if err != nil {
		return proxy
	}
	if inner := propertyOf(s, p.RequestWrapper); inner != nil {
		return referencedSchema(inner)
	}
	return proxy // a later check reports the missing wrapper property
}

// bodyOf returns the JSON body of op as it holds one resource: the item of an array body under
// BatchWrite, or the body itself.
func (p Policy) bodyOf(op *v3.Operation) *base.SchemaProxy {
	proxy := bodyProxy(op)
	if !p.BatchWrite {
		return proxy
	}
	if items := arrayItems(proxy); items != nil {
		return items
	}
	return proxy
}

// arrayItems returns the items of an array schema, or nil when proxy is no array.
func arrayItems(proxy *base.SchemaProxy) *base.SchemaProxy {
	s, err := schemaOf(proxy)
	if err != nil || !slices.Equal(s.Type, []string{"array"}) || s.Items == nil || !s.Items.IsA() {
		return nil
	}
	return s.Items.A
}

// referencedSchema returns the schema that allOf: [$ref] refers to, or proxy itself. The OpenAPI
// fork writes a reference with a description in that form. Validation and Build both read the
// request body through requestBody, so both see the fields of the referenced schema.
func referencedSchema(proxy *base.SchemaProxy) *base.SchemaProxy {
	seen := map[*base.SchemaProxy]bool{}
	for proxy != nil && !seen[proxy] {
		seen[proxy] = true
		s, err := schemaOf(proxy)
		if err != nil {
			return proxy
		}
		inner, err := singleAllOf(s, "request body")
		if err != nil || !inner.IsReference() {
			return proxy
		}
		proxy = inner
	}
	return proxy
}

// operationIDs returns the lifecycle operation IDs. A flag fills a slot the file
// leaves empty. The file and a flag cannot name different ids for one step.
// api.delete.operation still names a POST delete when the file has no operations.delete.
func (p Policy) operationIDs(ids OperationIDs) (OperationIDs, error) {
	var err error
	ids.Create, err = oneOperationID(opCreate, p.Operations.Create, ids.Create)
	if err != nil {
		return ids, err
	}
	ids.Get, err = oneOperationID(opGet, p.Operations.Get, ids.Get)
	if err != nil {
		return ids, err
	}
	ids.Update, err = oneOperationID(opUpdate, p.Operations.Update, ids.Update)
	if err != nil {
		return ids, err
	}
	fromFile := p.Operations.Delete
	if fromFile == "" {
		fromFile = p.DeleteOperation
	}
	ids.Delete, err = oneOperationID(opDelete, fromFile, ids.Delete)
	if err != nil {
		return ids, err
	}
	ids.List, err = oneOperationID(opList, p.Operations.List, ids.List)
	return ids, err
}

func oneOperationID(v verb, fromFile, flag string) (string, error) {
	if flag != "" && fromFile != "" && flag != fromFile {
		return "", fmt.Errorf("%s: the overrides name %s, and the flag names %s", v, fromFile, flag)
	}
	if flag != "" {
		return flag, nil
	}
	return fromFile, nil
}

// methods returns the HTTP methods that the operation of the lifecycle step may use.
func (p Policy) methods(v verb) []string {
	if p.Overwrite && v != opGet {
		return []string{"PUT", "POST"}
	}
	if v == opDelete && p.DeleteIDs != "" {
		return []string{"POST", "PUT", "PATCH"}
	}
	if v == opDelete && p.DeleteOperation != "" {
		return []string{"POST"}
	}
	if v == opCreate && p.CreateMethod != "" {
		return []string{p.CreateMethod}
	}
	if v == opUpdate && p.UpdateMethod != "" {
		return []string{p.UpdateMethod}
	}
	return verbMethods[v]
}

// AsInt64 reports whether the generated resource keeps the int32 field of component as a 64-bit
// integer.
func (p Policy) AsInt64(component, field string) bool {
	return component != "" && slices.Contains(p.Int64, component+"."+field)
}

// AsBool reports whether the generated resource shows the object field of component as a bool.
func (p Policy) AsBool(component, field string) bool {
	return component != "" && slices.Contains(p.Bools, component+"."+field)
}

// DefaultArm reports whether field of component is the arm that a request sends empty when the
// configuration sets no arm of its oneOf group.
func (p Policy) DefaultArm(component, field string) bool {
	return component != "" && slices.Contains(p.DefaultArms, component+"."+field)
}

// WithDefaultArms returns the groups of component. A group with a default arm allows no arm.
func (p Policy) WithDefaultArms(component string, groups []OneOfGroup) []OneOfGroup {
	out := slices.Clone(groups)
	for i, g := range out {
		if slices.ContainsFunc(g.Arms, func(arm string) bool { return p.DefaultArm(component, arm) }) {
			out[i].AllowNone = true
		}
	}
	return out
}

// wrapsResponses reports whether a response of the resource may wrap it in one property, or hold
// other values beside it. A released resource can. A batch or List API does by its shape: a Create
// answers with one result per item, a Get is the paged List, and an Update lists the resources that
// it updated. The shape is a fact of the API, so a new resource has it too.
func (p Policy) wrapsResponses() bool {
	return p.Existing || p.BatchWrite || p.GetFromList
}

func (p Policy) skips(component, field string) bool {
	return component != "" && slices.Contains(p.Skip, component+"."+field)
}

// releasedLimits reports whether the field line says that the limits of the Create, Update, and
// response schemas differ, and the released resource holds them all: the model then compares
// the types without the limits.
func (p Policy) releasedLimits(component, field string) bool {
	return p.Existing && component != "" && slices.Contains(p.ReleasedLimits, component+"."+field)
}

// releasedLimitsKind reports whether the kind states that every field with different limits keeps
// its released behavior (Policy.ReleasedLimitsAll).
func (p Policy) releasedLimitsKind() bool {
	return p.Existing && p.ReleasedLimitsAll
}

func (p Policy) fixedRequest(component, field string) bool {
	return component != "" && slices.Contains(p.FixedRequest, component+"."+field)
}

func (p Policy) released(component, field string) bool {
	return p.Existing && component != "" && (slices.Contains(p.Released, component+"."+field) || slices.Contains(p.ClientRequired, component+"."+field))
}

// createNegates reports whether the Create body sends the top-level field negated.
func (p Policy) createNegates(component, field string) bool {
	return component != "" && slices.Contains(p.CreateNegated, component+"."+field)
}

// updateDefault returns the value that Create leaves in a field that only Update can set, from an
// updateDefault line, or nil.
func (p Policy) updateDefault(component, field string) *string {
	if !p.Existing || component == "" {
		return nil
	}
	v, ok := p.UpdateDefaults[component+"."+field]
	if !ok {
		return nil
	}
	return &v
}

// withUpdateDefault returns the contract default of a request field, or the value of an
// updateDefault line when the contract declares none.
func (p Policy) withUpdateDefault(component, field string, contract *string) *string {
	if contract != nil {
		return contract
	}
	return p.updateDefault(component, field)
}

// OverridesDefault reports whether the behavior-overrides file replaces the default of the field.
// Then the generated resource does not use the server default of the contract.
func (p Policy) OverridesDefault(component, field string) bool {
	return p.Existing && component != "" && slices.Contains(p.Defaults, component+"."+field)
}

// EnumOverride reports whether the behavior-overrides file states the values of the enum.
func (p Policy) EnumOverride(component string) bool { return p.enumAnyPrefix(component) }

// readOnly reports whether the policy states that the server sets the field.
func (p Policy) readOnly(component, field string) bool {
	return component != "" && slices.Contains(p.ReadOnly, component+"."+field)
}

func (p Policy) enumAnyPrefix(component string) bool {
	return component != "" && slices.Contains(p.EnumAnyPrefix, component)
}

// pruneSkipped removes the fields that the policy skips from the resource and from its
// nested types. The resource does not manage them: it neither sends nor stores them.
func (r *Resource) pruneSkipped() {
	if len(r.Policy.Skip) == 0 {
		return
	}
	r.Fields = slices.DeleteFunc(r.Fields, func(f *ResourceField) bool { return r.Policy.skips(r.Name, f.Name) })
	// A skipped top-level arm leaves its group too, or the resource validator names an
	// attribute that the schema does not have.
	r.Groups = r.Policy.pruneGroups(r.Name, r.Groups)
	seen := map[*Type]bool{}
	for _, f := range r.Fields {
		r.Policy.pruneType(f.Type, seen)
	}
}

func (p Policy) pruneType(t *Type, seen map[*Type]bool) {
	if t == nil || seen[t] {
		return
	}
	seen[t] = true
	if t.Elem != nil {
		p.pruneType(t.Elem, seen)
	}
	if t.Kind != Object && t.Kind != OneOf {
		return
	}
	t.Fields = slices.DeleteFunc(t.Fields, func(f *Field) bool { return p.skips(t.Schema, f.Name) })
	for i := range t.Groups {
		// A skipped arm is one that skippedArmIssues allows: the group allows no arm.
		t.Groups[i].Arms = slices.DeleteFunc(slices.Clone(t.Groups[i].Arms), func(arm string) bool { return p.skips(t.Schema, arm) })
	}
	for _, f := range t.Fields {
		p.pruneType(f.Type, seen)
	}
}

// pruneGroups returns the groups of component without the arms that the policy skips. A group
// with no arm left is dropped: it has nothing to check.
func (p Policy) pruneGroups(component string, groups []OneOfGroup) []OneOfGroup {
	var out []OneOfGroup
	for _, g := range groups {
		g.Arms = slices.DeleteFunc(slices.Clone(g.Arms), func(arm string) bool { return p.skips(component, arm) })
		if len(g.Arms) != 0 {
			out = append(out, g)
		}
	}
	return out
}

// requiredOf returns the required list of a component without the fields that the policy
// makes optional.
func (p *Policy) requiredOf(component string, required []string) []string {
	if p == nil || component == "" || len(p.Optional) == 0 {
		return required
	}
	return slices.DeleteFunc(slices.Clone(required), func(field string) bool {
		return slices.Contains(p.Optional, component+"."+field)
	})
}

// withOptional returns s with the required list of the component after the policy, so the
// contract checks treat the fields that the policy makes optional as optional.
func (p *Policy) withOptional(component string, s *base.Schema) *base.Schema {
	if s == nil {
		return nil
	}
	required := p.requiredOf(component, s.Required)
	if len(required) == len(s.Required) {
		return s
	}
	out := *s
	out.Required = required
	return &out
}

// ComputedLine reports whether the generated resource keeps the server value of component.field
// when the user sets none. Until the server sets it, the value is unknown.
func (p Policy) ComputedLine(component, field string) bool { return p.computed(component, field) }

// OptionalLine reports whether an optional line relaxes component.field, a list or a map that the
// contract requires. The request still has the key, so expand sends an empty value, not null.
func (p Policy) OptionalLine(component, field string) bool {
	return component != "" && slices.Contains(p.Optional, component+"."+field)
}

// keepsState reports whether a line keeps the state value of component.field when the plan has
// none, so Update can send the value that Get returned.
func (p *Policy) keepsState(component, field string) bool {
	return p != nil && component != "" && slices.Contains(p.KeepState, component+"."+field)
}

func (p *Policy) computed(component, field string) bool {
	return p != nil && component != "" && slices.Contains(p.Computed, component+"."+field)
}

// asSet applies collection: set to component.field, retaining the API collection in WireKind so
// callers can convert operation-specific shapes. It then applies keyedBy, if present; keyedBy wins
// when both overrides target the same field, so the final collection type is a map.
// projectItems shows the list or set t of the field as the strings of one property of its items,
// when an itemName line says so: Get holds each item as an object with that property, and the
// requests send the property as a string.
func (p Policy) projectItems(component, field string, t *Type) error {
	property, ok := p.ItemNames[component+"."+field]
	if !ok || t == nil {
		return nil
	}
	location := fieldLocation(component, field)
	unsupported := func(message string) error {
		return &contractError{code: "ITEM_NAME_UNSUPPORTED", location: location, message: message,
			remediation: "Name a list or set of objects with a string property in an existing resource, or delete the itemName line."}
	}
	switch {
	case !p.Existing:
		return unsupported("itemName is for a resource that users already have.")
	case t.Kind != List && t.Kind != Set || t.Elem == nil || t.Elem.Kind != Object || t.Elem.Schema == "" || len(t.Elem.Wrappers) != 0:
		return unsupported("the field is not a list or set of objects with a component.")
	}
	item := fieldNamed(t.Elem.Fields, property)
	switch {
	case item == nil:
		return unsupported(fmt.Sprintf("the items of %s have no property %q.", t.Elem.Schema, property))
	case item.Type.Kind != String || len(item.Type.Wrappers) != 0 || item.Type.Format != "":
		return unsupported(fmt.Sprintf("the property %q of %s is not a plain string.", property, t.Elem.Schema))
	}
	t.Projected = &Projection{Schema: t.Elem.Schema, Property: property, Required: item.Attrs.Required}
	t.Elem = item.Type
	return nil
}

func (p *Policy) asSet(component, field string, t *Type) {
	if p != nil && t != nil && (t.Kind == List || t.Kind == Map && t.Elem != nil && t.Elem.Kind == Object) && component != "" && slices.Contains(p.Sets, component+"."+field) {
		t.Kind = Set
	}
	p.asMap(component, field, t)
}

// KeyedLine is a keyedBy line: the property that keys the list, and the property that is the
// value ("" for the rest of the item). Object shows the list as an object with an attribute per
// value of an enum key. Arms gives a value the oneOf arm that its item holds. KeyAs is the string
// property that expand sets to the attribute name.
type KeyedLine struct {
	Key, Value string
	Object     bool
	Arms       map[string]string
	KeyAs      string
}

// CreateResultLine names the properties of a result of a batch Create: the property that holds the
// resource, the enum property with the status of the item, the status values that mean that the
// item was created, and the string property with a message ("" for none).
type CreateResultLine struct {
	Resource, Status, Message string
	Created                   []string
	// MatchUsername names the string property of the result that echoes the username of the
	// request item ("" for none): the create joins the results to the request on it, so a
	// result of another item cannot pass for this one.
	MatchUsername string
}

// EnumValue is an accepted API value of an enum and the name that the generated resource gives it.
type EnumValue struct {
	API, Name string
}

// asMap makes t, a list or a set of objects, a map keyed by a string property of the object when
// a keyedBy line says so. The map value is the rest of the object, or one property of it. A map has
// no order, so an unordered list keys the same way. A line that does not fit leaves t as it is:
// the generator reports the line.
func (p *Policy) asMap(component, field string, t *Type) {
	if p == nil || t == nil || component == "" || t.Kind != List && t.Kind != Set || t.Elem == nil || t.Elem.Kind != Object {
		return
	}
	line, ok := p.KeyedBy[component+"."+field]
	if !ok {
		return
	}
	if line.Object {
		p.asKeyedObject(line, t)
		return
	}
	keyed := [2]string{line.Key, line.Value}
	item := t.Elem
	key := slices.IndexFunc(item.Fields, func(f *Field) bool { return f.Name == keyed[0] })
	if key < 0 || item.Fields[key].Type.Kind != String {
		return
	}
	elem := *item
	elem.Fields = slices.Delete(slices.Clone(item.Fields), key, key+1)
	t.Elem = &elem
	if keyed[1] != "" {
		value := slices.IndexFunc(item.Fields, func(f *Field) bool { return f.Name == keyed[1] })
		if value < 0 || len(item.Fields) != 2 {
			t.Elem = item
			return
		}
		t.Elem = item.Fields[value].Type
	}
	t.Kind, t.Keyed = Map, &Keyed{Key: keyed[0], Value: keyed[1], Item: item}
}

// ComponentOf returns the response component of a type: a request view names its request
// component and keeps the response component in Model. Field lines name the response component.
func ComponentOf(t *Type) string {
	if t.Model != "" {
		return t.Model
	}
	return t.Schema
}

// asKeyedObject makes t, a list of objects keyed by an enum property, an object with one
// attribute per accepted value of the enum. Each attribute is the item without the key, and with
// only the oneOf arm that the line gives the value, which is required there. The attributes are
// optional and computed: the API can return an item that the configuration does not have.
func (p *Policy) asKeyedObject(line KeyedLine, t *Type) {
	item := t.Elem
	key := slices.IndexFunc(item.Fields, func(f *Field) bool { return f.Name == line.Key })
	if key < 0 || item.Fields[key].Type.Kind != Enum {
		return
	}
	values := p.EnumValues[item.Fields[key].Type.Schema]
	if len(values) == 0 {
		return
	}
	arms := map[string]bool{}
	for _, arm := range line.Arms {
		arms[arm] = true
	}
	// The object has its own component name: its attributes are named after the enum values, and
	// must not meet the lines of the item fields.
	container := Type{Kind: Object, Schema: item.Schema + ".keyed"}
	keyed := &Keyed{Key: line.Key, Item: item, Object: true, KeyAs: line.KeyAs}
	for _, v := range values {
		variant := *item
		variant.Variant, variant.Groups, variant.AllowNone, variant.Fields = GoName(v.Name), nil, false, nil
		for i, f := range item.Fields {
			switch {
			case i == key:
				continue
			case f.Name == line.Arms[v.API]:
				own := *f
				own.Attrs.Required = true
				variant.Fields = append(variant.Fields, &own)
			case arms[f.Name] || inGroup(item.Groups, f.Name):
				continue
			default:
				variant.Fields = append(variant.Fields, f)
			}
		}
		container.Fields = append(container.Fields, &Field{Name: v.Name, Type: &variant, Attrs: Attrs{Computed: true}})
		keyed.Values = append(keyed.Values, KeyedValue{API: v.API, Field: v.Name})
	}
	container.Keyed = keyed
	*t = container
}

// inGroup reports whether name is an arm of a oneOf group.
func inGroup(groups []OneOfGroup, name string) bool {
	for _, g := range groups {
		if slices.Contains(g.Arms, name) {
			return true
		}
	}
	return false
}

// withoutSkippedArms returns the groups of the resource component name without the arms that the
// policy skips, and without a group that has fewer than two arms left.
func (p Policy) withoutSkippedArms(component string, groups []OneOfGroup) []OneOfGroup {
	var out []OneOfGroup
	for _, g := range groups {
		kept := make([]string, 0, len(g.Arms))
		for _, arm := range g.Arms {
			if !p.skips(component, arm) {
				kept = append(kept, arm)
			}
		}
		if len(kept) < 2 {
			continue
		}
		g.Arms = kept
		out = append(out, g)
	}
	return out
}
