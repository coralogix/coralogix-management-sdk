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

// disableSingleton is a singleton with a Create, a Get, an Update, and a Delete of its own. Get,
// Create, and Update are on /v1/setting and take no id. Delete is a POST with no body on
// /v1/setting/disable.
const disableSingleton = `openapi: 3.1.0
info: {title: t, version: 1.0.0}
paths:
  /v1/setting:
    post:
      operationId: Svc_CreateSetting
      requestBody: {required: true, content: {application/json: {schema: {$ref: '#/components/schemas/Setting'}}}}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Setting'}}}}}
    get:
      operationId: Svc_GetSetting
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Setting'}}}}}
    put:
      operationId: Svc_UpdateSetting
      requestBody: {required: true, content: {application/json: {schema: {$ref: '#/components/schemas/Setting'}}}}
      responses: {'200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/Setting'}}}}}
  /v1/setting/disable:
    post:
      operationId: Svc_DisableSetting
      responses: {'200': {description: ok, content: {application/json: {schema: {type: object}}}}}
components:
  schemas:
    Setting:
      type: object
      properties:
        name: {type: string}
`

func buildDisableSingleton(t *testing.T, spec string) (*Resource, []string, error) {
	t.Helper()
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	policy := Policy{Existing: true, DeleteOperation: "Svc_DisableSetting"}
	var codes []string
	for _, issue := range ValidateWithPolicy(doc, "Setting", OperationIDs{}, policy) {
		codes = append(codes, issue.Code)
	}
	r, err := BuildWithPolicy(doc, "Setting", OperationIDs{}, policy)
	return r, codes, err
}

// A Delete override describes a singleton whose Delete is a POST on the Get path plus one segment:
// Get has no path parameter, and the operation has none either.
func TestSingletonDeleteOverride(t *testing.T) {
	r, codes, err := buildDisableSingleton(t, disableSingleton)
	if err != nil || len(codes) != 0 {
		t.Fatalf("err = %v, issues = %v, want a valid singleton", err, codes)
	}
	if !r.Singleton || r.AlwaysExists || r.Delete.OperationID != "Svc_DisableSetting" {
		t.Fatalf("singleton = %t, always exists = %t, delete = %q, want a singleton that Svc_DisableSetting removes", r.Singleton, r.AlwaysExists, r.Delete.OperationID)
	}
}

// The override still needs the shape that it states, and without it a POST is no Delete.
func TestSingletonDeleteOverrideRejectsOtherShapes(t *testing.T) {
	const pathParam = "      parameters: [{name: id, in: path, required: true, schema: {type: string}}]\n"
	for name, test := range map[string]struct {
		edit func(string) string
		code string
		err  string
	}{
		"a path parameter": {
			edit: func(s string) string {
				return strings.Replace(s, "      operationId: Svc_DisableSetting\n", "      operationId: Svc_DisableSetting\n"+pathParam, 1)
			},
			code: "DELETE_OVERRIDE_ID_INCOMPATIBLE",
			err:  "path parameters",
		},
		"a path that is not the Get path plus a segment": {
			edit: func(s string) string { return strings.Replace(s, "/v1/setting/disable:", "/v1/other:", 1) },
			code: "DELETE_OVERRIDE_PATH_INCOMPATIBLE",
			err:  "want /v1/setting/<action>",
		},
		"a request body": {
			edit: func(s string) string {
				return strings.Replace(s, "      operationId: Svc_DisableSetting\n", "      operationId: Svc_DisableSetting\n      requestBody: {content: {application/json: {schema: {type: object}}}}\n", 1)
			},
			code: "DELETE_OVERRIDE_BODY_UNSUPPORTED",
			err:  "has a request body",
		},
		"a segment with a slash": {
			edit: func(s string) string { return strings.Replace(s, "/v1/setting/disable:", "/v1/setting/a/disable:", 1) },
			code: "DELETE_OVERRIDE_PATH_INCOMPATIBLE",
			err:  "want /v1/setting/<action>",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, codes, err := buildDisableSingleton(t, test.edit(disableSingleton))
			if len(codes) == 0 || !strings.Contains(strings.Join(codes, " "), test.code) {
				t.Errorf("issues = %v, want %s", codes, test.code)
			}
			if err == nil || !strings.Contains(err.Error(), test.err) {
				t.Errorf("err = %v, want one with %q", err, test.err)
			}
		})
	}
	t.Run("no override", func(t *testing.T) {
		doc, err := Load([]byte(disableSingleton))
		if err != nil {
			t.Fatal(err)
		}
		report := ValidateWithPolicy(doc, "Setting", OperationIDs{Delete: "Svc_DisableSetting"}, Policy{Existing: true})
		var codes []string
		for _, issue := range report {
			codes = append(codes, issue.Code)
		}
		if !strings.Contains(strings.Join(codes, " "), "OPERATION_METHOD_INCOMPATIBLE") {
			t.Errorf("issues = %v, want OPERATION_METHOD_INCOMPATIBLE: a POST is no Delete without the override", codes)
		}
	})
}
