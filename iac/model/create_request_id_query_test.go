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
	"strings"
	"testing"
)

// queryKeyThing is the contract of a Create that binds `body: "thing"`, as the API guidelines ask:
// the body is the resource, and the request-level fields are query parameters. ITEM are the
// parameters of the path item, CREATE those of the Create operation, and UPDATE those of the Update
// operation. RESPONSE adds properties to the resource.
const queryKeyThing = `openapi: 3.1.0
info: {title: t, version: 1.0.0}
paths:
  /v1/things:
    parameters: [ITEM]
    post:
      operationId: Svc_CreateThing
      parameters: [CREATE]
      requestBody:
        required: true
        content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
  /v1/things/{id}:
    parameters: [{name: id, in: path, required: true, schema: {type: string}}]
    get:
      operationId: Svc_GetThing
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    put:
      operationId: Svc_UpdateThing
      parameters: [UPDATE]
      requestBody:
        required: true
        content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}}
    delete:
      operationId: Svc_DeleteThing
      responses: {'200': {description: ok, content: {application/json: {schema: {type: object}}}}}
components:
  schemas:
    Mode: {type: string, enum: [MODE_UNSPECIFIED, MODE_A]}
    Thing:
      type: object
      required: [id, name]
      properties:
        id: {type: string, readOnly: true}
        name: {type: string, minLength: 1}
        RESPONSE
`

// buildQueryKeyThing builds queryKeyThing with the parameters of the path item, of Create, and of
// Update, and the extra properties of the resource.
func buildQueryKeyThing(t *testing.T, item, create, update, response string) (*Resource, error) {
	t.Helper()
	spec := strings.NewReplacer("ITEM", item, "CREATE", create, "UPDATE", update, "RESPONSE", response).Replace(queryKeyThing)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	return BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true})
}

// queryParam is an optional query parameter with the name and the schema.
func queryParam(name, schema string) string {
	return "{name: " + name + ", in: query, required: false, schema: " + schema + "}"
}

// An optional plain string query parameter named requestId or request_id of the Create call is the
// idempotency key, on the operation or on its path item. The model records that it is in the query,
// so a tool calls the SDK query setter. The Update call may have one too: only Create uses it.
func TestCreateRequestIDInQueryIsFound(t *testing.T) {
	for _, name := range []string{"requestId", "request_id"} {
		param := queryParam(name, "{type: string, maxLength: 128}")
		for _, c := range []struct{ where, item, create, update string }{
			{"operation", "", param, ""},
			{"path item", param, "", ""},
			{"also on update", "", param, param},
			{"operation overrides a path item enum", queryParam(name, "{type: string, enum: [A, B]}"), param, ""},
		} {
			t.Run(name+"/"+c.where, func(t *testing.T) {
				r, err := buildQueryKeyThing(t, c.item, c.create, c.update, "")
				if err != nil {
					t.Fatalf("Build: %v", err)
				}
				if r.CreateRequestID != name || r.CreateRequestIDIn != RequestInQuery {
					t.Fatalf("key = %q in %q, want %q in %q", r.CreateRequestID, r.CreateRequestIDIn, name, RequestInQuery)
				}
			})
		}
	}
}

// A query parameter that does not fit is no key, and the resource builds as before.
func TestCreateRequestIDInQueryOnlyByTheRules(t *testing.T) {
	cases := []struct{ name, item, create, update string }{
		{"another name", "", queryParam("idempotency_key", "{type: string}"), ""},
		{"an integer", "", queryParam("request_id", "{type: integer}"), ""},
		{"an enum", "", queryParam("request_id", "{$ref: '#/components/schemas/Mode'}"), ""},
		{"an inline enum", "", queryParam("request_id", "{type: string, enum: [A, B]}"), ""},
		{"a readOnly string", "", queryParam("request_id", "{type: string, readOnly: true}"), ""},
		{"no schema", "", "{name: request_id, in: query, required: false}", ""},
		{"a header", "", "{name: request_id, in: header, required: false, schema: {type: string}}", ""},
		{"only on update", "", "", queryParam("request_id", "{type: string}")},
		{"a path item string that Create overrides with an enum", queryParam("request_id", "{type: string}"), queryParam("request_id", "{type: string, enum: [A, B]}"), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := buildQueryKeyThing(t, c.item, c.create, c.update, "")
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if r.CreateRequestID != "" || r.CreateRequestIDIn != "" {
				t.Fatalf("key = %q in %q, want none", r.CreateRequestID, r.CreateRequestIDIn)
			}
		})
	}
}

// A required request_id query parameter would make every Create send a key that the tool must
// invent. Build refuses it, as it refuses every required query parameter of Create.
func TestCreateRequestIDInQueryRequiredIsRefused(t *testing.T) {
	_, err := buildQueryKeyThing(t, "", "{name: request_id, in: query, required: true, schema: {type: string}}", "", "")
	if err == nil || !strings.Contains(err.Error(), `required query parameter "request_id"`) {
		t.Fatalf("Build = %v, want a refusal of the required query parameter", err)
	}
}

// A resource field named request_id stays a field of the resource when the key is the query
// parameter of the same name.
func TestCreateRequestIDInQueryKeepsTheBodyField(t *testing.T) {
	r, err := buildQueryKeyThing(t, "", queryParam("request_id", "{type: string}"), "", "request_id: {type: string}")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateRequestID != "request_id" || r.CreateRequestIDIn != RequestInQuery {
		t.Fatalf("key = %q in %q, want request_id in the query", r.CreateRequestID, r.CreateRequestIDIn)
	}
	found := false
	for _, f := range r.Fields {
		found = found || f.Name == "request_id"
	}
	if !found {
		t.Fatalf("the resource field request_id is missing: %v", r.Fields)
	}
}

// A key in the body and one in the query: the body key wins, as before this rule existed.
func TestCreateRequestIDInBodyWinsOverQuery(t *testing.T) {
	r, err := buildKeyThing(t, keyShapes[0], "requestId: {type: string}", "", "")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateRequestIDIn != RequestInBody {
		t.Fatalf("CreateRequestIDIn = %q, want %q", r.CreateRequestIDIn, RequestInBody)
	}
	spec := strings.NewReplacer("FIELDS", keyShapes[0].fields, "CREATE", "requestId: {type: string}", "UPDATE", "", "REQUIRED", "").Replace(keyThing)
	spec = strings.Replace(spec, "      operationId: Svc_CreateThing\n", "      operationId: Svc_CreateThing\n      parameters: ["+queryParam("request_id", "{type: string}")+"]\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err = BuildWithPolicy(doc, "Thing", OperationIDs{}, keyShapes[0].policy)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateRequestID != "requestId" || r.CreateRequestIDIn != RequestInBody {
		t.Fatalf("key = %q in %q, want requestId in the body", r.CreateRequestID, r.CreateRequestIDIn)
	}
}

// A resource that always exists has no Create call of its own: the model implies it from Update. A
// request_id query parameter of that Update is no Create key.
func TestCreateRequestIDInQueryNotOnImpliedCreate(t *testing.T) {
	doc := loadAlwaysThing(t, func(s string) string {
		return strings.Replace(s, "      parameters:\n        - name: update_mask\n",
			"      parameters:\n        - {name: request_id, in: query, required: false, schema: {type: string}}\n        - name: update_mask\n", 1)
	})
	r, err := Build(doc, "AlwaysThing")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !r.AlwaysExists {
		t.Fatal("the fixture is no longer a resource that always exists")
	}
	if r.CreateRequestID != "" || r.CreateRequestIDIn != "" {
		t.Fatalf("key = %q in %q, want none for an implied Create", r.CreateRequestID, r.CreateRequestIDIn)
	}
}

// An operation parameter overrides the path item parameter with the same name and location
// (OpenAPI). A validate-only flag on both is one flag, and its shape is the operation's.
func TestValidateOnlyOperationOverridesPathItem(t *testing.T) {
	flag := queryParam("validate_only", "{type: boolean}")
	r, err := buildQueryKeyThing(t, flag, flag, "", "")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if r.CreateValidateOnlyIn != RequestInQuery {
		t.Fatalf("CreateValidateOnlyIn = %q, want %q", r.CreateValidateOnlyIn, RequestInQuery)
	}
	_, err = buildQueryKeyThing(t, flag, queryParam("validate_only", "{type: string}"), "", "")
	if err == nil || !strings.Contains(err.Error(), "is not a boolean") {
		t.Fatalf("Build error = %v, want the override to be read as not a boolean", err)
	}
}
