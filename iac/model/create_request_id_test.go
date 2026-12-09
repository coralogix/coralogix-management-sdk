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

// keyThing is a resource whose Create body has the properties CREATE, and whose Update body has the
// properties UPDATE. FIELDS is the resource part of both bodies: the property `name`, or the wrapper
// `thing` that holds it.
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
              REQUIRED
              properties:
                FIELDS
                CREATE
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
                FIELDS
                UPDATE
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
    Mode: {type: string, enum: [MODE_UNSPECIFIED, MODE_A]}
    Thing:
      type: object
      required: [id, name]
      properties:
        id: {type: string, readOnly: true}
        name: {type: string, minLength: 1}
`

// keyShape says where the resource sits in the request bodies.
type keyShape struct {
	name   string
	fields string
	policy Policy
}

var keyShapes = []keyShape{
	{"flat", "name: {type: string, minLength: 1}", Policy{Existing: true}},
	{"wrapped", "thing: {$ref: '#/components/schemas/ThingProperties'}", Policy{Existing: true, RequestWrapper: "thing"}},
	// The policy names a wrapper that the bodies do not have: the fields are flat.
	{"missing wrapper", "name: {type: string, minLength: 1}", Policy{Existing: true, RequestWrapper: "thing"}},
}

// buildKeyThing builds keyThing in a shape, with the Create properties, the Update properties, and the
// required line of the Create body.
func buildKeyThing(t *testing.T, shape keyShape, create, update, required string) (*Resource, error) {
	t.Helper()
	spec := strings.NewReplacer("FIELDS", shape.fields, "CREATE", create, "UPDATE", update, "REQUIRED", required).Replace(keyThing)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	return BuildWithPolicy(doc, "Thing", OperationIDs{}, shape.policy)
}

// An optional plain string named requestId that only the Create body has is the idempotency key, in
// every shape. It is no field of the resource, and the built resource names it.
func TestCreateRequestIDIsFound(t *testing.T) {
	for _, shape := range keyShapes {
		for _, name := range []string{"requestId", "request_id"} {
			t.Run(shape.name+"/"+name, func(t *testing.T) {
				r, err := buildKeyThing(t, shape, name+": {type: string, minLength: 36, maxLength: 36}", "", "")
				if err != nil {
					t.Fatalf("Build: %v", err)
				}
				if r.CreateRequestID != name || r.CreateRequestIDIn != RequestInBody {
					t.Fatalf("key = %q in %q, want %q in %q", r.CreateRequestID, r.CreateRequestIDIn, name, RequestInBody)
				}
				for _, f := range r.Fields {
					if f.Name == name {
						t.Fatalf("the idempotency key is a resource field: %v", r.Fields)
					}
				}
			})
		}
	}
}

// A property that does not fit is no key. The field checks and RequestOnlyFields see it again, as
// they did before: with a flat body Build refuses it, because the resource response does not have it.
// With a wrapper the property sits beside the wrapper, which Build does not read, so Build passes.
func TestCreateRequestIDOnlyByTheRules(t *testing.T) {
	cases := []struct {
		name, create, update, required string
	}{
		{"another name", "idempotencyKey: {type: string}", "", ""},
		{"an integer", "requestId: {type: integer}", "", ""},
		{"a referenced enum", "requestId: {$ref: '#/components/schemas/Mode'}", "", ""},
		{"an inline enum", "requestId: {type: string, enum: [A, B]}", "", ""},
		{"a string in allOf", "requestId: {allOf: [{type: string}]}", "", ""},
		{"a required key", "requestId: {type: string}", "", "required: [name, requestId]"},
		{"a key that Update has too", "requestId: {type: string}", "requestId: {type: string}", ""},
	}
	for _, shape := range keyShapes {
		for _, c := range cases {
			t.Run(shape.name+"/"+c.name, func(t *testing.T) {
				r, err := buildKeyThing(t, shape, c.create, c.update, c.required)
				if shape.name == "flat" || shape.name == "missing wrapper" {
					if err == nil || !strings.Contains(err.Error(), "FIELD_LIFECYCLE_UNSUPPORTED") && !strings.Contains(err.Error(), "unsupported field location") {
						t.Fatalf("Build = %v, want a refusal of the field that the response lacks", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("Build: %v", err)
				}
				if r.CreateRequestID != "" || r.CreateRequestIDIn != "" {
					t.Fatalf("key = %q in %q, want none", r.CreateRequestID, r.CreateRequestIDIn)
				}
			})
		}
	}
}

// A readOnly requestId is a field that the server sets. It is no key.
func TestCreateRequestIDIsNeverReadOnly(t *testing.T) {
	for _, shape := range keyShapes {
		t.Run(shape.name, func(t *testing.T) {
			r, err := buildKeyThing(t, shape, "requestId: {type: string, readOnly: true}", "", "")
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if r.CreateRequestID != "" {
				t.Fatalf("CreateRequestID = %q, want none for a readOnly property", r.CreateRequestID)
			}
		})
	}
}

// RequestOnlyFields and the field checks leave the key out: a flat body with a key has no
// request-only field and no issue on it.
func TestCreateRequestIDIsNoRequestOnlyField(t *testing.T) {
	spec := strings.NewReplacer("FIELDS", keyShapes[0].fields, "CREATE", "requestId: {type: string}", "UPDATE", "", "REQUIRED", "").Replace(keyThing)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	p := keyShapes[0].policy
	if fields, err := RequestOnlyFields(doc, "Thing", OperationIDs{}, p); err != nil || slices.Contains(fields, "requestId") {
		t.Fatalf("RequestOnlyFields = %v, %v: the idempotency key is no request-only field", fields, err)
	}
	for _, i := range ValidateWithPolicy(doc, "Thing", OperationIDs{}, p) {
		if strings.Contains(i.Location, "requestId") {
			t.Fatalf("the idempotency key has the issue %s %s", i.Code, i.Location)
		}
	}
}

// A requestId that the resource response has is a field of the resource, as before.
func TestCreateRequestIDThatTheResponseHasIsAField(t *testing.T) {
	spec := strings.NewReplacer("FIELDS", keyShapes[0].fields, "CREATE", "requestId: {type: string}", "UPDATE", "", "REQUIRED", "").Replace(keyThing)
	spec = strings.Replace(spec, "        id: {type: string, readOnly: true}\n", "        id: {type: string, readOnly: true}\n        requestId: {type: string}\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, keyShapes[0].policy); err == nil && r.CreateRequestID != "" {
		t.Fatalf("CreateRequestID = %q although the response has the property", r.CreateRequestID)
	}
}
