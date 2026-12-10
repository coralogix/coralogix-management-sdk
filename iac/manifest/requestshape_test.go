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
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

const requestShapesGolden = "testdata/widgets.requestshapes.json"

// widgetShapesManifest is the manifest of the resource target of the widgets, with the shapes that
// the model of the generator holds.
func widgetShapesManifest(t *testing.T) *Manifest {
	t.Helper()
	m := widgetManifest(false)
	m.RequestShapes = RequestShapesOf(buildWidgets(t, widgetsPolicy(true)))
	return m
}

// negateThingResource builds the model of a resource that has the flag as a field of its own, which
// Create sends negated.
func negateThingResource(t *testing.T) *model.Resource {
	t.Helper()
	raw, err := os.ReadFile("../model/testdata/negatething.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := model.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	p := model.Policy{
		Existing:                     true,
		CustomMethods:                true,
		UpdateIDInBody:               true,
		CreateResponseOnlyIDProperty: "id",
		RequestNames:                 map[string]string{"NegateThing.enabled": "disabled"},
		UpdateNames:                  map[string]string{"NegateThing.enabled": "enabled"},
		CreateNegated:                []string{"NegateThing.enabled"},
		Operations: model.OperationIDs{
			Create: "NegateThingsService_CreateNegateThing", Get: "NegateThingsService_GetNegateThing",
			Update: "NegateThingsService_UpdateNegateThing", Delete: "NegateThingsService_DeleteNegateThing",
		},
	}
	r, err := model.BuildWithPolicy(doc, "NegateThing", model.OperationIDs{}, p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// widgetShapes are the shapes of the widgets: each item is held in a wrapper object beside others,
// the flag is negated and named differently, the object that Create requires is required, and the
// server sets the id and the order.
var widgetShapes = map[string]RequestShape{
	"widgets[].aRules":      {Required: true},
	"widgets[].description": {Path: []string{"widget", "description"}},
	"widgets[].enabled":     {Negated: true, Path: []string{"widget", "disabled"}},
	"widgets[].id":          {ReadOnly: true},
	"widgets[].matcher":     {Path: []string{"widget", "matcher"}},
	"widgets[].name":        {Path: []string{"widget", "name"}},
	"widgets[].order":       {ReadOnly: true},
	"widgets[].retention":   {Path: []string{"widget", "retention"}},
}

// The shapes of the model are the fields that Create holds in another place or as their opposite,
// the objects that it requires, and the fields that only the response has: for a field of an object
// below the resource (the policy of a collection) and for a field of the resource itself. The model
// of a renderer, built from the api block, has the same.
func TestRequestShapesOf(t *testing.T) {
	want := widgetShapes
	generator := buildWidgets(t, widgetsPolicy(true))
	renderer := buildWidgets(t, widgetManifest(false).API.Apply(model.Policy{Existing: true}))
	for name, r := range map[string]*model.Resource{"generator": generator, "renderer": renderer} {
		if got := RequestShapesOf(r); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: RequestShapesOf = %v, want %v", name, got, want)
		}
	}
	want = map[string]RequestShape{"enabled": {Negated: true, Path: []string{"disabled"}}}
	if got := RequestShapesOf(negateThingResource(t)); !reflect.DeepEqual(got, want) {
		t.Errorf("a field of the resource: RequestShapesOf = %v, want %v", got, want)
	}
	// Without the negation line the flag keeps its path and is no longer negated.
	p := widgetsPolicy(true)
	p.RequestNegated = nil
	if got := RequestShapesOf(buildWidgets(t, p))["widgets[].enabled"]; !reflect.DeepEqual(got, RequestShape{Path: []string{"widget", "disabled"}}) {
		t.Errorf("RequestShapesOf without requestNegated: enabled = %+v", got)
	}
}

// The block is version 3, it is written one shape to a line in the order of the paths, and the file
// reads back and writes to the same bytes. UPDATE_GOLDEN=1 rewrites the file.
func TestRequestShapesRoundTrip(t *testing.T) {
	got, err := Write(widgetShapesManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(requestShapesGolden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(requestShapesGolden)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("Write differs from the file:\n%s\nwant:\n%s", got, want)
	}
	m := readGolden(t, requestShapesGolden)
	if m.FormatVersion != 3 {
		t.Errorf("formatVersion = %d, want 3", m.FormatVersion)
	}
	if !reflect.DeepEqual(m.RequestShapes, widgetShapes) {
		t.Errorf("RequestShapes = %v", m.RequestShapes)
	}
	if again, _ := Write(m); string(again) != string(want) {
		t.Errorf("Write(Read(file)) differs:\n%s", again)
	}
}

// A manifest with no shapes keeps its version and its bytes, and a block raises it to 3.
func TestRequestShapesNeedVersion3(t *testing.T) {
	if v := RequiredVersion(widgetManifest(false)); v != 2 {
		t.Errorf("RequiredVersion without shapes = %d, want 2", v)
	}
	if v := RequiredVersion(widgetShapesManifest(t)); v != 3 {
		t.Errorf("RequiredVersion with shapes = %d, want 3", v)
	}
	old := readGolden(t, goldens[0])
	old.RequestShapes = map[string]RequestShape{"rules[].entityType": {Negated: true}}
	if v := RequiredVersion(old); v != 3 {
		t.Errorf("RequiredVersion of a version 1 manifest with shapes = %d, want 3", v)
	}
	data, err := os.ReadFile(requestShapesGolden)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ from, to, code string }{
		"shapes in a version 2 file": {`"formatVersion": 3`, `"formatVersion": 2`, CodeVersionTooLow},
		"version 4 is unknown":       {`"formatVersion": 3`, `"formatVersion": 4`, CodeVersionUnsupported},
		"an unknown key in a shape":  {`"negated"`, `"extra": 1, "negated"`, CodeUnknownKey},
	} {
		_, err := Read([]byte(strings.Replace(string(data), c.from, c.to, 1)))
		var report issue.Report
		if !errors.As(err, &report) {
			t.Errorf("%s: err = %v, want a report", name, err)
			continue
		}
		wantCode(t, report, c.code)
	}
}

func TestRequestShapesCheckCodes(t *testing.T) {
	for name, c := range map[string]struct {
		shapes map[string]RequestShape
		want   string
	}{
		"a path that ends in an item":  {map[string]RequestShape{"widgets[]": {Negated: true}}, CodeRequestShapeInvalid},
		"an empty request path":        {map[string]RequestShape{"widgets[].name": {Path: []string{}}}, CodeRequestShapeInvalid},
		"an empty request name":        {map[string]RequestShape{"widgets[].name": {Path: []string{"widget", ""}}}, CodeRequestShapeInvalid},
		"a dotted request name":        {map[string]RequestShape{"widgets[].name": {Path: []string{"widget.name"}}}, CodeRequestShapeInvalid},
		"an empty path segment":        {map[string]RequestShape{"widgets..enabled": {Negated: true}}, CodeRequestShapeInvalid},
		"a shape that states no fact":  {map[string]RequestShape{"widgets[].enabled": {}}, CodeRequestShapeInvalid},
		"a path with a bad character":  {map[string]RequestShape{"widgets[].en abled": {Negated: true}}, CodeRequestShapeInvalid},
		"a path that is not a segment": {map[string]RequestShape{"": {Negated: true}}, CodeRequestShapeInvalid},
	} {
		m := widgetManifest(false)
		m.RequestShapes = c.shapes
		wantCode(t, Check(m), c.want)
		if _, err := Write(m); err == nil {
			t.Errorf("%s: Write accepted the manifest", name)
		}
		_ = name
	}
}

// The generator and the renderer have different models of the same resource, and the same shapes
// are valid for both. A shape that no field has, or that negates a field that is no boolean, is not.
func TestRequestShapesValidate(t *testing.T) {
	m := widgetShapesManifest(t)
	for name, r := range map[string]*model.Resource{
		"generator": buildWidgets(t, widgetsPolicy(true)),
		"renderer":  buildWidgets(t, m.API.Apply(model.Policy{Existing: true})),
	} {
		if report := Validate(m, r); len(report) != 0 {
			t.Errorf("%s: %s", name, report.Error())
		}
	}
	r := buildWidgets(t, widgetsPolicy(true))
	for name, path := range map[string]string{
		"a path that is no field":   "widgets[].nothing",
		"a field that is no bool":   "widgets[].name",
		"an item, not a field":      "widgets[]",
		"a wrapper of the resource": "widget.enabled",
	} {
		bad := widgetManifest(false)
		bad.RequestShapes = map[string]RequestShape{path: {Negated: true}}
		if report := Validate(bad, r); !hasCode(report, CodeRequestShapeInvalid) {
			t.Errorf("%s: Validate = %v, want %s", name, report, CodeRequestShapeInvalid)
		}
	}
	// The new facts have to fit the field.
	for name, c := range map[string]struct {
		path  string
		shape RequestShape
	}{
		"required on a string":        {"widgets[].name", RequestShape{Required: true}},
		"readOnly on a Create field":  {"widgets[].name", RequestShape{ReadOnly: true}},
		"required on a bool":          {"widgets[].enabled", RequestShape{Required: true}},
		"a request path on no field":  {"widgets[].nothing", RequestShape{Path: []string{"widget", "nothing"}}},
		"readOnly on a list of items": {"widgets", RequestShape{ReadOnly: false, Required: true}},
	} {
		bad := widgetManifest(false)
		bad.RequestShapes = map[string]RequestShape{c.path: c.shape}
		if report := Validate(bad, r); !hasCode(report, CodeRequestShapeInvalid) {
			t.Errorf("%s: Validate = %v, want %s", name, report, CodeRequestShapeInvalid)
		}
	}
	// A shape of a field of the resource itself.
	n := negateThingResource(t)
	nm := &Manifest{FormatVersion: 3, Component: "NegateThing", Target: Target{Type: TargetResource, Name: "things_thing"},
		RequestShapes: RequestShapesOf(n), Fields: []Field{
			{Path: "id", Omit: OmitIdentity},
			{Path: "name", Target: "name"},
			{Path: "enabled", Target: "enabled"},
			{Path: "note", Target: "note"},
		}}
	if report := Validate(nm, n); len(report) != 0 {
		t.Errorf("a field of the resource: %s", report.Error())
	}
}

func hasCode(report issue.Report, code string) bool {
	for _, i := range report {
		if i.Code == code {
			return true
		}
	}
	return false
}

// A field that a target skips is not in the model of its policy, and the server still sets it: the
// shapes of the call that a generator makes have it, and the shapes of that model do not.
func TestRequestShapesOfASkippedField(t *testing.T) {
	raw, err := os.ReadFile("testdata/widgets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := model.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	p := widgetsPolicy(true)
	p.Skip = []string{"Widget.order"}
	skipped := buildWidgets(t, p)
	if _, ok := RequestShapesOf(skipped)["widgets[].order"]; ok {
		t.Fatal("RequestShapesOf lists a skipped field, which the model does not have")
	}
	got, err := RequestShapes(doc, "WidgetList", model.OperationIDs{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, widgetShapes) {
		t.Errorf("RequestShapes = %v, want %v", got, widgetShapes)
	}
	if len(p.Skip) != 1 {
		t.Errorf("RequestShapes changed the policy of the caller: %v", p.Skip)
	}
}
