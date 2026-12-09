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
	"strings"
	"testing"
)

// An API with `body: "*"` has no query parameters, so it sends the validate-only flag at the top
// level of the JSON body: among the fields, or beside the request wrapper. The model reads it in
// every shape, for Create, for Update, and for both. It is no field of the resource, and the check
// reports no issue on it.
func TestValidateOnlyInBodyIsFound(t *testing.T) {
	for _, shape := range keyShapes {
		for _, name := range []string{"validateOnly", "validate_only"} {
			flag := name + ": {type: boolean}"
			for _, c := range []struct {
				where          string
				create, update string
			}{
				{"create", flag, ""},
				{"update", "", flag},
				{"both", flag, flag},
			} {
				t.Run(shape.name+"/"+name+"/"+c.where, func(t *testing.T) {
					spec := strings.NewReplacer("FIELDS", shape.fields, "CREATE", c.create, "UPDATE", c.update, "REQUIRED", "").Replace(keyThing)
					doc, err := Load([]byte(spec))
					if err != nil {
						t.Fatal(err)
					}
					for _, i := range ValidateWithPolicy(doc, "Thing", OperationIDs{}, shape.policy) {
						if strings.Contains(i.Location, name) || i.Code == "VALIDATE_ONLY_INVALID" {
							t.Fatalf("the flag has the issue %s %s: %s", i.Code, i.Location, i.Message)
						}
					}
					if fields, err := RequestOnlyFields(doc, "Thing", OperationIDs{}, shape.policy); err != nil || slices.Contains(fields, name) {
						t.Fatalf("RequestOnlyFields = %v, %v: the flag is no request-only field", fields, err)
					}
					r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, shape.policy)
					if err != nil {
						t.Fatalf("Build: %v", err)
					}
					wantIn := func(set string) RequestLocation {
						if set == "" {
							return ""
						}
						return RequestInBody
					}
					if r.CreateValidateOnly != (c.create != "") || r.CreateValidateOnlyIn != wantIn(c.create) {
						t.Fatalf("create = %t in %q, want %t in %q", r.CreateValidateOnly, r.CreateValidateOnlyIn, c.create != "", wantIn(c.create))
					}
					if r.UpdateValidateOnly != (c.update != "") || r.UpdateValidateOnlyIn != wantIn(c.update) {
						t.Fatalf("update = %t in %q, want %t in %q", r.UpdateValidateOnly, r.UpdateValidateOnlyIn, c.update != "", wantIn(c.update))
					}
					for _, f := range r.Fields {
						if isValidateOnlyName(f.Name) {
							t.Fatalf("the flag is a field of the resource: %+v", f)
						}
					}
				})
			}
		}
	}
}

// A body flag that a tool cannot send as a dry-run flag fails the check and the generation with
// VALIDATE_ONLY_INVALID, as a bad query parameter does.
func TestValidateOnlyInBodyInvalid(t *testing.T) {
	queryFlag := "      parameters: [{name: validate_only, in: query, required: false, schema: {type: boolean}}]\n"
	cases := []struct {
		name, create, update, required, query string
	}{
		{"create required", "validateOnly: {type: boolean}", "", "required: [validateOnly]", ""},
		{"create not boolean", "validateOnly: {type: string}", "", "", ""},
		{"update not boolean", "", "validate_only: {type: integer}", "", ""},
		{"create readOnly", "validateOnly: {type: boolean, readOnly: true}", "", "", ""},
		{"both names", "validateOnly: {type: boolean}\n                validate_only: {type: boolean}", "", "", ""},
		{"query and body", "validateOnly: {type: boolean}", "", "", queryFlag},
	}
	for _, shape := range keyShapes {
		for _, c := range cases {
			t.Run(shape.name+"/"+c.name, func(t *testing.T) {
				spec := strings.NewReplacer("FIELDS", shape.fields, "CREATE", c.create, "UPDATE", c.update, "REQUIRED", c.required).Replace(keyThing)
				if c.query != "" {
					spec = strings.Replace(spec, "      operationId: Svc_CreateThing\n", "      operationId: Svc_CreateThing\n"+c.query, 1)
				}
				doc, err := Load([]byte(spec))
				if err != nil {
					t.Fatal(err)
				}
				if codes := reportCodes(ValidateWithPolicy(doc, "Thing", OperationIDs{}, shape.policy)); !slices.Contains(codes, "VALIDATE_ONLY_INVALID") {
					t.Fatalf("codes %v do not contain VALIDATE_ONLY_INVALID", codes)
				}
				_, err = BuildWithPolicy(doc, "Thing", OperationIDs{}, shape.policy)
				if err == nil {
					t.Fatal("Build accepts an invalid validate-only flag")
				}
				if code := buildIssue(err).Code; code != "VALIDATE_ONLY_INVALID" {
					t.Fatalf("Build error %v has code %s, want VALIDATE_ONLY_INVALID", err, code)
				}
			})
		}
	}
}

// Only the top level of the body holds the flag. A validateOnly inside the request wrapper is a
// field of the resource, as any other property there.
func TestValidateOnlyInsideTheWrapperIsAField(t *testing.T) {
	shape := keyShapes[1] // wrapped
	spec := strings.NewReplacer("FIELDS", shape.fields, "CREATE", "", "UPDATE", "", "REQUIRED", "").Replace(keyThing)
	spec = strings.Replace(spec, "      required: [name]\n      properties:\n        name: {type: string, minLength: 1}\n",
		"      required: [name]\n      properties:\n        name: {type: string, minLength: 1}\n        validateOnly: {type: boolean}\n", 1)
	spec = strings.Replace(spec, "        id: {type: string, readOnly: true}\n", "        id: {type: string, readOnly: true}\n        validateOnly: {type: boolean}\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, shape.policy)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateValidateOnly || r.UpdateValidateOnly || r.CreateValidateOnlyIn != "" || r.UpdateValidateOnlyIn != "" {
		t.Fatalf("create %t in %q, update %t in %q, want no flag", r.CreateValidateOnly, r.CreateValidateOnlyIn, r.UpdateValidateOnly, r.UpdateValidateOnlyIn)
	}
	if !slices.ContainsFunc(r.Fields, func(f *ResourceField) bool { return f.Name == "validateOnly" }) {
		t.Fatalf("the property inside the wrapper is no resource field: %v", r.Fields)
	}
}
