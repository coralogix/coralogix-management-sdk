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

package examples

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/coralogix/coralogix-management-sdk/go/openapi/cxsdk"
	integrations "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/integration_service"
	webhooks "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/outgoing_webhooks_service"
)

func TestIntegration(t *testing.T) {
	cfg := newTestConfig()
	client := cxsdk.NewIntegrationsClient(cfg)

	awsRegion := os.Getenv("AWS_REGION")
	if awsRegion == "" {
		t.Fatalf("AWS_REGION environment variable is not set")
	}
	// A role that does not exist. The backend rejects a real role that it can
	// assume without an ExternalId.
	role := "arn:aws:iam::123456789012:role/example-role"
	teamID := os.Getenv("TEAM_ID")
	if teamID == "" {
		t.Fatalf("TEAM_ID environment variable is not set")
	}

	name := "aws-metrics-collector"
	version := "1.1.0"

	params := []integrations.Parameter{
		{
			Key:         strPtr("ApplicationName"),
			StringValue: strPtr("cxsdk"),
		},
		{
			Key:         strPtr("SubsystemName"),
			StringValue: strPtr("aws-metrics-collector"),
		},
		{
			Key:         strPtr("AwsRoleArn"),
			StringValue: &role,
		},
		{
			Key:         strPtr("IntegrationName"),
			StringValue: strPtr("sdk-integration-setup"),
		},
		{
			Key: strPtr("AwsRegions"),
			StringList: &integrations.StringList{
				Values: []string{awsRegion},
			},
		},
		{
			Key: strPtr("Statistics"),
			StringList: &integrations.StringList{
				Values: []string{"Average"},
			},
		},
		{
			Key:         strPtr("ExternalId"),
			StringValue: strPtr("sdk-fake-external-id@" + teamID),
		},
		{
			Key:          strPtr("DiscoverNamespaces"),
			BooleanValue: boolPtr(false),
		},
		{
			Key:          strPtr("IncludeLinkedAccounts"),
			BooleanValue: boolPtr(false),
		},
		{
			Key:          strPtr("WithAggregations"),
			BooleanValue: boolPtr(false),
		},
		{
			Key:          strPtr("EnrichWithTags"),
			BooleanValue: boolPtr(false),
		},
		{
			Key: strPtr("MetricNamespaces"),
			StringList: &integrations.StringList{
				Values: []string{"AWS/S3"},
			},
		},
	}

	testReq := integrations.TestIntegrationRequest{
		IntegrationData: integrations.IntegrationMetadata{
			IntegrationKey: name,
			Version:        version,
			IntegrationParameters: integrations.GenericIntegrationParameters{
				Parameters: params,
			},
		},
	}

	_, httpResp, err := client.IntegrationServiceTestIntegration(context.Background()).
		TestIntegrationRequest(testReq).Execute()
	require.NoError(t, cxsdk.NewAPIError(httpResp, err))

	saveReq := integrations.SaveIntegrationRequest{
		Metadata: integrations.IntegrationMetadata{
			IntegrationKey: name,
			Version:        version,
			IntegrationParameters: integrations.GenericIntegrationParameters{
				Parameters: params,
			},
		},
	}

	createResp, httpResp, err := client.IntegrationServiceSaveIntegration(context.Background()).
		SaveIntegrationRequest(saveReq).Execute()
	require.NoError(t, cxsdk.NewAPIError(httpResp, err))

	_, httpResp, err = client.
		IntegrationServiceDeleteIntegration(context.Background(), createResp.IntegrationId).
		Execute()
	require.NoError(t, cxsdk.NewAPIError(httpResp, err))
}

// eventBridgeTarget returns the event bus ARN and the role name for an AWS
// EventBridge webhook. The API needs an ExternalId on a new EventBridge webhook
// (CX-74509) and assumes the role with it, so a fake role fails. The test uses
// the CI AWS role (AWS_TEST_ROLE, a role ARN) and its ExternalId secret.
//   - The API builds the role ARN as arn:aws:iam::<bus account>:role/<roleName>,
//     so the bus is the default bus of the role's account.
//   - The SDK has no externalId field, so roleName carries it as
//     ROLE:SECRET@COMPANY_ID.
//
// Never log the return values: this is a public repository.
func eventBridgeTarget(t *testing.T) (eventBusArn string, roleName string) {
	t.Helper()
	role := os.Getenv("AWS_TEST_ROLE")
	secret := os.Getenv("AWS_TEST_EXTERNAL_ID_SECRET")
	teamID := os.Getenv("TEAM_ID")
	if role == "" || secret == "" || teamID == "" {
		t.Fatal("AWS_TEST_ROLE, AWS_TEST_EXTERNAL_ID_SECRET and TEAM_ID must be set")
	}
	arnParts := strings.Split(role, ":")
	nameStart := strings.LastIndex(role, "/")
	if len(arnParts) != 6 || nameStart < 0 {
		t.Fatal("AWS_TEST_ROLE is not an IAM role ARN")
	}
	eventBusArn = fmt.Sprintf("arn:aws:events:eu-north-1:%s:event-bus/default", arnParts[4])
	roleName = fmt.Sprintf("%s:%s@%s", role[nameStart+1:], secret, teamID)
	return eventBusArn, roleName
}

func TestWebhooks(t *testing.T) {
	cfg := newTestConfig()
	client := cxsdk.NewWebhooksClient(cfg)

	_, httpResp, err := client.OutgoingWebhooksServiceListAllOutgoingWebhooks(context.Background()).Execute()
	require.NoError(t, cxsdk.NewAPIError(httpResp, err))

	eventBusArn, roleName := eventBridgeTarget(t)
	tests := []struct {
		name string
		data webhooks.OutgoingWebhookInputData
	}{
		{
			name: "slack-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "slack-webhook",
				Type: webhooks.WEBHOOKTYPE_SLACK.Ptr(),
				Url:  webhooks.PtrString("https://join.slack.com/example"),
				Slack: &webhooks.SlackConfig{
					Attachments: []webhooks.Attachment{
						{
							IsActive: boolPtr(true),
							Type:     webhooks.ATTACHMENTTYPE_LOGS,
						},
					},
					Digests: []webhooks.Digest{
						{
							IsActive: boolPtr(true),
							Type:     webhooks.DIGESTTYPE_FLOW_ANOMALIES,
						},
					},
				},
			},
		},
		{
			name: "custom-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "custom-webhook",
				Type: webhooks.WEBHOOKTYPE_GENERIC.Ptr(),
				Url:  webhooks.PtrString("https://example-url.com"),
				GenericWebhook: &webhooks.GenericWebhookConfig{
					Method: webhooks.METHODTYPE_GET,
					Payload: webhooks.PtrString(
						"Hello from $ALERT_NAME, a coralogix alert",
					),
					Uuid: webhooks.PtrString(uuid.NewString()),
				},
			},
		},
		{
			name: "pager-duty-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "pager-duty-webhook",
				Type: webhooks.WEBHOOKTYPE_PAGERDUTY.Ptr(),
				Url:  webhooks.PtrString("https://example-url.com/"),
				PagerDuty: &webhooks.PagerDutyConfig{
					ServiceKey: "example-key",
				},
			},
		},
		{
			name: "email-group-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "email-group-webhook",
				Type: webhooks.WEBHOOKTYPE_EMAIL_GROUP.Ptr(),
				Url:  webhooks.PtrString("https://example-url.com/"),
				EmailGroup: &webhooks.EmailGroupConfig{
					EmailAddresses: []string{"user@example.com"}},
			},
		},
		{
			name: "jira-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "jira-webhook",
				Type: webhooks.WEBHOOKTYPE_JIRA.Ptr(),
				Url:  webhooks.PtrString("https://my-jira.atlassian.net/jira/"),
				Jira: &webhooks.JiraConfig{

					ProjectKey: "example-key",
					Email:      "email@coralogix.com",
					ApiToken:   "example-token",
				},
			},
		},
		{
			name: "opsgenie-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name:     "opsgenie-webhook",
				Type:     webhooks.WEBHOOKTYPE_OPSGENIE.Ptr(),
				Url:      webhooks.PtrString("https://example.opsgenie.com"),
				Opsgenie: map[string]interface{}{},
			},
		},
		{
			name: "demisto-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "demisto-webhook",
				Type: webhooks.WEBHOOKTYPE_DEMISTO.Ptr(),
				Url:  webhooks.PtrString("https://example.com"),
				Demisto: &webhooks.DemistoConfig{
					Uuid:    webhooks.PtrString(uuid.NewString()),
					Payload: "Hello from $ALERT_NAME, a coralogix alert",
				},
			},
		},
		{
			name: "sendlog-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "sendlog-webhook",
				Type: webhooks.WEBHOOKTYPE_SEND_LOG.Ptr(),
				SendLog: &webhooks.SendLogConfig{
					Uuid:    webhooks.PtrString(uuid.NewString()),
					Payload: "Hello from $ALERT_NAME, a coralogix alert",
				},
			},
		},
		{
			name: "event-bridge-webhook",
			data: webhooks.OutgoingWebhookInputData{
				Name: "event-bridge-webhook",
				Type: webhooks.WEBHOOKTYPE_AWS_EVENT_BRIDGE.Ptr(),
				Url:  webhooks.PtrString("https://aws.amazon.com"),
				AwsEventBridge: &webhooks.AwsEventBridgeConfig{
					EventBusArn: eventBusArn,
					Detail:      "example-detail",
					DetailType:  "example-detail-type",
					Source:      "example-source",
					RoleName:    roleName,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "opsgenie-webhook" {
				t.Skip("Skipping opsgenie-webhook test: example.opsgenie.com host cannot be resolved")
			}
			req := webhooks.CreateOutgoingWebhookRequest{
				Data: tt.data,
			}
			createResp, httpResp, err := client.
				OutgoingWebhooksServiceCreateOutgoingWebhook(context.Background()).
				CreateOutgoingWebhookRequest(req).
				Execute()
			require.NoError(t, cxsdk.NewAPIError(httpResp, err))
			require.NotEmpty(t, createResp.GetId())

			id := createResp.GetId()
			newName := fmt.Sprintf("%s-updated", tt.name)

			updateReq := webhooks.UpdateOutgoingWebhookRequest{
				Id:   id,
				Data: tt.data,
			}
			updateReq.Data.Name = newName

			_, httpResp, err = client.
				OutgoingWebhooksServiceUpdateOutgoingWebhook(context.Background()).
				UpdateOutgoingWebhookRequest(updateReq).
				Execute()
			require.NoError(t, cxsdk.NewAPIError(httpResp, err))

			_, httpResp, err = client.
				OutgoingWebhooksServiceGetOutgoingWebhook(context.Background(), id).
				Execute()
			require.NoError(t, cxsdk.NewAPIError(httpResp, err))

			_, httpResp, err = client.
				OutgoingWebhooksServiceDeleteOutgoingWebhook(context.Background(), id).
				Execute()
			require.NoError(t, cxsdk.NewAPIError(httpResp, err))
		})
	}
}

func strPtr(s string) *string { return &s }

func boolPtr(b bool) *bool { return &b }
