package payload

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/flexprice/flexprice/internal/types"
	"github.com/stretchr/testify/require"
)

func TestCatalogBuilders(t *testing.T) {
	factory := NewPayloadBuilderFactory(&Services{})
	data := json.RawMessage(`{"event_type":"plan.updated","plan":{"id":"plan-1"}}`)
	for _, e := range []types.WebhookEventName{types.WebhookEventPlanUpdated, types.WebhookEventAddonDeleted, types.WebhookEventPriceCreated} {
		builder, err := factory.GetBuilder(e)
		require.NoError(t, err)
		payload, err := builder.BuildPayload(context.Background(), e, data)
		require.NoError(t, err)
		require.JSONEq(t, string(data), string(payload))
	}
}
