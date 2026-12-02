package service

import (
	"context"

	"github.com/flexprice/flexprice/internal/api/dto"
	"github.com/flexprice/flexprice/internal/domain/invoice"
	"github.com/flexprice/flexprice/internal/domain/taxapplied"
	"github.com/flexprice/flexprice/internal/types"
)

// nativeTaxEngine is Flexprice's own calculation behind the same interface as an external
// one. It runs the rate cascade and arithmetic the tax service already owns.
type nativeTaxEngine struct {
	ServiceParams
}

func (e *nativeTaxEngine) GetProvider() types.TaxProvider {
	return types.TaxProviderFlexprice
}

// Calculate returns the amount untaxed for anything that is not an invoice. Native tax is
// resolved from an invoice's rate associations; a credit note has none of its own, so a natively
// credited amount carries no tax today. An invoice never reaches here: the invoice path resolves
// its rates first and calls TaxService.CalculateTaxes with them.
func (e *nativeTaxEngine) Calculate(ctx context.Context, req dto.TaxCalculationRequest) (*dto.TaxCalculationResult, error) {
	return &dto.TaxCalculationResult{
		Provider:    types.TaxProviderFlexprice,
		AmountTotal: req.Amount,
	}, nil
}

// Commit does nothing. Native tax is filed by the tenant, not by a provider, so there is
// no transaction to record.
func (e *nativeTaxEngine) Commit(ctx context.Context, inv *invoice.Invoice, appliedTaxes []*taxapplied.TaxApplied) (string, error) {
	return "", nil
}

// Reverse does nothing. Native tax was never filed with a provider, so there is nothing to
// un-file and no transaction to record.
func (e *nativeTaxEngine) Reverse(ctx context.Context, req dto.TaxReversalRequest) (string, error) {
	return "", nil
}

// TaxIdentifiers reads the VAT IDs from the tenant's and the customer's "vat_id" metadata.
// A missing value yields an empty list, so the invoice renders without it.
func (e *nativeTaxEngine) TaxIdentifiers(ctx context.Context, customerID string) ([]types.TaxIdentifier, []types.TaxIdentifier, error) {
	t, err := e.TenantRepo.GetByID(ctx, types.GetTenantID(ctx))
	if err != nil {
		return nil, nil, err
	}
	c, err := e.CustomerRepo.Get(ctx, customerID)
	if err != nil {
		return nil, nil, err
	}
	return vatIdentifiers(t.Metadata["vat_id"]), vatIdentifiers(c.Metadata["vat_id"]), nil
}

func vatIdentifiers(vatID string) []types.TaxIdentifier {
	if vatID == "" {
		return nil
	}
	return []types.TaxIdentifier{{Type: "eu_vat", Value: vatID}}
}
