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
	"strings"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
)

// contractError is a field that breaks the lifecycle contract. Validate and
// Build report it as the same issue.
type contractError struct {
	code, location, message, remediation string
}

func (e *contractError) Error() string { return e.location + ": " + e.message }

func (e *contractError) issue() issue.Issue {
	return issue.Issue{Code: e.code, Location: e.location, Message: e.message, Remediation: e.remediation}
}

// limitsDiffer reports whether merging the request types of the field into its response type
// fails. It merges clones: the merge writes into the nested types of its arguments, so the
// probe must not touch the caller's Elem or Fields. folded is the value that the real merge gets:
// a field that a createAs line folds has a Create object with only the folded properties, and the
// probe must not read the other properties as a lifecycle error, or an agreeing field would look
// like a drift.
func limitsDiffer(location string, get *Type, requests [2]*Type, folded bool) bool {
	getCopy, create, update := cloneType(get), cloneType(requests[0]), cloneType(requests[1])
	return mergeFoldedRequests(location, getCopy, create, update, folded) != nil
}

// cloneType returns a deep copy of t: the merge of the probe writes into the nested types of
// its arguments.
func cloneType(t *Type) *Type {
	if t == nil {
		return nil
	}
	out := *t
	if out.Elem != nil {
		out.Elem = cloneType(out.Elem)
	}
	if len(out.Fields) != 0 {
		// Range over the fields of t: out.Fields is the new slice that the loop fills.
		out.Fields = make([]*Field, len(t.Fields))
		for i, f := range t.Fields {
			field := *f
			if f.Type != nil {
				field.Type = cloneType(f.Type)
			}
			out.Fields[i] = &field
		}
	}
	if out.Keyed != nil {
		keyed := *out.Keyed
		keyed.Item = cloneType(out.Keyed.Item)
		out.Keyed = &keyed
	}
	if len(out.Wrappers) != 0 {
		out.Wrappers = slices.Clone(out.Wrappers)
	}
	if len(out.Values) != 0 {
		out.Values = slices.Clone(out.Values)
	}
	if len(out.Groups) != 0 {
		out.Groups = slices.Clone(out.Groups)
	}
	return &out
}

// mergeRequests merges the Create and the Update types of a top-level field
// into get, its type in the resource response, and classifies the nested
// fields. create or update is nil when that request does not have the field.
// location names the field in an error.
//
// The request types can use other components than the response, for example
// ThingSpecCreate for ThingSpec. Nested fields match by name. A nested field
// gets the lifecycle of a top-level field: Create, Update, and Get make it
// normal, Create and Get immutable, and Get only computed.
func mergeRequests(location string, get, create, update *Type) error {
	return mergeFoldedRequests(location, get, create, update, false)
}

// mergeFoldedRequests is mergeRequests for a field that can have a createAs line. folded tells that
// create is the object that foldCreateBody built from flat Create fields: it has only those
// properties.
func mergeFoldedRequests(location string, get, create, update *Type, folded bool) error {
	if create != nil {
		if err := mergeRequest(location, get, create, opCreate); err != nil {
			return err
		}
	}
	if update != nil {
		if err := mergeRequest(location, get, update, opUpdate); err != nil {
			return err
		}
	}
	return classifyFields(location, get, create != nil, update != nil, folded)
}

// mergeRequest checks that req, the type of a value in the op request, is the
// type of the same value in the resource response. It records on get the
// request components and the request attributes of the nested fields.
func mergeRequest(location string, get, req *Type, op verb) error {
	if get != nil && req != nil {
		if op == opCreate {
			get.CreateWireKind = req.WireKind
		} else {
			get.UpdateWireKind = req.WireKind
		}
	}
	if detail := typeDifference(get, req, op); detail != "" {
		return &contractError{
			code:        "FIELD_TYPE_INCONSISTENT",
			location:    location,
			message:     fmt.Sprintf("The %s request type differs from the resource response type: %s.", op, detail),
			remediation: "Use the same type, limits, enum values, and oneOf arms in the Create, Update, and resource response schemas. Component names and descriptions can differ.",
		}
	}
	if op == opCreate {
		adoptCreateRule(get, req)
	} else {
		recordUpdateRule(get, req)
	}
	if raisesMinItems(get, req) {
		// The resource that a user writes holds the items of the request.
		get.MinItems = req.MinItems
	}
	get.requestMinItems = true
	switch get.Kind {
	case List, Set:
		return mergeRequest(location+"[]", get.Elem, req.Elem, op)
	case Map:
		return mergeRequest(location+"{}", get.Elem, req.Elem, op)
	case Object, OneOf:
		return mergeFields(location, get, req, op)
	}
	return nil
}

func mergeFields(location string, get, req *Type, op verb) error {
	if op == opCreate {
		get.CreateSchema = req.Schema
	} else {
		get.UpdateSchema = req.Schema
	}
	for _, rf := range req.Fields {
		if rf.Attrs.ReadOnly {
			// A request component that the response shares holds the server-set field too. The
			// request does not send it, so the field is computed. Only existing mode gets here:
			// a new resource needs its own request component.
			continue
		}
		at := location + "." + rf.Name
		gf := fieldNamed(get.Fields, rf.Name)
		if gf == nil {
			return &contractError{
				code:        "FIELD_LIFECYCLE_UNSUPPORTED",
				location:    at,
				message:     fmt.Sprintf("The field is in the %s request but not in the resource response.", op),
				remediation: "Return the field in the resource response, or remove it from the request.",
			}
		}
		if !samePointer(gf.Attrs.Default, rf.Attrs.Default) {
			return &contractError{
				code:        "FIELD_TYPE_INCONSISTENT",
				location:    at,
				message:     fmt.Sprintf("The %s request and the resource response declare different defaults.", op),
				remediation: "Declare the same default in every schema of the field.",
			}
		}
		if op == opCreate {
			gf.RequestPath, gf.RequestObjects, gf.Negated = rf.RequestPath, rf.RequestObjects, rf.Negated
		} else if !slices.Equal(gf.RequestPath, rf.RequestPath) && gf.Create != nil {
			return &contractError{
				code:        "REQUEST_NAME_INCONSISTENT",
				location:    at,
				message:     fmt.Sprintf("The Create request holds the field at %q and the Update request at %q.", strings.Join(gf.RequestPath, "."), strings.Join(rf.RequestPath, ".")),
				remediation: "Use one request shape for Create and Update.",
			}
		} else if gf.Create == nil {
			gf.RequestPath, gf.RequestObjects, gf.Negated = rf.RequestPath, rf.RequestObjects, rf.Negated
		}
		attrs := rf.Attrs
		if op == opCreate {
			gf.Create = &attrs
		} else {
			gf.Update = &attrs
		}
		if err := mergeRequest(at, gf.Type, rf.Type, op); err != nil {
			return err
		}
	}
	return nil
}

// typeDifference returns how req differs from get, or "". It does not compare
// component names, descriptions, or the nested fields of an object.
func typeDifference(get, req *Type, op verb) string {
	// A set override can normalize one legacy mismatch: Get returns an object
	// map, while Create and Replace accept lists of matching objects.
	if get.Kind == Set && req.Kind == Set {
		switch {
		case isSupportedMapGetListRequest(get, req):
		case get.WireKind == Map || req.WireKind == Map:
			return fmt.Sprintf("wire collection kinds %s and %s are not supported with collection: set", req.WireKind, get.WireKind)
		}
	}
	switch {
	case get.Kind != req.Kind && !isSupportedMapGetListRequest(get, req):
		return fmt.Sprintf("kind %s, want %s", req.Kind, get.Kind)
	case get.Format != req.Format || get.WireString != req.WireString:
		return fmt.Sprintf("format %q, want %q", req.Format, get.Format)
	case get.Kind == Enum && get.Schema != req.Schema:
		return fmt.Sprintf("enum %s, want %s", req.Schema, get.Schema)
	case !slices.Equal(get.Values, req.Values) || get.EnumZero != req.EnumZero:
		return "different enum values"
	case !sameTypeLimits(get, writeLimits(get, req)):
		return "different limits"
	}
	return oneOfDifference(get, req, op)
}

// writeLimits returns req with the item minimum of get where req is the first request and requires
// more items than the response. A request can refuse fewer items than a response holds, because
// another write, such as a call that deletes one item, can leave fewer. Every later request must
// then require the same number of items, also when the first one required what the response does.
func writeLimits(get, req *Type) *Type {
	if !raisesMinItems(get, req) {
		return req
	}
	out := *req
	out.MinItems = get.MinItems
	return &out
}

// withoutLimits returns t with the limit keywords dropped: a field whose line says
// releasedLimits keeps its released behavior, and the released resource enforces no limit
// itself — it sends what the configuration holds and stores what the response echoes. The
// model then compares the request types with the response type without the limits. The
// response limits that the requests agree with leave the generated schema too: the released
// resource carries no validators for them, and the schema of the migration must keep the
// released look. ZeroValid and ReadZeroAsNull keep the values that the limits produced: a
// field whose response required a non-empty string still reads a zero as absent, which is
// what the released resource recorded.
func withoutLimits(t *Type) {
	if t == nil {
		return
	}
	t.MinLength, t.MaxLength, t.Pattern = nil, nil, ""
	t.Minimum, t.Maximum = nil, nil
	t.MinItems, t.MaxItems = nil, nil
	if t.Elem != nil {
		withoutLimits(t.Elem)
	}
	for _, f := range t.Fields {
		withoutLimits(f.Type)
	}
	if t.Keyed != nil {
		withoutLimits(t.Keyed.Item)
	}
}

func raisesMinItems(get, req *Type) bool {
	return !get.requestMinItems && req.MinItems != nil && (get.MinItems == nil || *req.MinItems > *get.MinItems)
}

func isSupportedMapGetListRequest(get, req *Type) bool {
	return get.Kind == Set && req.Kind == Set &&
		get.WireKind == Map && req.WireKind == List &&
		get.Elem != nil && req.Elem != nil &&
		get.Elem.Kind == Object && req.Elem.Kind == Object
}

func sameTypeLimits(get, req *Type) bool {
	if isSupportedMapGetListRequest(get, req) {
		return sameMapListSetLimits(get, req)
	}
	return sameLimits(get, req)
}

func sameMapListSetLimits(get, req *Type) bool {
	return samePointer(get.MinLength, req.MinLength) &&
		samePointer(get.MaxLength, req.MaxLength) &&
		get.Pattern == req.Pattern &&
		samePointer(get.Minimum, req.Minimum) &&
		samePointer(get.Maximum, req.Maximum) &&
		sameCollectionLimit(get.MinItems, req.MinItems) &&
		samePointer(get.MaxItems, req.MaxItems)
}

func sameCollectionLimit(a, b *int64) bool {
	return collectionLimit(a) == collectionLimit(b)
}

// Empty and omitted collection limits have the same meaning for these wire
// shapes: both allow zero values. A positive lower bound or any upper bound
// must still match.
func collectionLimit(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func sameLimits(a, b *Type) bool {
	return samePointer(a.MinLength, b.MinLength) && samePointer(a.MaxLength, b.MaxLength) && a.Pattern == b.Pattern &&
		samePointer(a.Minimum, b.Minimum) && samePointer(a.Maximum, b.Maximum) &&
		samePointer(a.MinItems, b.MinItems) && samePointer(a.MaxItems, b.MaxItems)
}

// oneOfDifference returns how the oneOf arms of req differ from get, or "".
// The arms must be the same. Whether a oneOf can have no arm can differ in one
// way: Create can require an arm where Update and the response allow none. A
// PATCH that changes only another field, for example family.active, sends no
// arm.
func oneOfDifference(get, req *Type, op verb) string {
	switch {
	case get.Discriminator != req.Discriminator:
		return fmt.Sprintf("discriminator %q, want %q", req.Discriminator, get.Discriminator)
	case get.Kind == OneOf && !sameSet(fieldNames(get), fieldNames(req)):
		return fmt.Sprintf("oneOf arms %v, want %v", fieldNames(req), fieldNames(get))
	case get.Kind == OneOf && noArmRuleBroken(get.AllowNone, req.AllowNone, op):
		return noArmDifference(op)
	case !sameGroupArms(get.Groups, req.Groups):
		return "different oneOf groups"
	}
	for _, g := range get.Groups {
		if noArmRuleBroken(g.AllowNone, matchingGroup(req.Groups, g).AllowNone, op) {
			return noArmDifference(op)
		}
	}
	return ""
}

// noArmRuleBroken reports whether a oneOf requires an arm that Create can
// leave out. In the Create merge, get is the response. In the Update merge,
// get has the Create rule (adoptCreateRule).
func noArmRuleBroken(getAllowsNone, reqAllowsNone bool, op verb) bool {
	if op == opCreate {
		return reqAllowsNone && !getAllowsNone
	}
	return getAllowsNone && !reqAllowsNone
}

func noArmDifference(op verb) string {
	if op == opCreate {
		return "Create allows a oneOf with no arm, but the resource response requires one"
	}
	return "Create allows a oneOf with no arm, but the Update request requires one"
}

// adoptCreateRule gives get the Create rule for a oneOf with no arm. The
// client configuration follows Create, so it requires an arm when Create
// does, also when Update and the response allow none.
func adoptCreateRule(get, create *Type) {
	get.AllowNone = create.AllowNone
	for i, g := range get.Groups {
		get.Groups[i].AllowNone = matchingGroup(create.Groups, g).AllowNone
	}
}

// recordUpdateRule keeps the "no arm" rule of the Update request next to the Create rule that get
// holds. A test hint for the update value follows it.
func recordUpdateRule(get, update *Type) {
	get.UpdateRule, get.UpdateAllowNone = true, update.AllowNone
	for i, g := range get.Groups {
		get.Groups[i].UpdateRule, get.Groups[i].UpdateAllowNone = true, matchingGroup(update.Groups, g).AllowNone
	}
}

// classifyFields sets the Behavior of the nested fields of t. create and
// update tell whether the Create and the Update requests send the value of t. folded tells that
// the Create request sends t as the object that a createAs line folds from flat fields.
func classifyFields(location string, t *Type, create, update, folded bool) error {
	return classifyFieldsIn(location, t, create, update, folded, false)
}

// classifyFieldsIn is classifyFields that also knows whether t is the item of a list or set, which
// is the only place where a field can be an EchoOnUpdate field.
func classifyFieldsIn(location string, t *Type, create, update, folded, item bool) error {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case List, Set:
		return classifyFieldsIn(location+"[]", t.Elem, create, update, folded, true)
	case Map:
		return classifyFieldsIn(location+"{}", t.Elem, create, update, folded, false)
	case Object, OneOf:
	default:
		return nil
	}
	for _, f := range t.Fields {
		at := location + "." + f.Name
		if err := classifyFieldIn(at, t, f, create, update, folded, item); err != nil {
			return err
		}
		// A property that the fold leaves to the server is a computed value, as one that only Get has.
		serverSet := folded && f.Create == nil
		if err := classifyFields(at, f.Type, create && f.Create != nil, update && f.Update != nil && !serverSet, false); err != nil {
			return err
		}
	}
	return nil
}

// classifyField sets the Behavior of f, a field of an object that the
// Create and the Update requests send when create and update are true. folded is as in classifyFields.
func classifyField(at string, f *Field, create, update, folded bool) error {
	return classifyFieldIn(at, nil, f, create, update, folded, false)
}

// classifyFieldIn is classifyField for a field of parent, which is the item of a list or set
// when item is true.
func classifyFieldIn(at string, parent *Type, f *Field, create, update, folded, item bool) error {
	inCreate, inUpdate := create && f.Create != nil, update && f.Update != nil
	switch {
	case !create && !update:
		// The value is computed. Its fields have no lifecycle of their own.
		return nil
	case !update:
		// Update does not send the parent. A change of the parent already
		// replaces the resource, so a Create field is normal inside it.
		f.Behavior = Computed
		if inCreate {
			f.Behavior = Normal
		}
		return nil
	case folded && !inCreate && inUpdate:
		// A createAs line sends only some properties of the parent at create, as flat fields. The
		// user cannot set another property then, so the server sets it. Update and Get have it.
		f.Behavior = Computed
		return nil
	}
	if !inCreate && inUpdate {
		// Only Update sends the field, and Get returns it: the lifecycle of an item id that the
		// server assigns and that Update echoes back to keep the item.
		if reason := echoOnUpdateRefusal(parent, f, item); reason != "" {
			return &contractError{
				code:        "FIELD_ECHO_ON_UPDATE_UNSUPPORTED",
				location:    at,
				message:     "The field is in the Update request and the response but not in the Create request, and it cannot be echoed on update: " + reason + ".",
				remediation: "Make the field a required string or integer in the response and an optional property in the Update item, as the id of a list or set item, or put it in the Create request as well.",
			}
		}
		f.Behavior = EchoOnUpdate
		return nil
	}
	behavior, err := Classify(inCreate, inUpdate, true)
	if err != nil {
		return &contractError{
			code:        "FIELD_LIFECYCLE_UNSUPPORTED",
			location:    at,
			message:     fmt.Sprintf("The field locations are Create=%t, Update=%t, Get=true.", inCreate, inUpdate),
			remediation: "Use a managed, immutable, or computed field lifecycle.",
		}
	}
	f.Behavior = behavior
	if inCreate && inUpdate && !f.Create.Required && f.Update.Required && !(f.Attrs.Required && f.Attrs.Computed && f.Attrs.KeepState) {
		return &contractError{
			code:        "FIELD_REQUIREDNESS_UNSUPPORTED",
			location:    at,
			message:     "The field is optional in Create but required in Update.",
			remediation: "Make the field optional in Update, or require it in Create so the client always has a value to send. A released resource that keeps the value Get returned states it on the field line.",
		}
	}
	return nil
}

// CreateType returns the type of the value in the Create request. Its objects
// name the Create components, and have the fields of the Create request with
// their Create attributes. Model names the response component of an object.
func (t *Type) CreateType() *Type { return t.requestType(opCreate) }

// UpdateType is CreateType for the Update request.
func (t *Type) UpdateType() *Type { return t.requestType(opUpdate) }

func (t *Type) requestType(op verb) *Type {
	if t == nil {
		return nil
	}
	out := *t
	out.Projected = nil // the requests send the strings
	out.Elem = t.Elem.requestType(op)
	out.WireKind = t.WireKind
	if op == opCreate && t.CreateWireKind != "" {
		out.WireKind = t.CreateWireKind
	}
	if op == opUpdate && t.UpdateWireKind != "" {
		out.WireKind = t.UpdateWireKind
	}
	out.Wrappers = requestWrappers(t.Wrappers, op)
	if w := t.RequestWrapper; w != nil {
		schema, attrs := w.CreateSchema, w.Create
		if op == opUpdate {
			schema, attrs = w.UpdateSchema, w.Update
		}
		if schema != "" {
			outer := *w
			outer.Schema = schema
			if attrs != nil {
				outer.Attrs = *attrs
			}
			out.Wrappers = append([]Wrapper{outer}, out.Wrappers...)
		}
	}
	out.RequestWrapper = nil
	if t.Kind != Object && t.Kind != OneOf {
		return &out
	}
	out.Model, out.Schema = t.Schema, t.CreateSchema
	if op == opUpdate {
		out.Schema = t.UpdateSchema
	}
	out.Fields = nil
	for _, f := range t.Fields {
		attrs := f.Create
		if op == opUpdate {
			attrs = f.Update
		}
		if attrs == nil {
			continue
		}
		out.Fields = append(out.Fields, &Field{Name: f.Name, Description: f.Description, Attrs: *attrs, Type: f.Type.requestType(op), Behavior: f.Behavior,
			RequestPath: f.RequestPath, RequestObjects: f.RequestObjects, Negated: f.Negated})
	}
	return &out
}

// requestWrappers returns the wrappers of a value in the op request: their request components,
// and the request attributes of the property that holds the value.
func requestWrappers(wrappers []Wrapper, op verb) []Wrapper {
	if len(wrappers) == 0 {
		return nil
	}
	out := make([]Wrapper, 0, len(wrappers))
	for _, w := range wrappers {
		schema, attrs := w.CreateSchema, w.Create
		if op == opUpdate {
			schema, attrs = w.UpdateSchema, w.Update
		}
		w.Schema = schema
		if attrs != nil {
			w.Attrs = *attrs
		}
		out = append(out, w)
	}
	return out
}

func fieldNamed(fields []*Field, name string) *Field {
	for _, f := range fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func fieldNames(t *Type) []string {
	names := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		names = append(names, f.Name)
	}
	return names
}

// sameGroupArms reports whether a and b have groups with the same arms, in
// any order.
func sameGroupArms(a, b []OneOfGroup) bool {
	if len(a) != len(b) {
		return false
	}
	for _, g := range a {
		if !slices.ContainsFunc(b, func(h OneOfGroup) bool { return sameSet(g.Arms, h.Arms) }) {
			return false
		}
	}
	return true
}

// matchingGroup returns the group of groups with the arms of g.
func matchingGroup(groups []OneOfGroup, g OneOfGroup) OneOfGroup {
	i := slices.IndexFunc(groups, func(h OneOfGroup) bool { return sameSet(g.Arms, h.Arms) })
	return groups[i]
}

func samePointer[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// echoOnUpdateRefusal returns why f, a field of parent that only the Update request and the
// response have, is no EchoOnUpdate field, or "" when it is one. item tells that parent is the item
// of a list or set. It is the one rule for the build and for the eligibility check, which reads the
// build error.
func echoOnUpdateRefusal(parent *Type, f *Field, item bool) string {
	switch {
	case !item:
		return "it is not a field of a list or set item"
	case parent.Kind == OneOf || inGroup(parent.Groups, f.Name):
		return "it is an arm of a oneOf"
	case f.Type.Kind != String && f.Type.Kind != Integer:
		return fmt.Sprintf("its type is %s, not a string or an integer", f.Type.Kind)
	case !f.Attrs.Required:
		return "the response does not require it"
	case f.Update.Required:
		return "the Update request requires it"
	}
	return ""
}
