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
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// movedThingPolicy is the policy of a released resource like the connectors.
var movedThingPolicy = Policy{Existing: true, RequestWrapper: "thing", ClientSetID: true}

func loadMovedThing(t *testing.T, edit func(string) string) *v3.Document {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "movedthing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		raw = []byte(edit(string(raw)))
	}
	doc, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// replaceOnce replaces old with new once, and fails the test when old is not in the spec.
func replaceOnce(t *testing.T, old, new string) func(string) string {
	t.Helper()
	return func(s string) string {
		if !strings.Contains(s, old) {
			t.Fatalf("the spec has no %q", old)
		}
		return strings.Replace(s, old, new, 1)
	}
}

func ambiguousIssue(report issue.Report, location string) *issue.Issue {
	for i := range report {
		if report[i].Code == "OPERATION_AMBIGUOUS" && report[i].Location == location {
			return &report[i]
		}
	}
	return nil
}

// A PATCH Update next to a deprecated PUT Replace is the Update. This is the shape of an API that
// moves from PUT to PATCH.
func TestDeprecatedReplaceGivesWayToPatch(t *testing.T) {
	doc := loadMovedThing(t, nil)
	if report := ValidateWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
	r, err := BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if r.Update.OperationID != "MovedThingsService_UpdateMovedThing" || r.Update.Method != "PATCH" || r.Replace || r.UpdateMask != "updateMask" {
		t.Fatalf("Update = %q %s (replace %v) mask %q, want the PATCH with its mask", r.Update.OperationID, r.Update.Method, r.Replace, r.UpdateMask)
	}
}

// Two Update operations that are not deprecated stay ambiguous.
func TestTwoCurrentUpdatesStayAmbiguous(t *testing.T) {
	doc := loadMovedThing(t, replaceOnce(t, "      deprecated: true\n", ""))
	report := ValidateWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	i := ambiguousIssue(report, "paths.update")
	if i == nil {
		t.Fatalf("report = %v, want OPERATION_AMBIGUOUS for Update", report)
	}
	for _, id := range []string{"MovedThingsService_ReplaceMovedThing", "MovedThingsService_UpdateMovedThing"} {
		if !strings.Contains(i.Message, id) {
			t.Errorf("message %q does not name %s", i.Message, id)
		}
	}
	if _, err := BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy); err == nil {
		t.Fatal("Build chose one of two current Update operations")
	}
}

// When every match is deprecated, no operation is preferred: the step stays ambiguous.
func TestAllDeprecatedUpdatesStayAmbiguous(t *testing.T) {
	doc := loadMovedThing(t, replaceOnce(t, "      operationId: MovedThingsService_UpdateMovedThing\n", "      operationId: MovedThingsService_UpdateMovedThing\n      deprecated: true\n"))
	report := ValidateWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	if ambiguousIssue(report, "paths.update") == nil {
		t.Fatalf("report = %v, want OPERATION_AMBIGUOUS for Update", report)
	}
	if _, err := BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy); err == nil {
		t.Fatal("Build chose one of two deprecated Update operations")
	}
}

// A deprecated operation that is the only match of its step still matches, as before.
func TestDeprecatedOperationAloneStillMatches(t *testing.T) {
	doc := loadMovedThing(t, func(s string) string {
		s = replaceOnce(t, "      operationId: MovedThingsService_UpdateMovedThing\n", "      operationId: MovedThingsService_UpdateMovedThing\n      deprecated: true\n")(s)
		return replaceOnce(t, "      operationId: MovedThingsService_ReplaceMovedThing\n", "      operationId: MovedThingsService_ReplaceOldThing\n")(s)
	})
	if report := ValidateWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
	r, err := BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if r.Update.OperationID != "MovedThingsService_UpdateMovedThing" {
		t.Fatalf("Update = %q, want the deprecated PATCH", r.Update.OperationID)
	}
}

// An explicit operationId wins over the preference: it can name the deprecated operation.
func TestExplicitDeprecatedOperationWins(t *testing.T) {
	doc := loadMovedThing(t, nil)
	ids := OperationIDs{Update: "MovedThingsService_ReplaceMovedThing"}
	found, report := validateOperations(doc, "MovedThing", ids, movedThingPolicy)
	if ambiguousIssue(report, "paths.update") != nil {
		t.Fatalf("report = %v, want no OPERATION_AMBIGUOUS", report)
	}
	if got := found[opUpdate]; got.op == nil || got.op.OperationId != ids.Update {
		t.Fatalf("Update = %+v, want the explicit deprecated PUT", got.op)
	}
}

// The preference holds for every step: of two Delete operations, the one that is not deprecated
// is the Delete.
func TestDeprecatedDeleteGivesWay(t *testing.T) {
	legacy := "  /moved/v1/legacy/things/{id}:\n    parameters:\n      - {name: id, in: path, required: true, schema: {type: string}}\n    delete:\n      tags: [Moved Things Service]\n      operationId: LegacyMovedThingsService_DeleteMovedThing\n      deprecated: true\n      responses:\n        '200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/DeleteMovedThingResponse'}}}}\ncomponents:"
	doc := loadMovedThing(t, replaceOnce(t, "components:", legacy))
	if report := ValidateWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
	r, err := BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if r.Delete.OperationID != "MovedThingsService_DeleteMovedThing" {
		t.Fatalf("Delete = %q, want the current Delete", r.Delete.OperationID)
	}

	doc = loadMovedThing(t, replaceOnce(t, "components:", strings.Replace(legacy, "      deprecated: true\n", "", 1)))
	if ambiguousIssue(ValidateWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy), "paths.delete") == nil {
		t.Fatal("two current Delete operations are not OPERATION_AMBIGUOUS")
	}
}

// The service fallback prefers the current operation too.
func TestServiceFallbackDeprecatedGetGivesWay(t *testing.T) {
	doc := loadSettingsThing(t, func(s string) string {
		s = extraGet("SettingsService_GetOtherSettings")(s)
		return strings.Replace(s, "operationId: SettingsService_GetOtherSettings\n", "operationId: SettingsService_GetOtherSettings\n      deprecated: true\n", 1)
	})
	if report := Validate(doc, "SettingsThing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("Validate: %v", report)
	}
	r, err := Build(doc, "SettingsThing")
	if err != nil {
		t.Fatal(err)
	}
	if r.Get.OperationID != "SettingsService_GetSettings" {
		t.Fatalf("Get = %q, want the current Get", r.Get.OperationID)
	}
}

// Of two GET operations on the Create path, the one that is not deprecated is the List.
func TestDeprecatedListGivesWay(t *testing.T) {
	legacy := "  /moved/v1/things/:\n    get:\n      tags: [Moved Things Service]\n      operationId: MovedThingsService_ListMovedThingsLegacy\n      deprecated: true\n      responses:\n        '200': {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/ListMovedThingsResponse'}}}}\ncomponents:"
	doc := loadMovedThing(t, replaceOnce(t, "components:", legacy))
	r, err := BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if r.List == nil || r.List.OperationID != "MovedThingsService_ListMovedThings" {
		t.Fatalf("List = %+v, ListProblem = %q, want the current List", r.List, r.ListProblem)
	}

	doc = loadMovedThing(t, replaceOnce(t, "components:", strings.Replace(legacy, "      deprecated: true\n", "", 1)))
	r, err = BuildWithPolicy(doc, "MovedThing", OperationIDs{}, movedThingPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if r.List != nil || !strings.Contains(r.ListProblem, "More than one GET") {
		t.Fatalf("List = %+v, ListProblem = %q, want an ambiguous List", r.List, r.ListProblem)
	}
}
