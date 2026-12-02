// Copyright 2024 Coralogix Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package forwardcompat

import (
	"encoding/json"
	"testing"

	presets "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/presets_service"
)

// A list response that holds an enum value added by the server after this SDK version must decode.
// The unknown item is kept, and IsValid tells the caller that the SDK does not know the value.
func TestListPresetSummariesResponse_UnknownEnumValueDecodes(t *testing.T) {
	payload := `{
		"presetSummaries": [
			{"id": "known", "name": "Slack", "connectorType": "SLACK"},
			{"id": "future", "name": "Future", "connectorType": "A_TYPE_ADDED_LATER"}
		]
	}`

	var resp presets.ListPresetSummariesResponse
	if err := json.Unmarshal([]byte(payload), &resp); err != nil {
		t.Fatalf("a response with an unknown enum value must decode: %v", err)
	}
	if len(resp.PresetSummaries) != 2 {
		t.Fatalf("expected 2 summaries, got %d", len(resp.PresetSummaries))
	}

	known := resp.PresetSummaries[0].ConnectorType
	if known == nil || *known != presets.NOTIFICATIONCENTERCONNECTORTYPE_SLACK || !known.IsValid() {
		t.Fatalf("a known value must stay valid, got %v", known)
	}

	unknown := resp.PresetSummaries[1].ConnectorType
	if unknown == nil || string(*unknown) != "A_TYPE_ADDED_LATER" {
		t.Fatalf("an unknown value must be kept as it is, got %v", unknown)
	}
	if unknown.IsValid() {
		t.Fatal("IsValid must be false for a value that the SDK does not know")
	}
}

// A caller that builds a value from text still gets an error for a value that the SDK does not know.
func TestNewEnumFromValue_StaysStrict(t *testing.T) {
	if _, err := presets.NewNotificationCenterConnectorTypeFromValue("A_TYPE_ADDED_LATER"); err == nil {
		t.Fatal("NewNotificationCenterConnectorTypeFromValue must reject an unknown value")
	}
	if _, err := presets.NewNotificationCenterConnectorTypeFromValue("SLACK"); err != nil {
		t.Fatalf("a known value must be accepted: %v", err)
	}
}
