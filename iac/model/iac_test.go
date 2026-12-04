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
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
)

func iacSpec(t *testing.T, replacements ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "iacthing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	spec := string(data)
	for i := 0; i < len(replacements); i += 2 {
		if !strings.Contains(spec, replacements[i]) {
			t.Fatalf("the spec has no %q", replacements[i])
		}
		spec = strings.Replace(spec, replacements[i], replacements[i+1], 1)
	}
	return []byte(spec)
}

func iacReport(t *testing.T, spec []byte) issue.Report {
	t.Helper()
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	return ValidateWithPolicy(doc, "IacThing", OperationIDs{}, Policy{})
}

func iacResource(t *testing.T) *Resource {
	t.Helper()
	doc, err := Load(iacSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "IacThing")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func iacField(t *testing.T, r *Resource, name string) *ResourceField {
	t.Helper()
	i := slices.IndexFunc(r.Fields, func(f *ResourceField) bool { return f.Name == name })
	if i < 0 {
		t.Fatalf("no field %s", name)
	}
	return r.Fields[i]
}

func TestIaCHintsValidSpecHasNoIssues(t *testing.T) {
	if report := iacReport(t, iacSpec(t)); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
}

func TestIaCHintsAreRead(t *testing.T) {
	r := iacResource(t)

	name := iacField(t, r, "name").IaC()
	if name == nil || !name.RequiredByAPI || !reflect.DeepEqual(name.Examples, []any{"alpha", "beta"}) {
		t.Fatalf("name hints = %+v, want required and two examples", name)
	}
	// The hint next to an enum $ref is read, and the type stays the enum.
	mode := iacField(t, r, "mode")
	if mode.Type.Kind != Enum || mode.IaC() == nil || !reflect.DeepEqual(mode.IaC().Examples, []any{"IAC_MODE_FAST", "IAC_MODE_SAFE"}) {
		t.Fatalf("mode = %+v hints %+v, want the enum with two examples", mode.Type.Kind, mode.IaC())
	}
	// value_requires: one value with requires (a scalar and an object), one that is untestable.
	wantValues := []IaCValueRequires{
		{Value: "IAC_MODE_FAST", Requires: []IaCRequires{
			{Field: "note", Equals: "fast note", HasEquals: true},
			{Field: "colors", Equals: map[string]any{"mem": map[string]any{"color": "#112233"}}, HasEquals: true},
		}},
		{Value: "IAC_MODE_SAFE", Untestable: "needs a licence"},
	}
	if !reflect.DeepEqual(mode.IaC().ValueRequires, wantValues) {
		t.Fatalf("mode value_requires = %+v, want %+v", mode.IaC().ValueRequires, wantValues)
	}
	priority := iacField(t, r, "priority").IaC()
	want := []IaCRequires{{Field: "mode", Equals: "IAC_MODE_FAST", HasEquals: true}, {Field: "name"}}
	if priority == nil || !reflect.DeepEqual(priority.ConflictsWith, []string{"note"}) || !reflect.DeepEqual(priority.Requires, want) {
		t.Fatalf("priority hints = %+v, want conflicts_with note and two requires", priority)
	}
	// A map example is an object that holds the keys.
	colors := iacField(t, r, "colors").IaC()
	if colors == nil || len(colors.Examples) != 2 {
		t.Fatalf("colors hints = %+v, want two examples", colors)
	}
	if first, ok := colors.Examples[0].(map[string]any); !ok || first["cpu"] == nil {
		t.Fatalf("colors example = %#v, want an object with the key cpu", colors.Examples[0])
	}
	// A nested field carries hints too.
	search := iacField(t, r, "search")
	text := fieldNamed(search.Type.Fields, "text").IaC()
	limit := fieldNamed(search.Type.Fields, "limit").IaC()
	if text == nil || len(text.Examples) != 2 || limit == nil || len(limit.Examples) != 2 {
		t.Fatalf("search hints = %+v and %+v, want two examples each", text, limit)
	}
	// arm_fixed is on an arm, and the oneOf still builds.
	source := iacField(t, r, "source")
	if arm := fieldNamed(source.Type.Fields, "logs").IaC(); arm == nil || !arm.ArmFixed {
		t.Fatalf("logs hints = %+v, want arm_fixed", arm)
	}
	if arm := fieldNamed(source.Type.Fields, "metrics").IaC(); arm != nil {
		t.Fatalf("metrics hints = %+v, want none", arm)
	}
	// A hint only in a request is found through the request attributes.
	note := iacField(t, r, "note")
	if note.Get.IaC != nil || note.Create.IaC == nil || note.IaC() == nil || len(note.IaC().Examples) != 2 {
		t.Fatalf("note: get %+v create %+v, want the hint in Create only", note.Get.IaC, note.Create.IaC)
	}
	// A field without a hint has none.
	if r.Fields[0].IaC() != nil {
		t.Fatalf("%s has hints %+v, want none", r.Fields[0].Name, r.Fields[0].IaC())
	}
}

// A hint changes no schema: the resource of a spec without hints is the resource with hints,
// except for the hints themselves.
func TestIaCHintsChangeNoType(t *testing.T) {
	with := iacResource(t)
	doc, err := Load([]byte(stripIaC(string(iacSpec(t)))))
	if err != nil {
		t.Fatal(err)
	}
	without, err := Build(doc, "IacThing")
	if err != nil {
		t.Fatal(err)
	}
	if len(with.Fields) != len(without.Fields) {
		t.Fatalf("fields %d and %d, want the same", len(with.Fields), len(without.Fields))
	}
	for i, f := range with.Fields {
		clearIaC(f.Type)
		if !reflect.DeepEqual(f.Type, without.Fields[i].Type) || f.Behavior != without.Fields[i].Behavior {
			t.Errorf("field %s differs with hints", f.Name)
		}
	}
}

// clearIaC removes the hints from the nested fields of t, so a type can be compared with one
// that was built without them.
func clearIaC(t *Type) {
	if t == nil {
		return
	}
	clearIaC(t.Elem)
	for _, f := range t.Fields {
		f.Attrs.IaC = nil
		if f.Create != nil {
			f.Create.IaC = nil
		}
		if f.Update != nil {
			f.Update.IaC = nil
		}
		clearIaC(f.Type)
	}
}

// stripIaC renames the extension, so the reader ignores it as a foreign x- key.
func stripIaC(spec string) string {
	return strings.ReplaceAll(spec, "x-coralogix-iac", "x-foreign-iac")
}

func TestIaCHintMistakesAreReported(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		want     string // a part of the message
		location string // a part of the location
	}{
		{"example is not an enum value", `examples: ["IAC_MODE_FAST", "IAC_MODE_SAFE"]`, `examples: ["IAC_MODE_FAST", "IAC_MODE_NOPE"]`, `"IAC_MODE_NOPE", which is not a value`, "IacThing.mode"},
		{"example is the enum zero value", `examples: ["IAC_MODE_FAST", "IAC_MODE_SAFE"]`, `examples: ["IAC_MODE_UNSPECIFIED"]`, "zero value", "IacThing.mode"},
		{"example is a number for a string", `examples: ["alpha", "beta"]`, `examples: [1, "beta"]`, "want a string", "IacThing.name"},
		{"example is too short", `examples: ["alpha", "beta"]`, `examples: ["", "beta"]`, "the minimum is 1", "IacThing.name"},
		{"integer example is a fraction", `examples: [10, 20]`, `examples: [1.5]`, "want an integer", "IacThing.search.limit"},
		{"integer example is over the maximum", `examples: [10, 20]`, `examples: [101]`, "the maximum is 100", "IacThing.search.limit"},
		{"int32 example is over the format range", `examples: [10, 20]`, `examples: [2147483648]`, "out of range for int32", "IacThing.search.limit"},
		{"uint64 example is negative", `examples: ["5", "6"]`, `examples: ["-1"]`, "out of range for uint64", "IacThing.search.count"},
		{"uint64 example is over the format range", `examples: ["5", "6"]`, `examples: ["18446744073709551616"]`, "out of range for uint64", "IacThing.search.count"},
		{"uint64 example is text", `examples: ["5", "6"]`, `examples: ["five"]`, "want an integer", "IacThing.search.count"},
		{"float example is over the format range", `examples: [0.5]`, `examples: [1e39]`, "out of range for float", "IacThing.search.ratio"},
		{"date example is a time", `examples: ["2026-01-02"]`, `examples: ["2026-01-02T03:04:05Z"]`, "is not a date", "IacThing.search.day"},
		{"byte example is not base64", `examples: ["aGVsbG8="]`, `examples: ["not base64!"]`, "is not base64 text", "IacThing.search.blob"},
		{"set example repeats an item", `examples: [["a", "b"]]`, `examples: [["a", "a"]]`, "items of a set are unique", "IacThing.search.tags"},
		{"knob on a field that no request sends", `        id: {type: string, readOnly: true, x-coralogix-presence: true}
        name:`, `        id: {type: string, readOnly: true, x-coralogix-presence: true}
        stamp:
          type: string
          readOnly: true
          x-coralogix-presence: true
          x-coralogix-iac: {requiredByApi: true}
        name:`, "No request sends this field", "IacThing.stamp"},
		{"uint64 digit string is over the range", `examples: ["7"]`, `examples: ["18446744073709551616"]`, "out of range for uint64", "IacThing.search.serial"},
		{"conflicts_with names a field that no request sends", `conflictsWith: [note]`, `conflictsWith: [id]`, `"id" is not sent by any request`, "IacThing.priority"},
		{"map example is a list", `{"cpu": {"color": "#ff0000"}}`, `["cpu"]`, "want an object that maps", "IacThing.colors"},
		{"map value has an unknown key", `{"cpu": {"color": "#ff0000"}}`, `{"cpu": {"colour": "#ff0000"}}`, `the key "colour", which is not a field`, "IacThing.colors"},
		{"map value is not an object", `{"cpu": {"color": "#ff0000"}}`, `{"cpu": "red"}`, "want an object", "IacThing.colors"},
		{"map value misses a required field", `{"cpu": {"color": "#ff0000"}}`, `{"cpu": {}}`, `does not set the required field "color"`, "IacThing.colors"},
		{"conflicts_with names a stranger", `conflictsWith: [note]`, `conflictsWith: [nope]`, `"nope" is not a sibling field`, "IacThing.priority"},
		{"conflicts_with names the field", `conflictsWith: [note]`, `conflictsWith: [priority]`, "names the field itself", "IacThing.priority"},
		{"requires names a stranger", `- {field: name}`, `- {field: nope}`, `"nope" is not a sibling field`, "IacThing.priority"},
		{"requires equals is not an enum value", `equals: "IAC_MODE_FAST"`, `equals: "IAC_MODE_NOPE"`, "not a value of the enum", "IacThing.priority"},
		{"value_requires names a value that is not in the enum", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_NOPE, untestable: "needs a licence"}`, `value_requires[1].value is "IAC_MODE_NOPE", which is not a value`, "IacThing.mode"},
		{"value_requires names the enum zero value", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_UNSPECIFIED, untestable: "needs a licence"}`, "zero value", "IacThing.mode"},
		{"value_requires repeats a value", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_FAST, untestable: "needs a licence"}`, `"IAC_MODE_FAST" appears twice`, "IacThing.mode"},
		{"value_requires has an empty value", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: "", untestable: "needs a licence"}`, "value_requires[1].value is empty", "IacThing.mode"},
		{"value_requires sets both requires and untestable", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_SAFE, untestable: "needs a licence", requires: [{field: note}]}`, "sets more than one of requires, untestable, and needs_nothing", "IacThing.mode"},
		{"value_requires sets needs_nothing and untestable", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_SAFE, untestable: "needs a licence", needsNothing: true}`, "sets more than one of requires, untestable, and needs_nothing", "IacThing.mode"},
		{"value_requires sets no form", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_SAFE}`, "sets none of requires, untestable, and needs_nothing", "IacThing.mode"},
		{"value_requires needs_nothing is not a bool", `{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_SAFE, needsNothing: maybe}`, `needsNothing is "maybe", want true or false`, "IacThing.mode"},
		{"untestable next to another knob", `requiredByApi: true`, "requiredByApi: true\n            untestable: needs a real account", "untestable is set next to another knob", "IacThing.name"},
		{"value_requires names a stranger", `{field: note, equals: "fast note"}`, `{field: nope, equals: "fast note"}`, `"nope" is not a sibling field`, "IacThing.mode"},
		{"value_requires names a field that no request sends", `{field: note, equals: "fast note"}`, `{field: id}`, `"id" is not sent by any request`, "IacThing.mode"},
		{"value_requires equals does not fit the sibling", `{field: note, equals: "fast note"}`, `{field: note, equals: 5}`, "want a string", "IacThing.mode"},
		{"value_requires object equals has an unknown key", `{"mem": {"color": "#112233"}}}`, `{"mem": {"colour": "#112233"}}}`, `the key "colour", which is not a field`, "IacThing.mode"},
		{"value_requires is not a list", `valueRequires:
              - value: IAC_MODE_FAST`, `valueRequires: nope
            ignored:
              - value: IAC_MODE_FAST`, "valueRequires is not a list", "IacThing.mode"},
		{"requires equals_any is not an enum value", `equals: "IAC_MODE_FAST"`, `equalsAny: ["IAC_MODE_FAST", "IAC_MODE_NOPE"]`, `requires[0].equals_any[1] is "IAC_MODE_NOPE", which is not a value`, "IacThing.priority"},
		{"requires equals_any has one value", `equals: "IAC_MODE_FAST"`, `equalsAny: ["IAC_MODE_FAST"]`, "equals_any has 1 value(s), want two or more", "IacThing.priority"},
		{"requires equals_any is empty", `equals: "IAC_MODE_FAST"`, `equalsAny: []`, "equals_any has 0 value(s), want two or more", "IacThing.priority"},
		{"requires equals_any repeats a value", `equals: "IAC_MODE_FAST"`, `equalsAny: ["IAC_MODE_FAST", "IAC_MODE_FAST"]`, "equals_any[1] repeats a value", "IacThing.priority"},
		{"requires sets both equals and equals_any", `equals: "IAC_MODE_FAST"`, `equals: "IAC_MODE_FAST", equalsAny: ["IAC_MODE_FAST", "IAC_MODE_SAFE"]`, "sets both equals and equals_any", "IacThing.priority"},
		{"requires equals_any is not a list", `equals: "IAC_MODE_FAST"`, `equalsAny: "IAC_MODE_FAST"`, "equalsAny is not a list", "IacThing.priority"},
		{"value_requires equals_any does not fit the sibling", `{field: note, equals: "fast note"}`, `{field: note, equalsAny: ["fast note", 5]}`, "equals_any[1] is a number, want a string", "IacThing.mode"},
		{"arm_fixed on a plain field", `conflictsWith: [note]`, "conflictsWith: [note]\n            armFixed: true", "not a oneOf arm", "IacThing.priority"},
		{"required_by_api is not a bool", `requiredByApi: true`, `requiredByApi: maybe`, `"maybe", want true or false`, "IacThing.name"},
		{"examples is not a list", `examples: ["alpha", "beta"]`, `examples: alpha`, "examples is not a list", "IacThing.name"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report := iacReport(t, iacSpec(t, test.old, test.new))
			i := slices.IndexFunc(report, func(item issue.Issue) bool {
				return item.Code == "IAC_HINT_INVALID" && strings.Contains(item.Message, test.want) && strings.Contains(item.Location, test.location)
			})
			if i < 0 {
				t.Fatalf("report = %v, want IAC_HINT_INVALID at %s with %q", report, test.location, test.want)
			}
			if report[i].Remediation == "" {
				t.Errorf("issue %+v has no remediation", report[i])
			}
			for _, item := range report {
				if item.Code != "IAC_HINT_INVALID" {
					t.Errorf("report has %s (%s), want only IAC_HINT_INVALID", item.Code, item.Message)
				}
			}
		})
	}
}

func TestIaCHintsDifferBetweenResponseAndRequest(t *testing.T) {
	// The response has a hint on note, and the Create request has another one.
	spec := iacSpec(t, `        note: {type: string, x-coralogix-presence: true}
        colors:`, `        note:
          type: string
          x-coralogix-presence: true
          x-coralogix-iac: {examples: ["response note"]}
        colors:`)
	report := iacReport(t, spec)
	if i := slices.IndexFunc(report, func(item issue.Issue) bool {
		return item.Code == "IAC_HINT_INVALID" && strings.Contains(item.Message, "different iac knobs") && strings.HasSuffix(item.Location, "IacThing.note")
	}); i < 0 {
		t.Fatalf("report = %v, want IAC_HINT_INVALID for different knobs on note", report)
	}
}

func TestIaCArmFixedOnAnArmIsValid(t *testing.T) {
	if report := iacReport(t, iacSpec(t, `x-coralogix-iac: {armFixed: true}`, `x-coralogix-iac: {armFixed: true, examples: [{"query": "a"}]}`)); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
}

// iacColorWithShade gives IacColor a second field, shade, and names it in the map example of colors
// and in the object that value_requires pins, as key.
func iacColorWithShade(t *testing.T, key string) []byte {
	t.Helper()
	return iacSpec(t,
		"color: {type: string, minLength: 1, x-coralogix-presence: true}",
		"color: {type: string, minLength: 1, x-coralogix-presence: true}\n        shade: {type: string, x-coralogix-presence: true}",
		`{"cpu": {"color": "#ff0000"}}`, `{"cpu": {"color": "#ff0000", "`+key+`": "dark"}}`,
		`{"mem": {"color": "#112233"}}}`, `{"mem": {"color": "#112233", "`+key+`": "dark"}}}`)
}

func TestIaCValueMayNameAFieldThatThePolicySkips(t *testing.T) {
	// An example and an equals value are values of the contract. A key that names a field that the
	// policy skips is valid: the resource does not show the field, so it cannot set it.
	tests := []struct {
		name string
		spec []byte
		skip []string
	}{
		{"map example and value_requires equals name a skipped nested field", iacColorWithShade(t, "shade"), []string{"IacColor.shade"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if report := iacPolicyReport(t, test.spec, Policy{Skip: test.skip}); len(report) != 0 {
				t.Fatalf("report = %v, want none", report)
			}
		})
	}
}

func TestIaCValueStillRejectsAStrangerKeyWhenThePolicySkips(t *testing.T) {
	report := iacPolicyReport(t, iacColorWithShade(t, "shades"), Policy{Skip: []string{"IacColor.shade"}})
	for _, location := range []string{"IacThing.colors", "IacThing.mode"} {
		if !slices.ContainsFunc(report, func(item issue.Issue) bool {
			return item.Code == "IAC_HINT_INVALID" && strings.Contains(item.Message, `the key "shades", which is not a field`) && strings.Contains(item.Location, location)
		}) {
			t.Errorf("report = %v, want IAC_HINT_INVALID for the key \"shades\" at %s", report, location)
		}
	}
}

// iacArmRequiresKind gives IacSource a string discriminator kind, and makes the logs arm require
// kind == "logs", the shape of an arm that needs the discriminator value of its arm.
func iacArmRequiresKind(t *testing.T, field string) []byte {
	t.Helper()
	return iacSpec(t,
		"x-coralogix-iac: {armFixed: true}\n        metrics:",
		"x-coralogix-iac:\n            armFixed: true\n            requires: [{field: "+field+", equals: \"logs\"}]\n        kind: {type: string, x-coralogix-presence: true}\n        metrics:")
}

func iacPolicyReport(t *testing.T, spec []byte, p Policy) issue.Report {
	t.Helper()
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	return ValidateWithPolicy(doc, "IacThing", OperationIDs{}, p)
}

func TestIaCHintMayNameASiblingThatThePolicySkips(t *testing.T) {
	// A knob is a fact of the contract. A resource that skips the named sibling cannot set it, so
	// the knob does not apply there, and the name is still valid.
	tests := []struct {
		name string
		spec []byte
		skip []string
	}{
		{"an arm requires a skipped discriminator", iacArmRequiresKind(t, "kind"), []string{"IacSource.kind"}},
		{"top-level knobs name a skipped field", iacSpec(t), []string{"IacThing.note"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if report := iacPolicyReport(t, test.spec, Policy{Skip: test.skip}); len(report) != 0 {
				t.Fatalf("report = %v, want none", report)
			}
		})
	}
}

func TestIaCHintStillRejectsAStrangerWhenThePolicySkips(t *testing.T) {
	report := iacPolicyReport(t, iacArmRequiresKind(t, "kinds"), Policy{Skip: []string{"IacSource.kind"}})
	i := slices.IndexFunc(report, func(item issue.Issue) bool {
		return item.Code == "IAC_HINT_INVALID" && strings.Contains(item.Message, `"kinds" is not a sibling field`) && strings.Contains(item.Location, "source.logs")
	})
	if i < 0 {
		t.Fatalf("report = %v, want IAC_HINT_INVALID for \"kinds\" at source.logs", report)
	}
}

func TestIaCArmRequiresADiscriminatorSibling(t *testing.T) {
	if report := iacReport(t, iacArmRequiresKind(t, "kind")); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
}

func TestIaCUnknownKeyIsIgnored(t *testing.T) {
	// An older reader works with a newer fork: a key that it does not know is not an error.
	spec := iacSpec(t, `conflictsWith: [note]`, "conflictsWith: [note]\n            futureKnob: 7")
	if report := iacReport(t, spec); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
}

func TestIaCSiblingExtensionsKeepOtherCoralogixKeysOutOfRef(t *testing.T) {
	// x-coralogix-iac next to a $ref is allowed. Another x-coralogix key next to it is not.
	spec := iacSpec(t, "$ref: '#/components/schemas/IacMode'\n          x-coralogix-iac:", "$ref: '#/components/schemas/IacMode'\n          x-coralogix-collection: set\n          x-coralogix-iac:")
	if report := iacReport(t, spec); len(report) == 0 {
		t.Fatal("report is empty, want an issue for x-coralogix-collection next to a $ref")
	}
}

// The update example (the second one) follows the Update request: a field that Create requires
// and Update does not can be left out of it. The create example (the first one) cannot leave it out.
func TestIaCUpdateExampleFollowsUpdateRequiredness(t *testing.T) {
	update := func(examples string) []byte {
		return iacSpec(t,
			// The Replace body has its own color component, where color is optional.
			`$ref: '#/components/schemas/IacColor'}
                search: {$ref: '#/components/schemas/IacSearch'}
                source: {$ref: '#/components/schemas/IacSource'}
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema: {$ref: '#/components/schemas/IacThing'}
    delete:`, `$ref: '#/components/schemas/IacColorUpdate'}
                search: {$ref: '#/components/schemas/IacSearch'}
                source: {$ref: '#/components/schemas/IacSource'}
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema: {$ref: '#/components/schemas/IacThing'}
    delete:`,
			"    IacColor:\n", `    IacColorUpdate:
      type: object
      required: []
      properties:
        color: {type: string, minLength: 1, x-coralogix-presence: true}
    IacColor:
`,
			`- {"cpu": {"color": "#00ff00"}, "mem": {"color": "#0000ff"}}`, examples)
	}
	if report := iacReport(t, update(`- {"cpu": {}}`)); len(report) != 0 {
		t.Fatalf("report = %v, want none: the update example may omit color", report)
	}
	report := iacReport(t, iacSpec(t, `{"cpu": {"color": "#ff0000"}}`, `{"cpu": {}}`))
	if i := slices.IndexFunc(report, func(item issue.Issue) bool {
		return strings.Contains(item.Message, `examples[0].cpu does not set the required field "color"`)
	}); i < 0 {
		t.Fatalf("report = %v, want the create example to need color", report)
	}
}

// replaceTail is the end of the Replace request in the test spec. The text before it is the last
// property of the Replace body, so a test can give that request its own component.
const replaceTail = `
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema: {$ref: '#/components/schemas/IacThing'}
    delete:`

// A oneOf that Create requires and Update does not: the update example may set no arm, and the
// create example may not. It holds for a oneOf alone and for a oneOf group inside an object
// that has other fields.
func TestIaCUpdateExampleFollowsUpdateNoArmRule(t *testing.T) {
	for _, withField := range []bool{false, true} {
		extra := ""
		if withField {
			extra = "        label: {type: string, x-coralogix-presence: true}\n"
		}
		spec := func(examples string) []byte {
			return iacSpec(t,
				"source: {$ref: '#/components/schemas/IacSource'}"+replaceTail, "source: {$ref: '#/components/schemas/IacSourceUpdate'}"+replaceTail,
				"    IacLogs:\n", `    IacSourceUpdate:
      type: object
      required: []
      properties:
`+extra+`        logs: {$ref: '#/components/schemas/IacLogs'}
        metrics: {$ref: '#/components/schemas/IacMetrics'}
      oneOf:
        - required: [logs]
        - required: [metrics]
        - not:
            anyOf:
              - required: [logs]
              - required: [metrics]
    IacLogs:
`,
				"      required: []\n      properties:\n        logs:\n          $ref: '#/components/schemas/IacLogs'", "      required: []\n      properties:\n"+extra+"        logs:\n          $ref: '#/components/schemas/IacLogs'",
				"        source: {$ref: '#/components/schemas/IacSource'}\n    IacSearch:", "        source:\n          $ref: '#/components/schemas/IacSource'\n          x-coralogix-iac:\n            examples: "+examples+"\n    IacSearch:")
		}
		if report := iacReport(t, spec(`[{"logs": {"query": "a"}}, {}]`)); len(report) != 0 {
			t.Fatalf("with a field %t: report = %v, want none: Update allows no arm", withField, report)
		}
		report := iacReport(t, spec(`[{}, {}]`))
		if i := slices.IndexFunc(report, func(item issue.Issue) bool {
			return strings.Contains(item.Message, "examples[0] sets none of logs, metrics")
		}); i < 0 || len(report) != 1 {
			t.Fatalf("with a field %t: report = %v, want one issue: the create example needs an arm", withField, report)
		}
	}
}

// A field that Update does not have (it is immutable) cannot be in the update example.
func TestIaCUpdateExampleHasOnlyFieldsOfTheUpdateRequest(t *testing.T) {
	spec := func(update string) []byte {
		return iacSpec(t,
			"colors:\n                  type: object\n                  additionalProperties: {$ref: '#/components/schemas/IacColor'}\n                search: {$ref: '#/components/schemas/IacSearch'}\n                source: {$ref: '#/components/schemas/IacSource'}"+replaceTail,
			"colors:\n                  type: object\n                  additionalProperties: {$ref: '#/components/schemas/IacColorUpdate'}\n                search: {$ref: '#/components/schemas/IacSearch'}\n                source: {$ref: '#/components/schemas/IacSource'}"+replaceTail,
			"    IacColor:\n      type: object\n      required: [color]\n      properties:\n        color: {type: string, minLength: 1, x-coralogix-presence: true}\n",
			`    IacColorUpdate:
      type: object
      required: []
      properties:
        label: {type: string, x-coralogix-presence: true}
    IacColor:
      type: object
      required: [color]
      properties:
        color: {type: string, minLength: 1, x-coralogix-presence: true}
        label: {type: string, x-coralogix-presence: true}
`,
			`- {"cpu": {"color": "#00ff00"}, "mem": {"color": "#0000ff"}}`, "- "+update)
	}
	if report := iacReport(t, spec(`{"cpu": {"label": "x"}}`)); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
	report := iacReport(t, spec(`{"cpu": {"color": "#00ff00"}}`))
	if i := slices.IndexFunc(report, func(item issue.Issue) bool {
		return strings.Contains(item.Message, "examples[1].cpu.color is not in the Update request")
	}); i < 0 {
		t.Fatalf("report = %v, want the update example not to set color", report)
	}
}

// An example is for a request: examples[1] on a field that Update does not send has no use.
func TestIaCExampleForARequestWithoutTheField(t *testing.T) {
	// note is in Create only here: the Replace body loses it, so the field is immutable.
	spec := iacSpec(t,
		"                note: {type: string, x-coralogix-presence: true}\n                colors:\n                  type: object\n                  additionalProperties: {$ref: '#/components/schemas/IacColor'}\n                search: {$ref: '#/components/schemas/IacSearch'}\n                source: {$ref: '#/components/schemas/IacSource'}"+replaceTail,
		"                colors:\n                  type: object\n                  additionalProperties: {$ref: '#/components/schemas/IacColor'}\n                search: {$ref: '#/components/schemas/IacSearch'}\n                source: {$ref: '#/components/schemas/IacSource'}"+replaceTail)
	report := iacReport(t, spec)
	if i := slices.IndexFunc(report, func(item issue.Issue) bool {
		return strings.Contains(item.Message, "examples[1] is for the Update request, which does not have this field") && strings.HasSuffix(item.Location, "IacThing.note")
	}); i < 0 {
		t.Fatalf("report = %v, want an issue for examples[1] of note", report)
	}
}

// A request can hold a field under another name, and a collection in another wire shape than the
// model. The model cannot tell what the example means there, so it does not guess.
func TestIaCExampleKeepsToWhatTheModelKnows(t *testing.T) {
	str := &Type{Kind: String}
	renamed := &Type{Kind: Object, Fields: []*Field{{Name: "policyName", Type: str, Create: &Attrs{Required: true}, RequestPath: []string{"policy", "name"}}}}
	if got := iacValueProblemsOf(Policy{}, renamed, map[string]any{"name": "x"}, "e", false); len(got) != 0 {
		t.Errorf("renamed field: problems = %v, want none", got)
	}
	plain := &Type{Kind: Object, Fields: []*Field{{Name: "policyName", Type: str, Create: &Attrs{}}}}
	if got := iacValueProblemsOf(Policy{}, plain, map[string]any{"name": "x"}, "e", false); len(got) != 1 {
		t.Errorf("unknown key: problems = %v, want one", got)
	}
	// A set that the API holds as a map is written as a map.
	object := &Type{Kind: Object, Fields: []*Field{{Name: "a", Type: str, Create: &Attrs{}}}}
	set := &Type{Kind: Set, WireKind: Map, Elem: object}
	if got := iacValueProblemsOf(Policy{}, set, map[string]any{"k": map[string]any{"a": "x"}}, "e", false); len(got) != 0 {
		t.Errorf("set held as a map: problems = %v, want none", got)
	}
	set.WireKind = List
	if got := iacValueProblemsOf(Policy{}, set, map[string]any{"k": map[string]any{"a": "x"}}, "e", false); len(got) != 1 {
		t.Errorf("set held as a list: problems = %v, want one (not a list)", got)
	}
}

func TestIaCValueRequiresOnAFieldThatIsNotAnEnum(t *testing.T) {
	spec := iacSpec(t, `x-coralogix-iac:
            examples: ["alpha", "beta"]
            requiredByApi: true`, `x-coralogix-iac:
            examples: ["alpha", "beta"]
            requiredByApi: true
            valueRequires: [{value: X, untestable: "no"}]`)
	report := iacReport(t, spec)
	if !slices.ContainsFunc(report, func(item issue.Issue) bool {
		return item.Code == "IAC_HINT_INVALID" && strings.Contains(item.Message, "not an enum") && strings.Contains(item.Location, "IacThing.name")
	}) {
		t.Fatalf("report = %v, want IAC_HINT_INVALID at IacThing.name that says the field is not an enum", report)
	}
}

// A hint changes no schema: value_requires does not change the type of its field.
func TestIaCValueRequiresChangeNoType(t *testing.T) {
	r := iacResource(t)
	mode := iacField(t, r, "mode")
	if mode.Type.Kind != Enum || !slices.Equal(mode.Type.Values, []string{"IAC_MODE_FAST", "IAC_MODE_SAFE"}) {
		t.Fatalf("mode type = %+v, want the enum with its two values", mode.Type)
	}
}

// equals_any lists the values of the sibling that the API accepts next to the field. The reader keeps
// them as JSON values, and a valid list reports nothing.
func TestIaCRequiresEqualsAnyIsRead(t *testing.T) {
	spec := iacSpec(t, `equals: "IAC_MODE_FAST"`, `equalsAny: ["IAC_MODE_FAST", "IAC_MODE_SAFE"]`)
	if report := iacReport(t, spec); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "IacThing")
	if err != nil {
		t.Fatal(err)
	}
	want := []IaCRequires{{Field: "mode", EqualsAny: []any{"IAC_MODE_FAST", "IAC_MODE_SAFE"}}, {Field: "name"}}
	if got := iacField(t, r, "priority").IaC().Requires; !reflect.DeepEqual(got, want) {
		t.Fatalf("priority requires = %+v, want %+v", got, want)
	}
}

func TestIaCNeedsNothingAndUntestableAreRead(t *testing.T) {
	spec := iacSpec(t,
		`{value: IAC_MODE_SAFE, untestable: "needs a licence"}`, `{value: IAC_MODE_SAFE, needsNothing: true}`,
		`note: {type: string, x-coralogix-presence: true}`,
		`note: {type: string, x-coralogix-presence: true, x-coralogix-iac: {untestable: needs a real account}}`,
		`x-coralogix-iac: {examples: ["first note", "second note"]}`, `x-coralogix-iac: {untestable: needs a real account}`)
	if report := iacReport(t, spec); len(report) != 0 {
		t.Fatalf("issues = %v, want none", report)
	}
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "IacThing")
	if err != nil {
		t.Fatal(err)
	}
	mode := iacField(t, r, "mode").IaC()
	if got := mode.ValueRequires[1]; got.Value != "IAC_MODE_SAFE" || !got.NeedsNothing || got.Untestable != "" || len(got.Requires) != 0 {
		t.Errorf("mode value_requires[1] = %+v, want IAC_MODE_SAFE that needs nothing", got)
	}
	if note := iacField(t, r, "note").IaC(); note == nil || note.Untestable != "needs a real account" {
		t.Errorf("note hints = %+v, want untestable", note)
	}
}
