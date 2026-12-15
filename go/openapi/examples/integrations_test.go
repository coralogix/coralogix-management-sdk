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
	"strconv"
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
	role := os.Getenv("AWS_TEST_ROLE")
	if role == "" {
		t.Fatalf("AWS_TEST_ROLE environment variable is not set")
	}

	name := "aws-metrics-collector"
	version := latestGARevision(t, client, name)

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
			Key:         strPtr("AwsRegion"),
			StringValue: &awsRegion,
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

func TestWebhooks(t *testing.T) {
	cfg := newTestConfig()
	client := cxsdk.NewWebhooksClient(cfg)

	_, httpResp, err := client.OutgoingWebhooksServiceListAllOutgoingWebhooks(context.Background()).Execute()
	require.NoError(t, cxsdk.NewAPIError(httpResp, err))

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
					EventBusArn: "arn:aws:events:us-east-1:123456789012:event-bus/default",
					Detail:      "example-detail",
					DetailType:  "example-detail-type",
					Source:      "example-source",
					RoleName:    "example-role",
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

// latestGARevision returns the newest GA revision of an integration.
// The backend rejects deploys of old revisions, so a hard-coded version breaks
// when a new revision ships.
func latestGARevision(t *testing.T, client *integrations.IntegrationServiceAPIService, key string) string {
	t.Helper()

	resp, httpResp, err := client.IntegrationServiceGetIntegrationDetails(context.Background(), key).Execute()
	require.NoError(t, cxsdk.NewAPIError(httpResp, err))
	require.NotNil(t, resp.IntegrationDetail)
	require.NotNil(t, resp.IntegrationDetail.Integration)

	latest := ""
	for _, revision := range resp.IntegrationDetail.Integration.Revisions {
		if revision.Lifecycle == nil || *revision.Lifecycle != integrations.REVISIONLIFECYCLE_REVISION_LIFECYCLE_GA || revision.Version == nil {
			continue
		}
		if latest == "" || compareVersions(*revision.Version, latest) > 0 {
			latest = *revision.Version
		}
	}
	require.NotEmpty(t, latest, "integration %q has no GA revision", key)
	return latest
}

// compareVersions compares dotted numeric versions such as "1.2.10" and "1.2.9".
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x - y
		}
	}
	return 0
}

func strPtr(s string) *string { return &s }

func boolPtr(b bool) *bool { return &b }
