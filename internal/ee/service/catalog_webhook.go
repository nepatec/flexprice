package service

import (
	"context"
	"encoding/json"

	"github.com/flexprice/flexprice/internal/api/dto"
	"github.com/flexprice/flexprice/internal/clock"
	"github.com/flexprice/flexprice/internal/domain/addon"
	"github.com/flexprice/flexprice/internal/domain/plan"
	"github.com/flexprice/flexprice/internal/domain/price"
	"github.com/flexprice/flexprice/internal/types"
	webhookDto "github.com/flexprice/flexprice/internal/webhook/dto"
	"github.com/samber/lo"
)

// Nepatec fork: plan, addon and price events (see types.WebhookEventPlanCreated), and the entitlement and feature
// events of the entitlements and features that plan deletion and cloning write in bulk.
//
// Published like upstream's feature and entitlement events: right after the write, with the context of the write (in a
// transaction only if the write already has one). A failed publish is logged and does not fail the change.

// PublishPlanEvent is also used by the environment clone workflow. The prices are those created with the plan (clone).
func PublishPlanEvent(ctx context.Context, params ServiceParams, eventName types.WebhookEventName, p *plan.Plan, prices []*price.Price) {
	publishEvent(ctx, params, eventName, types.SystemEntityTypePlan, p.ID,
		webhookDto.PlanWebhookPayload{EventType: eventName, Plan: &dto.PlanResponse{
			Plan:   p,
			Prices: lo.Map(prices, func(pr *price.Price, _ int) *dto.PriceResponse { return &dto.PriceResponse{Price: pr} }),
		}})
}

func publishAddonEvent(ctx context.Context, params ServiceParams, eventName types.WebhookEventName, a *addon.Addon) {
	publishEvent(ctx, params, eventName, types.SystemEntityTypeAddon, a.ID,
		webhookDto.AddonWebhookPayload{EventType: eventName, Addon: &dto.AddonResponse{Addon: a}})
}

// publishPriceEvent publishes events of plan and addon prices only (not of subscription overrides, commitments, …).
func publishPriceEvent(ctx context.Context, params ServiceParams, eventName types.WebhookEventName, p *price.Price) {
	if p.EntityType != types.PRICE_ENTITY_TYPE_PLAN && p.EntityType != types.PRICE_ENTITY_TYPE_ADDON {
		return
	}
	publishEvent(ctx, params, eventName, types.SystemEntityTypePrice, p.ID,
		webhookDto.PriceWebhookPayload{EventType: eventName, Price: &dto.PriceResponse{Price: p}})
}

// PublishEntitlementEvent publishes like the entitlement service (also used by the environment clone workflow).
func PublishEntitlementEvent(ctx context.Context, params ServiceParams, eventName types.WebhookEventName, entitlementID string) {
	publishEvent(ctx, params, eventName, types.SystemEntityTypeEntitlement, entitlementID,
		webhookDto.InternalEntitlementEvent{EntitlementID: entitlementID, TenantID: types.GetTenantID(ctx)})
}

// PublishFeatureEvent publishes like the feature service (used by the environment clone workflow).
func PublishFeatureEvent(ctx context.Context, params ServiceParams, eventName types.WebhookEventName, featureID string) {
	publishEvent(ctx, params, eventName, types.SystemEntityTypeFeature, featureID,
		webhookDto.InternalFeatureEvent{FeatureID: featureID, TenantID: types.GetTenantID(ctx)})
}

func publishEvent(ctx context.Context, params ServiceParams, eventName types.WebhookEventName, entityType types.SystemEntityType, entityID string, payload any) {
	if params.WebhookPublisher == nil { // Not set in many upstream tests
		return
	}

	webhookPayload, err := json.Marshal(payload)
	if err != nil {
		params.Logger.Error(ctx, "failed to marshal webhook payload", "error", err)
		return
	}

	if err := params.WebhookPublisher.PublishWebhook(ctx, &types.WebhookEvent{
		ID:            types.GenerateUUIDWithPrefix(types.UUID_PREFIX_SYSTEM_EVENT),
		EventName:     eventName,
		TenantID:      types.GetTenantID(ctx),
		EnvironmentID: types.GetEnvironmentID(ctx),
		UserID:        types.GetUserID(ctx),
		Timestamp:     clock.Now(),
		Payload:       json.RawMessage(webhookPayload),
		EntityType:    entityType,
		EntityID:      entityID,
	}); err != nil {
		params.Logger.Error(ctx, "failed to publish webhook event", "event_name", eventName, "error", err)
	}
}
