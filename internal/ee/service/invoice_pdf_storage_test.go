package service

import (
	"context"

	"github.com/flexprice/flexprice/internal/api/dto"
	"github.com/flexprice/flexprice/internal/config"
	"github.com/flexprice/flexprice/internal/domain/invoice"
	domainpdf "github.com/flexprice/flexprice/internal/domain/pdf"
	"github.com/flexprice/flexprice/internal/domain/tenant"
	"github.com/flexprice/flexprice/internal/storage"
	"github.com/flexprice/flexprice/internal/storage/storagetypes"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/shopspring/decimal"
)

type countingPDFGenerator struct{ renders int }

func (g *countingPDFGenerator) RenderInvoicePdf(context.Context, *domainpdf.InvoiceData, *types.TemplateName) ([]byte, error) {
	g.renders++
	return []byte("%PDF-render"), nil
}

type invoicePDFStore struct{ *fakeImportStorage }

func (f invoicePDFStore) Upload(_ context.Context, req *storagetypes.UploadRequest) (*storagetypes.UploadResponse, error) {
	f.put(req.Key, req.Data)
	return &storagetypes.UploadResponse{Key: req.Key}, nil
}

type invoicePDFResolver struct {
	fakeImportResolver
	store storagetypes.Storage
}

func (r *invoicePDFResolver) ForPlatform(context.Context, storage.Purpose) (storagetypes.Storage, error) {
	return r.store, nil
}

func (r *invoicePDFResolver) BucketConfigFor(storage.Purpose) (config.BucketConfig, error) {
	return config.BucketConfig{Bucket: "flexprice-invoices", PresignExpiryDuration: "1h"}, nil
}

// withInvoicePDFStorage wires a counting renderer and an in-memory bucket into the suite's service.
func (s *InvoiceServiceSuite) withInvoicePDFStorage(status types.InvoiceStatus) (*invoice.Invoice, *countingPDFGenerator, *fakeImportStorage) {
	ctx := s.GetContext()
	s.NoError(s.GetStores().TenantRepo.Create(ctx, &tenant.Tenant{ID: types.GetTenantID(ctx), Name: "Acme GmbH", InternalStatus: types.TenantInternalStatusActive}))
	inv := &invoice.Invoice{
		ID:            types.GenerateUUIDWithPrefix(types.UUID_PREFIX_INVOICE),
		CustomerID:    s.testData.customer.ID,
		InvoiceType:   types.InvoiceTypeOneOff,
		InvoiceStatus: status,
		PaymentStatus: types.PaymentStatusPending,
		Currency:      "eur",
		AmountDue:     decimal.NewFromInt(10),
		BaseModel:     types.GetDefaultBaseModel(ctx),
	}
	s.NoError(s.invoiceRepo.Create(ctx, inv))
	s.NotEmpty(inv.EnvironmentID)

	gen := &countingPDFGenerator{}
	objects := newFakeImportStorage()
	svc := s.service.(*invoiceService)
	svc.PDFGenerator = gen
	svc.StorageResolver = &invoicePDFResolver{store: invoicePDFStore{objects}}
	return inv, gen, objects
}

func (s *InvoiceServiceSuite) TestGetInvoicePDFUrl_FinalizedStoredOnce() {
	inv, gen, objects := s.withInvoicePDFStorage(types.InvoiceStatusFinalized)

	first, err := s.service.GetInvoicePDFUrl(s.GetContext(), dto.InvoicePDFRequest{InvoiceID: inv.ID})
	s.NoError(err)
	second, err := s.service.GetInvoicePDFUrl(s.GetContext(), dto.InvoicePDFRequest{InvoiceID: inv.ID})
	s.NoError(err)
	s.Equal(1, gen.renders)
	s.Equal(first, second)
	s.Contains(objects.objects, invoicePDFDir(inv)+inv.ID+".pdf")

	// force_generate replaces the stored copy.
	_, err = s.service.GetInvoicePDFUrl(s.GetContext(), dto.InvoicePDFRequest{InvoiceID: inv.ID, ForceGenerate: true})
	s.NoError(err)
	s.Equal(2, gen.renders)
}

func (s *InvoiceServiceSuite) TestGetInvoicePDFUrl_DraftNotUnderFinalKey() {
	inv, gen, objects := s.withInvoicePDFStorage(types.InvoiceStatusDraft)

	for range 2 {
		_, err := s.service.GetInvoicePDFUrl(s.GetContext(), dto.InvoicePDFRequest{InvoiceID: inv.ID})
		s.NoError(err)
	}

	s.Equal(2, gen.renders)
	s.NotContains(objects.objects, invoicePDFDir(inv)+inv.ID+".pdf")
	s.Contains(objects.objects, invoicePDFDir(inv)+inv.ID+"-draft.pdf")
}

func invoicePDFDir(inv *invoice.Invoice) string {
	return inv.TenantID + "/" + inv.EnvironmentID + "/" + inv.CustomerID + "/"
}

func (s *InvoiceServiceSuite) TestGetInvoicePDFUrl_FinalizedFailsOnMissingTaxIDs() {
	inv, gen, objects := s.withInvoicePDFStorage(types.InvoiceStatusFinalized)
	s.selectStripeTaxEngine() // without a Stripe connection, so the tax IDs cannot be read

	_, err := s.service.GetInvoicePDFUrl(s.GetContext(), dto.InvoicePDFRequest{InvoiceID: inv.ID})
	s.Error(err)
	s.Zero(gen.renders)
	s.Empty(objects.objects)

	// A draft is re-rendered on every request, so it still renders without them.
	draft := *inv
	draft.ID, draft.InvoiceStatus = types.GenerateUUIDWithPrefix(types.UUID_PREFIX_INVOICE), types.InvoiceStatusDraft
	s.NoError(s.invoiceRepo.Create(s.GetContext(), &draft))
	_, err = s.service.GetInvoicePDFUrl(s.GetContext(), dto.InvoicePDFRequest{InvoiceID: draft.ID})
	s.NoError(err)
	s.Equal(1, gen.renders)
}
