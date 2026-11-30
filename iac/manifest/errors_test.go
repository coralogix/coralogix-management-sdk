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
	"maps"
	"slices"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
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
		{"secret on a bool", CodeFactKind, func(m *Manifest) {
			entry(m, "rules[].enabled").Absent, entry(m, "rules[].enabled").Secret = "", &Secret{StandIn: StandInVariable}
		}},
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

// An integer field takes a whole number as default and as filter value, with every digit.
func TestValidateRequiresAWholeNumberForAnInteger(t *testing.T) {
	integer := &model.Type{Kind: model.Integer}
	item := &model.Type{Kind: model.Object, Fields: []*model.Field{{Name: "level", Type: integer}}}
	r := &model.Resource{
		Name: "Counter",
		Fields: []*model.ResourceField{
			{Name: "count", Type: integer},
			{Name: "levels", Type: &model.Type{Kind: model.List, Elem: item}},
		},
	}
	build := func(edit func(count, level *Field)) issue.Report {
		m := &Manifest{
			FormatVersion: FormatVersion,
			Component:     "Counter",
			Target:        Target{Type: TargetResource, Name: "counter"},
			Fields: []Field{
				{Path: "count", Target: "count", Number: NumberInt},
				{Path: "levels", Target: "levels", Collection: CollectionList},
				{Path: "levels[].level", Target: "levels[].level", Number: NumberInt},
			},
		}
		edit(entry(m, "count"), entry(m, "levels[].level"))
		return Validate(m, r)
	}
	cases := []struct {
		name    string
		edit    func(count, level *Field)
		allowed bool
	}{
		{"whole default", func(c, _ *Field) { c.Default = []byte(`2`) }, true},
		{"whole default with a zero fraction", func(c, _ *Field) { c.Default = []byte(`2.0`) }, true},
		{"default above 2^53", func(c, _ *Field) { c.Default = []byte(`9007199254740993`) }, true},
		{"fractional default", func(c, _ *Field) { c.Default = []byte(`1.5`) }, false},
		{"quoted whole default", func(c, _ *Field) { c.Quoted, c.Default = true, []byte(`"50"`) }, true},
		{"quoted fractional default", func(c, _ *Field) { c.Quoted, c.Default = true, []byte(`"1.5"`) }, false},
		{"quoted default that is a fraction", func(c, _ *Field) { c.Quoted, c.Default = true, []byte(`"1/2"`) }, false},
		{"whole filter value", func(_, l *Field) {
			*l = Field{Path: l.Path, Omit: OmitFilter, DropItemWhen: []byte(`3`)}
		}, true},
		{"fractional filter value", func(_, l *Field) {
			*l = Field{Path: l.Path, Omit: OmitFilter, DropItemWhen: []byte(`3.5`)}
		}, false},
	}
	for _, c := range cases {
		report := build(c.edit)
		if c.allowed && len(report) != 0 {
			t.Errorf("%s: %s", c.name, report.Error())
		}
		if !c.allowed && len(report) == 0 {
			t.Errorf("%s: no problem reported", c.name)
		}
	}
}

// A map of objects that a collection: set line shows as a set is still a map in the API JSON.
func TestWalkFollowsTheWireKind(t *testing.T) {
	object := &model.Type{Kind: model.Object, WireKind: model.Object, Fields: []*model.Field{{Name: "enabled", Type: &model.Type{Kind: model.Bool}}}}
	items := &model.Type{Kind: model.Set, WireKind: model.Map, Elem: object}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{{Name: "items", Type: items}}}
	var got []string
	for _, n := range walkResource(r) {
		got = append(got, n.path)
	}
	if want := []string{"items", "items{}.enabled"}; !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
	m := &Manifest{
		FormatVersion: FormatVersion,
		Component:     "Thing",
		Target:        Target{Type: TargetResource, Name: "thing"},
		Fields: []Field{
			{Path: "items", Target: "items", Collection: CollectionSet},
			{Path: "items{}.enabled", Target: "items[].enabled"},
		},
	}
	wantCode(t, Validate(m, r), CodeFactKind)
	m.Fields = []Field{{Path: "items", Omit: OmitSkipped}}
	if report := Validate(m, r); len(report) != 0 {
		t.Fatalf("an omitted map covers its values: %s", report.Error())
	}
	m.Fields = append(m.Fields, Field{Path: "items[].enabled", Omit: OmitSkipped})
	wantCode(t, Validate(m, r), CodePathUnknown)
}

// A filter compares the API JSON. A 64-bit integer is a string of digits there.
func TestValidateFilterValueOfAnIntegerThatTheAPISendsAsAString(t *testing.T) {
	wire := &model.Type{Kind: model.Integer, WireString: true}
	plain := &model.Type{Kind: model.Integer}
	for _, c := range []struct {
		name    string
		typ     *model.Type
		value   string
		allowed bool
	}{
		{"wire string with a string", wire, `"50"`, true},
		{"wire string with a number", wire, `50`, false},
		{"wire string with text", wire, `"fifty"`, false},
		{"wire string with a fraction", wire, `"1.5"`, false},
		{"plain integer with a number", plain, `50`, true},
		{"plain integer with a string", plain, `"50"`, false},
	} {
		item := &model.Type{Kind: model.Object, Fields: []*model.Field{{Name: "level", Type: c.typ}}}
		r := &model.Resource{Name: "Counter", Fields: []*model.ResourceField{{Name: "levels", Type: &model.Type{Kind: model.List, Elem: item}}}}
		m := &Manifest{
			FormatVersion: FormatVersion,
			Component:     "Counter",
			Target:        Target{Type: TargetResource, Name: "counter"},
			Fields: []Field{
				{Path: "levels", Target: "levels", Collection: CollectionList},
				{Path: "levels[].level", Omit: OmitFilter, DropItemWhen: []byte(c.value)},
			},
		}
		report := Validate(m, r)
		if c.allowed && len(report) != 0 {
			t.Errorf("%s: %s", c.name, report.Error())
		}
		if !c.allowed {
			wantCode(t, report, CodeFilterFieldInvalid)
		}
	}
}

// A wrapper object around each element of a collection is part of the path of the fields in it.
func TestWalkPutsElementWrappersInThePath(t *testing.T) {
	item := &model.Type{
		Kind:     model.Object,
		Wrappers: []model.Wrapper{{Field: "value"}},
		Fields:   []*model.Field{{Name: "enabled", Type: &model.Type{Kind: model.Bool}}},
	}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{
		{Name: "items", Type: &model.Type{Kind: model.List, Elem: item}},
		{Name: "byName", Type: &model.Type{Kind: model.Map, Elem: item}},
	}}
	var got []string
	for _, n := range walkResource(r) {
		got = append(got, n.path)
	}
	want := []string{"items", "items[].value.enabled", "byName", "byName{}.value.enabled"}
	if !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

// A list of values that the API wraps one by one cannot be shown yet: the path to each value goes
// through the wrapper.
func TestValidateRefusesAListOfWrappedValues(t *testing.T) {
	elem := &model.Type{Kind: model.String, Wrappers: []model.Wrapper{{Field: "value"}}}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{{Name: "tags", Type: &model.Type{Kind: model.List, Elem: elem}}}}
	m := &Manifest{
		FormatVersion: FormatVersion,
		Component:     "Thing",
		Target:        Target{Type: TargetResource, Name: "thing"},
		Fields:        []Field{{Path: "tags", Target: "tags", Collection: CollectionList}},
	}
	wantCode(t, Validate(m, r), CodeFactKind)
	m.Fields = []Field{{Path: "tags", Omit: OmitSkipped}}
	if report := Validate(m, r); len(report) != 0 {
		t.Fatal(report.Error())
	}
}

// The default of a list, set, or map is checked element by element, in the shape of the target.
func TestValidateChecksTheElementsOfACollectionDefault(t *testing.T) {
	integer := &model.Type{Kind: model.Integer}
	object := &model.Type{Kind: model.Object}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{
		{Name: "counts", Type: &model.Type{Kind: model.List, Elem: integer}},
		{Name: "byName", Type: &model.Type{Kind: model.Map, Elem: integer}},
		{Name: "objects", Type: &model.Type{Kind: model.Set, Elem: object}},
	}}
	cases := []struct {
		name    string
		field   Field
		allowed bool
	}{
		{"whole integers", Field{Path: "counts", Collection: CollectionList, Default: []byte(`[1, 2]`)}, true},
		{"empty list", Field{Path: "counts", Collection: CollectionList, Default: []byte(`[]`)}, true},
		{"null", Field{Path: "counts", Collection: CollectionList, Default: []byte(`null`)}, true},
		{"text in a list", Field{Path: "counts", Collection: CollectionList, Default: []byte(`["not a number", 1.5]`)}, false},
		{"fraction in a list", Field{Path: "counts", Collection: CollectionList, Default: []byte(`[1, 1.5]`)}, false},
		{"null element", Field{Path: "counts", Collection: CollectionList, Default: []byte(`[null]`)}, false},
		{"object for a list", Field{Path: "counts", Collection: CollectionList, Default: []byte(`{}`)}, false},
		{"quoted whole numbers", Field{Path: "counts", Collection: CollectionList, Number: NumberInt, Quoted: true, Default: []byte(`["1", "2"]`)}, true},
		{"unquoted in a quoted list", Field{Path: "counts", Collection: CollectionList, Number: NumberInt, Quoted: true, Default: []byte(`[1]`)}, false},
		{"map values", Field{Path: "byName", Default: []byte(`{"a": 1}`)}, true},
		{"map value of another kind", Field{Path: "byName", Default: []byte(`{"a": "x"}`)}, false},
		{"set of objects", Field{Path: "objects", Collection: CollectionSet, Default: []byte(`[{}]`)}, true},
		{"set element that is no object", Field{Path: "objects", Collection: CollectionSet, Default: []byte(`[1]`)}, false},
	}
	for _, c := range cases {
		f := c.field
		f.Target = f.Path
		if f.Path == "counts" || f.Path == "byName" {
			f.Number = NumberInt
		}
		if c.field.Number == "" && f.Path != "objects" {
			f.Quoted = false
		}
		m := &Manifest{
			FormatVersion: FormatVersion,
			Component:     "Thing",
			Target:        Target{Type: TargetResource, Name: "thing"},
			Fields: []Field{
				{Path: "counts", Target: "counts", Collection: CollectionList, Number: NumberInt},
				{Path: "byName", Target: "by_name", Number: NumberInt},
				{Path: "objects", Target: "objects", Collection: CollectionSet},
			},
		}
		*entry(m, f.Path) = f
		report := Validate(m, r)
		if c.allowed && len(report) != 0 {
			t.Errorf("%s: %s", c.name, report.Error())
		}
		if !c.allowed {
			wantCode(t, report, CodeDefaultKindIncorrect)
		}
	}
}

// A collection of collections has no path in format version 1, so it cannot be shown.
func TestValidateRefusesACollectionOfCollections(t *testing.T) {
	object := &model.Type{Kind: model.Object, Fields: []*model.Field{{Name: "enabled", Type: &model.Type{Kind: model.Bool}}}}
	inner := &model.Type{Kind: model.List, Elem: object}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{{Name: "items", Type: &model.Type{Kind: model.Map, Elem: inner}}}}
	m := &Manifest{
		FormatVersion: FormatVersion,
		Component:     "Thing",
		Target:        Target{Type: TargetResource, Name: "thing"},
		Fields:        []Field{{Path: "items", Target: "items"}},
	}
	wantCode(t, Validate(m, r), CodeFactKind)
	m.Fields = []Field{{Path: "items", Omit: OmitSkipped}}
	if report := Validate(m, r); len(report) != 0 {
		t.Fatalf("an omitted field covers what is below it: %s", report.Error())
	}
}

// The format cannot check the properties of an object default, so it accepts only {}.
func TestValidateAcceptsOnlyAnEmptyObjectDefault(t *testing.T) {
	cases := []struct {
		path    string
		value   string
		allowed bool
	}{
		{"rules", `[{"enabled": true}]`, false},
		{"rules", `[{"enabled": "not a bool"}]`, false},
		{"rules", `[{}]`, true},
		{"rules", `[]`, true},
		{"rules", `[1]`, false},
	}
	for _, c := range cases {
		m := readGolden(t, goldens[0])
		e := entry(m, c.path)
		e.Absent, e.Default = "", []byte(c.value)
		report := Validate(m, loadResource(t))
		if c.allowed && len(report) != 0 {
			t.Errorf("%s: %s", c.value, report.Error())
		}
		if !c.allowed {
			if len(report) == 0 {
				t.Errorf("%s: no problem reported", c.value)
				continue
			}
			if got := report[0].Code; got != CodeDefaultUnsupported && got != CodeDefaultKindIncorrect {
				t.Errorf("%s: code = %s", c.value, got)
			}
		}
	}
	// An object field has the same rule.
	object := &model.Type{Kind: model.Object, Fields: []*model.Field{{Name: "enabled", Type: &model.Type{Kind: model.Bool}}}}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{{Name: "limits", Type: object}}}
	m := &Manifest{
		FormatVersion: FormatVersion,
		Component:     "Thing",
		Target:        Target{Type: TargetResource, Name: "thing"},
		Fields: []Field{
			{Path: "limits", Target: "limits", Default: []byte(`{"enabled": true}`)},
			{Path: "limits.enabled", Target: "limits.enabled"},
		},
	}
	wantCode(t, Validate(m, r), CodeDefaultUnsupported)
	entry(m, "limits").Default = []byte(`{}`)
	if report := Validate(m, r); len(report) != 0 {
		t.Fatal(report.Error())
	}
}

// A default on a oneOf arm would select the arm, as absent "zero" would.
func TestValidateRefusesADefaultOnAnArm(t *testing.T) {
	boolType := &model.Type{Kind: model.Bool}
	nested := &model.Type{Kind: model.OneOf, Fields: []*model.Field{{Name: "left", Type: boolType}, {Name: "right", Type: boolType}}}
	r := &model.Resource{
		Name:   "Choice",
		Groups: []model.OneOfGroup{{Arms: []string{"top", "other"}}},
		Fields: []*model.ResourceField{
			{Name: "top", Type: boolType},
			{Name: "other", Type: boolType},
			{Name: "nested", Type: nested},
		},
	}
	build := func(def string) *Manifest {
		fields := []Field{
			{Path: "top", Target: "top"},
			{Path: "other", Target: "other"},
			{Path: "nested", Target: "nested"},
			{Path: "nested.left", Target: "nested.left"},
			{Path: "nested.right", Target: "nested.right"},
		}
		if def != "" {
			for i := range fields {
				if fields[i].Path != "nested" {
					fields[i].Default = []byte(def)
				}
			}
		}
		return &Manifest{FormatVersion: FormatVersion, Component: "Choice", Target: Target{Type: TargetResource, Name: "choice"}, Fields: fields}
	}
	if report := Validate(build(""), r); len(report) != 0 {
		t.Fatal(report.Error())
	}
	if report := Validate(build("null"), r); len(report) != 0 {
		t.Fatalf("a null default selects nothing: %s", report.Error())
	}
	report := Validate(build("false"), r)
	wantCode(t, report, CodeDefaultOnArm)
	if got := len(report); got != 4 {
		t.Errorf("report has %d problems, want one for each of the four arms:\n%s", got, report.Error())
	}
}

// Two target paths cannot both hold a value when one is below a single value, or below a
// container of another shape.
func TestValidateRefusesTargetPathsThatCannotNest(t *testing.T) {
	cases := []struct {
		name    string
		edit    func(*Manifest)
		allowed bool
	}{
		{"golden", func(*Manifest) {}, true},
		{"below a string", func(m *Manifest) { entry(m, "rules[].enabled").Target = "rules[].entity_type.child" }, false},
		{"below an enum", func(m *Manifest) { entry(m, "rules[].enabled").Target = "rules[].allocation_type.child" }, false},
		{"below a set as an object", func(m *Manifest) { entry(m, "rules[].enabled").Target = "rules.enabled" }, false},
		{"below a set as a map", func(m *Manifest) { entry(m, "rules[].enabled").Target = "rules{}.enabled" }, false},
		{"shared place that is an array and a map", func(m *Manifest) {
			entry(m, "rules[].enabled").Target = "other[].enabled"
			entry(m, "rules[].entityType").Target = "other{}.entity_type"
		}, false},
		{"shared place that is an object and an array", func(m *Manifest) {
			entry(m, "rules[].enabled").Target = "other.enabled"
			entry(m, "rules[].entityType").Target = "other[].entity_type"
		}, false},
		{"shared place that is an object twice", func(m *Manifest) {
			entry(m, "rules[].enabled").Target = "other.enabled"
			entry(m, "rules[].entityType").Target = "other.entity_type"
		}, true},
		{"another item of the set", func(m *Manifest) { entry(m, "rules[].enabled").Target = "rules[].extra.enabled" }, true},
		{"a secret reference below a string", func(m *Manifest) {
			entry(m, "rules[].entityType").Secret = &Secret{StandIn: StandInSecretRef, Target: "rules[].entity_type.ref"}
		}, false},
	}
	for _, c := range cases {
		m := readGolden(t, goldens[0])
		c.edit(m)
		report := Validate(m, loadResource(t))
		if c.allowed && len(report) != 0 {
			t.Errorf("%s: %s", c.name, report.Error())
		}
		if !c.allowed {
			wantCode(t, report, CodeTargetPathConflict)
		}
	}
	// An object holds a field below it.
	object := &model.Type{Kind: model.Object, Fields: []*model.Field{{Name: "enabled", Type: &model.Type{Kind: model.Bool}}}}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{{Name: "limits", Type: object}}}
	m := &Manifest{
		FormatVersion: FormatVersion,
		Component:     "Thing",
		Target:        Target{Type: TargetResource, Name: "thing"},
		Fields: []Field{
			{Path: "limits", Target: "limits"},
			{Path: "limits.enabled", Target: "limits.enabled"},
		},
	}
	if report := Validate(m, r); len(report) != 0 {
		t.Fatal(report.Error())
	}
	entry(m, "limits.enabled").Target = "limits[].enabled"
	wantCode(t, Validate(m, r), CodeTargetPathConflict)
}

// The renderer writes a default, and compares a filter value. Both must fit the enum: a default is
// a spelling that the entry produces, and a filter value is an API value.
func TestValidateChecksEnumDefaultsFiltersAndZero(t *testing.T) {
	kind := &model.Type{Kind: model.Enum, Values: []string{"KIND_A", "KIND_B"}, EnumZero: "KIND_UNSPECIFIED"}
	item := &model.Type{Kind: model.Object, Fields: []*model.Field{{Name: "kind", Type: kind}}}
	r := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{
		{Name: "kind", Type: kind},
		{Name: "kinds", Type: &model.Type{Kind: model.List, Elem: kind}},
		{Name: "byName", Type: &model.Type{Kind: model.Map, Elem: kind}},
		{Name: "items", Type: &model.Type{Kind: model.List, Elem: item}},
	}}
	spellings := map[string]*string{"KIND_UNSPECIFIED": str("a"), "KIND_A": str("a"), "KIND_B": str("b")}
	cases := []struct {
		name  string
		field Field
		code  string // empty: allowed
	}{
		{"default is a spelling", Field{Path: "kind", Default: []byte(`"b"`)}, ""},
		{"default is no spelling", Field{Path: "kind", Default: []byte(`"c"`)}, CodeDefaultEnumUnknown},
		{"default is an API value", Field{Path: "kind", Default: []byte(`"KIND_A"`)}, CodeDefaultEnumUnknown},
		{"default is null", Field{Path: "kind", Default: []byte(`null`)}, ""},
		{"list default is spellings", Field{Path: "kinds", Collection: CollectionList, Default: []byte(`["a", "b"]`)}, ""},
		{"list default has no spelling", Field{Path: "kinds", Collection: CollectionList, Default: []byte(`["a", "c"]`)}, CodeDefaultEnumUnknown},
		{"map default has no spelling", Field{Path: "byName", Default: []byte(`{"x": "c"}`)}, CodeDefaultEnumUnknown},
		{"null spelling is no default", Field{Path: "kind", Default: []byte(`"b"`)}, CodeDefaultEnumUnknown},
		{"absent zero with a mapped zero", Field{Path: "kind", Absent: AbsentZero}, ""},
		{"absent zero with a null zero", Field{Path: "kind", Absent: AbsentZero}, CodeEnumZeroUnmapped},
	}
	for _, c := range cases {
		own := maps.Clone(spellings)
		switch c.name {
		case "null spelling is no default":
			own["KIND_B"] = nil
		case "absent zero with a null zero":
			own["KIND_UNSPECIFIED"] = nil
		}
		f := c.field
		f.Target, f.Enum = f.Path, own
		m := &Manifest{
			FormatVersion: FormatVersion, Component: "Thing", Target: Target{Type: TargetResource, Name: "thing"},
			Fields: []Field{
				{Path: "kinds", Target: "kinds", Collection: CollectionList, Enum: own},
				{Path: "byName", Target: "by_name", Enum: own},
				{Path: "items", Target: "items", Collection: CollectionList},
				{Path: "items[].kind", Omit: OmitFilter, DropItemWhen: []byte(`"KIND_A"`)},
				{Path: "kind", Target: "kind", Enum: own},
			},
		}
		*entry(m, f.Path) = f
		report := Validate(m, r)
		if c.code == "" && len(report) != 0 {
			t.Errorf("%s: %s", c.name, report.Error())
		}
		if c.code != "" {
			wantCode(t, report, c.code)
		}
	}
	noZero := &model.Type{Kind: model.Enum, Values: []string{"KIND_A"}}
	rNoZero := &model.Resource{Name: "Thing", Fields: []*model.ResourceField{{Name: "kind", Type: noZero}}}
	m := &Manifest{FormatVersion: FormatVersion, Component: "Thing", Target: Target{Type: TargetResource, Name: "thing"},
		Fields: []Field{{Path: "kind", Target: "kind", Absent: AbsentZero, Enum: map[string]*string{"KIND_A": str("a")}}}}
	wantCode(t, Validate(m, rNoZero), CodeEnumZeroUnmapped)

	for _, c := range []struct {
		name    string
		value   string
		allowed bool
	}{
		{"API value", `"KIND_B"`, true},
		{"zero value", `"KIND_UNSPECIFIED"`, true},
		{"spelling", `"b"`, false},
		{"not a string", `1`, false},
	} {
		m := &Manifest{FormatVersion: FormatVersion, Component: "Thing", Target: Target{Type: TargetResource, Name: "thing"},
			Fields: []Field{
				{Path: "kind", Target: "kind", Enum: spellings},
				{Path: "kinds", Target: "kinds", Collection: CollectionList, Enum: spellings},
				{Path: "byName", Target: "by_name", Enum: spellings},
				{Path: "items", Target: "items", Collection: CollectionList},
				{Path: "items[].kind", Omit: OmitFilter, DropItemWhen: []byte(c.value)},
			}}
		report := Validate(m, r)
		if c.allowed && len(report) != 0 {
			t.Errorf("filter %s: %s", c.name, report.Error())
		}
		if !c.allowed {
			wantCode(t, report, CodeFilterFieldInvalid)
		}
	}
}

// The renderer must not write a credential that the manifest holds, or an empty one.
func TestCheckRefusesADefaultOrAbsentZeroOnASecret(t *testing.T) {
	for _, edit := range []func(*Field){
		func(f *Field) { f.Default = []byte(`"hunter2"`) },
		func(f *Field) { f.Absent = AbsentZero },
	} {
		m := readGolden(t, goldens[0])
		f := entry(m, "rules[].entityType")
		f.Absent, f.Default = "", nil
		f.Secret = &Secret{StandIn: StandInVariable}
		edit(f)
		wantCode(t, Check(m), CodeSecretInvalid)
	}
	m := readGolden(t, goldens[0])
	f := entry(m, "rules[].entityType")
	f.Secret = &Secret{StandIn: StandInVariable}
	if report := Check(m); len(report) != 0 {
		t.Errorf("a plain secret: %s", report.Error())
	}
}

// A spelling that is empty is no value of the target. null says "shown as absent".
func TestCheckRefusesAnEmptyEnumSpelling(t *testing.T) {
	m := readGolden(t, goldens[0])
	entry(m, "rules[].allocationType").Enum["ALLOCATION_TYPE_LOCKED_UNITS"] = str("")
	wantCode(t, Check(m), CodeFactInvalid)
}
