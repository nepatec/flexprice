package service

import (
	"encoding/json"

	"github.com/flexprice/flexprice/internal/api/dto"
	"github.com/flexprice/flexprice/internal/domain/entitlement"
	"github.com/flexprice/flexprice/internal/domain/plan"
	"github.com/flexprice/flexprice/internal/domain/price"
	"github.com/flexprice/flexprice/internal/testutil"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
)

// Nepatec fork: plan, addon and price events, and entitlement events of bulk writes (see catalog_webhook.go).

func (s *PlanServiceSuite) catalogEvents() []map[string]any {
	var events []map[string]any
	for _, event := range s.GetWebhookPublisher().(*testutil.InMemoryWebhookPublisher).Events() {
		var payload map[string]any
		s.NoError(json.Unmarshal(event.Payload, &payload))
		if eventType, ok := payload["event_type"]; ok {
			s.Equal(string(event.EventName), eventType)
		} else {
			payload["event_type"] = string(event.EventName) // Internal payload (completed when delivered)
		}
		events = append(events, payload)
	}
	return events
}

func (s *PlanServiceSuite) TestPlanEvents() {
	ctx := s.GetContext()
	s.NoError(s.GetStores().PlanRepo.Create(ctx, &plan.Plan{ID: "plan-ev", Name: "Plan", BaseModel: types.GetDefaultBaseModel(ctx)}))
	s.createPlanEntitlement("ent-ev", "plan-ev")

	_, err := s.service.UpdatePlan(ctx, "plan-ev", dto.UpdatePlanRequest{Description: lo.ToPtr("New description")})
	s.NoError(err)
	s.NoError(s.service.DeletePlan(ctx, "plan-ev"))

	events := s.catalogEvents()
	s.Len(events, 3)
	s.Equal("plan.updated", events[0]["event_type"])
	s.Equal("New description", events[0]["plan"].(map[string]any)["description"])
	// The entitlements deleted with the plan
	s.Equal("entitlement.deleted", events[1]["event_type"])
	s.Equal("ent-ev", events[1]["entitlement_id"])
	s.Equal("plan.deleted", events[2]["event_type"])
	s.Equal(string(types.StatusArchived), events[2]["plan"].(map[string]any)["status"])
}

func (s *PlanServiceSuite) createPlanEntitlement(id, planID string) {
	ctx := s.GetContext()
	_, err := s.GetStores().EntitlementRepo.Create(ctx, &entitlement.Entitlement{
		ID:          id,
		EntityType:  types.ENTITLEMENT_ENTITY_TYPE_PLAN,
		EntityID:    planID,
		FeatureID:   "feat-1",
		FeatureType: types.FeatureTypeBoolean,
		IsEnabled:   true,
		BaseModel:   types.GetDefaultBaseModel(ctx),
	})
	s.NoError(err)
}

func (s *PlanServiceSuite) TestPriceEvents() {
	ctx := s.GetContext()
	params := s.params
	params.SettingsRepo = s.GetStores().SettingsRepo
	priceService := NewPriceService(params)
	s.NoError(s.GetStores().PriceRepo.Create(ctx, &price.Price{
		ID:                 "price-ev",
		Amount:             decimal.NewFromInt(100),
		Currency:           "usd",
		EntityType:         types.PRICE_ENTITY_TYPE_PLAN,
		EntityID:           "plan-1",
		Type:               types.PRICE_TYPE_FIXED,
		BillingPeriod:      types.BILLING_PERIOD_MONTHLY,
		BillingPeriodCount: 1,
		BillingModel:       types.BILLING_MODEL_FLAT_FEE,
		InvoiceCadence:     types.InvoiceCadenceAdvance,
		BaseModel:          types.GetDefaultBaseModel(ctx),
	}))

	// A new amount replaces the price
	newPrice, err := priceService.UpdatePrice(ctx, "price-ev", dto.UpdatePriceRequest{Amount: lo.ToPtr(decimal.NewFromInt(200))})
	s.NoError(err)
	s.NoError(priceService.DeletePrice(ctx, newPrice.ID, dto.DeletePriceRequest{}))

	events := s.catalogEvents()
	s.Len(events, 3)
	s.Equal("price.updated", events[0]["event_type"])
	s.Equal("price-ev", events[0]["price"].(map[string]any)["id"])
	s.NotNil(events[0]["price"].(map[string]any)["end_date"])
	s.Equal("price.created", events[1]["event_type"])
	s.Equal(newPrice.ID, events[1]["price"].(map[string]any)["id"])
	s.Equal("price.deleted", events[2]["event_type"])
	s.Equal(newPrice.ID, events[2]["price"].(map[string]any)["id"])
	s.Equal("PLAN", events[2]["price"].(map[string]any)["entity_type"])
}

func (s *PlanServiceSuite) TestClonePlanEventContainsThePrices() {
	ctx := s.GetContext()
	s.NoError(s.GetStores().PlanRepo.Create(ctx, &plan.Plan{ID: "plan-src", Name: "Source", LookupKey: "source", BaseModel: types.GetDefaultBaseModel(ctx)}))
	s.NoError(s.GetStores().PriceRepo.Create(ctx, &price.Price{
		ID:                 "price-src",
		Amount:             decimal.NewFromInt(100),
		Currency:           "usd",
		EntityType:         types.PRICE_ENTITY_TYPE_PLAN,
		EntityID:           "plan-src",
		Type:               types.PRICE_TYPE_FIXED,
		BillingPeriod:      types.BILLING_PERIOD_MONTHLY,
		BillingPeriodCount: 1,
		BillingModel:       types.BILLING_MODEL_FLAT_FEE,
		InvoiceCadence:     types.InvoiceCadenceAdvance,
		BaseModel:          types.GetDefaultBaseModel(ctx),
	}))
	s.createPlanEntitlement("ent-src", "plan-src")

	clone, err := s.service.ClonePlan(ctx, "plan-src", dto.ClonePlanRequest{Name: "Clone", LookupKey: "clone"})
	s.NoError(err)

	// One event for the plan and its prices (no price.created per cloned price), one per cloned entitlement
	events := s.catalogEvents()
	s.Len(events, 2)
	s.Equal("entitlement.created", events[0]["event_type"])
	s.Equal(clone.Entitlements[0].ID, events[0]["entitlement_id"])
	s.Equal("plan.created", events[1]["event_type"])
	plan := events[1]["plan"].(map[string]any)
	s.Equal(clone.ID, plan["id"])
	s.Len(plan["prices"], 1)
}
