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
	"errors"
	"slices"
	"testing"
)

// A released resource that states api.updateMaskInBody builds and validates, as a tool that sets
// Policy{Existing: true, UpdateMaskInBody: true} needs.
func TestExistingResourceWithABodyMaskIsValid(t *testing.T) {
	doc, err := Load([]byte(updateBodyMask(t, string(validSpec(t)), true)))
	if err != nil {
		t.Fatal(err)
	}
	p := Policy{Existing: true, UpdateMaskInBody: true}
	r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.MaskInBody || r.UpdateMask != "updateMask" || r.UpdateMaskPattern == "" || !r.Policy.Existing {
		t.Fatalf("body %t, mask %q, pattern %q, existing %t", r.MaskInBody, r.UpdateMask, r.UpdateMaskPattern, r.Policy.Existing)
	}
	for _, item := range ValidateWithPolicy(doc, "Thing", OperationIDs{}, p) {
		if item.Code == "CLEAR_BEHAVIOR_UNKNOWN" || item.Code == "UPDATE_MASK_CONTRACT_MISSING" || item.Location == "components.schemas.Thing.updateMask" {
			t.Fatalf("a released body mask is reported: %v", item)
		}
	}
}

// A tool that builds a released resource without knowing where the mask is tells a body mask from
// any other error by the type, not by the message.
func TestBodyMaskOnAReleasedBuildHasATypedError(t *testing.T) {
	body, err := Load([]byte(updateBodyMask(t, string(validSpec(t)), true)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = BuildWithPolicy(body, "Thing", OperationIDs{}, Policy{Existing: true})
	var maskErr *UpdateMaskInBodyError
	if !errors.As(err, &maskErr) || maskErr.Property != "updateMask" {
		t.Fatalf("err = %v, want an UpdateMaskInBodyError for updateMask", err)
	}

	// The retry that the error asks for builds.
	if _, err := BuildWithPolicy(body, "Thing", OperationIDs{}, Policy{Existing: true, UpdateMaskInBody: true}); err != nil {
		t.Fatal(err)
	}

	// A mask that is also a query parameter is a contract problem, not a body mask.
	both, err := Load([]byte(updateBodyMask(t, string(validSpec(t)), false)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildWithPolicy(both, "Thing", OperationIDs{}, Policy{Existing: true}); err == nil || errors.As(err, &maskErr) {
		t.Fatalf("err = %v, want a plain error for a mask in the query and the body", err)
	}
	plain, err := Load(validSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildWithPolicy(plain, "Thing", OperationIDs{}, Policy{Existing: true}); err != nil {
		t.Fatal(err)
	}
}

// The eligibility check and the model agree on the echoed item id: whatever Build accepts, Validate
// reports nothing for, and the refusal that Build gives is the one that Validate reports.
func TestEchoOnUpdateParityBetweenValidateAndBuild(t *testing.T) {
	accept := widgetSpec(t)
	refuse := widgetSpec(t, "required: [id, label]", "required: [label]")
	for name, p := range map[string]Policy{"new": {}, "released": {Existing: true}} {
		t.Run(name, func(t *testing.T) {
			for spec, want := range map[string]string{string(accept): "", string(refuse): "FIELD_ECHO_ON_UPDATE_UNSUPPORTED"} {
				doc, err := Load([]byte(spec))
				if err != nil {
					t.Fatal(err)
				}
				_, buildErr := BuildWithPolicy(doc, "Widget", OperationIDs{}, p)
				codes := slices.Compact(reportCodes(ValidateWithPolicy(doc, "Widget", OperationIDs{}, p)))
				switch {
				case want == "" && (buildErr != nil || len(codes) != 0):
					t.Fatalf("build %v, validate %v, want both to accept", buildErr, codes)
				case want != "" && (buildErr == nil || !slices.Contains(codes, want)):
					t.Fatalf("build %v, validate %v, want both to refuse with %s", buildErr, codes, want)
				}
			}
		})
	}
}
