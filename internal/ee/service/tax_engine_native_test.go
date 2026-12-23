package service

import (
	"testing"

	"github.com/flexprice/flexprice/internal/domain/customer"
	"github.com/flexprice/flexprice/internal/domain/tenant"
	"github.com/flexprice/flexprice/internal/testutil"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNativeTaxIdentifiers(t *testing.T) {
	vat := func(v string) []types.TaxIdentifier {
		return []types.TaxIdentifier{{Type: "eu_vat", Value: v}}
	}
	tests := []struct {
		name         string
		tenantMeta   map[string]string
		customerMeta map[string]string
		wantBiller   []types.TaxIdentifier
		wantCustomer []types.TaxIdentifier
	}{
		{"both set", map[string]string{"vat_id": "DE111"}, map[string]string{"vat_id": "DE222"}, vat("DE111"), vat("DE222")},
		{"none set", nil, nil, nil, nil},
		{"only customer", nil, map[string]string{"vat_id": "DE222"}, nil, vat("DE222")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenants, customers := testutil.NewInMemoryTenantStore(), testutil.NewInMemoryCustomerStore()
			ctx := testutil.SetupContext()
			require.NoError(t, tenants.Create(ctx, &tenant.Tenant{ID: types.GetTenantID(ctx), Metadata: tt.tenantMeta}))
			require.NoError(t, customers.Create(ctx, &customer.Customer{ID: "cust_1", Metadata: tt.customerMeta}))
			engine := &nativeTaxEngine{ServiceParams{TenantRepo: tenants, CustomerRepo: customers}}

			biller, cust, err := engine.TaxIdentifiers(ctx, "cust_1")

			require.NoError(t, err)
			assert.Equal(t, tt.wantBiller, biller)
			assert.Equal(t, tt.wantCustomer, cust)
		})
	}
}

func TestGetBillerInfo_PaymentInstructions(t *testing.T) {
	tests := []struct {
		name     string
		meta     map[string]string
		wantInst string
		wantIBAN string
	}{
		{"iban and bic", map[string]string{"iban": "DE02100100100006820101", "bic": "PBNKDEFF"}, "IBAN DE02100100100006820101 · BIC PBNKDEFF", "DE02100100100006820101"},
		{"iban, bic and bank name", map[string]string{"iban": "DE02100100100006820101", "bic": "PBNKDEFF", "bank_name": "Postbank"}, "Postbank · IBAN DE02100100100006820101 · BIC PBNKDEFF", "DE02100100100006820101"},
		{"iban only", map[string]string{"iban": "DE02100100100006820101"}, "IBAN DE02100100100006820101", "DE02100100100006820101"},
		{"bic without iban", map[string]string{"bic": "PBNKDEFF"}, "", ""},
		{"none", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &invoiceService{}
			got := s.getBillerInfo(&tenant.Tenant{Name: "Acme", Metadata: tt.meta}, nil)
			assert.Equal(t, tt.wantInst, got.PaymentInstructions)
			assert.Equal(t, tt.wantIBAN, got.IBAN)
		})
	}
}
