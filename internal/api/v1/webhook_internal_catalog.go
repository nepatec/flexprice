package v1

import (
	webhookDto "github.com/flexprice/flexprice/internal/webhook/dto"
)

// Nepatec fork: doc-only stubs of the plan, addon and price events (see webhook_internal.go).

var _ = []any{
	(*webhookDto.PlanWebhookPayload)(nil),
	(*webhookDto.AddonWebhookPayload)(nil),
	(*webhookDto.PriceWebhookPayload)(nil),
}

// WebhookEventPlanCreated godoc
// @Summary plan.created
// @Description Fired when a new plan is created. A cloned plan (also by an environment clone) contains the prices created with it (no price.created for them). Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.PlanWebhookPayload "Webhook payload"
// @Router /webhook-events/plan.created [post]
func WebhookEventPlanCreated() {}

// WebhookEventPlanUpdated godoc
// @Summary plan.updated
// @Description Fired when a plan is updated. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.PlanWebhookPayload "Webhook payload"
// @Router /webhook-events/plan.updated [post]
func WebhookEventPlanUpdated() {}

// WebhookEventPlanDeleted godoc
// @Summary plan.deleted
// @Description Fired when a plan is archived. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.PlanWebhookPayload "Webhook payload"
// @Router /webhook-events/plan.deleted [post]
func WebhookEventPlanDeleted() {}

// WebhookEventAddonCreated godoc
// @Summary addon.created
// @Description Fired when a new addon is created. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.AddonWebhookPayload "Webhook payload"
// @Router /webhook-events/addon.created [post]
func WebhookEventAddonCreated() {}

// WebhookEventAddonUpdated godoc
// @Summary addon.updated
// @Description Fired when an addon is updated. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.AddonWebhookPayload "Webhook payload"
// @Router /webhook-events/addon.updated [post]
func WebhookEventAddonUpdated() {}

// WebhookEventAddonDeleted godoc
// @Summary addon.deleted
// @Description Fired when an addon is archived. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.AddonWebhookPayload "Webhook payload"
// @Router /webhook-events/addon.deleted [post]
func WebhookEventAddonDeleted() {}

// WebhookEventPriceCreated godoc
// @Summary price.created
// @Description Fired when a new price of a plan or addon is created (also when an update of the amount replaces a price, not for the prices of a cloned plan). Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.PriceWebhookPayload "Webhook payload"
// @Router /webhook-events/price.created [post]
func WebhookEventPriceCreated() {}

// WebhookEventPriceUpdated godoc
// @Summary price.updated
// @Description Fired when a price of a plan or addon is updated or terminated by an update of the amount. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.PriceWebhookPayload "Webhook payload"
// @Router /webhook-events/price.updated [post]
func WebhookEventPriceUpdated() {}

// WebhookEventPriceDeleted godoc
// @Summary price.deleted
// @Description Fired when a price of a plan or addon is terminated. Doc-only for parsing.
// @Tags Webhook Events
// @Accept json
// @Produce json
// @Success 200 {object} webhookDto.PriceWebhookPayload "Webhook payload"
// @Router /webhook-events/price.deleted [post]
func WebhookEventPriceDeleted() {}
