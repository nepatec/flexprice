package payload

import (
	"context"
	"encoding/json"

	"github.com/flexprice/flexprice/internal/types"
)

// catalogPayloadBuilder sends the payload of plan, addon and price events as published.
type catalogPayloadBuilder struct{}

func (catalogPayloadBuilder) BuildPayload(_ context.Context, _ types.WebhookEventName, data json.RawMessage) (json.RawMessage, error) {
	return data, nil
}

func registerCatalogBuilders(builders map[types.WebhookEventName]func() PayloadBuilder) {
	for _, e := range []types.WebhookEventName{
		types.WebhookEventPlanCreated,
		types.WebhookEventPlanUpdated,
		types.WebhookEventPlanDeleted,
		types.WebhookEventAddonCreated,
		types.WebhookEventAddonUpdated,
		types.WebhookEventAddonDeleted,
		types.WebhookEventPriceCreated,
		types.WebhookEventPriceUpdated,
		types.WebhookEventPriceDeleted,
	} {
		builders[e] = func() PayloadBuilder { return catalogPayloadBuilder{} }
	}
}
