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
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// The widgets contract (testdata/widgets.yaml) is a collection resource with the shapes of the
// format version 2: a string that holds many names, an object with one id, the rules of one kind
// that the target shows on the widget, a list that a target shows as a map, and a flag that a
// request sends negated.
const (
	widgetsWrite = "WidgetsService_OverwriteKindAWidgets"
	widgetsGet   = "WidgetsService_ListWidgets"
)

var widgetGoldens = []string{"testdata/widgets.resource.json", "testdata/widgets.object.json"}

// widgetsPolicy is what the generator knows about the contract. full adds what only a generator
// has: the keyedBy line that a map target needs.
func widgetsPolicy(full bool) model.Policy {
	p := model.Policy{
		Existing:  true,
		Overwrite: true,
		GetQuery:  map[string]string{"kind": "WIDGET_KIND_A"},
		Operations: model.OperationIDs{
			Create: widgetsWrite, Get: widgetsGet, Update: widgetsWrite, Delete: widgetsWrite,
		},
		RequestWrappers: map[string]string{"Widget": "widget"},
		RequestNames:    map[string]string{"Widget.enabled": "disabled"},
		RequestNegated:  []string{"Widget.enabled"},
		Unwrap:          []string{"Retention"},
	}
	if full {
		p.KeyedBy = map[string]model.KeyedLine{"Rules.tags": {Key: "key"}}
	}
	return p
}

func buildWidgets(t *testing.T, p model.Policy) *model.Resource {
	t.Helper()
	raw, err := os.ReadFile("testdata/widgets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := model.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if report := model.ValidateWithPolicy(doc, "WidgetList", model.OperationIDs{}, p); len(report) != 0 {
		t.Fatalf("model: %v", report)
	}
	r, err := model.BuildWithPolicy(doc, "WidgetList", model.OperationIDs{}, p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// widgetManifest is the manifest of one target, as a generator writes it.
func widgetManifest(object bool) *Manifest {
	api := APIOf(widgetsPolicy(true))
	if !object {
		return &Manifest{FormatVersion: FormatVersion, Component: "WidgetList", API: api,
			Target: Target{Type: TargetResource, Name: "things_widgets"}, Fields: []Field{
				{Path: "widgets", Target: "widgets", Collection: CollectionList},
				{Path: "widgets[].id", Omit: OmitComputed},
				{Path: "widgets[].order", Omit: OmitComputed},
				{Path: "widgets[].name", Target: "widgets[].name"},
				{Path: "widgets[].description", Target: "widgets[].description"},
				{Path: "widgets[].enabled", Target: "widgets[].enabled"},
				{Path: "widgets[].matcher", Inline: true},
				{Path: "widgets[].matcher.names", Target: "widgets[].matchers", Collection: CollectionSet, JoinedBy: ","},
				{Path: "widgets[].retention.id", Target: "widgets[].retention_id"},
				{Path: "widgets[].aRules", Inline: true},
				{Path: "widgets[].aRules.values", Target: "widgets[].values", Collection: CollectionList},
				{Path: "widgets[].aRules.tags", Target: "widgets[].tags", KeyedBy: "key"},
				{Path: "widgets[].aRules.tags[].key", Omit: OmitKey},
				{Path: "widgets[].aRules.tags[].note", Target: "widgets[].tags{}.note"},
				{Path: "widgets[].bRules", Omit: OmitSkipped},
			}}
	}
	return &Manifest{FormatVersion: FormatVersion, Component: "WidgetList", API: api,
		Target: Target{Type: TargetObject, APIVersion: "things.example/v1", Kind: "Widgets"}, Fields: []Field{
			{Path: "widgets", Target: "widgets", Collection: CollectionList},
			{Path: "widgets[].id", Omit: OmitComputed},
			{Path: "widgets[].order", Omit: OmitComputed},
			{Path: "widgets[].name", Target: "widgets[].name"},
			{Path: "widgets[].description", Target: "widgets[].description"},
			{Path: "widgets[].enabled", Target: "widgets[].disabled", Negate: true},
			{Path: "widgets[].matcher", Target: "widgets[].matcher"},
			{Path: "widgets[].matcher.names", Target: "widgets[].matcher.names", Collection: CollectionList, JoinedBy: ","},
			{Path: "widgets[].retention.id", Target: "widgets[].retention.ref.id"},
			{Path: "widgets[].aRules", Inline: true},
			{Path: "widgets[].aRules.values", Target: "widgets[].values", Collection: CollectionList},
			{Path: "widgets[].aRules.tags", Target: "widgets[].tags", Collection: CollectionList},
			{Path: "widgets[].aRules.tags[].key", Target: "widgets[].tags[].key"},
			{Path: "widgets[].aRules.tags[].note", Target: "widgets[].tags[].note"},
			{Path: "widgets[].bRules", Omit: OmitSkipped},
		}}
}

// A file that Write made reads back, and writes back to the same bytes. The files are version 2.
// UPDATE_GOLDEN=1 rewrites them.
func TestWidgetGoldensRoundTrip(t *testing.T) {
	for i, name := range widgetGoldens {
		got, err := Write(widgetManifest(i == 1))
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(name, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s: Write differs from the file:\n%s\nwant:\n%s", name, got, want)
		}
		m := readGolden(t, name)
		if m.FormatVersion != 2 {
			t.Errorf("%s: formatVersion = %d, want 2", name, m.FormatVersion)
		}
		if again, _ := Write(m); string(again) != string(want) {
			t.Errorf("%s: Write(Read(file)) differs:\n%s", name, again)
		}
	}
}

// A generator sets FormatVersion 1. Write raises it for a manifest that needs 2, and keeps 1 for a
// manifest that does not.
func TestWriteStampsTheLowestVersion(t *testing.T) {
	data, err := Write(widgetManifest(false))
	if err != nil || !strings.Contains(string(data), `"formatVersion": 2`) {
		t.Fatalf("Write = %q, %v, want version 2", data, err)
	}
	if v := RequiredVersion(widgetManifest(false)); v != 2 {
		t.Errorf("RequiredVersion = %d, want 2", v)
	}
	old := readGolden(t, goldens[0])
	if v := RequiredVersion(old); v != 1 {
		t.Errorf("RequiredVersion(old) = %d, want 1", v)
	}
	data, err = Write(old)
	if err != nil || !strings.Contains(string(data), `"formatVersion": 1`) {
		t.Fatalf("Write(old) = %q, %v, want version 1", data, err)
	}
}

// Each fact of version 2 alone makes the manifest version 2.
func TestEachFactNeedsVersion2(t *testing.T) {
	edits := map[string]func(*Manifest){
		"api":      func(m *Manifest) { m.API = &API{Unwrap: []string{"Retention"}} },
		"inline":   func(m *Manifest) { entry(m, "id").Omit, entry(m, "id").Inline = "", true },
		"joinedBy": func(m *Manifest) { entry(m, "rules[].entityType").JoinedBy = "," },
		"negate":   func(m *Manifest) { entry(m, "rules[].enabled").Negate = true },
		"keyedBy":  func(m *Manifest) { entry(m, "rules").KeyedBy = "entityType" },
		"key":      func(m *Manifest) { entry(m, "id").Omit = OmitKey },
		"absentWhenSet": func(m *Manifest) {
			entry(m, "rules[].allocation").AbsentWhenSet = []string{"rules[].enabled"}
		},
	}
	for name, edit := range edits {
		m := readGolden(t, goldens[0])
		edit(m)
		if v := RequiredVersion(m); v != 2 {
			t.Errorf("%s: RequiredVersion = %d, want 2", name, v)
		}
		// Check does not mind: the generator validates before Write stamps the version.
		for _, c := range Check(m) {
			if c.Code == CodeVersionTooLow {
				t.Errorf("%s: Check reports the version", name)
			}
		}
		// A file that says version 1 and uses the fact is refused by Read.
		data, err := Write(m)
		if err != nil {
			if name == "absentWhenSet" {
				t.Fatal(err)
			}
			continue // the edit is no valid manifest on its own: the version is what this test checks
		}
		_, err = Read([]byte(strings.Replace(string(data), `"formatVersion": 2`, `"formatVersion": 1`, 1)))
		var report issue.Report
		if !errors.As(err, &report) {
			t.Errorf("%s: err = %v, want a report", name, err)
			continue
		}
		wantCode(t, report, CodeVersionTooLow)
	}
}

func TestReadVersions(t *testing.T) {
	data, err := os.ReadFile(widgetGoldens[0])
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ from, to, code string }{
		"version 4 is unknown":        {`"formatVersion": 2`, `"formatVersion": 4`, CodeVersionUnsupported},
		"a version 2 key in a v1":     {`"formatVersion": 2`, `"formatVersion": 1`, CodeVersionTooLow},
		"an unknown key in version 2": {`"component"`, `"extra": 1, "component"`, CodeUnknownKey},
		"an unknown key in the api":   {`"unwrap"`, `"extra": 1, "unwrap"`, CodeUnknownKey},
	} {
		_, err := Read([]byte(strings.Replace(string(data), c.from, c.to, 1)))
		var report issue.Report
		if !errors.As(err, &report) {
			t.Errorf("%s: err = %v, want a report", name, err)
			continue
		}
		wantCode(t, report, c.code)
	}
	// The message names the range of the reader that rejects the version.
	_, err = Read([]byte(strings.Replace(string(data), `"formatVersion": 2`, `"formatVersion": 9`, 1)))
	if err == nil || !strings.Contains(err.Error(), "supports 1 to 3") {
		t.Errorf("err = %v, want the supported range", err)
	}
}

// The renderer has the contract and the manifest. It builds the model from the block, with no
// keyedBy line, and the manifest of the generator is valid for that model too.
func TestValidateAcceptsTheWidgetGoldens(t *testing.T) {
	for i, name := range widgetGoldens {
		// The provider keys the list as a map, so its model has the keyedBy line. The Operator
		// shows a list, and its model has none.
		generator := buildWidgets(t, widgetsPolicy(i == 0))
		m := readGolden(t, name)
		if report := Validate(m, generator); len(report) != 0 {
			t.Errorf("%s: generator model: %s", name, report.Error())
		}
		renderer := buildWidgets(t, m.API.Apply(model.Policy{Existing: true}))
		if report := Validate(m, renderer); len(report) != 0 {
			t.Errorf("%s: renderer model: %s", name, report.Error())
		}
		if !reflect.DeepEqual(walkPaths(generator), walkPaths(renderer)) {
			t.Errorf("%s: the two models list other paths", name)
		}
		if !renderer.Overwrite || len(renderer.GetQuery) != 1 || renderer.GetQuery[0].Name != "kind" || renderer.GetQuery[0].Value != "WIDGET_KIND_A" || renderer.Update.OperationID != widgetsWrite {
			t.Errorf("%s: the renderer model is no overwrite resource: %+v", name, renderer.GetQuery)
		}
	}
}

func walkPaths(r *model.Resource) []string {
	var out []string
	for _, n := range walkResource(r) {
		out = append(out, n.path)
	}
	slices.Sort(out)
	return out
}

// Without the block the renderer cannot build the model: the facts are not in the contract.
func TestTheModelNeedsTheBlock(t *testing.T) {
	raw, err := os.ReadFile("testdata/widgets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := model.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.BuildWithPolicy(doc, "WidgetList", model.OperationIDs{}, model.Policy{Existing: true}); err == nil {
		t.Fatal("the model builds without the block")
	}
}

func TestAPIOfAndApply(t *testing.T) {
	p := widgetsPolicy(true)
	a := APIOf(p)
	got := a.Apply(model.Policy{Existing: true})
	if !got.Existing || !got.Overwrite || !reflect.DeepEqual(got.GetQuery, p.GetQuery) || got.Operations != p.Operations ||
		!reflect.DeepEqual(got.RequestWrappers, p.RequestWrappers) || !reflect.DeepEqual(got.RequestNames, p.RequestNames) ||
		!reflect.DeepEqual(got.RequestNegated, p.RequestNegated) || !reflect.DeepEqual(got.Unwrap, p.Unwrap) {
		t.Errorf("Apply = %+v, want the facts of %+v", got, p)
	}
	if got.KeyedBy != nil {
		t.Error("the block carries keyedBy: it is not a fact of the block")
	}
	if APIOf(model.Policy{Existing: true, RequestWrapper: "thing", UpdateIDInBody: true}) != nil {
		t.Error("a policy with no fact of the block has a block")
	}
	var none *API
	if base := (model.Policy{Existing: true}); !reflect.DeepEqual(none.Apply(base), base) {
		t.Error("a nil block changes the policy")
	}
	// The sort makes the block independent of the order that a generator lists things in.
	b := APIOf(model.Policy{Unwrap: []string{"B", "A"}})
	if !slices.Equal(b.Unwrap, []string{"A", "B"}) {
		t.Errorf("unwrap = %v, want it sorted", b.Unwrap)
	}
}

func TestValidateChecksTheBlock(t *testing.T) {
	r := buildWidgets(t, widgetsPolicy(true))
	for name, edit := range map[string]func(*API){
		"query":    func(a *API) { a.Overwrite.GetQuery = map[string]string{"kind": "WIDGET_KIND_B"} },
		"wrapper":  func(a *API) { a.RequestWrappers = nil },
		"unwrap":   func(a *API) { a.Unwrap = append(a.Unwrap, "Matcher") },
		"negation": func(a *API) { a.RequestNegated = nil },
		"names":    func(a *API) { a.RequestNames = map[string]string{"Widget.name": "title"} },
		"op":       func(a *API) { o := *a.Operations; o.Get = "Other_Get"; a.Operations = &o },
	} {
		m := widgetManifest(false)
		edit(m.API)
		report := Validate(m, r)
		if len(report) == 0 {
			t.Errorf("%s: Validate accepted the block", name)
			continue
		}
		wantCode(t, report, CodeAPIMismatch)
	}
	// A manifest with no block is not checked against the policy: it is a format 1 manifest.
	m := readGolden(t, goldens[0])
	if report := Validate(m, loadResource(t)); len(report) != 0 {
		t.Error(report.Error())
	}
}

func TestCheckAPICodes(t *testing.T) {
	for name, edit := range map[string]func(*API){
		"empty":                func(a *API) { *a = API{} },
		"some lifecycle slots": func(a *API) { a.Operations = &Operations{Create: "A", Get: "B"} },
		"no operation":         func(a *API) { a.Overwrite = nil; a.Operations = &Operations{} },
		"two writes":           func(a *API) { o := *a.Operations; o.Delete = "Other"; a.Operations = &o },
		"overwrite no ops":     func(a *API) { a.Operations = nil },
		"empty query value":    func(a *API) { a.Overwrite.GetQuery = map[string]string{"kind": ""} },
		"wrapper no value":     func(a *API) { a.RequestWrappers = map[string]string{"Widget": ""} },
		"name no field":        func(a *API) { a.RequestNames = map[string]string{"Widget": "x"} },
		"negated no field":     func(a *API) { a.RequestNegated = []string{"Widget."} },
		"unwrap twice":         func(a *API) { a.Unwrap = []string{"A", "A"} },
	} {
		m := widgetManifest(false)
		edit(m.API)
		report := Check(m)
		if len(report) == 0 {
			t.Errorf("%s: Check accepted the block", name)
			continue
		}
		wantCode(t, report, CodeAPIInvalid)
	}
	// A component with dots is a component: the field is what follows the last dot.
	m := widgetManifest(false)
	m.API = &API{RequestNegated: []string{"thing.v1.Widget.enabled"}}
	if report := Check(m); len(report) != 0 {
		t.Error(report.Error())
	}
}

// Each case edits a good widget manifest into a bad one that Check finds without the model.
func TestCheckCodesOfVersion2(t *testing.T) {
	cases := []struct {
		code string
		edit func(*Manifest)
	}{
		{CodeEntryForm, func(m *Manifest) { entry(m, "widgets[].matcher").Target = "widgets[].m" }},
		{CodeEntryForm, func(m *Manifest) { entry(m, "widgets[].matcher").Inline = false }},
		{CodeFactOnUnshown, func(m *Manifest) { entry(m, "widgets[].matcher").Negate = true }},
		{CodeFactMissing, func(m *Manifest) { entry(m, "widgets[].matcher.names").Collection = "" }},
		{CodeFactInvalid, func(m *Manifest) { entry(m, "widgets[].matcher.names").Collection = "bag" }},
		{CodeKeyedByInvalid, func(m *Manifest) { entry(m, "widgets[].aRules.tags").Collection = CollectionList }},
		{CodeKeyedByInvalid, func(m *Manifest) { entry(m, "widgets[].aRules.tags").KeyedBy = "a.b" }},
		{CodeKeyedByInvalid, func(m *Manifest) { entry(m, "widgets[].aRules.tags").KeyedBy = "note" }},
		{CodeKeyedByInvalid, func(m *Manifest) { entry(m, "widgets[].aRules.tags[].key").Omit = OmitComputed }},
		{CodeKeyedByInvalid, func(m *Manifest) { entry(m, "widgets[].aRules.tags").KeyedBy = "" }},
		{CodeKeyedByInvalid, func(m *Manifest) { entry(m, "widgets[].id").Omit = OmitKey }},
	}
	for _, c := range cases {
		m := widgetManifest(false)
		c.edit(m)
		wantCode(t, Check(m), c.code)
	}
}

// Each case edits a good widget manifest into one that is well formed and wrong for the model.
func TestValidateCodesOfVersion2(t *testing.T) {
	cases := []struct {
		name   string
		object bool
		code   string
		edit   func(*Manifest)
	}{
		{"inline on a string", false, CodeInlineInvalid, func(m *Manifest) {
			*entry(m, "widgets[].name") = Field{Path: "widgets[].name", Inline: true}
		}},
		{"inline on a list", false, CodeInlineInvalid, func(m *Manifest) {
			*entry(m, "widgets") = Field{Path: "widgets", Inline: true}
		}},
		{"inline needs the entries below", false, CodeFieldMissing, func(m *Manifest) {
			m.Fields = slices.DeleteFunc(m.Fields, func(f Field) bool { return f.Path == "widgets[].aRules.values" })
		}},
		{"joinedBy on a list", false, CodeFactKind, func(m *Manifest) { entry(m, "widgets[].aRules.values").JoinedBy = "," }},
		{"joinedBy on a bool", false, CodeFactKind, func(m *Manifest) {
			entry(m, "widgets[].enabled").JoinedBy, entry(m, "widgets[].enabled").Collection = ",", CollectionList
		}},
		{"joinedBy with equality", false, CodeFactKind, func(m *Manifest) { entry(m, "widgets[].matcher.names").Equality = EqualityJSON }},
		{"joinedBy with secret", false, CodeFactKind, func(m *Manifest) {
			entry(m, "widgets[].matcher.names").Secret = &Secret{StandIn: StandInVariable}
		}},
		{"collection on a string", false, CodeFactKind, func(m *Manifest) { entry(m, "widgets[].name").Collection = CollectionList }},
		{"negate on a string", true, CodeFactKind, func(m *Manifest) { entry(m, "widgets[].name").Negate = true }},
		{"keyedBy on a string", false, CodeKeyedByInvalid, func(m *Manifest) {
			entry(m, "widgets[].name").KeyedBy = "key"
		}},
		{"keyedBy on a list of strings", false, CodeKeyedByInvalid, func(m *Manifest) {
			m.Fields = append(m.Fields, Field{Path: "widgets[].aRules.values[].key", Omit: OmitKey})
			entry(m, "widgets[].aRules.values").KeyedBy = "key"
			entry(m, "widgets[].aRules.values").Collection = ""
		}},
		{"a list target for a keyed list", false, CodeTargetPathConflict, func(m *Manifest) {
			entry(m, "widgets[].aRules.tags[].note").Target = "widgets[].tags[].note"
		}},
	}
	for _, c := range cases {
		m := widgetManifest(c.object)
		c.edit(m)
		report := Validate(m, buildWidgets(t, widgetsPolicy(true)))
		if len(report) == 0 {
			t.Errorf("%s: Validate accepted the manifest", c.name)
			continue
		}
		wantCode(t, report, c.code)
	}
}

// A model that keys the list in another way than a plain key (a value property) is refused.
func TestKeyedByRefusesTheOtherKeyedForms(t *testing.T) {
	p := widgetsPolicy(true)
	p.KeyedBy = map[string]model.KeyedLine{"Rules.tags": {Key: "key", Value: "note"}}
	r := buildWidgets(t, p)
	wantCode(t, Validate(widgetManifest(false), r), CodeKeyedByInvalid)
}

// A keyed list that the model holds as a map, shown with no keyedBy, is not silently a list.
func TestAKeyedModelNeedsTheFact(t *testing.T) {
	wantCode(t, Validate(widgetManifest(true), buildWidgets(t, widgetsPolicy(true))), CodeFactKind)
}

// absent omit is the default, and shows an empty list as nothing: a target that reads an empty
// list as null needs no fact.
func TestAnEmptyListIsAbsentByDefault(t *testing.T) {
	m := widgetManifest(false)
	if entry(m, "widgets[].aRules.values").Absent != "" {
		t.Fatal("the fixture sets absent")
	}
	if report := Validate(m, buildWidgets(t, widgetsPolicy(true))); len(report) != 0 {
		t.Fatal(report.Error())
	}
}

func TestJoinedByDefault(t *testing.T) {
	r := buildWidgets(t, widgetsPolicy(false))
	m := widgetManifest(true)
	entry(m, "widgets[].matcher.names").Default = []byte(`["a","b"]`)
	if report := Validate(m, r); len(report) != 0 {
		t.Errorf("a list default: %s", report.Error())
	}
	entry(m, "widgets[].matcher.names").Default = []byte(`"a,b"`)
	wantCode(t, Validate(m, r), CodeDefaultKindIncorrect)
	entry(m, "widgets[].matcher.names").Default = nil
	entry(m, "widgets[].matcher.names").Absent = AbsentZero
	if report := Validate(m, r); len(report) != 0 {
		t.Errorf("absent zero: %s", report.Error())
	}
}

func TestNegateWithDefault(t *testing.T) {
	r := buildWidgets(t, widgetsPolicy(false))
	m := widgetManifest(true)
	entry(m, "widgets[].enabled").Default = []byte(`false`)
	if report := Validate(m, r); len(report) != 0 {
		t.Error(report.Error())
	}
	entry(m, "widgets[].enabled").Default = []byte(`"no"`)
	wantCode(t, Validate(m, r), CodeDefaultKindIncorrect)
}

// absentWhenSet says that a field reads as missing when a sibling holds a value. The siblings can
// be a scalar, an unwrapped value, or a list of objects, and the field a list of objects too.
func TestAbsentWhenSet(t *testing.T) {
	r := buildWidgets(t, widgetsPolicy(true))
	m := widgetManifest(false)
	entry(m, "widgets[].description").AbsentWhenSet = []string{"widgets[].retention.id", "widgets[].enabled"}
	entry(m, "widgets[].aRules.tags").AbsentWhenSet = []string{"widgets[].aRules.values"}
	if report := Validate(m, r); len(report) != 0 {
		t.Fatal(report.Error())
	}
	data, err := Write(m)
	if err != nil {
		t.Fatal(err)
	}
	// Write sorts the paths, so the order that a generator lists them in does not matter.
	if !strings.Contains(string(data), `"absentWhenSet":["widgets[].enabled","widgets[].retention.id"]`) {
		t.Errorf("the paths are not written sorted:\n%s", data)
	}
	back, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := entry(back, "widgets[].description").AbsentWhenSet; !slices.Equal(got, []string{"widgets[].enabled", "widgets[].retention.id"}) {
		t.Errorf("absentWhenSet = %v after the round trip", got)
	}
	if again, _ := Write(back); string(again) != string(data) {
		t.Errorf("Write(Read(Write(m))) differs:\n%s", again)
	}
	if report := Validate(back, buildWidgets(t, widgetsPolicy(false))); len(report) != 0 {
		t.Errorf("renderer model: %s", report.Error())
	}
}

func TestAbsentWhenSetCodes(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Manifest)
	}{
		{"itself", func(m *Manifest) { entry(m, "widgets[].name").AbsentWhenSet = []string{"widgets[].name"} }},
		{"twice", func(m *Manifest) {
			entry(m, "widgets[].name").AbsentWhenSet = []string{"widgets[].enabled", "widgets[].enabled"}
		}},
		{"no entry", func(m *Manifest) { entry(m, "widgets[].name").AbsentWhenSet = []string{"widgets[].other"} }},
		{"omitted sibling", func(m *Manifest) { entry(m, "widgets[].name").AbsentWhenSet = []string{"widgets[].id"} }},
		{"inline sibling", func(m *Manifest) { entry(m, "widgets[].name").AbsentWhenSet = []string{"widgets[].aRules"} }},
	}
	for _, c := range cases {
		m := widgetManifest(false)
		c.edit(m)
		wantCode(t, Check(m), CodeAbsentWhenInvalid)
	}
	// On an entry that is not shown.
	m := widgetManifest(false)
	entry(m, "widgets[].id").AbsentWhenSet = []string{"widgets[].name"}
	wantCode(t, Check(m), CodeFactOnUnshown)
	// A field of another object is no sibling.
	m = widgetManifest(false)
	entry(m, "widgets[].aRules.values").AbsentWhenSet = []string{"widgets[].name"}
	wantCode(t, Validate(m, buildWidgets(t, widgetsPolicy(true))), CodeAbsentWhenInvalid)
	m = widgetManifest(false)
	entry(m, "widgets[].name").AbsentWhenSet = []string{"widgets[].aRules.values"}
	wantCode(t, Validate(m, buildWidgets(t, widgetsPolicy(true))), CodeAbsentWhenInvalid)
}

// The default of a keyed list is a map in the target, whether the model keys the list (the
// generator) or holds a list (the renderer).
func TestKeyedByDefaultIsAMap(t *testing.T) {
	for name, full := range map[string]bool{"generator": true, "renderer": false} {
		r := buildWidgets(t, widgetsPolicy(full))
		m := widgetManifest(false)
		entry(m, "widgets[].aRules.tags").Default = []byte(`{}`)
		if report := Validate(m, r); len(report) != 0 {
			t.Errorf("%s: a map default: %s", name, report.Error())
		}
		entry(m, "widgets[].aRules.tags").Default = []byte(`[]`)
		wantCode(t, Validate(m, r), CodeDefaultKindIncorrect)
		entry(m, "widgets[].aRules.tags").Default = []byte(`{"a":{"note":"x"}}`)
		wantCode(t, Validate(m, r), CodeDefaultUnsupported)
	}
}
