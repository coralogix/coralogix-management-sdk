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

const requestIDThing = `openapi: 3.1.0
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
                requestId: {type: string}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
  /v1/things/{id}:
    parameters: [{name: id, in: path, required: true, schema: {type: string}}]
    get:
      operationId: Svc_GetThing
      tags: [Things Service]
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
                name: {type: string, minLength: 1}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    delete:
      operationId: Svc_DeleteThing
      tags: [Things Service]
      responses: {'200': {description: ok, content: {application/json: {schema: {type: object}}}}}
components:
  schemas:
    Thing:
      type: object
      required: [id, name]
      properties:
        id: {type: string, readOnly: true}
        name: {type: string, minLength: 1}
`

// An idempotency key of the Create body needs the SDK field that holds it and the helper that
// reads the HTTP status of an error. Without a key, the generated code needs neither.
func TestCreateRequestIDSDKNames(t *testing.T) {
	refs := func(spec string) []Ref {
		t.Helper()
		doc, err := model.Load([]byte(spec))
		if err != nil {
			t.Fatal(err)
		}
		r, err := model.BuildWithPolicy(doc, "Thing", model.OperationIDs{}, model.Policy{Existing: true})
		if err != nil {
			t.Fatal(err)
		}
		out, err := Names(r, "Things Service", "example/sdk", nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	has := func(list []Ref, path, name string) bool {
		for _, ref := range list {
			if ref.Path == path && ref.Name == name {
				return true
			}
		}
		return false
	}
	with := refs(requestIDThing)
	if !has(with, "create.body.requestId", "RequestId") {
		t.Fatalf("no SDK field for the idempotency key in %v", with)
	}
	if !has(with, "cxsdk.errors", "Code") {
		t.Fatalf("no cxsdk.Code in %v", with)
	}
	without := refs(strings.Replace(requestIDThing, "                requestId: {type: string}\n", "", 1))
	if has(without, "create.body.requestId", "RequestId") || has(without, "cxsdk.errors", "Code") {
		t.Fatalf("a resource without a key has key names: %v", without)
	}
}

// An idempotency key in the query of Create needs the setter of the request builder, named after
// the key, and no field of a body type.
func TestCreateRequestIDInQuerySDKNames(t *testing.T) {
	spec := strings.Replace(requestIDThing, "                requestId: {type: string}\n", "", 1)
	spec = strings.Replace(spec, "      tags: [Things Service]\n      requestBody:\n", "      tags: [Things Service]\n      parameters: [{name: request_id, in: query, required: false, schema: {type: string}}]\n      requestBody:\n", 1)
	doc, err := model.Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err := model.BuildWithPolicy(doc, "Thing", model.OperationIDs{}, model.Policy{Existing: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.CreateRequestIDIn != model.RequestInQuery {
		t.Fatalf("CreateRequestIDIn = %q, want the query", r.CreateRequestIDIn)
	}
	refs, err := Names(r, "Things Service", "example/sdk", nil)
	if err != nil {
		t.Fatal(err)
	}
	var setter *Ref
	for i, ref := range refs {
		if strings.HasPrefix(ref.Path, "create.body.request") {
			t.Fatalf("a body field for a key in the query: %+v", ref)
		}
		if ref.Path == "create.request_id" {
			setter = &refs[i]
		}
	}
	if setter == nil || setter.Name != "RequestId" || setter.Kind != KindMethod || !strings.HasPrefix(setter.Want, "func(requestId string) ") {
		t.Fatalf("setter = %+v, want the method RequestId(requestId string) of the builder", setter)
	}
	found := false
	for _, ref := range refs {
		found = found || ref.Path == "cxsdk.errors" && ref.Name == "Code"
	}
	if !found {
		t.Fatalf("no cxsdk.Code in %v", refs)
	}
}
