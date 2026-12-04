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
	"encoding/base64"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	"go.yaml.in/yaml/v4"
)

// extIac is the extension that the OpenAPI fork writes from openapiv3_field.iac.
const extIac = "x-coralogix-iac"

// IaCHints are the facts that the API owner states about one field, for the tests that a tool
// generates. A hint never changes the schema of the resource. The fork writes them from the knobs
// of the proto field (openapiv3_field.iac), in x-coralogix-iac.
//
// Names are the JSON property names of the sibling fields, the same as Field.Name.
type IaCHints struct {
	// Examples are values of the field, as the API writes them (JSON). Examples[0] is the value
	// for a create, and Examples[1] is the value for an update. A map or an object example holds
	// the whole value. Each example is a string, a bool, a number, a []any, or a map[string]any.
	Examples []any
	// RequiredByAPI: the API refuses a create that does not set the field.
	RequiredByAPI bool
	// ConflictsWith are the sibling fields that the API refuses together with this field.
	ConflictsWith []string
	// Requires are the sibling fields that the API needs when this field is set.
	Requires []IaCRequires
	// ArmFixed is true on a oneOf arm: an update cannot switch to or from this arm.
	ArmFixed bool
	// ValueRequires are facts for single values of an enum field: the sibling fields that a config
	// must set when the field has the value, or that the value cannot be tested.
	ValueRequires []IaCValueRequires
	// Untestable is the reason that no test can set the field. On a oneOf arm, the tests never pick
	// the arm. It is the only hint of the field.
	Untestable string

	// problems are the mistakes that the reader found. Validate reports them.
	problems []iacProblem
}

// IaCRequires says that a field needs the sibling field Field, and its value Equals when
// HasEquals is true, or one of the values EqualsAny. A requires sets at most one of the two.
//
// EqualsAny lists the values that the API accepts next to the field. A value that it does not list is
// one that a test must not combine with the field, so a new value of the sibling is never combined
// with the field until the list names it.
type IaCRequires struct {
	Field     string
	Equals    any
	HasEquals bool
	EqualsAny []any
}

// IaCValueRequires is what a config needs when an enum field has Value. A value has exactly one of
// Requires, Untestable, and NeedsNothing. Untestable is the reason that no test can use the value.
// NeedsNothing says that a test can use the value with no other field set for it.
type IaCValueRequires struct {
	Value        string
	Requires     []IaCRequires
	Untestable   string
	NeedsNothing bool
}

type iacProblem struct{ message, fix string }

// IaC returns the hints of the field, or nil. The hints sit on the schema of the field in the
// resource response, in the Create request, or in the Update request. The first one in that
// order is the result. Validate reports hints that differ between these places.
func (f *ResourceField) IaC() *IaCHints { return firstIaC(f.Get, f.Create, f.Update) }

// IaC returns the hints of the field, or nil. See ResourceField.IaC.
func (f *Field) IaC() *IaCHints { return firstIaC(&f.Attrs, f.Create, f.Update) }

func firstIaC(attrs ...*Attrs) *IaCHints {
	for _, a := range attrs {
		if a != nil && a.IaC != nil {
			return a.IaC
		}
	}
	return nil
}

// iacOf reads x-coralogix-iac of a property schema. It returns nil when the extension is absent.
// A mistake does not stop the build: Validate reports it, because the hints change no schema.
// Keys that this reader does not know are ignored, so an older reader works with a newer fork.
func iacOf(s *base.Schema) *IaCHints {
	node := s.Extensions.GetOrZero(extIac)
	if node == nil {
		return nil
	}
	h := &IaCHints{}
	bad := func(message, fix string) { h.problems = append(h.problems, iacProblem{message, fix}) }
	if node.Kind != yaml.MappingNode {
		bad(extIac+" is not an object.", "Write the knobs in openapiv3_field.iac, for example iac: { required_by_api: true }.")
		return h
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]
		switch key {
		case "examples":
			iacList(value, key, bad, func(n *yaml.Node, at string) {
				var v any
				if err := n.Decode(&v); err != nil {
					bad(at+" is not a JSON value.", "Write the example as JSON, for example '\"text\"' or '{\"key\": 1}'.")
					return
				}
				h.Examples = append(h.Examples, v)
			})
		case "requiredByApi":
			h.RequiredByAPI = iacBool(value, key, bad)
		case "armFixed":
			h.ArmFixed = iacBool(value, key, bad)
		case "conflictsWith":
			iacList(value, key, bad, func(n *yaml.Node, at string) {
				h.ConflictsWith = append(h.ConflictsWith, n.Value)
			})
		case "requires":
			iacList(value, key, bad, func(n *yaml.Node, at string) {
				h.Requires = append(h.Requires, iacRequire(n, at, bad))
			})
		case "valueRequires":
			iacList(value, key, bad, func(n *yaml.Node, at string) {
				h.ValueRequires = append(h.ValueRequires, iacValueRequire(n, at, bad))
			})
		case "untestable":
			h.Untestable = value.Value
		}
	}
	return h
}

// iacList calls add for each item of a sequence node.
func iacList(n *yaml.Node, key string, bad func(message, fix string), add func(*yaml.Node, string)) {
	if n.Kind != yaml.SequenceNode {
		bad(fmt.Sprintf("%s is not a list.", key), "Write a list.")
		return
	}
	for i, item := range n.Content {
		add(item, fmt.Sprintf("%s[%d]", key, i))
	}
}

func iacBool(n *yaml.Node, key string, bad func(message, fix string)) bool {
	switch n.Value {
	case "true":
		return true
	case "false":
		return false
	}
	bad(fmt.Sprintf("%s is %q, want true or false.", key, n.Value), "Write true or false.")
	return false
}

func iacRequire(n *yaml.Node, at string, bad func(message, fix string)) IaCRequires {
	var r IaCRequires
	if n.Kind != yaml.MappingNode {
		bad(at+" is not an object.", "Write requires: { field: \"other_field\" }.")
		return r
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		switch n.Content[i].Value {
		case "field":
			r.Field = n.Content[i+1].Value
		case "equals":
			if err := n.Content[i+1].Decode(&r.Equals); err != nil {
				bad(at+".equals is not a JSON value.", "Write equals as JSON, for example '\"apm\"'.")
				continue
			}
			r.HasEquals = true
		case "equalsAny":
			r.EqualsAny = []any{} // present, also when the list is empty
			iacList(n.Content[i+1], at+".equalsAny", bad, func(item *yaml.Node, itemAt string) {
				var v any
				if err := item.Decode(&v); err != nil {
					bad(itemAt+" is not a JSON value.", "Write each value as JSON, for example '\"apm\"'.")
					return
				}
				r.EqualsAny = append(r.EqualsAny, v)
			})
		}
	}
	return r
}

func iacValueRequire(n *yaml.Node, at string, bad func(message, fix string)) IaCValueRequires {
	var v IaCValueRequires
	if n.Kind != yaml.MappingNode {
		bad(at+" is not an object.", "Write valueRequires: [{ value: \"VALUE\", requires: [...] }].")
		return v
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i].Value, n.Content[i+1]
		switch key {
		case "value":
			v.Value = value.Value
		case "untestable":
			v.Untestable = value.Value
		case "needsNothing":
			v.NeedsNothing = iacBool(value, at+".needsNothing", bad)
		case "requires":
			iacList(value, at+".requires", bad, func(r *yaml.Node, rat string) {
				v.Requires = append(v.Requires, iacRequire(r, rat, bad))
			})
		}
	}
	return v
}

// iacSubject is one field with the facts that the hint checks need.
type iacSubject struct {
	name  string
	typ   *Type
	attrs []*Attrs // response, Create, Update
}

// iacHintIssues reports the hints of the resource that the API contract cannot hold: a hint that
// the reader could not parse, an example that does not fit the type of the field, a name that is
// not a sibling field, and an arm_fixed on a field that is not a oneOf arm.
func iacHintIssues(r *Resource) issue.Report {
	subjects := make([]iacSubject, 0, len(r.Fields))
	for _, f := range r.Fields {
		subjects = append(subjects, iacSubject{f.Name, f.Type, []*Attrs{f.Get, f.Create, f.Update}})
	}
	return iacFieldIssues(r.Policy, r.Name, "components.schemas."+r.Name, subjects, armNames(r.Groups, false))
}

// iacFieldIssues checks the hints of the fields of one component. The policy has already removed
// the fields that it skips, so a hint can name a sibling that the contract has and the resource
// does not: that name is not an error (see iacValueProblems).
func iacFieldIssues(p Policy, component, location string, subjects []iacSubject, arms []string) issue.Report {
	var report issue.Report
	byName := make(map[string]iacSubject, len(subjects))
	for _, s := range subjects {
		byName[s.name] = s
	}
	for _, s := range subjects {
		at := location + "." + s.name
		report = append(report, iacOwnIssues(p, component, at, s, byName, slices.Contains(arms, s.name))...)
		report = append(report, iacNestedIssues(p, at, s.typ)...)
	}
	return report
}

func iacNestedIssues(p Policy, location string, t *Type) issue.Report {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case List, Set, Map:
		return iacNestedIssues(p, location+"[]", t.Elem)
	case Object, OneOf:
		subjects := make([]iacSubject, 0, len(t.Fields))
		for _, f := range t.Fields {
			subjects = append(subjects, iacSubject{f.Name, f.Type, []*Attrs{&f.Attrs, f.Create, f.Update}})
		}
		return iacFieldIssues(p, t.Schema, location, subjects, armNames(t.Groups, t.Kind == OneOf, t.Fields...))
	}
	return nil
}

// armNames returns the names of the oneOf arms: every field of a OneOf, and the arms of the groups.
func armNames(groups []OneOfGroup, all bool, fields ...*Field) []string {
	var out []string
	if all {
		for _, f := range fields {
			out = append(out, f.Name)
		}
	}
	for _, g := range groups {
		out = append(out, g.Arms...)
	}
	return out
}

func iacOwnIssues(p Policy, component, location string, s iacSubject, siblings map[string]iacSubject, isArm bool) issue.Report {
	var found []*IaCHints
	for _, a := range s.attrs {
		if a != nil && a.IaC != nil {
			found = append(found, a.IaC)
		}
	}
	if len(found) == 0 {
		return nil
	}
	h := found[0]
	var problems []iacProblem
	if s.attrs[1] == nil && s.attrs[2] == nil {
		problems = append(problems, iacProblem{
			"No request sends this field, so its iac knobs have no effect.",
			"Remove the iac knobs, or put them on a field that the Create or Update request has.",
		})
	}
	for _, other := range found[1:] {
		if !reflect.DeepEqual(h, other) {
			problems = append(problems, iacProblem{
				"The field has different iac knobs in the response and in a request.",
				"Put the knobs on one proto field, or write the same knobs on each.",
			})
			break
		}
	}
	for _, found := range found {
		problems = append(problems, found.problems...)
	}
	problems = append(problems, iacValueProblems(p, component, h, s, siblings, isArm)...)
	var report issue.Report
	for _, p := range problems {
		report = append(report, issue.Issue{Code: "IAC_HINT_INVALID", Location: location, Message: p.message, Remediation: p.fix})
	}
	return report
}

// iacValueProblems checks the values and the sibling names of one hint of a field of component. A
// hint names fields of the contract. The policy has removed the fields that it skips, and a resource
// that does not show a field cannot set it, so a skipped name is valid and has nothing to check.
func iacValueProblems(p Policy, component string, h *IaCHints, s iacSubject, siblings map[string]iacSubject, isArm bool) []iacProblem {
	var out []iacProblem
	for i, example := range h.Examples {
		if i < 2 && s.attrs[1+i] == nil && s.attrs[2-i] != nil {
			out = append(out, iacProblem{
				fmt.Sprintf("examples[%d] is for the %s request, which does not have this field.", i, iacOpName(i == 1)),
				"Remove the example, or add the field to the request.",
			})
			continue
		}
		for _, message := range iacValueProblemsOf(p, s.typ, example, fmt.Sprintf("examples[%d]", i), i == 1) {
			out = append(out, iacProblem{message, "Change the example to a value that the API accepts for this field, written as JSON."})
		}
	}
	sibling := func(key, name string) (*Type, bool) {
		other, ok := siblings[name]
		switch {
		case name == s.name:
			out = append(out, iacProblem{fmt.Sprintf("%s names the field itself.", key), "Name another field of the same message."})
		case !ok && p.skips(component, name):
			// The resource skips the sibling, so no config sets it and its type is gone.
		case !ok:
			out = append(out, iacProblem{fmt.Sprintf("%s: %q is not a sibling field.", key, name),
				"Use the proto name (snake_case) of a field in the same message. The JSON names of the siblings are: " + strings.Join(sortedNames(siblings), ", ") + "."})
		case other.attrs[1] == nil && other.attrs[2] == nil:
			// A test cannot set a field that no request sends, so the knob would never apply.
			out = append(out, iacProblem{fmt.Sprintf("%s: %q is not sent by any request.", key, name),
				"Name a sibling field that the Create or Update request has."})
		}
		return other.typ, ok && name != s.name
	}
	for i, name := range h.ConflictsWith {
		sibling(fmt.Sprintf("conflicts_with[%d]", i), name)
	}
	for i, req := range h.Requires {
		out = append(out, iacRequiresProblems(p, fmt.Sprintf("requires[%d]", i), req, sibling)...)
	}
	out = append(out, iacValueRequiresProblems(p, h, s, sibling)...)
	if h.ArmFixed && !isArm {
		out = append(out, iacProblem{"arm_fixed is on a field that is not a oneOf arm.", "Remove arm_fixed, or put it on a field of a oneof."})
	}
	if h.Untestable != "" && hasOtherHint(h) {
		out = append(out, iacProblem{"untestable is set next to another knob.", "No test sets the field, so keep only untestable."})
	}
	return out
}

// hasOtherHint reports whether a hint other than Untestable is set.
func hasOtherHint(h *IaCHints) bool {
	return len(h.Examples) > 0 || h.RequiredByAPI || len(h.ConflictsWith) > 0 || len(h.Requires) > 0 || h.ArmFixed ||
		len(h.ValueRequires) > 0
}

func countTrue(conditions ...bool) int {
	n := 0
	for _, c := range conditions {
		if c {
			n++
		}
	}
	return n
}

// iacValueRequiresProblems checks the value_requires entries of an enum field: each names a value of
// the enum once, has requires or untestable, and its requires name sibling fields that the requests
// send, with values that fit the types of those fields.
func iacValueRequiresProblems(p Policy, h *IaCHints, s iacSubject, sibling func(key, name string) (*Type, bool)) []iacProblem {
	if len(h.ValueRequires) == 0 {
		return nil
	}
	enum := s.typ
	if enum != nil && (enum.Kind == List || enum.Kind == Set) {
		enum = enum.Elem
	}
	if enum == nil || enum.Kind != Enum {
		return []iacProblem{{"value_requires is on a field that is not an enum.", "Remove value_requires, or put it on an enum field."}}
	}
	var out []iacProblem
	seen := map[string]bool{}
	for i, entry := range h.ValueRequires {
		key := fmt.Sprintf("value_requires[%d]", i)
		switch {
		case entry.Value == "":
			out = append(out, iacProblem{key + ".value is empty.", "Name a value of the enum: " + strings.Join(enum.Values, ", ") + "."})
		case entry.Value == enum.EnumZero:
			out = append(out, iacProblem{fmt.Sprintf("%s.value is the zero value %s, which means unset.", key, entry.Value),
				"Remove the entry. Use one of: " + strings.Join(enum.Values, ", ") + "."})
		case !slices.Contains(enum.Values, entry.Value):
			out = append(out, iacProblem{fmt.Sprintf("%s.value is %q, which is not a value of the enum.", key, entry.Value),
				"Use one of: " + strings.Join(enum.Values, ", ") + "."})
		case seen[entry.Value]:
			out = append(out, iacProblem{fmt.Sprintf("%s.value %q appears twice.", key, entry.Value), "Give each value one entry."})
		}
		seen[entry.Value] = true
		switch forms := countTrue(len(entry.Requires) > 0, entry.Untestable != "", entry.NeedsNothing); {
		case forms > 1:
			out = append(out, iacProblem{key + " sets more than one of requires, untestable, and needs_nothing.", "Set one of them."})
		case forms == 0:
			out = append(out, iacProblem{key + " sets none of requires, untestable, and needs_nothing.",
				"Set requires, untestable with the reason, or needs_nothing."})
		}
		for j, req := range entry.Requires {
			out = append(out, iacRequiresProblems(p, fmt.Sprintf("%s.requires[%d]", key, j), req, sibling)...)
		}
	}
	return out
}

// iacRequiresProblems checks one requires entry: it names a sibling field that a request sends, sets
// at most one of equals and equals_any, and its values fit the type of the sibling. equals_any lists
// two or more different values: with one value it is equals.
func iacRequiresProblems(p Policy, key string, req IaCRequires, sibling func(key, name string) (*Type, bool)) []iacProblem {
	var out []iacProblem
	t, ok := sibling(key+".field", req.Field)
	fit := func(v any, at string) {
		if !ok {
			return
		}
		for _, message := range iacValueProblemsOf(p, t, v, at, false) {
			out = append(out, iacProblem{message, "Change " + at + " to a value that field " + req.Field + " accepts, written as JSON."})
		}
	}
	if req.HasEquals && req.EqualsAny != nil {
		out = append(out, iacProblem{key + " sets both equals and equals_any.", "Keep equals for one value, or equals_any for two or more."})
	}
	if req.HasEquals {
		fit(req.Equals, key+".equals")
	}
	if req.EqualsAny != nil && len(req.EqualsAny) < 2 {
		out = append(out, iacProblem{fmt.Sprintf("%s.equals_any has %d value(s), want two or more.", key, len(req.EqualsAny)),
			"Write one value as equals, or list every value that the API accepts in equals_any."})
	}
	for i, v := range req.EqualsAny {
		at := fmt.Sprintf("%s.equals_any[%d]", key, i)
		if slices.IndexFunc(req.EqualsAny[:i], func(w any) bool { return reflect.DeepEqual(v, w) }) >= 0 {
			out = append(out, iacProblem{at + " repeats a value.", "List each value once."})
			continue
		}
		fit(v, at)
	}
	return out
}

func sortedNames(siblings map[string]iacSubject) []string {
	names := make([]string, 0, len(siblings))
	for name := range siblings {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// iacValueProblemsOf returns why v is not a value of t. at names the value in the messages. update
// is true for the update example: a field is required there when the Update request requires it,
// and in any other value when the Create request requires it. A
// type that the API holds in another shape than the model (a wrapper, a projection, a keyed map)
// is not checked: its JSON shape is not the one of the model. p tells which fields of an object the
// policy skips: the model no longer has them, and a key that names one is valid.
func iacValueProblemsOf(p Policy, t *Type, v any, at string, update bool) []string {
	if t == nil || len(t.Wrappers) != 0 || t.Projected != nil || t.Keyed != nil || t.RequestWrapper != nil {
		return nil
	}
	if iacOtherWireShape(t, update) {
		return nil
	}
	if v == nil {
		return []string{at + " is null. A null is not a value."}
	}
	switch t.Kind {
	case String:
		return iacStringProblems(t, v, at)
	case Enum:
		return iacEnumProblems(t, v, at)
	case Bool:
		if _, ok := v.(bool); !ok {
			return []string{fmt.Sprintf("%s is %s, want a bool.", at, jsonKind(v))}
		}
	case Number, Integer:
		return iacNumberProblems(t, v, at)
	case List, Set:
		return iacListProblems(p, t, v, at, update)
	case Map:
		return iacMapProblems(p, t, v, at, update)
	case Object, OneOf:
		return iacObjectProblems(p, t, v, at, update)
	}
	return nil
}

// iacOtherWireShape reports whether the request holds a collection as a map where the model has a
// list or a set, or the other way round (a keyed collection). The example is in the wire shape.
func iacOtherWireShape(t *Type, update bool) bool {
	if t.Kind != List && t.Kind != Set && t.Kind != Map {
		return false
	}
	wire := t.WireKind
	switch {
	case update && t.UpdateWireKind != "":
		wire = t.UpdateWireKind
	case !update && t.CreateWireKind != "":
		wire = t.CreateWireKind
	}
	return wire != "" && (wire == Map) != (t.Kind == Map)
}

func iacStringProblems(t *Type, v any, at string) []string {
	s, ok := v.(string)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want a string.", at, jsonKind(v))}
	}
	var out []string
	if t.DigitString != "" {
		out = append(out, iacDigitStringProblems(t, s, at)...)
	}
	n := int64(utf8.RuneCountInString(s))
	if t.MinLength != nil && n < *t.MinLength {
		out = append(out, fmt.Sprintf("%s has %d characters, the minimum is %d.", at, n, *t.MinLength))
	}
	if t.MaxLength != nil && n > *t.MaxLength {
		out = append(out, fmt.Sprintf("%s has %d characters, the maximum is %d.", at, n, *t.MaxLength))
	}
	if t.Pattern != "" {
		if re, err := regexp.Compile(t.Pattern); err == nil && !re.MatchString(s) {
			out = append(out, fmt.Sprintf("%s does not match the pattern %s.", at, t.Pattern))
		}
	}
	return append(out, iacFormatProblems(t.Format, s, at)...)
}

// iacDigitStringProblems checks a 64-bit number that the API writes as a string of digits. The
// pattern may be absent (an existing resource), so the range is checked here too.
func iacDigitStringProblems(t *Type, s, at string) []string {
	n, ok := integerOf(s, true)
	if !ok {
		if t.Pattern == "" {
			return []string{fmt.Sprintf("%s is not a number written as digits.", at)}
		}
		return nil // the pattern reports it
	}
	if r := integerRanges[t.DigitString]; n.Cmp(r[0]) < 0 || n.Cmp(r[1]) > 0 {
		return []string{fmt.Sprintf("%s is %s, which is out of range for %s (%s to %s).", at, n, t.DigitString, r[0], r[1])}
	}
	return nil
}

// iacFormatProblems checks the string formats that have one exact meaning. Another format is not checked.
func iacFormatProblems(format, s, at string) []string {
	switch format {
	case "date-time":
		if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
			return []string{fmt.Sprintf("%s is not an RFC 3339 time, for example \"2026-01-02T03:04:05Z\".", at)}
		}
	case "date":
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return []string{fmt.Sprintf("%s is not a date, for example \"2026-01-02\".", at)}
		}
	case "byte":
		if _, err := base64.StdEncoding.DecodeString(s); err != nil {
			return []string{fmt.Sprintf("%s is not base64 text.", at)}
		}
	}
	return nil
}

func iacEnumProblems(t *Type, v any, at string) []string {
	s, ok := v.(string)
	switch {
	case !ok:
		return []string{fmt.Sprintf("%s is %s, want an enum value.", at, jsonKind(v))}
	case s == t.EnumZero:
		return []string{fmt.Sprintf("%s is the zero value %s, which means unset. Use one of: %s.", at, s, strings.Join(t.Values, ", "))}
	case !slices.Contains(t.Values, s):
		return []string{fmt.Sprintf("%s is %q, which is not a value of the enum. Use one of: %s.", at, s, strings.Join(t.Values, ", "))}
	}
	return nil
}

func iacNumberProblems(t *Type, v any, at string) []string {
	if t.Kind == Integer {
		return iacIntegerProblems(t, v, at)
	}
	f, ok := numberOf(v)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want a number.", at, jsonKind(v))}
	}
	if t.Format == "float" && math.Abs(f) > math.MaxFloat32 {
		return []string{fmt.Sprintf("%s is %v, which is out of range for float.", at, f)}
	}
	return iacLimitProblems(t, f, at)
}

// iacIntegerProblems checks an integer example. It keeps the exact value, so a 64-bit number is
// not rounded, and it checks the range of the format (int32, uint32, int64, uint64).
func iacIntegerProblems(t *Type, v any, at string) []string {
	n, ok := integerOf(v, t.WireString)
	if !ok {
		if f, isNumber := numberOf(v); isNumber {
			return []string{fmt.Sprintf("%s is %v, want an integer.", at, f)}
		}
		return []string{fmt.Sprintf("%s is %s, want an integer.", at, jsonKind(v))}
	}
	var out []string
	if r, known := integerRanges[t.Format]; known && (n.Cmp(r[0]) < 0 || n.Cmp(r[1]) > 0) {
		out = append(out, fmt.Sprintf("%s is %s, which is out of range for %s (%s to %s).", at, n, t.Format, r[0], r[1]))
	}
	f, _ := new(big.Float).SetInt(n).Float64()
	return append(out, iacLimitProblems(t, f, at)...)
}

func iacLimitProblems(t *Type, f float64, at string) []string {
	var out []string
	if t.Minimum != nil && f < *t.Minimum {
		out = append(out, fmt.Sprintf("%s is %v, the minimum is %v.", at, f, *t.Minimum))
	}
	if t.Maximum != nil && f > *t.Maximum {
		out = append(out, fmt.Sprintf("%s is %v, the maximum is %v.", at, f, *t.Maximum))
	}
	return out
}

var (
	wireInteger   = regexp.MustCompile(`^-?[0-9]+$`)
	integerRanges = map[string][2]*big.Int{
		"int32":  {big.NewInt(math.MinInt32), big.NewInt(math.MaxInt32)},
		"uint32": {big.NewInt(0), big.NewInt(math.MaxUint32)},
		"int64":  {big.NewInt(math.MinInt64), big.NewInt(math.MaxInt64)},
		"uint64": {big.NewInt(0), new(big.Int).SetUint64(math.MaxUint64)},
	}
)

// integerOf returns the exact value of a JSON integer. A 64-bit number can be a string of digits,
// when wireString is true. A number with a fraction is not an integer.
func integerOf(v any, wireString bool) (*big.Int, bool) {
	switch n := v.(type) {
	case int:
		return big.NewInt(int64(n)), true
	case int64:
		return big.NewInt(n), true
	case uint64:
		return new(big.Int).SetUint64(n), true
	case float64:
		if n != math.Trunc(n) || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, false
		}
		i, _ := new(big.Float).SetFloat64(n).Int(nil)
		return i, true
	case string:
		if !wireString || !wireInteger.MatchString(n) {
			return nil, false
		}
		return new(big.Int).SetString(n, 10)
	}
	return nil, false
}

func iacListProblems(p Policy, t *Type, v any, at string, update bool) []string {
	items, ok := v.([]any)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want a list.", at, jsonKind(v))}
	}
	var out []string
	if t.MinItems != nil && int64(len(items)) < *t.MinItems {
		out = append(out, fmt.Sprintf("%s has %d items, the minimum is %d.", at, len(items), *t.MinItems))
	}
	if t.MaxItems != nil && int64(len(items)) > *t.MaxItems {
		out = append(out, fmt.Sprintf("%s has %d items, the maximum is %d.", at, len(items), *t.MaxItems))
	}
	for i, item := range items {
		out = append(out, iacValueProblemsOf(p, t.Elem, item, fmt.Sprintf("%s[%d]", at, i), update)...)
		if t.Kind == Set && slices.ContainsFunc(items[:i], func(earlier any) bool { return reflect.DeepEqual(earlier, item) }) {
			out = append(out, fmt.Sprintf("%s[%d] repeats an earlier item, but the items of a set are unique.", at, i))
		}
	}
	return out
}

func iacMapProblems(p Policy, t *Type, v any, at string, update bool) []string {
	entries, ok := v.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want an object that maps keys to values.", at, jsonKind(v))}
	}
	var out []string
	if t.MinItems != nil && int64(len(entries)) < *t.MinItems {
		out = append(out, fmt.Sprintf("%s has %d entries, the minimum is %d.", at, len(entries), *t.MinItems))
	}
	if t.MaxItems != nil && int64(len(entries)) > *t.MaxItems {
		out = append(out, fmt.Sprintf("%s has %d entries, the maximum is %d.", at, len(entries), *t.MaxItems))
	}
	for _, key := range sortedKeys(entries) {
		out = append(out, iacValueProblemsOf(p, t.Elem, entries[key], at+"."+key, update)...)
	}
	return out
}

func iacObjectProblems(p Policy, t *Type, v any, at string, update bool) []string {
	object, ok := v.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want an object.", at, jsonKind(v))}
	}
	var out []string
	// A request can hold a field under another name (requestAs, a request wrapper). The model does
	// not tell which key of the example that is, so such an object gets no key check.
	renamed := slices.ContainsFunc(t.Fields, func(f *Field) bool { return f.RequestPath != nil })
	for _, key := range sortedKeys(object) {
		f := fieldNamed(t.Fields, key)
		if f == nil && renamed {
			continue
		}
		if f == nil && p.skips(t.Schema, key) {
			continue // a field of the contract that the resource does not show
		}
		if f == nil {
			names := make([]string, 0, len(t.Fields))
			for _, f := range t.Fields {
				names = append(names, f.Name)
			}
			out = append(out, fmt.Sprintf("%s has the key %q, which is not a field. The fields are: %s.", at, key, strings.Join(names, ", ")))
			continue
		}
		if f.Attrs.ReadOnly {
			out = append(out, fmt.Sprintf("%s.%s is read only: the server sets it.", at, key))
			continue
		}
		if attrs := iacRequestAttrs(f, update); attrs == nil {
			out = append(out, fmt.Sprintf("%s.%s is not in the %s request, so the example cannot set it.", at, key, iacOpName(update)))
			continue
		}
		out = append(out, iacValueProblemsOf(p, f.Type, object[key], at+"."+key, update)...)
	}
	for _, f := range t.Fields {
		attrs := iacRequestAttrs(f, update)
		if f.RequestPath != nil {
			continue
		}
		if _, set := object[f.Name]; !set && attrs != nil && attrs.Required && t.Kind == Object && !slices.Contains(armNames(t.Groups, false), f.Name) {
			out = append(out, fmt.Sprintf("%s does not set the required field %q.", at, f.Name))
		}
	}
	return append(out, iacArmProblems(t, object, at, update)...)
}

// iacRequestAttrs returns the attributes of a nested field in the Update request (update) or in the
// Create request. nil means that the request does not have the field.
func iacRequestAttrs(f *Field, update bool) *Attrs {
	if update {
		return f.Update
	}
	return f.Create
}

func iacOpName(update bool) string {
	if update {
		return "Update"
	}
	return "Create"
}

// iacArmProblems checks that an example sets one arm of each oneOf group, not several. A group
// that can have no arm follows the rule of the request that the example is for.
func iacArmProblems(t *Type, object map[string]any, at string, update bool) []string {
	groups := t.Groups
	if t.Kind == OneOf {
		g := OneOfGroup{AllowNone: t.AllowNone, UpdateRule: t.UpdateRule, UpdateAllowNone: t.UpdateAllowNone}
		for _, f := range t.Fields {
			g.Arms = append(g.Arms, f.Name)
		}
		groups = []OneOfGroup{g}
	}
	var out []string
	for _, g := range groups {
		var set []string
		for _, arm := range g.Arms {
			if _, ok := object[arm]; ok {
				set = append(set, arm)
			}
		}
		allowNone := g.AllowNone
		if update && g.UpdateRule {
			allowNone = g.UpdateAllowNone
		}
		switch {
		case len(set) > 1:
			out = append(out, fmt.Sprintf("%s sets %s, but at most one of %s can be set.", at, strings.Join(set, " and "), strings.Join(g.Arms, ", ")))
		case len(set) == 0 && !allowNone:
			out = append(out, fmt.Sprintf("%s sets none of %s, but one must be set.", at, strings.Join(g.Arms, ", ")))
		}
	}
	return out
}

func numberOf(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func jsonKind(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case bool:
		return "a bool"
	case []any:
		return "a list"
	case map[string]any:
		return "an object"
	case nil:
		return "null"
	}
	return "a number"
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
