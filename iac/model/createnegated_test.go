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

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// negatePolicy is the rule set of testdata/negatething.yaml: Create sends the flag as disabled,
// negated, and Update and Get hold it as enabled.
func negatePolicy() Policy {
	return Policy{
		Existing:                     true,
		CustomMethods:                true,
		UpdateIDInBody:               true,
		CreateResponseOnlyIDProperty: "id",
		RequestNames:                 map[string]string{"NegateThing.enabled": "disabled"},
		UpdateNames:                  map[string]string{"NegateThing.enabled": "enabled"},
		CreateNegated:                []string{"NegateThing.enabled"},
		Operations: OperationIDs{
			Create: "NegateThingsService_CreateNegateThing", Get: "NegateThingsService_GetNegateThing",
			Update: "NegateThingsService_UpdateNegateThing", Delete: "NegateThingsService_DeleteNegateThing",
		},
	}
}

func negateDoc(t *testing.T) *v3.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "negatething.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func negateCodes(t *testing.T, p Policy) []string {
	t.Helper()
	return slices.Compact(reportCodes(ValidateWithPolicy(negateDoc(t), "NegateThing", OperationIDs{}, p)))
}

// Create sends disabled, negated; Update and Get keep enabled. The contract checks pass, and the
// field records both paths and that only Create negates.
func TestCreateNegatedField(t *testing.T) {
	if got := negateCodes(t, negatePolicy()); len(got) != 0 {
		t.Fatalf("issues = %v, want none", got)
	}
	r, err := BuildWithPolicy(negateDoc(t), "NegateThing", OperationIDs{}, negatePolicy())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range r.Fields {
		names = append(names, f.Name)
	}
	if !slices.Equal(names, []string{"id", "name", "enabled", "note"}) {
		t.Fatalf("fields = %v, want the resource fields: no disabled", names)
	}
	f := renameField(t, r, "enabled")
	if f.Behavior != Normal || f.Create == nil || f.Update == nil || !f.InGet {
		t.Errorf("enabled: behavior %s, create %+v, update %+v, InGet %t, want a managed field", f.Behavior, f.Create, f.Update, f.InGet)
	}
	if !f.CreateNegated || f.RequestPathOf(false) != "disabled" || f.RequestPathOf(true) != "enabled" {
		t.Errorf("enabled: CreateNegated %t, create path %q, update path %q, want true, disabled, enabled", f.CreateNegated, f.RequestPathOf(false), f.RequestPathOf(true))
	}
	if f.Type == nil || f.Type.Kind != Bool {
		t.Errorf("enabled type = %+v, want a boolean", f.Type)
	}
	if note := renameField(t, r, "note"); note.CreateNegated {
		t.Error("note.CreateNegated = true")
	}
}

// Without the line the field is the same, and nothing is negated.
func TestCreateNegatedAbsentChangesNothing(t *testing.T) {
	p := negatePolicy()
	p.CreateNegated = nil
	if got := negateCodes(t, p); len(got) != 0 {
		t.Fatalf("issues = %v, want none", got)
	}
	r, err := BuildWithPolicy(negateDoc(t), "NegateThing", OperationIDs{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if f := renameField(t, r, "enabled"); f.CreateNegated || f.RequestPathOf(false) != "disabled" {
		t.Errorf("enabled: CreateNegated %t, create path %q", f.CreateNegated, f.RequestPathOf(false))
	}
}

func TestCreateNegatedIssues(t *testing.T) {
	tests := map[string]struct {
		edit func(*Policy)
		want string
	}{
		"not a boolean": {
			edit: func(p *Policy) { p.CreateNegated = []string{"NegateThing.name"} },
			want: "CREATE_NEGATED_UNSUPPORTED",
		},
		"not in Create": {
			// id is in Update and Get, and Create does not send it.
			edit: func(p *Policy) { p.CreateNegated = []string{"NegateThing.id"} },
			want: "CREATE_NEGATED_UNSUPPORTED",
		},
		"another component": {
			edit: func(p *Policy) { p.CreateNegated = []string{"Other.enabled"} },
			want: "CREATE_NEGATED_UNSUPPORTED",
		},
		"no such field": {
			edit: func(p *Policy) { p.CreateNegated = []string{"NegateThing.missing"} },
			want: "CREATE_NEGATED_UNKNOWN_FIELD",
		},
		"new resource": {
			edit: func(p *Policy) { p.Existing = false },
			want: "CREATE_NEGATED_UNSUPPORTED",
		},
		"no requestAs": {
			edit: func(p *Policy) { delete(p.RequestNames, "NegateThing.enabled") },
			want: "CREATE_NEGATED_UNSUPPORTED",
		},
		"skipped field": {
			edit: func(p *Policy) { p.Skip = []string{"NegateThing.enabled"} },
			want: "OVERRIDE_UNUSED",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := negatePolicy()
			tc.edit(&p)
			if got := negateCodes(t, p); !slices.Contains(got, tc.want) {
				t.Fatalf("issues = %v, want %s", got, tc.want)
			}
		})
	}
}

// Build refuses a createNegate line on a field that is not a boolean.
func TestCreateNegatedBuildRefusesAField(t *testing.T) {
	p := negatePolicy()
	p.CreateNegated = []string{"NegateThing.name"}
	if _, err := BuildWithPolicy(negateDoc(t), "NegateThing", OperationIDs{}, p); err == nil {
		t.Fatal("Build accepted createNegate on a string field")
	}
}

// negateDefaultsSpec declares the server default of the flag in each schema, in the terms of the
// schema: Create sends disabled, so false there is true for enabled.
func negateDefaultsSpec(t *testing.T, create string) *v3.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "negatething.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	spec := string(data)
	for _, r := range [][2]string{
		{"disabled: {type: boolean, x-coralogix-presence: true}", "disabled: {type: boolean, default: " + create + ", x-coralogix-presence: true}"},
		{"enabled: {type: boolean, x-coralogix-presence: true}", "enabled: {type: boolean, default: true, x-coralogix-presence: true}"},
	} {
		if !strings.Contains(spec, r[0]) {
			t.Fatalf("the spec has no %q", r[0])
		}
		spec = strings.ReplaceAll(spec, r[0], r[1])
	}
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// The default of the Create field is compared in the terms of the resource field: disabled false and
// enabled true are one default, and disabled true is another.
func TestCreateNegatedDefaultIsNegated(t *testing.T) {
	doc := negateDefaultsSpec(t, "false")
	if got := slices.Compact(reportCodes(ValidateWithPolicy(doc, "NegateThing", OperationIDs{}, negatePolicy()))); len(got) != 0 {
		t.Fatalf("issues = %v, want none: disabled false is enabled true", got)
	}
	r, err := BuildWithPolicy(doc, "NegateThing", OperationIDs{}, negatePolicy())
	if err != nil {
		t.Fatal(err)
	}
	f := renameField(t, r, "enabled")
	if f.Create.Default == nil || *f.Create.Default != "true" || f.Update.Default == nil || *f.Update.Default != "true" {
		t.Errorf("enabled defaults: create %v, update %v, want true in both", f.Create.Default, f.Update.Default)
	}

	other := negateDefaultsSpec(t, "true")
	if got := slices.Compact(reportCodes(ValidateWithPolicy(other, "NegateThing", OperationIDs{}, negatePolicy()))); !slices.Contains(got, "FIELD_DEFAULT_CONTRACT_INCONSISTENT") {
		t.Fatalf("issues = %v, want FIELD_DEFAULT_CONTRACT_INCONSISTENT: disabled true is enabled false, Update says true", got)
	}
	// Without the line the same contract is inconsistent: false against true.
	p := negatePolicy()
	p.CreateNegated = nil
	if got := slices.Compact(reportCodes(ValidateWithPolicy(doc, "NegateThing", OperationIDs{}, p))); !slices.Contains(got, "FIELD_DEFAULT_CONTRACT_INCONSISTENT") {
		t.Fatalf("issues without createNegate = %v, want FIELD_DEFAULT_CONTRACT_INCONSISTENT", got)
	}
}
