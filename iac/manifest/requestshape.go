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

package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// RequestShape (format version 3) says how the Create request of the resource holds one field,
// when that is not how the API returns it. It is a fact about the API and says nothing about a
// target, so two manifests of one resource hold the same shapes. A reader that has no OpenAPI
// document of the resource reads the shape of a request from it, because the model that holds
// the same facts needs the document.
//
// The key of a shape in Manifest.RequestShapes is the path of the field in the API, as the paths
// of the entries are, except for a wrapper object that a target shows as a value: the path of the
// field is the path in the model, without it.
type RequestShape struct {
	// Negated: the Create request holds the opposite of the boolean. This is Policy.RequestNegated
	// for a field of a nested object, and Policy.CreateNegated for a field of the resource.
	Negated bool `json:"negated,omitempty"`
	// Path is the path of the property that holds the field in the request object of its parent, as
	// names, when it is not the field name: ["policy", "name"] for an item that a Create request
	// holds in a wrapper object beside others, and ["policy", "disabled"] for a negated boolean that
	// the request names differently. It is Field.RequestPath, and ResourceField.RequestPath
	// split at the dots. Absent: the field keeps its name.
	Path []string `json:"path,omitempty"`
	// Required: the Create request requires this object, so it holds {} when the resource has
	// nothing in it, and a request without the property is refused.
	Required bool `json:"required,omitempty"`
	// ReadOnly: the contract marks the response field read-only and the Create request does not
	// have it. The server sets it, so an export drops it.
	ReadOnly bool `json:"readOnly,omitempty"`
}

// maxShapeDepth stops the walk of a type that holds itself.
const maxShapeDepth = 12

// requestField is a field of the resource, with its place in the model.
type requestField struct {
	path string
	typ  *model.Type
	// top is the field of the resource that this is, and nested the field of an object that it is.
	// Exactly one is set.
	top    *model.ResourceField
	nested *model.Field
}

// requestFields lists every field of the resource and of the objects below it, as the model
// holds them: a list item is "[]", and a map value "{}". A keyed list is its list of items.
func requestFields(r *model.Resource) []requestField {
	var out []requestField
	for _, f := range r.Fields {
		out = append(out, requestField{path: f.Name, typ: f.Type, top: f})
		out = collectRequestFields(out, f.Name, f.Type, 0)
	}
	return out
}

func collectRequestFields(out []requestField, path string, t *model.Type, depth int) []requestField {
	if t == nil || depth > maxShapeDepth {
		return out
	}
	if t.Keyed != nil {
		return collectRequestFields(out, path+string(ElemItem), t.Keyed.Item, depth+1)
	}
	switch t.Kind {
	case model.List, model.Set:
		return collectRequestFields(out, path+string(ElemItem), t.Elem, depth+1)
	case model.Map:
		return collectRequestFields(out, path+string(ElemValue), t.Elem, depth+1)
	case model.Object, model.OneOf:
		for _, c := range t.Fields {
			p := path + "." + c.Name
			out = append(out, requestField{path: p, typ: c.Type, nested: c})
			out = collectRequestFields(out, p, c.Type, depth+1)
		}
	}
	return out
}

// RequestShapesOf returns the request shapes that the model of a resource holds, for the
// requestShapes of a manifest: the fields whose Create request is not the shape of the field. It
// returns nil when there is none, and the manifest then has no block. A field that the policy of the
// model skips is not in the model, so it has no shape here: use RequestShapes, which builds the model
// without the skip lines.
func RequestShapesOf(r *model.Resource) map[string]RequestShape {
	var out map[string]RequestShape
	for _, f := range requestFields(r) {
		var shape RequestShape
		switch {
		case f.top != nil:
			shape.Negated = f.top.CreateNegated
			if f.top.RequestPath != "" {
				shape.Path = strings.Split(f.top.RequestPath, ".")
			}
			shape.Required = requiredObject(f.top.Create, f.typ)
			shape.ReadOnly = f.top.Get != nil && createLacks(f.top.Create, *f.top.Get)
		default:
			shape.Negated = f.nested.Negated
			shape.Path = slices.Clone(f.nested.RequestPath)
			shape.Required = requiredObject(f.nested.Create, f.typ)
			shape.ReadOnly = createLacks(f.nested.Create, f.nested.Attrs)
		}
		if shape.isZero() {
			continue
		}
		if out == nil {
			out = map[string]RequestShape{}
		}
		out[f.path] = shape
	}
	return out
}

func (s RequestShape) isZero() bool {
	return !s.Negated && len(s.Path) == 0 && !s.Required && !s.ReadOnly
}

// requiredObject reports whether the Create request requires the field and the field is an object.
func requiredObject(create *model.Attrs, t *model.Type) bool {
	return create != nil && create.Required && t != nil && t.Kind == model.Object
}

// createLacks reports whether the response marks the field read-only and Create does not have it.
func createLacks(create *model.Attrs, response model.Attrs) bool {
	return create == nil && response.ReadOnly
}

// RequestShapes derives the request shapes of the resource that the policy describes, from the
// contract: the call that a generator makes, with the arguments that it builds the model with. It
// builds the model without the skip lines of the policy. A target skips a field that the server sets
// (a creation time, an owner), and the model of a skipped field is gone, but the Create request still
// lacks it, and a reader that exports the resource still has to drop it. The model of the policy
// has no such field, and RequestShapesOf of that model would not list it.
func RequestShapes(doc *v3.Document, component string, ids model.OperationIDs, policy model.Policy) (map[string]RequestShape, error) {
	policy.Skip = nil
	r, err := model.BuildWithPolicy(doc, component, ids, policy)
	if err != nil {
		return nil, fmt.Errorf("the model of %s without its skip lines: %w", component, err)
	}
	return RequestShapesOf(r), nil
}

// checkRequestShapes checks the paths and the shapes of a manifest without the model.
func checkRequestShapes(shapes map[string]RequestShape) issue.Report {
	var report issue.Report
	for _, path := range slices.Sorted(maps.Keys(shapes)) {
		bad := func(msg string) {
			report = append(report, problem(CodeRequestShapeInvalid, "requestShapes."+path, msg,
				"Key a shape by the path of a field, and set at least one fact in it."))
		}
		if _, err := ParsePath(path); err != nil {
			bad("The path is not a field path: " + err.Error())
			continue
		}
		shape := shapes[path]
		switch {
		case shape.isZero():
			bad("The shape states no fact.")
		case shape.Path != nil && len(shape.Path) == 0:
			bad("path is empty.")
		case slices.ContainsFunc(shape.Path, func(s string) bool { return s == "" || strings.ContainsAny(s, "[]{}. \t\n") }):
			bad("path has an empty name, or a name with a character that the path syntax uses.")
		}
	}
	return report
}

// validateRequestShapes checks that each shape is on a field of the resource, and that the fact
// fits the type of the field.
func validateRequestShapes(m *Manifest, r *model.Resource) issue.Report {
	if len(m.RequestShapes) == 0 {
		return nil
	}
	fields := map[string]requestField{}
	for _, f := range requestFields(r) {
		fields[f.path] = f
	}
	var report issue.Report
	for _, path := range slices.Sorted(maps.Keys(m.RequestShapes)) {
		shape := m.RequestShapes[path]
		f, ok := fields[path]
		if !ok {
			report = append(report, problem(CodeRequestShapeInvalid, "requestShapes."+path,
				"The resource has no field at this path.",
				"Key a shape by the path of a field in the model, without the wrapper object of an unwrapped value."))
			continue
		}
		if shape.Negated && (f.typ == nil || f.typ.Kind != model.Bool) {
			report = append(report, problem(CodeRequestShapeInvalid, "requestShapes."+path,
				fmt.Sprintf("negated is on a field that is not a boolean (%s).", kindName(f.typ)),
				"Use negated on a boolean field."))
		}
		if shape.Required && (f.typ == nil || f.typ.Kind != model.Object) {
			report = append(report, problem(CodeRequestShapeInvalid, "requestShapes."+path,
				fmt.Sprintf("required is on a field that is not an object (%s).", kindName(f.typ)),
				"Use required on an object field: the request holds {} for it."))
		}
		if shape.ReadOnly && (f.top != nil && f.top.Create != nil || f.nested != nil && f.nested.Create != nil) {
			report = append(report, problem(CodeRequestShapeInvalid, "requestShapes."+path,
				"readOnly is on a field that the Create request has.",
				"Use readOnly on a field that only the response has."))
		}
	}
	return report
}
