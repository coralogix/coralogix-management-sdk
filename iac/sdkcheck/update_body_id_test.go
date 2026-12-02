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
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// bodyIDThing has an Update with no id in its path. The Update body holds the server-set id
// under the name thingId, while Get and the path call it id.
const bodyIDThing = `openapi: 3.1.0
info: {title: t, version: 1.0.0}
paths:
  /v1/things:
    post:
      operationId: Svc_CreateThing
      tags: [Things Service]
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                name: {type: string, minLength: 1}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    put:
      operationId: Svc_UpdateThing
      tags: [Things Service]
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                thingId: {type: string}
                name: {type: string, minLength: 1}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
  /v1/things/{id}:
    parameters: [{name: id, in: path, required: true, schema: {type: string}}]
    get:
      operationId: Svc_GetThing
      tags: [Things Service]
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    delete:
      operationId: Svc_DeleteThing
      tags: [Things Service]
      responses: {'200': {description: ok, content: {application/json: {schema: {type: object}}}}}
components:
  schemas:
    Thing:
      type: object
      properties:
        id: {type: string}
        name: {type: string, minLength: 1}
`

func bodyIDNames(t *testing.T, spec string, updateNames map[string]string) []Ref {
	t.Helper()
	doc, err := model.Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	policy := model.Policy{
		Existing: true, UpdateIDInBody: true, ServerSetID: true,
		ReadOnly: []string{"Thing.id"}, UpdateNames: updateNames,
	}
	r, err := model.BuildWithPolicy(doc, "Thing", model.OperationIDs{}, policy)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := Names(r, "Things Service", "example/sdk", nil)
	if err != nil {
		t.Fatal(err)
	}
	return refs
}

func bodyIDRef(refs []Ref) (Ref, bool) {
	for _, ref := range refs {
		if ref.Path == "update.body.id" && ref.Kind == KindField {
			return ref, true
		}
	}
	return Ref{}, false
}

// An updateAs line on a server-set body id names the SDK field that Update sets. The path keeps
// the resource name of the id, so the generator finds the ref the same way with or without the line.
func TestServerSetBodyIDUsesUpdateName(t *testing.T) {
	ref, ok := bodyIDRef(bodyIDNames(t, bodyIDThing, map[string]string{"Thing.id": "thingId"}))
	if !ok {
		t.Fatal("no update.body.id ref")
	}
	if ref.Owner != "SvcUpdateThingRequest" || ref.Name != "ThingId" {
		t.Errorf("update.body.id = %s.%s, want SvcUpdateThingRequest.ThingId", ref.Owner, ref.Name)
	}
}

// Without the line, the body holds the id under the name of the resource field.
func TestServerSetBodyIDWithoutUpdateName(t *testing.T) {
	spec := strings.Replace(bodyIDThing, "                thingId: {type: string}\n", "                id: {type: string}\n", 1)
	ref, ok := bodyIDRef(bodyIDNames(t, spec, nil))
	if !ok {
		t.Fatal("no update.body.id ref")
	}
	if ref.Owner != "SvcUpdateThingRequest" || ref.Name != "Id" {
		t.Errorf("update.body.id = %s.%s, want SvcUpdateThingRequest.Id", ref.Owner, ref.Name)
	}
}

// The generated Update sets the id on the body itself, so an id inside an object of the body is
// refused with a message instead of naming a field that the body does not have.
func TestServerSetBodyIDInsideObject(t *testing.T) {
	spec := strings.Replace(bodyIDThing, "                thingId: {type: string}\n", "                meta: {$ref: '#/components/schemas/Meta'}\n", 1)
	spec += "    Meta:\n      type: object\n      properties:\n        thingId: {type: string}\n"
	doc, err := model.Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	policy := model.Policy{
		Existing: true, UpdateIDInBody: true, ServerSetID: true,
		ReadOnly: []string{"Thing.id"}, UpdateNames: map[string]string{"Thing.id": "meta.thingId"},
	}
	r, err := model.BuildWithPolicy(doc, "Thing", model.OperationIDs{}, policy)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Names(r, "Things Service", "example/sdk", nil)
	if err == nil || !strings.Contains(err.Error(), `"meta.thingId", inside an object`) {
		t.Fatalf("err = %v, want the nested id refused", err)
	}
}
