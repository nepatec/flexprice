package types

// Plan, addon and price events (Nepatec fork: lets a consumer keep its copy of the product catalog up to date)
const (
	WebhookEventPlanCreated WebhookEventName = "plan.created"
	WebhookEventPlanUpdated WebhookEventName = "plan.updated"
	WebhookEventPlanDeleted WebhookEventName = "plan.deleted"

	WebhookEventAddonCreated WebhookEventName = "addon.created"
	WebhookEventAddonUpdated WebhookEventName = "addon.updated"
	WebhookEventAddonDeleted WebhookEventName = "addon.deleted"

	// Prices of plans and addons only. A price update that changes the amount terminates the price and creates a new
	// one (price.created).
	WebhookEventPriceCreated WebhookEventName = "price.created"
	WebhookEventPriceUpdated WebhookEventName = "price.updated"
	WebhookEventPriceDeleted WebhookEventName = "price.deleted"
)

const SystemEntityTypeAddon SystemEntityType = "addon"
