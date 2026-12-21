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

package cxsdk

import (
	actions "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/actions_service"
	aiapplications "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/ai_applications_service"
	aievaluations "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/ai_evaluations_service"
	alerts "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/alert_definitions_service"
	alertscheduler "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/alert_scheduler_rule_service"
	apikeys "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/api_keys_service"
	casesettings "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/case_settings_service"
	connectors "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/connectors_service"
	customEnrichments "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/custom_enrichments_service"
	dashboardfolders "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/dashboard_folders_service"
	dashboards "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/dashboard_service"
	enrichments "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/enrichments_service"
	events2metrics "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/events2metrics_service"
	extensiondeployments "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/extension_deployment_service"
	extensions "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/extension_service"
	configgroups "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/fleet_manager_configuration_groups"
	viewsfolders "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/folders_for_views_service"
	globalrouters "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/global_routers_service"
	identity "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/identity_service"
	healthrules "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/infrastructure_health_rules_service"
	integrations "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/integration_service"
	ipaccess "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/ip_access_service"
	archivemetrics "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/metrics_data_archive_service"
	webhooks "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/outgoing_webhooks_service"
	tcopolicies "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/policies_service"
	presets "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/presets_service"
	pafunnels "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/product_analytics_funnels_service"
	paheatmaps "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/product_analytics_heatmaps_service"
	papathways "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/product_analytics_pathways_service"
	pasettings "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/product_analytics_settings_service"
	quotas "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/quota_allocation_rule_set_service"
	archiveretention "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/retentions_service"
	customroles "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/role_management_service"
	scopes "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/scopes_service"
	groups "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/team_groups_management_service"
	teams "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/teams_service"
	users "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/users_management_service"

	// slo (no plural) is the legacy service. slos (plural) is the new one.
	recordingrules "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/recording_rules_service"
	rulegroups "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/rule_groups_service"
	slos "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/slos_service"
	targets "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/target_service"
	views "github.com/coralogix/coralogix-management-sdk/go/openapi/gen/views_service"
)

// ClientSet provides access to all API clients.
type ClientSet struct {
	actions                  *actions.ActionsServiceAPIService
	aiApplications           *aiapplications.AIApplicationsServiceAPIService
	aiEvaluations            *aievaluations.AIEvaluationsServiceAPIService
	alerts                   *alerts.AlertDefinitionsServiceAPIService
	alertScheduler           *alertscheduler.AlertSchedulerRuleServiceAPIService
	apiKeys                  *apikeys.APIKeysServiceAPIService
	archiveLogs              *targets.TargetServiceAPIService
	archiveMetrics           *archivemetrics.MetricsDataArchiveServiceAPIService
	archiveRetentions        *archiveretention.RetentionsServiceAPIService
	caseSettings             *casesettings.CaseSettingsServiceAPIService
	healthRules              *healthrules.InfrastructureHealthRulesServiceAPIService
	connectors               *connectors.ConnectorsServiceAPIService
	configGroups             *configgroups.FleetManagerConfigurationGroupsAPIService
	ipAccess                 *ipaccess.IPAccessServiceAPIService
	customRoles              *customroles.RoleManagementServiceAPIService
	dashboards               *dashboards.DashboardServiceAPIService
	dashboardFolders         *dashboardfolders.DashboardFoldersServiceAPIService
	enrichments              *enrichments.EnrichmentsServiceAPIService
	groups                   *groups.TeamGroupsManagementServiceAPIService
	customEnrichments        *customEnrichments.CustomEnrichmentsServiceAPIService
	extensions               *extensions.ExtensionServiceAPIService
	events2metrics           *events2metrics.Events2MetricsServiceAPIService
	extensionDeployments     *extensiondeployments.ExtensionDeploymentServiceAPIService
	integrations             *integrations.IntegrationServiceAPIService
	globalRouters            *globalrouters.GlobalRoutersServiceAPIService
	identity                 *identity.IdentityServiceAPIService
	presets                  *presets.PresetsServiceAPIService
	productAnalyticsFunnels  *pafunnels.ProductAnalyticsFunnelsServiceAPIService
	productAnalyticsHeatmaps *paheatmaps.ProductAnalyticsHeatmapsServiceAPIService
	productAnalyticsPathways *papathways.ProductAnalyticsPathwaysServiceAPIService
	productAnalyticsSettings *pasettings.ProductAnalyticsSettingsServiceAPIService
	quotas                   *quotas.QuotaAllocationRuleSetServiceAPIService
	scopes                   *scopes.ScopesServiceAPIService
	slos                     *slos.SlosServiceAPIService
	recordingRules           *recordingrules.RecordingRulesServiceAPIService
	ruleGroups               *rulegroups.RuleGroupsServiceAPIService
	tcoPolicies              *tcopolicies.PoliciesServiceAPIService
	webhooks                 *webhooks.OutgoingWebhooksServiceAPIService
	views                    *views.ViewsServiceAPIService
	viewsFolders             *viewsfolders.FoldersForViewsServiceAPIService
	teams                    *teams.TeamsServiceAPIService
	users                    *users.UsersManagementServiceAPIService
}

// Actions returns the ActionsServiceAPIService client.
func (c *ClientSet) Actions() *actions.ActionsServiceAPIService {
	return c.actions
}

// AIApplications returns the AIApplicationsServiceAPIService client.
func (c *ClientSet) AIApplications() *aiapplications.AIApplicationsServiceAPIService {
	return c.aiApplications
}

// AIEvaluations returns the AIEvaluationsServiceAPIService client.
func (c *ClientSet) AIEvaluations() *aievaluations.AIEvaluationsServiceAPIService {
	return c.aiEvaluations
}

// Alerts returns the AlertDefinitionsServiceAPIService client.
func (c *ClientSet) Alerts() *alerts.AlertDefinitionsServiceAPIService {
	return c.alerts
}

// AlertScheduler returns the AlertSchedulerRuleServiceAPIService client.
func (c *ClientSet) AlertScheduler() *alertscheduler.AlertSchedulerRuleServiceAPIService {
	return c.alertScheduler
}

// ArchiveLogs returns the TargetServiceAPIService client.
func (c *ClientSet) ArchiveLogs() *targets.TargetServiceAPIService {
	return c.archiveLogs
}

// ArchiveMetrics returns the MetricsDataArchiveServiceAPIService client.
func (c *ClientSet) ArchiveMetrics() *archivemetrics.MetricsDataArchiveServiceAPIService {
	return c.archiveMetrics
}

// ArchiveRetentions returns the RetentionsServiceAPIService client.
func (c *ClientSet) ArchiveRetentions() *archiveretention.RetentionsServiceAPIService {
	return c.archiveRetentions
}

// CaseSettings returns the CaseSettingsServiceAPIService client.
func (c *ClientSet) CaseSettings() *casesettings.CaseSettingsServiceAPIService {
	return c.caseSettings
}

// InfrastructureHealthRules returns the InfrastructureHealthRulesServiceAPIService client.
func (c *ClientSet) InfrastructureHealthRules() *healthrules.InfrastructureHealthRulesServiceAPIService {
	return c.healthRules
}

// APIKeys returns the APIKeysServiceAPIService client.
func (c *ClientSet) APIKeys() *apikeys.APIKeysServiceAPIService {
	return c.apiKeys
}

// Connectors returns the ConnectorsServiceAPIService client.
func (c *ClientSet) Connectors() *connectors.ConnectorsServiceAPIService {
	return c.connectors
}

// IPAccess returns the IPAccessServiceAPIService client.
func (c *ClientSet) IPAccess() *ipaccess.IPAccessServiceAPIService {
	return c.ipAccess
}

// Dashboards returns the DashboardServiceAPIService client.
func (c *ClientSet) Dashboards() *dashboards.DashboardServiceAPIService {
	return c.dashboards
}

// DashboardFolders returns the DashboardFoldersServiceAPIService client.
func (c *ClientSet) DashboardFolders() *dashboardfolders.DashboardFoldersServiceAPIService {
	return c.dashboardFolders
}

// Enrichments returns the EnrichmentsServiceAPIService client.
func (c *ClientSet) Enrichments() *enrichments.EnrichmentsServiceAPIService {
	return c.enrichments
}

// Groups returns the TeamGroupsManagementServiceAPIService client.
func (c *ClientSet) Groups() *groups.TeamGroupsManagementServiceAPIService {
	return c.groups
}

// CustomEnrichments returns the CustomEnrichmentsServiceAPIService client.
func (c *ClientSet) CustomEnrichments() *customEnrichments.CustomEnrichmentsServiceAPIService {
	return c.customEnrichments
}

// Events2Metrics returns the Events2MetricsServiceAPIService client.
func (c *ClientSet) Events2Metrics() *events2metrics.Events2MetricsServiceAPIService {
	return c.events2metrics
}

// CustomRoles returns the RoleManagementServiceAPIService client.
func (c *ClientSet) CustomRoles() *customroles.RoleManagementServiceAPIService {
	return c.customRoles
}

// Extensions returns the ExtensionServiceAPIService client.
func (c *ClientSet) Extensions() *extensions.ExtensionServiceAPIService {
	return c.extensions
}

// ConfigGroups returns the FleetManagerConfigurationGroupsAPIService client.
func (c *ClientSet) ConfigGroups() *configgroups.FleetManagerConfigurationGroupsAPIService {
	return c.configGroups
}

// ExtensionDeployments returns the ExtensionDeploymentServiceAPIService client.
func (c *ClientSet) ExtensionDeployments() *extensiondeployments.ExtensionDeploymentServiceAPIService {
	return c.extensionDeployments
}

// Integrations returns the IntegrationServiceAPIService client.
func (c *ClientSet) Integrations() *integrations.IntegrationServiceAPIService {
	return c.integrations
}

// GlobalRouters returns the GlobalRoutersServiceAPIService client.
func (c *ClientSet) GlobalRouters() *globalrouters.GlobalRoutersServiceAPIService {
	return c.globalRouters
}

// Identity returns the IdentityServiceAPIService client.
func (c *ClientSet) Identity() *identity.IdentityServiceAPIService {
	return c.identity
}

// Presets returns the PresetsServiceAPIService client.
func (c *ClientSet) Presets() *presets.PresetsServiceAPIService {
	return c.presets
}

// ProductAnalyticsFunnels returns the ProductAnalyticsFunnelsServiceAPIService client.
func (c *ClientSet) ProductAnalyticsFunnels() *pafunnels.ProductAnalyticsFunnelsServiceAPIService {
	return c.productAnalyticsFunnels
}

// ProductAnalyticsHeatmaps returns the ProductAnalyticsHeatmapsServiceAPIService client.
func (c *ClientSet) ProductAnalyticsHeatmaps() *paheatmaps.ProductAnalyticsHeatmapsServiceAPIService {
	return c.productAnalyticsHeatmaps
}

// ProductAnalyticsPathways returns the ProductAnalyticsPathwaysServiceAPIService client.
func (c *ClientSet) ProductAnalyticsPathways() *papathways.ProductAnalyticsPathwaysServiceAPIService {
	return c.productAnalyticsPathways
}

// ProductAnalyticsSettings returns the ProductAnalyticsSettingsServiceAPIService client.
func (c *ClientSet) ProductAnalyticsSettings() *pasettings.ProductAnalyticsSettingsServiceAPIService {
	return c.productAnalyticsSettings
}

// Quotas returns the QuotaAllocationRuleSetServiceAPIService client.
func (c *ClientSet) Quotas() *quotas.QuotaAllocationRuleSetServiceAPIService {
	return c.quotas
}

// SLOs returns the SlosServiceAPIService client.
func (c *ClientSet) SLOs() *slos.SlosServiceAPIService {
	return c.slos
}

// RecordingRules returns the RecordingRulesServiceAPIService client.
func (c *ClientSet) RecordingRules() *recordingrules.RecordingRulesServiceAPIService {
	return c.recordingRules
}

// RuleGroups returns the RuleGroupsServiceAPIService client.
func (c *ClientSet) RuleGroups() *rulegroups.RuleGroupsServiceAPIService {
	return c.ruleGroups
}

// TCOPolicies returns the PoliciesServiceAPIService client.
func (c *ClientSet) TCOPolicies() *tcopolicies.PoliciesServiceAPIService {
	return c.tcoPolicies
}

// Scopes returns the ScopesServiceAPIService client.
func (c *ClientSet) Scopes() *scopes.ScopesServiceAPIService {
	return c.scopes
}

// Webhooks returns the OutgoingWebhooksServiceAPIService client.
func (c *ClientSet) Webhooks() *webhooks.OutgoingWebhooksServiceAPIService {
	return c.webhooks
}

// Views returns the ViewsServiceAPIService client.
func (c *ClientSet) Views() *views.ViewsServiceAPIService {
	return c.views
}

// ViewsFolders returns the FoldersForViewsServiceAPIService client.
func (c *ClientSet) ViewsFolders() *viewsfolders.FoldersForViewsServiceAPIService {
	return c.viewsFolders
}

// Teams returns the TeamsServiceAPIService client.
func (c *ClientSet) Teams() *teams.TeamsServiceAPIService {
	return c.teams
}

// Users returns the UsersManagementServiceAPIService client.
func (c *ClientSet) Users() *users.UsersManagementServiceAPIService {
	return c.users
}

// NewClientSet builds a ClientSet from CallPropertiesCreator.
func NewClientSet(c *Config) *ClientSet {
	return &ClientSet{
		actions:                  NewActionsClient(c),
		aiApplications:           NewAIApplicationsClient(c),
		aiEvaluations:            NewAIEvaluationsClient(c),
		alerts:                   NewAlertsClient(c),
		alertScheduler:           NewAlertSchedulerClient(c),
		apiKeys:                  NewAPIKeysClient(c),
		archiveMetrics:           NewArchiveMetricsClient(c),
		archiveLogs:              NewArchiveLogsClient(c),
		archiveRetentions:        NewArchiveRetentionsClient(c),
		caseSettings:             NewCaseSettingsClient(c),
		healthRules:              NewInfrastructureHealthRulesClient(c),
		ipAccess:                 NewIPAccessClient(c),
		connectors:               NewConnectorsClient(c),
		configGroups:             NewConfigGroupsClient(c),
		customRoles:              NewCustomRolesClient(c),
		dashboards:               NewDashboardClient(c),
		dashboardFolders:         NewDashboardFoldersClient(c),
		enrichments:              NewEnrichmentsClient(c),
		groups:                   NewGroupsClient(c),
		customEnrichments:        NewCustomEnrichmentsClient(c),
		events2metrics:           NewEvents2MetricsClient(c),
		extensions:               NewExtensionsClient(c),
		extensionDeployments:     NewExtensionDeploymentsClient(c),
		integrations:             NewIntegrationsClient(c),
		globalRouters:            NewGlobalRoutersClient(c),
		identity:                 NewIdentityClient(c),
		presets:                  NewPresetsClient(c),
		productAnalyticsFunnels:  NewProductAnalyticsFunnelsClient(c),
		productAnalyticsHeatmaps: NewProductAnalyticsHeatmapsClient(c),
		productAnalyticsPathways: NewProductAnalyticsPathwaysClient(c),
		productAnalyticsSettings: NewProductAnalyticsSettingsClient(c),
		quotas:                   NewQuotasClient(c),
		scopes:                   NewScopesClient(c),
		slos:                     NewSLOsClient(c),
		recordingRules:           NewRecordingRulesClient(c),
		ruleGroups:               NewRuleGroupsClient(c),
		tcoPolicies:              NewTCOPoliciesClient(c),
		webhooks:                 NewWebhooksClient(c),
		views:                    NewViewsClient(c),
		viewsFolders:             NewViewsFoldersClient(c),
		teams:                    NewTeamsClient(c),
		users:                    NewUsersClient(c),
	}
}

// NewActionsClient builds a new ActionsServiceAPIService from CallPropertiesCreator.
func NewActionsClient(c *Config) *actions.ActionsServiceAPIService {
	cfg := actions.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = actions.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return actions.NewAPIClient(cfg).ActionsServiceAPI
}

// NewAIApplicationsClient builds a new AIApplicationsServiceAPIService from CallPropertiesCreator.
func NewAIApplicationsClient(c *Config) *aiapplications.AIApplicationsServiceAPIService {
	cfg := aiapplications.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = aiapplications.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return aiapplications.NewAPIClient(cfg).AIApplicationsServiceAPI
}

// NewAIEvaluationsClient builds a new AIEvaluationsServiceAPIService from CallPropertiesCreator.
func NewAIEvaluationsClient(c *Config) *aievaluations.AIEvaluationsServiceAPIService {
	cfg := aievaluations.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = aievaluations.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return aievaluations.NewAPIClient(cfg).AIEvaluationsServiceAPI
}

// NewCaseSettingsClient builds a new CaseSettingsServiceAPIService from CallPropertiesCreator.
func NewCaseSettingsClient(c *Config) *casesettings.CaseSettingsServiceAPIService {
	cfg := casesettings.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = casesettings.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return casesettings.NewAPIClient(cfg).CaseSettingsServiceAPI
}

// NewInfrastructureHealthRulesClient builds a new InfrastructureHealthRulesServiceAPIService from CallPropertiesCreator.
func NewInfrastructureHealthRulesClient(c *Config) *healthrules.InfrastructureHealthRulesServiceAPIService {
	cfg := healthrules.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = healthrules.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return healthrules.NewAPIClient(cfg).InfrastructureHealthRulesServiceAPI
}

// NewAlertsClient builds a new AlertDefinitionsServiceAPIService from CallPropertiesCreator.
func NewAlertsClient(c *Config) *alerts.AlertDefinitionsServiceAPIService {
	cfg := alerts.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}

	cfg.Servers = alerts.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return alerts.NewAPIClient(cfg).AlertDefinitionsServiceAPI
}

// NewAlertSchedulerClient builds a new AlertSchedulerRuleServiceAPIService from CallPropertiesCreator.
func NewAlertSchedulerClient(c *Config) *alertscheduler.AlertSchedulerRuleServiceAPIService {
	cfg := alertscheduler.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = alertscheduler.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return alertscheduler.NewAPIClient(cfg).AlertSchedulerRuleServiceAPI
}

// NewAPIKeysClient builds a new APIKeysServiceAPIService from CallPropertiesCreator.
func NewAPIKeysClient(c *Config) *apikeys.APIKeysServiceAPIService {
	cfg := apikeys.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = apikeys.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return apikeys.NewAPIClient(cfg).APIKeysServiceAPI
}

// NewArchiveMetricsClient builds a new MetricsDataArchiveServiceAPIService from CallPropertiesCreator.
func NewArchiveMetricsClient(c *Config) *archivemetrics.MetricsDataArchiveServiceAPIService {
	cfg := archivemetrics.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = archivemetrics.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return archivemetrics.NewAPIClient(cfg).MetricsDataArchiveServiceAPI
}

// NewIPAccessClient builds a new IPAccessServiceAPIService from CallPropertiesCreator.
func NewIPAccessClient(c *Config) *ipaccess.IPAccessServiceAPIService {
	cfg := ipaccess.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = ipaccess.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return ipaccess.NewAPIClient(cfg).IPAccessServiceAPI
}

// NewConnectorsClient builds a new ConnectorsServiceAPIService from CallPropertiesCreator.
func NewConnectorsClient(c *Config) *connectors.ConnectorsServiceAPIService {
	cfg := connectors.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = connectors.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return connectors.NewAPIClient(cfg).ConnectorsServiceAPI
}

// NewCustomRolesClient builds a new RoleManagementServiceAPIService from CallPropertiesCreator.
func NewCustomRolesClient(c *Config) *customroles.RoleManagementServiceAPIService {
	cfg := customroles.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = customroles.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return customroles.NewAPIClient(cfg).RoleManagementServiceAPI
}

// NewDashboardClient builds a new DashboardServiceAPIService from CallPropertiesCreator.
func NewDashboardClient(c *Config) *dashboards.DashboardServiceAPIService {
	cfg := dashboards.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = dashboards.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return dashboards.NewAPIClient(cfg).DashboardServiceAPI
}

// NewDashboardFoldersClient builds a new DashboardFoldersServiceAPIService from CallPropertiesCreator.
func NewDashboardFoldersClient(c *Config) *dashboardfolders.DashboardFoldersServiceAPIService {
	cfg := dashboardfolders.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = dashboardfolders.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return dashboardfolders.NewAPIClient(cfg).DashboardFoldersServiceAPI
}

// NewEnrichmentsClient builds a new EnrichmentsServiceAPIService from CallPropertiesCreator.
func NewEnrichmentsClient(c *Config) *enrichments.EnrichmentsServiceAPIService {
	cfg := enrichments.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = enrichments.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return enrichments.NewAPIClient(cfg).EnrichmentsServiceAPI
}

// NewGroupsClient builds a new TeamGroupsManagementServiceAPIService from CallPropertiesCreator.
func NewGroupsClient(c *Config) *groups.TeamGroupsManagementServiceAPIService {
	cfg := groups.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = groups.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return groups.NewAPIClient(cfg).TeamGroupsManagementServiceAPI
}

// NewCustomEnrichmentsClient builds a new CustomEnrichmentsServiceAPIService from CallPropertiesCreator.
func NewCustomEnrichmentsClient(c *Config) *customEnrichments.CustomEnrichmentsServiceAPIService {
	cfg := customEnrichments.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = customEnrichments.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return customEnrichments.NewAPIClient(cfg).CustomEnrichmentsServiceAPI
}

// NewEvents2MetricsClient builds a new Events2MetricsServiceAPIService from CallPropertiesCreator.
func NewEvents2MetricsClient(c *Config) *events2metrics.Events2MetricsServiceAPIService {
	cfg := events2metrics.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = events2metrics.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return events2metrics.NewAPIClient(cfg).Events2MetricsServiceAPI
}

// NewExtensionsClient builds a new ExtensionServiceAPIService from CallPropertiesCreator.
func NewExtensionsClient(c *Config) *extensions.ExtensionServiceAPIService {
	cfg := extensions.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = extensions.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return extensions.NewAPIClient(cfg).ExtensionServiceAPI
}

// NewConfigGroupsClient builds a new FleetManagerConfigurationGroupsAPIService from CallPropertiesCreator.
func NewConfigGroupsClient(c *Config) *configgroups.FleetManagerConfigurationGroupsAPIService {
	cfg := configgroups.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = configgroups.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return configgroups.NewAPIClient(cfg).FleetManagerConfigurationGroupsAPI
}

// NewExtensionDeploymentsClient builds a new ExtensionDeploymentServiceAPIService from CallPropertiesCreator.
func NewExtensionDeploymentsClient(c *Config) *extensiondeployments.ExtensionDeploymentServiceAPIService {
	cfg := extensiondeployments.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = extensiondeployments.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return extensiondeployments.NewAPIClient(cfg).ExtensionDeploymentServiceAPI
}

// NewIntegrationsClient builds a new IntegrationServiceAPIService from CallPropertiesCreator.
func NewIntegrationsClient(c *Config) *integrations.IntegrationServiceAPIService {
	cfg := integrations.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = integrations.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return integrations.NewAPIClient(cfg).IntegrationServiceAPI
}

// NewGlobalRoutersClient builds a new GlobalRoutersServiceAPIService from CallPropertiesCreator.
func NewGlobalRoutersClient(c *Config) *globalrouters.GlobalRoutersServiceAPIService {
	cfg := globalrouters.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = globalrouters.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return globalrouters.NewAPIClient(cfg).GlobalRoutersServiceAPI
}

// NewIdentityClient builds a new IdentityServiceAPIService from CallPropertiesCreator.
func NewIdentityClient(c *Config) *identity.IdentityServiceAPIService {
	cfg := identity.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = identity.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return identity.NewAPIClient(cfg).IdentityServiceAPI
}

// NewPresetsClient builds a new PresetsServiceAPIService from CallPropertiesCreator.
func NewPresetsClient(c *Config) *presets.PresetsServiceAPIService {
	cfg := presets.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = presets.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return presets.NewAPIClient(cfg).PresetsServiceAPI
}

// NewProductAnalyticsFunnelsClient builds a new ProductAnalyticsFunnelsServiceAPIService from CallPropertiesCreator.
func NewProductAnalyticsFunnelsClient(c *Config) *pafunnels.ProductAnalyticsFunnelsServiceAPIService {
	cfg := pafunnels.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = pafunnels.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return pafunnels.NewAPIClient(cfg).ProductAnalyticsFunnelsServiceAPI
}

// NewProductAnalyticsHeatmapsClient builds a new ProductAnalyticsHeatmapsServiceAPIService from CallPropertiesCreator.
func NewProductAnalyticsHeatmapsClient(c *Config) *paheatmaps.ProductAnalyticsHeatmapsServiceAPIService {
	cfg := paheatmaps.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = paheatmaps.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return paheatmaps.NewAPIClient(cfg).ProductAnalyticsHeatmapsServiceAPI
}

// NewProductAnalyticsPathwaysClient builds a new ProductAnalyticsPathwaysServiceAPIService from CallPropertiesCreator.
func NewProductAnalyticsPathwaysClient(c *Config) *papathways.ProductAnalyticsPathwaysServiceAPIService {
	cfg := papathways.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = papathways.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return papathways.NewAPIClient(cfg).ProductAnalyticsPathwaysServiceAPI
}

// NewProductAnalyticsSettingsClient builds a new ProductAnalyticsSettingsServiceAPIService from CallPropertiesCreator.
func NewProductAnalyticsSettingsClient(c *Config) *pasettings.ProductAnalyticsSettingsServiceAPIService {
	cfg := pasettings.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = pasettings.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return pasettings.NewAPIClient(cfg).ProductAnalyticsSettingsServiceAPI
}

// NewQuotasClient builds a new QuotaAllocationRuleSetServiceAPIService from CallPropertiesCreator.
func NewQuotasClient(c *Config) *quotas.QuotaAllocationRuleSetServiceAPIService {
	cfg := quotas.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = quotas.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return quotas.NewAPIClient(cfg).QuotaAllocationRuleSetServiceAPI
}

// NewScopesClient builds a new ScopesServiceAPIService from CallPropertiesCreator.
func NewScopesClient(c *Config) *scopes.ScopesServiceAPIService {
	cfg := scopes.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = scopes.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return scopes.NewAPIClient(cfg).ScopesServiceAPI
}

// NewSLOsClient builds a new SlosServiceAPIService from CallPropertiesCreator.
func NewSLOsClient(c *Config) *slos.SlosServiceAPIService {
	cfg := slos.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = slos.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return slos.NewAPIClient(cfg).SlosServiceAPI
}

// NewRecordingRulesClient builds a new RecordingRulesServiceAPIService from CallPropertiesCreator.
func NewRecordingRulesClient(c *Config) *recordingrules.RecordingRulesServiceAPIService {
	cfg := recordingrules.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = recordingrules.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return recordingrules.NewAPIClient(cfg).RecordingRulesServiceAPI
}

// NewRuleGroupsClient builds a new RuleGroupsServiceAPIService from CallPropertiesCreator.
func NewRuleGroupsClient(c *Config) *rulegroups.RuleGroupsServiceAPIService {
	cfg := rulegroups.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = rulegroups.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return rulegroups.NewAPIClient(cfg).RuleGroupsServiceAPI
}

// NewTCOPoliciesClient builds a new PoliciesServiceAPIService from CallPropertiesCreator.
func NewTCOPoliciesClient(c *Config) *tcopolicies.PoliciesServiceAPIService {
	cfg := tcopolicies.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = tcopolicies.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return tcopolicies.NewAPIClient(cfg).PoliciesServiceAPI
}

// NewWebhooksClient builds a new OutgoingWebhooksServiceAPIService from CallPropertiesCreator.
func NewWebhooksClient(c *Config) *webhooks.OutgoingWebhooksServiceAPIService {
	cfg := webhooks.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = webhooks.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return webhooks.NewAPIClient(cfg).OutgoingWebhooksServiceAPI
}

// NewViewsClient builds a new ViewsServiceAPIService from CallPropertiesCreator.
func NewViewsClient(c *Config) *views.ViewsServiceAPIService {
	cfg := views.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = views.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return views.NewAPIClient(cfg).ViewsServiceAPI
}

// NewViewsFoldersClient builds a new FoldersForViewsServiceAPIService from CallPropertiesCreator.
func NewViewsFoldersClient(c *Config) *viewsfolders.FoldersForViewsServiceAPIService {
	cfg := viewsfolders.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = viewsfolders.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return viewsfolders.NewAPIClient(cfg).FoldersForViewsServiceAPI
}

// NewArchiveLogsClient builds a new TargetServiceAPIService from CallPropertiesCreator.
func NewArchiveLogsClient(c *Config) *targets.TargetServiceAPIService {
	cfg := targets.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = targets.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return targets.NewAPIClient(cfg).TargetServiceAPI
}

// NewArchiveRetentionsClient builds a new RetentionsServiceAPIService from CallPropertiesCreator.
func NewArchiveRetentionsClient(c *Config) *archiveretention.RetentionsServiceAPIService {
	cfg := archiveretention.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = archiveretention.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return archiveretention.NewAPIClient(cfg).RetentionsServiceAPI
}

// NewTeamsClient builds a new TeamsServiceAPIService from CallPropertiesCreator.
func NewTeamsClient(c *Config) *teams.TeamsServiceAPIService {
	cfg := teams.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = teams.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return teams.NewAPIClient(cfg).TeamsServiceAPI
}

// NewUsersClient builds a new UsersManagementServiceAPIService from CallPropertiesCreator.
func NewUsersClient(c *Config) *users.UsersManagementServiceAPIService {
	cfg := users.NewConfiguration()
	if c.httpClient != nil {
		cfg.HTTPClient = c.httpClient
	}
	cfg.Servers = users.ServerConfigurations{{URL: c.url}}
	for k, v := range c.headers {
		cfg.AddDefaultHeader(k, v)
	}
	return users.NewAPIClient(cfg).UsersManagementServiceAPI
}
