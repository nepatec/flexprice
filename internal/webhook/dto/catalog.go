package webhookDto

import (
	"github.com/flexprice/flexprice/internal/api/dto"
	"github.com/flexprice/flexprice/internal/types"
)

// The catalog payloads are complete when published (snapshot of the change, also of a deleted entity).

type PlanWebhookPayload struct {
	EventType types.WebhookEventName `json:"event_type"`
	Plan      *dto.PlanResponse      `json:"plan"`
}

type AddonWebhookPayload struct {
	EventType types.WebhookEventName `json:"event_type"`
	Addon     *dto.AddonResponse     `json:"addon"`
}

type PriceWebhookPayload struct {
	EventType types.WebhookEventName `json:"event_type"`
	Price     *dto.PriceResponse     `json:"price"`
}
