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
	"slices"
	"testing"
)

// allOfSearch writes the nested message the way the API contract does: an allOf wrapper of one
// $ref, in the Create request, the Replace request, and the response.
func allOfSearch(t *testing.T, extra ...string) []byte {
	t.Helper()
	const ref = "search: {$ref: '#/components/schemas/GadgetSearch'}"
	const wrapped = "search:\n                  allOf:\n                    - $ref: '#/components/schemas/GadgetSearch'"
	replacements := []string{
		"                " + ref, "                " + wrapped,
		"                " + ref, "                " + wrapped,
		"        " + ref, "        search:\n          allOf:\n            - $ref: '#/components/schemas/GadgetSearch'",
	}
	return gadgetSpec(t, append(replacements, extra...)...)
}

func newGadgetCodes(t *testing.T, spec []byte) []string {
	t.Helper()
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Compact(reportCodes(ValidateWithPolicy(doc, "Gadget", OperationIDs{}, Policy{})))
}

// A new resource can have a nested field with a server default in a message that its request
// reaches through an allOf wrapper. The model reads the default of the field itself.
func TestNestedServerDefaultThroughAllOfWrapper(t *testing.T) {
	spec := allOfSearch(t)
	if codes := newGadgetCodes(t, spec); len(codes) != 0 {
		t.Fatalf("codes = %v, want none", codes)
	}
	doc, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "Gadget")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(r.Fields, func(f *ResourceField) bool { return f.Name == "search" })
	if i < 0 {
		t.Fatal("no field search")
	}
	syntax := fieldNamed(r.Fields[i].Type.Fields, "syntax")
	if syntax == nil || syntax.Create == nil || syntax.Create.Default == nil || *syntax.Create.Default != "GADGET_SYNTAX_PLAIN" {
		t.Fatalf("search.syntax = %+v, want the create default", syntax)
	}
	if syntax.Update == nil || syntax.Update.Default == nil || *syntax.Update.Default != "GADGET_SYNTAX_PLAIN" {
		t.Fatalf("search.syntax update = %+v, want the update default", syntax.Update)
	}
}

func TestNestedServerDefaultThroughAllOfWrapperRules(t *testing.T) {
	tests := map[string]struct {
		replacements []string
		want         string // the code that the check must report, or "" for none
	}{
		"bool with presence": {
			[]string{"        syntax:\n          $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n", "        syntax:\n          $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n        fuzzy: {type: boolean, default: true, x-coralogix-presence: true}\n"},
			"",
		},
		"bool without presence": {
			[]string{"        syntax:\n          $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n", "        syntax:\n          $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n        fuzzy: {type: boolean, default: true}\n"},
			"NESTED_FIELD_DEFAULT_UNSUPPORTED",
		},
		"enum with a default next to the allOf wrapper": {
			[]string{"        syntax:\n          $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n", "        syntax:\n          allOf:\n            - $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n"},
			"",
		},
		"default only inside the allOf target": {
			[]string{
				"        syntax:\n          $ref: '#/components/schemas/GadgetSyntax'\n          default: GADGET_SYNTAX_PLAIN\n",
				"        syntax:\n          allOf:\n            - $ref: '#/components/schemas/GadgetSyntax'\n",
				"      enum: [GADGET_SYNTAX_UNSPECIFIED, GADGET_SYNTAX_PLAIN, GADGET_SYNTAX_REGEX]",
				"      default: GADGET_SYNTAX_PLAIN\n      enum: [GADGET_SYNTAX_UNSPECIFIED, GADGET_SYNTAX_PLAIN, GADGET_SYNTAX_REGEX]",
			},
			"NESTED_FIELD_DEFAULT_UNSUPPORTED",
		},
		"required field": {
			[]string{"required: [text]", "required: [text, syntax]"},
			"NESTED_FIELD_DEFAULT_UNSUPPORTED",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			codes := newGadgetCodes(t, allOfSearch(t, test.replacements...))
			if test.want == "" {
				if slices.Contains(codes, "NESTED_FIELD_DEFAULT_UNSUPPORTED") {
					t.Fatalf("codes = %v, want no NESTED_FIELD_DEFAULT_UNSUPPORTED", codes)
				}
				return
			}
			if !slices.Contains(codes, test.want) {
				t.Fatalf("codes = %v, want %s", codes, test.want)
			}
		})
	}
}

// A nested message that the request and the response share can hold a readOnly field. The request
// does not send it, so a new resource accepts it, as a released one does.
func TestNestedReadOnlyFieldOfASharedMessageIsAccepted(t *testing.T) {
	spec := allOfSearch(t, "        text: {type: string, minLength: 1, x-coralogix-presence: true}\n", "        text: {type: string, minLength: 1, x-coralogix-presence: true}\n        hits: {type: integer, format: int32, readOnly: true, minimum: 0, maximum: 1000}\n")
	if codes := newGadgetCodes(t, spec); slices.Contains(codes, "FIELD_LIFECYCLE_UNSUPPORTED") {
		t.Fatalf("codes = %v, want no FIELD_LIFECYCLE_UNSUPPORTED", codes)
	}
}
