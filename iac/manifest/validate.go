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
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// Validate checks a manifest against the model of its resource. The model must come from the
// same OpenAPI that the target read, and from the policy that the target used.
//
// It reports:
//   - a component that is not the resource;
//   - a field of the resource with no entry, and an entry for a path that is no field;
//   - an entry below an omitted or refused field, which already covers it;
//   - a shape fact on a field of another kind, and a shape fact that the field needs and lacks;
//   - an enum map that misses a value of the API, or names a value that the API does not have.
//
// The paths of a manifest depend on the policy of the model: an unwrap line puts the wrapper in
// the path, and a skip line removes a field. Validate the manifest with the model that the
// generator built, from the same policy that it used.
//
// It first reports what Check reports, and stops there when the manifest is malformed.
func Validate(m *Manifest, r *model.Resource) issue.Report {
	if report := Check(m); len(report) > 0 {
		return report.Normalize()
	}
	var report issue.Report
	if m.Component != r.Name {
		report = append(report, problem(CodeComponentMismatch, "component",
			fmt.Sprintf("The manifest is for %q. The resource is %q.", m.Component, r.Name),
			"Validate a manifest against the model of its own component."))
	}
	if m.API != nil {
		if keys := m.API.differences(APIOf(r.Policy)); len(keys) > 0 {
			report = append(report, problem(CodeAPIMismatch, "api",
				fmt.Sprintf("The api block differs from the policy that built the model in: %s.", strings.Join(keys, ", ")),
				"Write the block with APIOf from the policy of the model, and build the model with Apply."))
		}
	}
	report = append(report, validateRequestShapes(m, r)...)
	nodes := walkResource(r)
	byPath := make(map[string]node, len(nodes))
	for _, n := range nodes {
		byPath[n.path] = n
	}
	entries := make(map[string]Field, len(m.Fields))
	for _, f := range m.Fields {
		entries[f.Path] = f
	}

	for _, f := range m.Fields {
		n, ok := byPath[f.Path]
		if !ok {
			report = append(report, problem(CodePathUnknown, f.Path,
				"The resource has no field at this path.",
				"Use the path of a field in the API JSON, as the model lists it. A field below an omitted or refused field has no entry."))
			continue
		}
		if covering := coveringEntry(n, byPath, entries); covering != "" {
			report = append(report, problem(CodeEntryCovered, f.Path,
				fmt.Sprintf("The entry for %q already omits or refuses this field.", covering),
				"Remove the entry. An omitted or refused field covers the fields below it."))
			continue
		}
		report = append(report, checkAgainstType(f, n)...)
	}
	report = append(report, absentWhenSiblings(m, byPath)...)
	report = append(report, targetConflicts(m, byPath)...)
	for _, n := range nodes {
		if _, ok := entries[n.path]; ok || coveringEntry(n, byPath, entries) != "" {
			continue
		}
		report = append(report, problem(CodeFieldMissing, n.path,
			"The resource has this field, and the manifest has no entry for it.",
			"Show the field with target, omit it with a reason, or refuse it."))
	}
	return report.Normalize()
}

// absentWhenSiblings checks that each path of an absentWhenSet is a field of the object that holds
// the field. An unwrapped value is a field of the object that holds the wrapper.
func absentWhenSiblings(m *Manifest, byPath map[string]node) issue.Report {
	var report issue.Report
	for _, f := range m.Fields {
		self, ok := byPath[f.Path]
		if !ok {
			continue
		}
		for _, p := range f.AbsentWhenSet {
			other, found := byPath[p]
			switch {
			case !found:
				report = append(report, problem(CodeAbsentWhenInvalid, f.Path,
					fmt.Sprintf("absentWhenSet names %q, and the resource has no field at this path.", p),
					"Use the path of a field in the API JSON, as the model lists it."))
			case other.parent != self.parent:
				report = append(report, problem(CodeAbsentWhenInvalid, f.Path,
					fmt.Sprintf("absentWhenSet names %q, which is not a field of the same object.", p),
					"Name only fields that the same object holds. The path of an unwrapped value ends in its wrapper."))
			}
		}
	}
	return report
}

// coveringEntry returns the path of the nearest ancestor that omits or refuses its fields.
func coveringEntry(n node, byPath map[string]node, entries map[string]Field) string {
	for parent := n.parent; parent != ""; parent = byPath[parent].parent {
		if f, ok := entries[parent]; ok && f.covers() {
			return parent
		}
	}
	return ""
}

func isCollection(k model.Kind) bool {
	return k == model.List || k == model.Set || k == model.Map
}

func isScalar(k model.Kind) bool {
	switch k {
	case model.String, model.Bool, model.Number, model.Integer, model.Enum:
		return true
	}
	return false
}

// valueType is the type that the scalar facts apply to: the element of a list, set, or map of
// scalars, or the type itself.
func valueType(t *model.Type) *model.Type {
	if (t.Kind == model.List || t.Kind == model.Set || t.Kind == model.Map) && t.Elem != nil && isScalar(t.Elem.Kind) {
		return t.Elem
	}
	return t
}

func checkAgainstType(f Field, n node) issue.Report {
	var report issue.Report
	add := func(code, msg, fix string) { report = append(report, problem(code, f.Path, msg, fix)) }

	if f.Omit == OmitFilter {
		if n.typ != nil && !isScalar(n.typ.Kind) {
			add(CodeFilterFieldInvalid, "A filter compares a scalar field, but this field is a "+string(n.typ.Kind)+".", "Filter on a bool, string, number, or enum field.")
		} else if n.typ != nil {
			report = append(report, checkFilterValue(f, n.typ)...)
		}
	}
	if f.Inline {
		switch {
		case n.skipped:
			add(CodePathUnknown, "The policy skips this field, so it has no model to show.", "Omit the field, or remove the skip line.")
		case n.typ == nil || n.typ.Keyed != nil || n.typ.Kind != model.Object && n.typ.Kind != model.OneOf:
			add(CodeInlineInvalid, "inline is for an object, but this field is "+kindName(n.typ)+".", "Show the field with target, or omit it.")
		}
		return report
	}
	if !f.shown() {
		return report
	}
	if n.skipped {
		add(CodePathUnknown, "The policy skips this field, so it has no model to show.", "Omit the field, or remove the skip line.")
		return report
	}
	t := n.typ
	keyed := f.KeyedBy != ""
	switch {
	case keyed:
		if r := checkKeyedBy(f, t); len(r) > 0 {
			return append(report, r...)
		}
	case t.Keyed != nil:
		add(CodeFactKind, "A list that the target shows as a map needs keyedBy.", "Add keyedBy with the key property, or omit or refuse the field.")
		return report
	}
	if t.Projected != nil {
		add(CodeFactKind, "The format cannot describe a list that the target shows as strings.", "Omit or refuse the field, or add the shape to the format first.")
		return report
	}
	if wireKind(t) == model.Map && t.Kind != model.Map {
		add(CodeFactKind, "Format version 1 cannot describe a map that the target shows as a "+string(t.Kind)+".", "Omit or refuse the field, or add the shape to the format first.")
		return report
	}
	if t.Elem != nil && isCollection(wireKind(t.Elem)) {
		add(CodeFactKind, "Format version 1 cannot describe a collection of collections: a path has one [] or {} step for each name.", "Omit or refuse the field, or add the shape to the format first.")
		return report
	}
	if t.Elem != nil && len(t.Elem.Wrappers) > 0 && isScalar(t.Elem.Kind) {
		add(CodeFactKind, "Format version 1 cannot describe a list or map of wrapped values: the path to each value goes through the wrapper.", "Omit or refuse the field, or add the shape to the format first.")
		return report
	}
	v := valueType(t)

	switch t.Kind {
	case model.List, model.Set:
		if f.Collection == "" && !keyed {
			add(CodeFactMissing, "A shown list or set needs collection.", `Set collection to "list" or "set".`)
		}
	default:
		if f.Collection != "" && f.JoinedBy == "" {
			add(CodeFactKind, "collection is set on a "+string(t.Kind)+".", "Remove collection. It applies to a list or set.")
		}
	}
	if f.JoinedBy != "" && t.Kind != model.String {
		add(CodeFactKind, "joinedBy is set on a "+string(t.Kind)+".", "Remove joinedBy. It applies to a string that the target shows as a list or set.")
	}
	if f.Negate && t.Kind != model.Bool {
		add(CodeFactKind, "negate is set on a "+string(t.Kind)+".", "Remove negate. It applies to a bool.")
	}
	report = append(report, checkNumber(f, v)...)
	report = append(report, checkEnum(f, v)...)
	if f.JoinedBy != "" && (f.Equality != "" || f.Secret != nil) {
		add(CodeFactKind, "joinedBy goes with neither equality nor secret.", "A string that the target shows as pieces is no document and no credential.")
	}
	if f.Equality != "" && v.Kind != model.String {
		add(CodeFactKind, "equality is set on a "+string(v.Kind)+".", "Remove equality. It applies to a string that holds a document.")
	}
	if f.Secret != nil && v.Kind != model.String {
		add(CodeFactKind, "secret is set on a "+string(v.Kind)+".", "Mark a string field, or a list or map of strings.")
	}
	if f.Absent == AbsentZero && n.arm {
		add(CodeAbsentZeroOnArm, "A oneOf arm has no zero value: a missing arm is a different choice.", "Remove absent.")
	}
	if f.Absent == AbsentZero && t.Kind == model.Enum {
		report = append(report, checkEnumZero(f, t)...)
	}
	if f.Default != nil && n.arm && strings.TrimSpace(string(f.Default)) != "null" {
		add(CodeDefaultOnArm, "A oneOf arm has no default: writing one selects the arm, and the arms exclude each other.", "Remove default.")
	} else if f.Default != nil && keyed {
		// The target shows a map, whether the model keyed the list or not.
		item := t.Elem
		if t.Keyed != nil {
			item = t.Keyed.Item
		}
		report = append(report, checkDefault(f, &model.Type{Kind: model.Map, Elem: item})...)
	} else if f.Default != nil && f.JoinedBy != "" && t.Kind == model.String {
		pieces := &model.Type{Kind: model.List, Elem: &model.Type{Kind: model.String}}
		if f.Collection == CollectionSet {
			pieces.Kind = model.Set
		}
		report = append(report, checkDefault(f, pieces)...)
	} else if f.Default != nil {
		report = append(report, checkDefault(f, t)...)
	}
	return report
}

func kindName(t *model.Type) string {
	if t == nil {
		return "a skipped field"
	}
	return "a " + string(t.Kind)
}

// checkKeyedBy checks that the field is a list or set of objects, or the map that the model made of
// one, whose items have the key as a string property. The wire paths are the same for both models.
func checkKeyedBy(f Field, t *model.Type) issue.Report {
	bad := func(msg string) issue.Report {
		return issue.Report{problem(CodeKeyedByInvalid, f.Path, msg, "Use keyedBy on a list or set of objects, with a string property of the item as the key.")}
	}
	var item *model.Type
	switch {
	case t.Keyed != nil:
		if t.Keyed.Key != f.KeyedBy || t.Keyed.Value != "" || t.Keyed.Object {
			return bad("The model keys the list in another way than a plain key property: format version 2 describes only that.")
		}
		item = t.Keyed.Item
	case (t.Kind == model.List || t.Kind == model.Set) && t.Elem != nil && t.Elem.Kind == model.Object:
		item = t.Elem
	default:
		return bad("keyedBy is set on " + kindName(t) + ".")
	}
	i := slices.IndexFunc(item.Fields, func(g *model.Field) bool { return g.Name == f.KeyedBy })
	if i < 0 || item.Fields[i].Type.Kind != model.String {
		return bad(fmt.Sprintf("The item has no string property %q.", f.KeyedBy))
	}
	return nil
}

func checkNumber(f Field, v *model.Type) issue.Report {
	var want []string
	switch v.Kind {
	case model.Integer:
		want = []string{NumberInt}
	case model.Number:
		want = []string{NumberFloat32, NumberFloat64}
	default:
		if f.Number != "" {
			return issue.Report{problem(CodeFactKind, f.Path, "number is set on a "+string(v.Kind)+".", "Remove number. It applies to numbers.")}
		}
		return nil
	}
	if f.Number == "" {
		return issue.Report{problem(CodeFactMissing, f.Path, "A shown number needs number.", fmt.Sprintf("Set number to one of %v.", want))}
	}
	if !slices.Contains(want, f.Number) {
		return issue.Report{problem(CodeFactKind, f.Path, fmt.Sprintf("number %q does not fit a %s.", f.Number, v.Kind), fmt.Sprintf("Use one of %v.", want))}
	}
	return nil
}

func checkEnum(f Field, v *model.Type) issue.Report {
	if v.Kind != model.Enum {
		if f.Enum != nil || f.EnumRefused != nil {
			return issue.Report{problem(CodeFactKind, f.Path, "enum is set on a "+string(v.Kind)+".", "Remove enum and enumRefused. They apply to an enum.")}
		}
		return nil
	}
	if f.Enum == nil && f.EnumRefused == nil {
		return issue.Report{problem(CodeFactMissing, f.Path, "A shown enum needs enum.",
			"Map every API value to its spelling in the target. The renderer never derives a spelling.")}
	}
	var report issue.Report
	values := enumValues(v)
	for _, value := range values {
		_, mapped := f.Enum[value]
		_, refused := f.EnumRefused[value]
		if !mapped && !refused {
			report = append(report, problem(CodeEnumIncomplete, f.Path,
				fmt.Sprintf("The API accepts the enum value %q, and the entry neither maps nor refuses it.", value),
				"Add it to enum with its spelling (null for absent), or to enumRefused with a reason."))
		}
	}
	for _, name := range enumKeys(f) {
		if !slices.Contains(values, name) {
			report = append(report, problem(CodeEnumValueUnknown, f.Path,
				fmt.Sprintf("The API has no enum value %q.", name), "Remove it, or fix the spelling of the API value."))
		}
	}
	return report
}

// checkEnumZero checks that a missing enum is shown as a value of the target. The zero value of
// the API enum is what a missing value means, so the entry must map it to a spelling.
func checkEnumZero(f Field, v *model.Type) issue.Report {
	if v.EnumZero == "" {
		return issue.Report{problem(CodeEnumZeroUnmapped, f.Path, "The API enum has no zero value, so absent: zero shows nothing.", "Remove absent.")}
	}
	if spelling := f.Enum[v.EnumZero]; spelling == nil {
		return issue.Report{problem(CodeEnumZeroUnmapped, f.Path,
			fmt.Sprintf("absent: zero shows the zero value %q, and the entry maps it to no spelling.", v.EnumZero),
			"Map the zero value to a spelling in enum, or remove absent.")}
	}
	return nil
}

// enumValues returns the API values of an enum: the listed ones and the zero value.
func enumValues(v *model.Type) []string {
	values := slices.Clone(v.Values)
	if v.EnumZero != "" {
		values = append(values, v.EnumZero)
	}
	return values
}

// enumSpellings returns the spellings that the target shows for the enum. A null spelling is no
// value.
func enumSpellings(f Field) []string {
	var spellings []string
	for _, spelling := range f.Enum {
		if spelling != nil {
			spellings = append(spellings, *spelling)
		}
	}
	return spellings
}

func enumKeys(f Field) []string {
	keys := make([]string, 0, len(f.Enum)+len(f.EnumRefused))
	for k := range f.Enum {
		keys = append(keys, k)
	}
	for k := range f.EnumRefused {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// checkScalarValue checks that a JSON value fits a scalar type.
func checkScalarValue(path, code, what string, raw json.RawMessage, t *model.Type) issue.Report {
	value, ok := decodeScalar(raw)
	if !ok {
		return nil // Check reports a value that is not a scalar.
	}
	var fits bool
	switch value.(type) {
	case bool:
		fits = t.Kind == model.Bool
	case string:
		fits = t.Kind == model.String || t.Kind == model.Enum
	case json.Number:
		fits = t.Kind == model.Number || (t.Kind == model.Integer && wholeNumber(value.(json.Number).String()))
	}
	if fits {
		return nil
	}
	return issue.Report{problem(code, path, fmt.Sprintf("%s does not fit a %s field.", what, t.Kind), "Use a value of the type of the field.")}
}

// checkDefault checks that the default has the shape of the field, and of each element of a
// list, set, or map.
func checkDefault(f Field, t *model.Type) issue.Report {
	return checkDefaultValue(f, t, f.Default, true)
}

// checkDefaultValue checks one JSON value against a type. Only the whole default can be null.
func checkDefaultValue(f Field, t *model.Type, raw json.RawMessage, top bool) issue.Report {
	bad := func(msg string) issue.Report {
		return issue.Report{problem(CodeDefaultKindIncorrect, f.Path, msg, "Write the default in the shape of the target field.")}
	}
	text := strings.TrimSpace(string(raw))
	if text == "null" {
		if top {
			return nil
		}
		return bad("An element of a default is not null.")
	}
	switch t.Kind {
	case model.List, model.Set:
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return bad("The default of a list or set is a JSON array or null.")
		}
		return checkDefaultElements(f, t, items)
	case model.Map:
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			return bad("The default of a map is a JSON object or null.")
		}
		items := make([]json.RawMessage, 0, len(values))
		for _, name := range slices.Sorted(maps.Keys(values)) {
			items = append(items, values[name])
		}
		return checkDefaultElements(f, t, items)
	case model.Object, model.OneOf:
		var properties map[string]json.RawMessage
		if json.Unmarshal(raw, &properties) != nil {
			return bad("The default of an object is a JSON object or null.")
		}
		if len(properties) > 0 {
			return issue.Report{problem(CodeDefaultUnsupported, f.Path,
				"Format version 1 cannot check the properties of an object default against the shape of the target.",
				"Use an empty object ({}), or omit the default.")}
		}
		return nil
	}
	if f.Quoted && (t.Kind == model.Number || t.Kind == model.Integer) {
		return checkQuotedNumberDefault(raw, t, bad)
	}
	if r := checkScalarValue(f.Path, CodeDefaultKindIncorrect, "default", raw, t); len(r) > 0 {
		return r
	}
	value, ok := decodeScalar(raw)
	if !ok {
		return bad("The default of a scalar is a scalar.")
	}
	if text, isString := value.(string); isString && t.Kind == model.Enum && !slices.Contains(enumSpellings(f), text) {
		return issue.Report{problem(CodeDefaultEnumUnknown, f.Path,
			fmt.Sprintf("The default %q is not a spelling that enum produces, so the target would reject it.", text),
			fmt.Sprintf("Use one of %v, or fix the enum map.", slices.Sorted(slices.Values(enumSpellings(f)))))}
	}
	return nil
}

func checkDefaultElements(f Field, t *model.Type, items []json.RawMessage) issue.Report {
	if t.Elem == nil {
		return nil
	}
	var report issue.Report
	for _, item := range items {
		report = append(report, checkDefaultValue(f, t.Elem, item, false)...)
	}
	return report
}

// checkQuotedNumberDefault checks the default of a number that the target writes as a quoted
// decimal. The default has the shape of the target, so it is a JSON string that holds a number.
func checkQuotedNumberDefault(raw json.RawMessage, t *model.Type, bad func(string) issue.Report) issue.Report {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return bad("The default of a quoted number is a JSON string that holds a decimal, such as \"50\".")
	}
	if _, ok := decimal(text); !ok {
		return bad(fmt.Sprintf("The default %q is not a decimal number.", text))
	}
	if t.Kind == model.Integer && !wholeNumber(text) {
		return bad(fmt.Sprintf("The default %q is not a whole number, and the field is an integer.", text))
	}
	return nil
}

// checkFilterValue checks that dropItemWhen is a value that the API JSON holds in the field. An
// integer that the API sends as a string (a 64-bit number) is a string of digits there.
func checkFilterValue(f Field, t *model.Type) issue.Report {
	if t.Kind == model.Enum {
		if r := checkScalarValue(f.Path, CodeFilterFieldInvalid, "dropItemWhen", f.DropItemWhen, t); len(r) > 0 {
			return r
		}
		if text, ok := decodeScalar(f.DropItemWhen); ok {
			if name, isString := text.(string); isString && !slices.Contains(enumValues(t), name) {
				return issue.Report{problem(CodeFilterFieldInvalid, f.Path,
					fmt.Sprintf("The API has no enum value %q, so the filter never matches.", name),
					"Write an API value of the enum, as the API JSON holds it.")}
			}
		}
		return nil
	}
	if t.Kind != model.Integer || !t.WireString {
		return checkScalarValue(f.Path, CodeFilterFieldInvalid, "dropItemWhen", f.DropItemWhen, t)
	}
	value, ok := decodeScalar(f.DropItemWhen)
	if !ok {
		return nil // Check reports a value that is not a scalar.
	}
	if text, isString := value.(string); !isString || !wholeNumber(text) {
		return issue.Report{problem(CodeFilterFieldInvalid, f.Path,
			"The API sends this integer as a string of digits, so dropItemWhen is a string such as \"50\".",
			"Write the value as the API JSON holds it.")}
	}
	return nil
}

// targetShape is what the target holds at a target path: a single value, an object, a list or
// set of items, or a map of values.
type targetShape int

const (
	shapeValue targetShape = iota
	shapeObject
	shapeItems
	shapeValues
)

// shapeOf returns the shape that a shown field has in the target.
func shapeOf(t *model.Type) targetShape {
	elemIsObject := t.Elem != nil && (t.Elem.Kind == model.Object || t.Elem.Kind == model.OneOf)
	switch {
	case t.Kind == model.Object || t.Kind == model.OneOf:
		return shapeObject
	case (t.Kind == model.List || t.Kind == model.Set) && elemIsObject:
		return shapeItems
	case t.Kind == model.Map && elemIsObject:
		return shapeValues
	}
	return shapeValue
}

type shownTarget struct {
	field    string
	segments []Segment
	shape    targetShape
}

// claim is what one target path says about the value at a place of the target.
type claim struct {
	field  string
	target string
	shape  targetShape
}

// targetConflicts reports two target paths that cannot both hold a value. Every segment of a
// target path says what the value at its place is: "rules[].x" says that "rules" holds items,
// "rules.x" says that it is an object, and a shown field of a single value says that the place has
// nothing below it. Two paths that say different things about one place conflict, also when no
// field has the place as its own target, for example "other[].a" next to "other{}.b".
func targetConflicts(m *Manifest, byPath map[string]node) issue.Report {
	var shown []shownTarget
	for _, f := range m.Fields {
		n, ok := byPath[f.Path]
		if !f.shown() || !ok || n.typ == nil {
			continue
		}
		add := func(target string, shape targetShape) {
			if segments, err := ParsePath(target); err == nil {
				shown = append(shown, shownTarget{field: f.Path, segments: segments, shape: shape})
			}
		}
		shape := shapeOf(n.typ)
		if f.KeyedBy != "" {
			shape = shapeValues
		}
		add(f.Target, shape)
		if f.Secret != nil && f.Secret.Target != "" {
			add(f.Secret.Target, shapeValue)
		}
	}
	slices.SortStableFunc(shown, func(a, b shownTarget) int { return strings.Compare(a.field, b.field) })

	var report issue.Report
	first := map[string]claim{}
	for _, s := range shown {
		for i, seg := range s.segments {
			place := FormatPath(s.segments[:i]) + "/" + seg.Name
			shape := shapeObject
			switch {
			case i == len(s.segments)-1:
				shape = s.shape
			case seg.Elem == ElemItem:
				shape = shapeItems
			case seg.Elem == ElemValue:
				shape = shapeValues
			}
			prior, seen := first[place]
			if !seen {
				first[place] = claim{field: s.field, target: FormatPath(s.segments), shape: shape}
				continue
			}
			if prior.shape != shape {
				report = append(report, problem(CodeTargetPathConflict, s.field,
					fmt.Sprintf("The target path %q needs %q to be %s, and the target path %q of %q needs it to be %s.",
						FormatPath(s.segments), FormatPath(s.segments[:i+1]), shape, prior.target, prior.field, prior.shape),
					"Give the fields target paths that agree on the shape of the shared place, or show the other field with a matching shape."))
			}
		}
	}
	return report
}

func (s targetShape) String() string {
	return [...]string{"a single value", "an object", "a list or set of items", "a map of values"}[s]
}
