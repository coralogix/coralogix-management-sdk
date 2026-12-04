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
	"slices"
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
)

const (
	slotID       = "id: {type: string, x-coralogix-presence: true}"
	createSlots  = "type: array\n                  items: {$ref: '#/components/schemas/CreateSlot'}"
	updateSlots  = "type: array\n                  items: {$ref: '#/components/schemas/UpdateSlot'}"
	responseList = "type: array\n          items: {$ref: '#/components/schemas/Slot'}"
	updateSlot   = "    UpdateSlot:\n      type: object\n      required: [label]\n"
)

// widgetSpec reads testdata/echo.yaml: a new resource with a list of items whose id only the Update
// item and the response have. It replaces every occurrence of each old text, in pairs.
func widgetSpec(t *testing.T, replacements ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "echo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	spec := string(data)
	for i := 0; i < len(replacements); i += 2 {
		if !strings.Contains(spec, replacements[i]) {
			t.Fatalf("the spec has no %q", replacements[i])
		}
		spec = strings.ReplaceAll(spec, replacements[i], replacements[i+1])
	}
	return []byte(spec)
}

func widgetIssues(t *testing.T, spec []byte) issue.Report {
	t.Helper()
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	return ValidateWithPolicy(doc, "Widget", OperationIDs{}, Policy{})
}

func widgetItem(t *testing.T, spec []byte) *Type {
	t.Helper()
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "Widget")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(r.Fields, func(f *ResourceField) bool { return f.Name == "slots" })
	if i < 0 {
		t.Fatal("no slots field")
	}
	return r.Fields[i].Type.Elem
}

func TestEchoOnUpdateIsAccepted(t *testing.T) {
	tests := map[string][]string{
		"list item with a string id": nil,
		"set item with a string id": {
			createSlots, createSlots + "\n                  uniqueItems: true\n                  x-coralogix-collection: set",
			updateSlots, updateSlots + "\n                  uniqueItems: true\n                  x-coralogix-collection: set",
			responseList, responseList + "\n          uniqueItems: true\n          x-coralogix-collection: set",
		},
		"list item with an integer id": {slotID, "id: {type: integer, format: int64, x-coralogix-presence: true}"},
	}
	for name, replacements := range tests {
		t.Run(name, func(t *testing.T) {
			spec := widgetSpec(t, replacements...)
			if report := widgetIssues(t, spec); len(report) != 0 {
				t.Fatal(report)
			}
			item := widgetItem(t, spec)
			id := fieldNamed(item.Fields, "id")
			if id.Behavior != EchoOnUpdate || !id.EchoesOnUpdate() || id.Create != nil || id.Update == nil {
				t.Fatalf("id: behavior %q create %v update %v, want %q only in Update", id.Behavior, id.Create, id.Update, EchoOnUpdate)
			}
			if label := fieldNamed(item.Fields, "label"); label.Behavior != Normal || label.EchoesOnUpdate() {
				t.Fatalf("label behavior = %q, want %q", label.Behavior, Normal)
			}
			if got := fieldNames(item.CreateType()); !slices.Equal(got, []string{"label"}) {
				t.Errorf("Create item fields = %v, want only label", got)
			}
			if got := fieldNames(item.UpdateType()); !slices.Equal(got, []string{"id", "label"}) {
				t.Errorf("Update item fields = %v, want id and label", got)
			}
			if got := fieldNamed(item.UpdateType().Fields, "id").Behavior; got != EchoOnUpdate {
				t.Errorf("the Update item id behavior = %q, want %q", got, EchoOnUpdate)
			}
		})
	}
}

// When Create has the id too, it is a normal field, and nothing is echoed.
func TestEchoOnUpdateNeedsAnUpdateOnlyField(t *testing.T) {
	spec := widgetSpec(t, "    CreateSlot:\n      type: object\n      required: [label]\n      properties:\n", "    CreateSlot:\n      type: object\n      required: [label]\n      properties:\n        "+slotID+"\n")
	if report := widgetIssues(t, spec); len(report) != 0 {
		t.Fatal(report)
	}
	id := fieldNamed(widgetItem(t, spec).Fields, "id")
	if id.Behavior != Normal || id.EchoesOnUpdate() {
		t.Fatalf("id behavior = %q, want %q", id.Behavior, Normal)
	}
}

func TestEchoOnUpdateRefusals(t *testing.T) {
	idBox := "components:\n  schemas:\n    IdBox:\n      type: object\n      required: [value]\n      properties:\n        value: {type: string, x-coralogix-presence: true}\n"
	tests := map[string]struct {
		replacements []string
		code, at     string
	}{
		"the Update request requires it": {
			[]string{updateSlot + "      properties:\n        " + slotID, "    UpdateSlot:\n      type: object\n      required: [label, id]\n      properties:\n        " + slotID},
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Widget.slots[].id",
		},
		"the response does not require it": {
			[]string{"required: [id, label]", "required: [label]"},
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Widget.slots[].id",
		},
		"it is not a string or an integer": {
			[]string{slotID, "id: {type: boolean, x-coralogix-presence: true}"},
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Widget.slots[].id",
		},
		"it is an object": {
			[]string{slotID, "id: {$ref: '#/components/schemas/IdBox'}", "components:\n  schemas:\n", idBox},
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Widget.slots[].id",
		},
		"the item is a map value": {
			[]string{
				createSlots, "type: object\n                  additionalProperties: {$ref: '#/components/schemas/CreateSlot'}",
				updateSlots, "type: object\n                  additionalProperties: {$ref: '#/components/schemas/UpdateSlot'}",
				responseList, "type: object\n          additionalProperties: {$ref: '#/components/schemas/Slot'}",
			},
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Widget.slots{}.id",
		},
		"it is a field of an object inside an item": {
			[]string{
				"        label: {type: string, minLength: 1, x-coralogix-presence: true}\n    CreateSlot:", "        label: {type: string, minLength: 1, x-coralogix-presence: true}\n        meta:\n          type: object\n          required: [id]\n          properties:\n            " + slotID + "\n            note: {type: string, x-coralogix-presence: true}\n    CreateSlot:",
				"      required: [label]\n      properties:\n        label: {type: string, minLength: 1, x-coralogix-presence: true}\n    UpdateSlot:", "      required: [label]\n      properties:\n        label: {type: string, minLength: 1, x-coralogix-presence: true}\n        meta:\n          type: object\n          properties:\n            note: {type: string, x-coralogix-presence: true}\n    UpdateSlot:",
				"      required: [label]\n      properties:\n        id: {type: string, x-coralogix-presence: true}\n        label: {type: string, minLength: 1, x-coralogix-presence: true}\n",
				"      required: [label]\n      properties:\n        id: {type: string, x-coralogix-presence: true}\n        label: {type: string, minLength: 1, x-coralogix-presence: true}\n        meta:\n          type: object\n          properties:\n            " + slotID + "\n            note: {type: string, x-coralogix-presence: true}\n",
			},
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Widget.slots[].meta.id",
		},
		"it is a top-level field": {
			[]string{
				"                name: {type: string, minLength: 1, x-coralogix-presence: true}\n                slots:\n                  " + updateSlots, "                name: {type: string, minLength: 1, x-coralogix-presence: true}\n                revision: {type: string, x-coralogix-presence: true}\n                slots:\n                  " + updateSlots,
				"        slots:\n          " + responseList, "        revision: {type: string, x-coralogix-presence: true}\n        slots:\n          " + responseList,
			},
			"FIELD_LIFECYCLE_UNSUPPORTED", "components.schemas.Widget.revision",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var found []issue.Issue
			for _, item := range widgetIssues(t, widgetSpec(t, test.replacements...)) {
				if item.Location == test.at {
					found = append(found, item)
				}
			}
			if len(found) != 1 || found[0].Code != test.code {
				t.Fatalf("issues at %s = %v, want one %s", test.at, found, test.code)
			}
		})
	}
}

// An arm of a oneOf is never an echoed id. The rule is the one that Build and Validate share.
func TestEchoOnUpdateRefusesAnArm(t *testing.T) {
	f := &Field{Name: "id", Type: &Type{Kind: String}, Attrs: Attrs{Required: true}, Update: &Attrs{}}
	item := &Type{Kind: Object, Fields: []*Field{f}}
	if reason := echoOnUpdateRefusal(item, f, true); reason != "" {
		t.Fatalf("a plain item id is refused: %s", reason)
	}
	item.Groups = []OneOfGroup{{Arms: []string{"id", "other"}}}
	if reason := echoOnUpdateRefusal(item, f, true); !strings.Contains(reason, "oneOf") {
		t.Fatalf("reason = %q, want the arm of a oneOf refused", reason)
	}
	item.Groups, item.Kind = nil, OneOf
	if reason := echoOnUpdateRefusal(item, f, true); !strings.Contains(reason, "oneOf") {
		t.Fatalf("reason = %q, want the arm of a oneOf type refused", reason)
	}
}
