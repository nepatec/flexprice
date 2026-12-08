package activities

import (
	"testing"

	domainEntitlement "github.com/flexprice/flexprice/internal/domain/entitlement"
	domainFeature "github.com/flexprice/flexprice/internal/domain/feature"
	domainPlan "github.com/flexprice/flexprice/internal/domain/plan"
	"github.com/flexprice/flexprice/internal/ee/service"
	temporalmodels "github.com/flexprice/flexprice/internal/temporal/models"
	"github.com/flexprice/flexprice/internal/testutil"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/samber/lo"
	"github.com/stretchr/testify/suite"
)

// Nepatec fork: the cloned features, plans and entitlements are announced like ones created via the API.
type EnvironmentActivitiesSuite struct {
	testutil.BaseServiceTestSuite
}

func TestEnvironmentActivities(t *testing.T) {
	suite.Run(t, new(EnvironmentActivitiesSuite))
}

func (s *EnvironmentActivitiesSuite) TestClonePublishesCreatedEvents() {
	s.WithEnvironment("env_source")
	ctx := s.GetContext()
	s.NoError(s.GetStores().FeatureRepo.Create(ctx, &domainFeature.Feature{
		ID: "feat-src", Name: "Feature", LookupKey: "feature", Type: types.FeatureTypeBoolean,
		EnvironmentID: "env_source", BaseModel: types.GetDefaultBaseModel(ctx)}))
	s.NoError(s.GetStores().PlanRepo.Create(ctx, &domainPlan.Plan{
		ID: "plan-src", Name: "Plan", EnvironmentID: "env_source", BaseModel: types.GetDefaultBaseModel(ctx)}))
	_, err := s.GetStores().EntitlementRepo.Create(ctx, &domainEntitlement.Entitlement{
		ID: "ent-src", EntityType: types.ENTITLEMENT_ENTITY_TYPE_PLAN, EntityID: "plan-src", FeatureID: "feat-src",
		FeatureType: types.FeatureTypeBoolean, IsEnabled: true, EnvironmentID: "env_source",
		BaseModel: types.GetDefaultBaseModel(ctx)})
	s.NoError(err)

	activities := NewEnvironmentActivities(service.ServiceParams{
		Logger:           s.GetLogger(),
		DB:               s.GetDB(),
		PlanRepo:         s.GetStores().PlanRepo,
		PriceRepo:        s.GetStores().PriceRepo,
		EntitlementRepo:  s.GetStores().EntitlementRepo,
		CreditGrantRepo:  s.GetStores().CreditGrantRepo,
		FeatureRepo:      s.GetStores().FeatureRepo,
		MeterRepo:        s.GetStores().MeterRepo,
		WebhookPublisher: s.GetWebhookPublisher(),
	})
	input := temporalmodels.CloneEnvironmentInput{
		SourceEnvironmentID: "env_source",
		TargetEnvironmentID: "env_target",
		TenantID:            types.GetTenantID(ctx),
		UserID:              types.GetUserID(ctx),
	}
	features, err := activities.CloneEnvironmentFeatures(ctx, input)
	s.NoError(err)
	s.Equal(1, features.FeaturesCloned)
	plans, err := activities.CloneEnvironmentPlans(ctx, input)
	s.NoError(err)
	s.Equal(1, plans.PlansCloned)

	webhooks := s.GetPublishedWebhooks()
	s.Equal([]types.WebhookEventName{
		types.WebhookEventFeatureCreated,
		types.WebhookEventEntitlementCreated,
		types.WebhookEventPlanCreated,
	}, lo.Map(webhooks, func(w *types.WebhookEvent, _ int) types.WebhookEventName { return w.EventName }))
	for _, webhook := range webhooks {
		s.Equal("env_target", webhook.EnvironmentID)
	}
	s.Equal(features.FeatureIDs[0], webhooks[0].EntityID)
	s.Equal(plans.PlanIDs[0], webhooks[2].EntityID)
}
