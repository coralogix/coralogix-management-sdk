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
	"slices"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

func str(s string) *string { return &s }

// entry returns a pointer to the entry with the path, in a fresh copy of the golden manifest.
func entry(m *Manifest, path string) *Field {
	for i := range m.Fields {
		if m.Fields[i].Path == path {
			return &m.Fields[i]
		}
	}
	panic("no entry " + path)
}

// Each case edits a good manifest into a bad one. Check finds the problems that need no model.
func TestCheckCodes(t *testing.T) {
	cases := []struct {
		code string
		edit func(*Manifest)
	}{
		{CodeVersionUnsupported, func(m *Manifest) { m.FormatVersion = 0 }},
		{CodeComponentMissing, func(m *Manifest) { m.Component = "" }},
		{CodeTargetInvalid, func(m *Manifest) { m.Target.Type = "kitchen" }},
		{CodeTargetInvalid, func(m *Manifest) { m.Target.Name = "" }},
		{CodeTargetInvalid, func(m *Manifest) { m.Target.Kind = "X" }},
		{CodePathInvalid, func(m *Manifest) { entry(m, "id").Path = "rules[]" }},
		{CodePathInvalid, func(m *Manifest) { entry(m, "id").Path = "a..b" }},
		{CodePathInvalid, func(m *Manifest) { entry(m, "id").Path = "" }},
		{CodePathDuplicate, func(m *Manifest) { entry(m, "id").Path = "rules" }},
		{CodeTargetPathInvalid, func(m *Manifest) { entry(m, "rules").Target = "rules[]" }},
		{CodeTargetPathDuplicate, func(m *Manifest) { entry(m, "rules[].enabled").Target = "rules[].entity_type" }},
		{CodeEntryForm, func(m *Manifest) { entry(m, "id").Omit = "" }},
		{CodeEntryForm, func(m *Manifest) { entry(m, "id").Target = "id" }},
		{CodeOmitUnknown, func(m *Manifest) { entry(m, "id").Omit = "hidden" }},
		{CodeFilterInvalid, func(m *Manifest) { entry(m, "rules[].cxManaged").DropItemWhen = nil }},
		{CodeFilterInvalid, func(m *Manifest) { entry(m, "rules[].cxManaged").Path = "cxManaged" }},
		{CodeFilterInvalid, func(m *Manifest) { entry(m, "rules[].cxManaged").DropItemWhen = []byte(`{"a":1}`) }},
		{CodeFilterInvalid, func(m *Manifest) { entry(m, "id").DropItemWhen = []byte(`true`) }},
		{CodeRefuseInvalid, func(m *Manifest) {
			*entry(m, "id") = Field{Path: "id", Refuse: &Refusal{Code: "bad code", Message: "m", Remedy: "r"}}
		}},
		{CodeRefuseInvalid, func(m *Manifest) {
			*entry(m, "id") = Field{Path: "id", Refuse: &Refusal{Code: "X", Message: "m"}}
		}},
		{CodeRefuseInvalid, func(m *Manifest) {
			*entry(m, "id") = Field{Path: "id", Refuse: &Refusal{Code: "X", When: "never", Message: "m", Remedy: "r"}}
		}},
		{CodeFactOnUnshown, func(m *Manifest) { entry(m, "id").Collection = CollectionList }},
		{CodeFactInvalid, func(m *Manifest) { entry(m, "rules").Collection = "bag" }},
		{CodeFactInvalid, func(m *Manifest) { entry(m, "rules").Absent = "null" }},
		{CodeFactInvalid, func(m *Manifest) { entry(m, "rules[].allocation").Number = "float16" }},
		{CodeFactInvalid, func(m *Manifest) { entry(m, "rules[].entityType").Equality = "toml" }},
		{CodeFactInvalid, func(m *Manifest) { entry(m, "rules[].entityType").Quoted = true }},
		{CodeFactInvalid, func(m *Manifest) {
			entry(m, "rules[].allocationType").EnumRefused = map[string]string{"ALLOCATION_TYPE_LOCKED_UNITS": "no"}
		}},
		{CodeDefaultAndAbsent, func(m *Manifest) { entry(m, "rules[].allocationType").Absent = AbsentZero }},
		{CodeSecretInvalid, func(m *Manifest) { entry(m, "rules[].entityType").Secret = &Secret{StandIn: "plain"} }},
		{CodeSecretInvalid, func(m *Manifest) { entry(m, "rules[].entityType").Secret = &Secret{StandIn: StandInSecretRef} }},
		{CodeSecretInvalid, func(m *Manifest) {
			entry(m, "rules[].entityType").Secret = &Secret{StandIn: StandInVariable, Target: "x"}
		}},
		{CodeSecretInvalid, func(m *Manifest) {
			entry(m, "rules[].entityType").Secret = &Secret{StandIn: StandInSecretRef, Target: "rules[].enabled"}
		}},
	}
	for _, c := range cases {
		m := readGolden(t, goldens[0])
		c.edit(m)
		wantCode(t, Check(m), c.code)
	}
}

// Each case edits a good manifest into one that is well formed and wrong for the model.
func TestValidateCodes(t *testing.T) {
	cases := []struct {
		name string
		code string
		edit func(*Manifest)
	}{
		{"component", CodeComponentMismatch, func(m *Manifest) { m.Component = "Other" }},
		{"unknown path", CodePathUnknown, func(m *Manifest) { entry(m, "id").Path = "ident" }},
		{"missing entry", CodeFieldMissing, func(m *Manifest) {
			m.Fields = slices.DeleteFunc(m.Fields, func(f Field) bool { return f.Path == "rules[].enabled" })
		}},
		{"entry below an omitted field", CodeEntryCovered, func(m *Manifest) {
			*entry(m, "rules") = Field{Path: "rules", Omit: OmitSkipped}
		}},
		{"collection on a scalar", CodeFactKind, func(m *Manifest) { entry(m, "rules[].enabled").Collection = CollectionList }},
		{"collection missing", CodeFactMissing, func(m *Manifest) { entry(m, "rules").Collection = "" }},
		{"number on a bool", CodeFactKind, func(m *Manifest) { entry(m, "rules[].enabled").Number = NumberInt }},
		{"number missing", CodeFactMissing, func(m *Manifest) {
			entry(m, "rules[].allocation").Number, entry(m, "rules[].allocation").Quoted = "", false
		}},
		{"int on a float", CodeFactKind, func(m *Manifest) { entry(m, "rules[].allocation").Number = NumberInt }},
		{"enum on a string", CodeFactKind, func(m *Manifest) {
			entry(m, "rules[].entityType").Enum = map[string]*string{"A": str("a")}
		}},
		{"enum missing", CodeFactMissing, func(m *Manifest) { entry(m, "rules[].allocationType").Enum = nil }},
		{"enum value not mapped", CodeEnumIncomplete, func(m *Manifest) {
			delete(entry(m, "rules[].allocationType").Enum, "ALLOCATION_TYPE_LOCKED_UNITS")
		}},
		{"enum value unknown", CodeEnumValueUnknown, func(m *Manifest) {
			entry(m, "rules[].allocationType").Enum["ALLOCATION_TYPE_NEW"] = str("new")
		}},
		{"equality on a bool", CodeFactKind, func(m *Manifest) { entry(m, "rules[].enabled").Equality = EqualityJSON }},
		{"secret on a bool", CodeFactKind, func(m *Manifest) { entry(m, "rules[].enabled").Secret = &Secret{StandIn: StandInVariable} }},
		{"default of another kind", CodeDefaultKindIncorrect, func(m *Manifest) { entry(m, "rules[].allocationType").Default = []byte(`true`) }},
		{"list default on a scalar", CodeDefaultKindIncorrect, func(m *Manifest) {
			entry(m, "rules[].enabled").Absent, entry(m, "rules[].enabled").Default = "", []byte(`[]`)
		}},
		{"filter value of another kind", CodeFilterFieldInvalid, func(m *Manifest) {
			entry(m, "rules[].cxManaged").DropItemWhen = []byte(`"yes"`)
		}},
		{"shown skipped field", CodePathUnknown, nil},
	}
	for _, c := range cases {
		for _, name := range goldens {
			skip := []string{}
			if c.edit == nil {
				skip = []string{"Rule.cxManaged"}
			}
			m := readGolden(t, name)
			if c.edit == nil {
				*entry(m, "rules[].cxManaged") = Field{Path: "rules[].cxManaged", Target: "rules[].cx_managed"}
			} else {
				c.edit(m)
			}
			report := Validate(m, loadResource(t, skip...))
			if len(report) == 0 {
				t.Errorf("%s (%s): no problem reported", c.name, name)
				continue
			}
			wantCode(t, report, c.code)
		}
	}
}

// A refused field needs no shape. The refusal can sit on an arm or on any field.
func TestValidateAcceptsRefusedAndOmittedSubtrees(t *testing.T) {
	m := readGolden(t, goldens[0])
	m.Fields = slices.DeleteFunc(m.Fields, func(f Field) bool { return len(f.Path) > 5 })
	*entry(m, "rules") = Field{Path: "rules", Refuse: &Refusal{Code: "UNSUPPORTED_RULES", Message: "The target cannot show rules.", Remedy: "Manage the rules through the API."}}
	if report := Validate(m, loadResource(t)); len(report) != 0 {
		t.Fatalf("a refused list covers its items: %s", report.Error())
	}
}

// A model with a wrapper object has the wrapper in the path.
func TestWalkPutsWrappersInThePath(t *testing.T) {
	typ := &model.Type{Kind: model.String, Wrappers: []model.Wrapper{{Field: "value"}}}
	r := &model.Resource{Name: "X", Fields: []*model.ResourceField{{Name: "query", Type: typ}}}
	var got []string
	for _, n := range walkResource(r) {
		got = append(got, n.path)
	}
	if want := []string{"query.value"}; !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func TestParsePath(t *testing.T) {
	good := []string{"id", "rules[].entityType", "labels{}.color", "a.b.c[].d{}.e"}
	for _, p := range good {
		segs, err := ParsePath(p)
		if err != nil {
			t.Errorf("ParsePath(%q): %v", p, err)
			continue
		}
		if got := FormatPath(segs); got != p {
			t.Errorf("FormatPath(ParsePath(%q)) = %q", p, got)
		}
	}
	for _, p := range []string{"", ".", "a.", "[]", "a[]", "a{}", "a b", "a[0]", "a[].[]"} {
		if _, err := ParsePath(p); err == nil {
			t.Errorf("ParsePath(%q) succeeded", p)
		}
	}
}

// The default of a number has the shape of the target: a quoted number has a quoted default.
func TestValidateChecksTheDefaultOfAQuotedNumber(t *testing.T) {
	r := loadResource(t)
	cases := []struct {
		golden  string
		value   string
		allowed bool
	}{
		{goldens[1], `"50"`, true},
		{goldens[1], `"0.5"`, true},
		{goldens[1], `50`, false},
		{goldens[1], `"fifty"`, false},
		{goldens[0], `50`, true},
		{goldens[0], `"50"`, false},
	}
	for _, c := range cases {
		m := readGolden(t, c.golden)
		e := entry(m, "rules[].allocation")
		e.Absent, e.Default = "", []byte(c.value)
		report := Validate(m, r)
		if c.allowed && len(report) != 0 {
			t.Errorf("%s default %s: %s", c.golden, c.value, report.Error())
		}
		if !c.allowed {
			wantCode(t, report, CodeDefaultKindIncorrect)
		}
	}
}

// A top-level oneOf arm has no zero value, as a nested arm has none.
func TestValidateRefusesAbsentZeroOnATopLevelArm(t *testing.T) {
	boolType := &model.Type{Kind: model.Bool}
	r := &model.Resource{
		Name:   "Choice",
		Groups: []model.OneOfGroup{{Arms: []string{"left", "right"}}},
		Fields: []*model.ResourceField{
			{Name: "enabled", Type: boolType},
			{Name: "left", Type: boolType},
			{Name: "right", Type: boolType},
		},
	}
	m := &Manifest{
		FormatVersion: FormatVersion,
		Component:     "Choice",
		Target:        Target{Type: TargetResource, Name: "choice"},
		Fields: []Field{
			{Path: "enabled", Target: "enabled", Absent: AbsentZero},
			{Path: "left", Target: "left"},
			{Path: "right", Target: "right"},
		},
	}
	if report := Validate(m, r); len(report) != 0 {
		t.Fatalf("a plain field takes absent zero: %s", report.Error())
	}
	entry(m, "left").Absent = AbsentZero
	entry(m, "right").Absent = AbsentZero
	report := Validate(m, r)
	wantCode(t, report, CodeAbsentZeroOnArm)
	if got := len(report); got != 2 {
		t.Errorf("report has %d problems, want one for each arm:\n%s", got, report.Error())
	}
}
