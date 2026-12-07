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
	"testing"
)

// An Update body without the wrapper property, next to a Create body that has it, is read as the
// resource itself. No file states it: the contract does. The file of the resource keeps its
// requestWrapper line when the API moves its Update from a wrapped PUT to a PATCH.
func TestUpdateWithoutTheWrapperIsUnwrapped(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "patchthing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	p := Policy{Existing: true, RequestWrapper: "thing", ClientSetID: true}
	if report := ValidateWithPolicy(doc, "PatchThing", OperationIDs{}, p); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
	r, err := BuildWithPolicy(doc, "PatchThing", OperationIDs{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Policy.UpdateUnwrapped || r.Policy.CreateUnwrapped || r.Policy.WrapperOf(true) != "thing" || r.Policy.WrapperOf(false) != "" {
		t.Fatalf("policy = %+v, want only the Create body wrapped", r.Policy)
	}
	if r.Update.RequestComponent != "" {
		t.Fatalf("Update.RequestComponent = %q, want none: the Update body is the resource", r.Update.RequestComponent)
	}
	for _, f := range r.Fields {
		if f.Name == "name" && (f.Create == nil || f.Update == nil) {
			t.Fatalf("name = %+v, want a field in Create (wrapped) and Update (flat body)", f)
		}
	}
}

// A Create body without the wrapper and an Update body with it stay as before: only Create is
// unwrapped.
func TestUnwrappedCreateIsNoUnwrappedUpdate(t *testing.T) {
	r := loadActionThing(t)
	if r.Policy.UpdateUnwrapped {
		t.Fatalf("policy = %+v, want the Update body wrapped", r.Policy)
	}
}
