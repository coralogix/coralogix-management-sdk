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

// keyThing is a resource whose Create body has an idempotency key. KEY is replaced by the property
// of the body, and WRAPPED by the Create body that holds it.
const keyThing = `openapi: 3.1.0
info: {title: t, version: 1.0.0}
paths:
  /v1/things:
    post:
      operationId: Svc_CreateThing
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                thing: {$ref: '#/components/schemas/ThingProperties'}
                KEY
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
  /v1/things/{id}:
    parameters: [{name: id, in: path, required: true, schema: {type: string}}]
    get:
      operationId: Svc_GetThing
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    put:
      operationId: Svc_UpdateThing
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                thing: {$ref: '#/components/schemas/ThingProperties'}
                UPDATEKEY
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    delete:
      operationId: Svc_DeleteThing
      responses: {'200': {description: ok, content: {application/json: {schema: {type: object}}}}}
components:
  schemas:
    ThingProperties:
      type: object
      required: [name]
      properties:
        name: {type: string, minLength: 1}
    Thing:
      type: object
      required: [id, name]
      properties:
        id: {type: string, readOnly: true}
        name: {type: string, minLength: 1}
`

func requestIDResource(t *testing.T, key, updateKey string) *Resource {
	t.Helper()
	spec := strings.Replace(keyThing, "KEY", key, 1)
	spec = strings.Replace(spec, "UPDATEKEY", updateKey, 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, RequestWrapper: "thing"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return r
}

// An optional string property requestId that only the Create body has is the idempotency key. It is
// beside the request wrapper, so it is no field of the resource, and the built resource names it.
func TestCreateRequestIDBesideTheWrapper(t *testing.T) {
	r := requestIDResource(t, "requestId: {type: string, pattern: '^[0-9a-f-]{36}$', minLength: 36, maxLength: 36}", "")
	if r.CreateRequestID != "requestId" {
		t.Fatalf("CreateRequestID = %q, want requestId", r.CreateRequestID)
	}
	for _, f := range r.Fields {
		if f.Name == "requestId" {
			t.Fatalf("the idempotency key is a resource field: %v", r.Fields)
		}
	}
}

// The snake case name is the key too.
func TestCreateRequestIDSnakeCase(t *testing.T) {
	r := requestIDResource(t, "request_id: {type: string}", "")
	if r.CreateRequestID != "request_id" {
		t.Fatalf("CreateRequestID = %q, want request_id", r.CreateRequestID)
	}
}

// Without a request wrapper the key sits among the fields of the Create body. It is still no field of
// the resource: the field checks and RequestOnlyFields leave it out.
func TestCreateRequestIDWithoutAWrapper(t *testing.T) {
	spec := strings.NewReplacer("KEY", "requestId: {type: string}", "UPDATEKEY", "",
		"thing: {$ref: '#/components/schemas/ThingProperties'}", "name: {type: string, minLength: 1}").Replace(keyThing)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	p := Policy{Existing: true}
	r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, p)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateRequestID != "requestId" {
		t.Fatalf("CreateRequestID = %q, want requestId", r.CreateRequestID)
	}
	if fields, err := RequestOnlyFields(doc, "Thing", OperationIDs{}, p); err != nil || slices.Contains(fields, "requestId") {
		t.Fatalf("RequestOnlyFields = %v, %v: the idempotency key is no request-only field", fields, err)
	}
	for _, i := range ValidateWithPolicy(doc, "Thing", OperationIDs{}, p) {
		if strings.Contains(i.Location, "requestId") {
			t.Fatalf("the idempotency key has the issue %s %s", i.Code, i.Location)
		}
	}
}

// A property that does not fit is no idempotency key. Another name, another type, a required
// property, or a property that Update has too is a field of the resource, and Build refuses it
// because the resource response does not have it.
func TestCreateRequestIDOnlyByTheRules(t *testing.T) {
	for name, key := range map[string]string{
		"another name":     "idempotencyKey: {type: string}",
		"an integer":       "requestId: {type: integer}",
		"an enum":          "requestId: {type: string, enum: [A, B]}",
		"required in body": "requestId: {type: string}\n              required: [requestId]",
	} {
		spec := strings.Replace(strings.Replace(keyThing, "KEY", key, 1), "UPDATEKEY", "", 1)
		doc, err := Load([]byte(spec))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, RequestWrapper: "thing"})
		if err == nil && r.CreateRequestID != "" {
			t.Fatalf("%s: CreateRequestID = %q, want none", name, r.CreateRequestID)
		}
	}
	// Update has the property too: it is a field of both requests, not a key of Create.
	spec := strings.Replace(strings.Replace(keyThing, "KEY", "requestId: {type: string}", 1), "UPDATEKEY", "requestId: {type: string}", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, RequestWrapper: "thing"}); err == nil && r.CreateRequestID != "" {
		t.Fatalf("CreateRequestID = %q although Update has the property", r.CreateRequestID)
	}
}

// A policy can name a request wrapper that the Create body does not have: the fields are then flat. The
// key is still found among them.
func TestCreateRequestIDWithAWrapperThatTheBodyLacks(t *testing.T) {
	spec := strings.NewReplacer("KEY", "requestId: {type: string}", "UPDATEKEY", "",
		"thing: {$ref: '#/components/schemas/ThingProperties'}", "name: {type: string, minLength: 1}").Replace(keyThing)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, RequestWrapper: "thing"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateRequestID != "requestId" {
		t.Fatalf("CreateRequestID = %q, want requestId", r.CreateRequestID)
	}
}
