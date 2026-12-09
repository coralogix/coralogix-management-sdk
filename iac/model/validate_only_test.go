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

const (
	createOperationLine = "      operationId: ThingsService_CreateThing\n"
	updateMaskLine      = "        - name: updateMask\n"
	getOperationLine    = "      operationId: ThingsService_GetThing\n"
)

// validateOnlyParam is one parameter entry, at the indentation of the operation parameters of
// testdata/openapi.yaml.
func validateOnlyParam(name, in, typ string, required bool) string {
	return "        - name: " + name + "\n          in: " + in + "\n          required: " + map[bool]string{true: "true", false: "false"}[required] + "\n          schema: {type: " + typ + "}\n"
}

// thingWithValidateOnly returns testdata/openapi.yaml with create added to the Create
// parameters and update added to the Update parameters. An empty string adds nothing.
func thingWithValidateOnly(t *testing.T, create, update string) string {
	t.Helper()
	spec := string(validSpec(t))
	if create != "" {
		edited := strings.Replace(spec, createOperationLine, createOperationLine+"      parameters:\n"+create, 1)
		if edited == spec {
			t.Fatal("cannot locate the Create operation")
		}
		spec = edited
	}
	if update != "" {
		edited := strings.Replace(spec, updateMaskLine, update+updateMaskLine, 1)
		if edited == spec {
			t.Fatal("cannot locate the Update parameters")
		}
		spec = edited
	}
	return spec
}

func TestValidateOnlyIsAbsentByDefault(t *testing.T) {
	doc, err := Load(validSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if r.CreateValidateOnly || r.UpdateValidateOnly {
		t.Fatalf("create %t, update %t, want false without the parameter", r.CreateValidateOnly, r.UpdateValidateOnly)
	}
}

// Both names are read: the OpenAPI fork names query parameters with the proto name.
func TestValidateOnlyIsRead(t *testing.T) {
	for _, tc := range []struct {
		name           string
		create, update string
	}{
		{"both, proto name", validateOnlyParam("validate_only", "query", "boolean", false), validateOnlyParam("validate_only", "query", "boolean", false)},
		{"both, JSON name", validateOnlyParam("validateOnly", "query", "boolean", false), validateOnlyParam("validateOnly", "query", "boolean", false)},
		{"create only", validateOnlyParam("validate_only", "query", "boolean", false), ""},
		{"update only", "", validateOnlyParam("validate_only", "query", "boolean", false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Load([]byte(thingWithValidateOnly(t, tc.create, tc.update)))
			if err != nil {
				t.Fatal(err)
			}
			if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
				t.Fatalf("Validate: %v", report)
			}
			r, err := Build(doc, "Thing")
			if err != nil {
				t.Fatal(err)
			}
			if r.CreateValidateOnly != (tc.create != "") || r.UpdateValidateOnly != (tc.update != "") {
				t.Fatalf("create %t, update %t, want %t and %t", r.CreateValidateOnly, r.UpdateValidateOnly, tc.create != "", tc.update != "")
			}
			for _, flag := range []struct {
				set bool
				in  RequestLocation
			}{{tc.create != "", r.CreateValidateOnlyIn}, {tc.update != "", r.UpdateValidateOnlyIn}} {
				if want := map[bool]RequestLocation{true: RequestInQuery}[flag.set]; flag.in != want {
					t.Fatalf("location %q, want %q", flag.in, want)
				}
			}
			for _, f := range r.Fields {
				if isValidateOnlyName(f.Name) {
					t.Fatalf("the parameter is a field of the resource: %+v", f)
				}
			}
		})
	}
}

// A validate-only parameter that a tool cannot send as a dry-run flag fails the check and the
// generation with one code. A required one is not REQUIRED_PARAMETER_UNSUPPORTED: the parameter
// is known, and its shape is wrong.
func TestValidateOnlyInvalid(t *testing.T) {
	for _, tc := range []struct {
		name           string
		create, update string
	}{
		{"create not boolean", validateOnlyParam("validate_only", "query", "string", false), ""},
		{"update not boolean", "", validateOnlyParam("validateOnly", "query", "string", false)},
		{"create required", validateOnlyParam("validate_only", "query", "boolean", true), ""},
		{"update required", "", validateOnlyParam("validate_only", "query", "boolean", true)},
		{"not in the query", validateOnlyParam("validate_only", "header", "boolean", false), ""},
		{"both names", validateOnlyParam("validate_only", "query", "boolean", false) + validateOnlyParam("validateOnly", "query", "boolean", false), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Load([]byte(thingWithValidateOnly(t, tc.create, tc.update)))
			if err != nil {
				t.Fatal(err)
			}
			codes := reportCodes(Validate(doc, "Thing", OperationIDs{}))
			if !slices.Contains(codes, "VALIDATE_ONLY_INVALID") {
				t.Fatalf("codes %v do not contain VALIDATE_ONLY_INVALID", codes)
			}
			if slices.Contains(codes, "REQUIRED_PARAMETER_UNSUPPORTED") {
				t.Fatalf("codes %v report the parameter twice", codes)
			}
			_, err = Build(doc, "Thing")
			if err == nil {
				t.Fatal("Build accepts an invalid validate-only parameter")
			}
			if code := buildIssue(err).Code; code != "VALIDATE_ONLY_INVALID" {
				t.Fatalf("Build error %v has code %s, want VALIDATE_ONLY_INVALID", err, code)
			}
		})
	}
}

// Only a write has a dry run. Get keeps the old rules: an optional parameter is ignored, and a
// required one is an unsupported parameter.
func TestValidateOnlyOnGetIsNotRead(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)), getOperationLine, getOperationLine+"      parameters:\n"+validateOnlyParam("validate_only", "query", "string", false), 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("Validate: %v", report)
	}
	r, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if r.CreateValidateOnly || r.UpdateValidateOnly {
		t.Fatalf("create %t, update %t, want false for a Get parameter", r.CreateValidateOnly, r.UpdateValidateOnly)
	}

	spec = strings.Replace(string(validSpec(t)), getOperationLine, getOperationLine+"      parameters:\n"+validateOnlyParam("validate_only", "query", "boolean", true), 1)
	if doc, err = Load([]byte(spec)); err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "REQUIRED_PARAMETER_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain REQUIRED_PARAMETER_UNSUPPORTED", codes)
	}
}

// A singleton that always exists creates with its Update call, so Create has the parameter of
// Update.
func TestValidateOnlyOfAnAlwaysExistsSingleton(t *testing.T) {
	doc := loadAlwaysThing(t, func(spec string) string {
		return strings.Replace(spec, "        - name: update_mask\n", "        - name: validate_only\n          in: query\n          schema: {type: boolean}\n        - name: update_mask\n", 1)
	})
	if report := Validate(doc, "AlwaysThing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("Validate: %v", report)
	}
	r, err := Build(doc, "AlwaysThing")
	if err != nil {
		t.Fatal(err)
	}
	if !r.AlwaysExists || !r.CreateValidateOnly || !r.UpdateValidateOnly {
		t.Fatalf("always exists %t, create %t, update %t, want all true", r.AlwaysExists, r.CreateValidateOnly, r.UpdateValidateOnly)
	}
	if r.CreateValidateOnlyIn != RequestInQuery || r.UpdateValidateOnlyIn != RequestInQuery {
		t.Fatalf("create in %q, update in %q, want the query", r.CreateValidateOnlyIn, r.UpdateValidateOnlyIn)
	}
}
