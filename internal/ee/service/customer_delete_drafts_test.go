package service

import (
	"github.com/flexprice/flexprice/internal/domain/addonassociation"
	domainCustomer "github.com/flexprice/flexprice/internal/domain/customer"
	"github.com/flexprice/flexprice/internal/domain/subscription"
	"github.com/flexprice/flexprice/internal/types"
)

func (s *CustomerServiceSuite) TestDeleteCustomer_BlockedWhileBilling() {
	for _, status := range []types.SubscriptionStatus{
		types.SubscriptionStatusPaused,
		types.SubscriptionStatusTrialing,
		types.SubscriptionStatusIncomplete,
	} {
		s.Run(string(status), func() {
			s.SetupTest()
			ctx := s.GetContext()
			s.Require().NoError(s.GetStores().CustomerRepo.Create(ctx, &domainCustomer.Customer{ID: "cust-billing", Name: "Customer", BaseModel: types.GetDefaultBaseModel(ctx)}))
			s.Require().NoError(s.GetStores().SubscriptionRepo.Create(ctx, &subscription.Subscription{
				ID:                 "sub-billing",
				CustomerID:         "cust-billing",
				SubscriptionStatus: status,
				BaseModel:          types.GetDefaultBaseModel(ctx),
			}))

			err := s.service.DeleteCustomer(ctx, "cust-billing")

			s.ErrorContains(err, "customer cannot be deleted due to active subscriptions")
		})
	}
}

func (s *CustomerServiceSuite) TestDeleteCustomer_ArchivesDraftSubscriptions() {
	ctx := s.GetContext()
	stores := s.GetStores()
	service := NewCustomerService(ServiceParams{
		Logger:                     s.GetLogger(),
		DB:                         s.GetDB(),
		CustomerRepo:               stores.CustomerRepo,
		SubRepo:                    stores.SubscriptionRepo,
		WalletRepo:                 stores.WalletRepo,
		AddonAssociationRepo:       stores.AddonAssociationRepo,
		CouponAssociationRepo:      stores.CouponAssociationRepo,
		CreditGrantRepo:            stores.CreditGrantRepo,
		CreditGrantApplicationRepo: stores.CreditGrantApplicationRepo,
		CommitmentRepo:             stores.CommitmentRepo,
		TaxAssociationRepo:         stores.TaxAssociationRepo,
		SettingsRepo:               stores.SettingsRepo,
		WebhookPublisher:           s.GetWebhookPublisher(),
	})

	s.Require().NoError(stores.CustomerRepo.Create(ctx, &domainCustomer.Customer{ID: "cust-drafts", Name: "Customer", BaseModel: types.GetDefaultBaseModel(ctx)}))
	for id, status := range map[string]types.SubscriptionStatus{
		"sub-draft":     types.SubscriptionStatusDraft,
		"sub-cancelled": types.SubscriptionStatusCancelled,
	} {
		s.Require().NoError(stores.SubscriptionRepo.Create(ctx, &subscription.Subscription{
			ID:                 id,
			CustomerID:         "cust-drafts",
			SubscriptionStatus: status,
			BaseModel:          types.GetDefaultBaseModel(ctx),
		}))
	}
	s.Require().NoError(stores.AddonAssociationRepo.Create(ctx, &addonassociation.AddonAssociation{
		ID:          "assoc-draft",
		EntityID:    "sub-draft",
		EntityType:  types.AddonAssociationEntityTypeSubscription,
		AddonID:     "addon-1",
		AddonStatus: types.AddonStatusActive,
		BaseModel:   types.GetDefaultBaseModel(ctx),
	}))

	s.Require().NoError(service.DeleteCustomer(ctx, "cust-drafts"))

	draft, err := stores.SubscriptionRepo.Get(ctx, "sub-draft")
	s.Require().NoError(err)
	s.Equal(types.StatusArchived, draft.Status)
	association, err := stores.AddonAssociationRepo.GetByID(ctx, "assoc-draft")
	s.Require().NoError(err)
	s.Equal(types.StatusArchived, association.Status)
	cancelled, err := stores.SubscriptionRepo.Get(ctx, "sub-cancelled")
	s.Require().NoError(err)
	s.Equal(types.StatusPublished, cancelled.Status)
}
