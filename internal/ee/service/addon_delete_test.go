package service

import (
	"testing"
	"time"

	"github.com/flexprice/flexprice/internal/domain/addon"
	"github.com/flexprice/flexprice/internal/domain/addonassociation"
	"github.com/flexprice/flexprice/internal/domain/subscription"
	"github.com/flexprice/flexprice/internal/testutil"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/samber/lo"
	"github.com/stretchr/testify/suite"
)

type AddonDeleteSuite struct {
	testutil.BaseServiceTestSuite
}

func TestAddonDeleteSuite(t *testing.T) {
	suite.Run(t, new(AddonDeleteSuite))
}

func (s *AddonDeleteSuite) TestDeleteAddon_InUseOnlyOnLiveSubscriptions() {
	now := time.Now().UTC()
	past, future := now.Add(-time.Hour), now.Add(30*24*time.Hour)

	tests := []struct {
		name               string
		subscriptionStatus types.SubscriptionStatus
		archived           bool
		addonStatus        types.AddonStatus
		associationEnd     *time.Time
		lineItemEnd        time.Time
		wantInUse          bool
	}{
		{name: "active subscription", subscriptionStatus: types.SubscriptionStatusActive, addonStatus: types.AddonStatusActive, wantInUse: true},
		{name: "draft subscription", subscriptionStatus: types.SubscriptionStatusDraft, addonStatus: types.AddonStatusActive, wantInUse: true},
		// A cancellation ends the line items but leaves a onetime addon's association active until its period end.
		{name: "cancelled subscription", subscriptionStatus: types.SubscriptionStatusCancelled, addonStatus: types.AddonStatusActive, associationEnd: &future, lineItemEnd: past},
		// Discarding a draft archives it and leaves its line items published and open-ended.
		{name: "archived draft subscription", subscriptionStatus: types.SubscriptionStatusDraft, archived: true, addonStatus: types.AddonStatusActive},
		{name: "removed from active subscription", subscriptionStatus: types.SubscriptionStatusActive, addonStatus: types.AddonStatusCancelled, associationEnd: &past, lineItemEnd: past},
		{name: "ended on active subscription", subscriptionStatus: types.SubscriptionStatusActive, addonStatus: types.AddonStatusActive, associationEnd: &past, lineItemEnd: past},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			ctx := s.GetContext()
			stores := s.GetStores()
			svc := &addonService{ServiceParams: ServiceParams{
				Logger:                   s.GetLogger(),
				AddonRepo:                stores.AddonRepo,
				AddonAssociationRepo:     stores.AddonAssociationRepo,
				SubscriptionLineItemRepo: stores.SubscriptionLineItemRepo,
				SubRepo:                  stores.SubscriptionRepo,
				WebhookPublisher:         s.GetWebhookPublisher(),
			}}

			s.Require().NoError(stores.AddonRepo.Create(ctx, &addon.Addon{ID: "addon-1", Name: "Addon", LookupKey: "addon-1", BaseModel: types.GetDefaultBaseModel(ctx)}))
			s.Require().NoError(stores.SubscriptionRepo.Create(ctx, &subscription.Subscription{
				ID:                 "sub-1",
				SubscriptionStatus: tt.subscriptionStatus,
				BaseModel:          types.GetDefaultBaseModel(ctx),
			}))
			s.Require().NoError(stores.AddonAssociationRepo.Create(ctx, &addonassociation.AddonAssociation{
				ID:          "assoc-1",
				EntityID:    "sub-1",
				EntityType:  types.AddonAssociationEntityTypeSubscription,
				AddonID:     "addon-1",
				StartDate:   lo.ToPtr(now.Add(-24 * time.Hour)),
				EndDate:     tt.associationEnd,
				AddonStatus: tt.addonStatus,
				BaseModel:   types.GetDefaultBaseModel(ctx),
			}))
			s.Require().NoError(stores.SubscriptionLineItemRepo.Create(ctx, &subscription.SubscriptionLineItem{
				ID:                 "line-1",
				SubscriptionID:     "sub-1",
				EntityID:           "addon-1",
				EntityType:         types.SubscriptionLineItemEntityTypeAddon,
				AddonAssociationID: lo.ToPtr("assoc-1"),
				StartDate:          now.Add(-24 * time.Hour),
				EndDate:            tt.lineItemEnd,
				BaseModel:          types.GetDefaultBaseModel(ctx),
			}))
			if tt.archived {
				s.Require().NoError(stores.SubscriptionRepo.Delete(ctx, "sub-1"))
			}

			err := svc.DeleteAddon(ctx, "addon-1")

			if tt.wantInUse {
				s.ErrorContains(err, "cannot delete addon that is in use")
				return
			}
			s.NoError(err)
		})
	}
}
