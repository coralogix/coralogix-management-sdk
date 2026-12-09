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

package sdkcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// The validate-only setter has one name, ValidateOnly, for both parameter names. It is a method of
// the request builder, like the update-mask setter, so a missing one is reported the same way.
func TestNamesHaveTheValidateOnlySetter(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "model", "testdata", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.Replace(string(data), "      operationId: ThingsService_CreateThing\n",
		"      operationId: ThingsService_CreateThing\n      parameters:\n        - name: validate_only\n          in: query\n          schema: {type: boolean}\n", 1)
	spec = strings.Replace(spec, "        - name: updateMask\n",
		"        - name: validateOnly\n          in: query\n          schema: {type: boolean}\n        - name: updateMask\n", 1)
	if spec == string(data) {
		t.Fatal("cannot add the parameters")
	}
	doc, err := model.Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err := model.Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	refs, err := Names(r, "Things Service", "example.com/sdk", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Ref{}
	for _, ref := range refs {
		got[ref.Path] = ref
	}
	for path, builder := range map[string]string{
		"create.validateOnly": "ApiThingsServiceCreateThingRequest",
		"update.validateOnly": "ApiThingsServiceUpdateThingRequest",
	} {
		ref, ok := got[path]
		if !ok {
			t.Fatalf("no ref %s", path)
		}
		want := Ref{Path: path, Kind: KindMethod, Pkg: ref.Pkg, Owner: builder, Name: "ValidateOnly",
			Want: "func(validateOnly bool) " + builder, Rule: RuleParameter}
		if ref != want {
			t.Errorf("ref %s = %+v, want %+v", path, ref, want)
		}
		if mask := got["update.mask"]; ref.Kind != mask.Kind || ref.Rule != mask.Rule {
			t.Errorf("ref %s is %s/%s, the mask setter is %s/%s", path, ref.Kind, ref.Rule, mask.Kind, mask.Rule)
		}
	}
	for _, path := range []string{"create.body.validateOnly", "update.body.validateOnly"} {
		if ref, ok := got[path]; ok {
			t.Errorf("a body field for a query parameter: %+v", ref)
		}
	}
}

func TestNamesWithoutValidateOnlyHaveNoSetter(t *testing.T) {
	for _, ref := range thingNames(t, nil) {
		if strings.HasSuffix(ref.Path, ".validateOnly") {
			t.Errorf("ref %s: the contract has no validate-only parameter", ref.Path)
		}
	}
}

// A validate-only flag in the body is the field ValidateOnly (*bool) of the body type, for both
// names. It has no setter of the request builder. Create and Update each get their own name.
func TestNamesHaveTheValidateOnlyBodyField(t *testing.T) {
	for _, name := range []string{"validateOnly", "validate_only"} {
		t.Run(name, func(t *testing.T) {
			spec := strings.Replace(requestIDThing, "                requestId: {type: string}\n", "                "+name+": {type: boolean}\n", 1)
			spec = strings.Replace(spec, "              properties:\n                name: {type: string, minLength: 1}\n      responses",
				"              properties:\n                name: {type: string, minLength: 1}\n                "+name+": {type: boolean}\n      responses", 1)
			doc, err := model.Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			r, err := model.BuildWithPolicy(doc, "Thing", model.OperationIDs{}, model.Policy{Existing: true})
			if err != nil {
				t.Fatal(err)
			}
			if r.CreateValidateOnlyIn != model.RequestInBody || r.UpdateValidateOnlyIn != model.RequestInBody {
				t.Fatalf("create in %q, update in %q, want the body", r.CreateValidateOnlyIn, r.UpdateValidateOnlyIn)
			}
			refs, err := Names(r, "Things Service", "example/sdk", nil)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]Ref{}
			for _, ref := range refs {
				got[ref.Path] = ref
			}
			for _, call := range []string{"create", "update"} {
				if ref, ok := got[call+".validateOnly"]; ok {
					t.Errorf("a setter for a flag in the body: %+v", ref)
				}
				ref, ok := got[call+".body.validateOnly"]
				if !ok {
					t.Fatalf("no ref %s.body.validateOnly", call)
				}
				owner := got[call+".body"].Name
				want := Ref{Path: call + ".body.validateOnly", Kind: KindField, Pkg: ref.Pkg, Owner: owner, Name: "ValidateOnly", Want: "*bool", Rule: RuleProperty}
				if owner == "" || ref != want {
					t.Errorf("ref = %+v, want %+v", ref, want)
				}
			}
		})
	}
}
