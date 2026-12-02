package pdf

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/flexprice/flexprice/internal/config"
	"github.com/flexprice/flexprice/internal/domain/pdf"
	"github.com/flexprice/flexprice/internal/einvoice"
	ierr "github.com/flexprice/flexprice/internal/errors"
	"github.com/flexprice/flexprice/internal/logger"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/flexprice/flexprice/internal/typst"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Mocking the typst.Compiler for testing
type MockCompiler struct {
	mock.Mock
}

func (m *MockCompiler) CompileTemplate(templateName types.TemplateName, jsonData []byte, options ...typst.CompileOptsBuilder) ([]byte, error) {
	args := m.Called(templateName, jsonData, options)
	return args.Get(0).([]byte), args.Error(1)
}

func (m *MockCompiler) CleanupGeneratedFiles(files ...string) {
	m.Called(files)
}

func (m *MockCompiler) Compile(opts typst.CompileOpts) (string, error) {
	args := m.Called(opts)
	return args.String(0), args.Error(1)
}

func (m *MockCompiler) CompileToBytes(opts typst.CompileOpts) ([]byte, error) {
	args := m.Called(opts)
	return args.Get(0).([]byte), args.Error(1)
}

// Test for RenderInvoicePdf
func TestRenderInvoicePdf(t *testing.T) {
	mockCompiler := new(MockCompiler)
	service := &service{
		typst: mockCompiler,
	}

	data := &pdf.InvoiceData{ID: "123"}
	expectedPDF := []byte("mocked PDF content")

	jsonData, err := json.Marshal(data)
	assert.NoError(t, err)

	mockCompiler.On("CompileTemplate", types.TemplateInvoiceDefault, jsonData, mock.Anything).Return(expectedPDF, nil)

	pdf, err := service.RenderInvoicePdf(context.Background(), data, nil)

	assert.NoError(t, err)
	assert.Equal(t, expectedPDF, pdf)
}

func TestRenderInvoicePdf_Error(t *testing.T) {
	mockCompiler := new(MockCompiler)
	service := &service{
		typst: mockCompiler,
	}

	data := &pdf.InvoiceData{ID: "123"}
	expectedError := ierr.NewError("compilation error").Mark(ierr.ErrSystem)

	mockCompiler.On("CompileTemplate", types.TemplateInvoiceDefault, mock.Anything, mock.Anything).Return([]byte{}, expectedError)

	pdf, err := service.RenderInvoicePdf(context.Background(), data, nil)

	assert.Error(t, err)
	assert.ErrorIs(t, err, expectedError)
	assert.Nil(t, pdf)
}

func day(s string) pdf.CustomTime {
	t, _ := time.Parse("2006-01-02", s)
	return pdf.CustomTime{Time: t}
}

// renderFixture renders with the real typst binary and templates; status sets the invoice status.
func renderFixture(t *testing.T, status types.InvoiceStatus, modify func(d *pdf.InvoiceData)) ([]byte, error) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not available")
	}
	log, err := logger.NewLogger(config.GetDefaultConfig())
	require.NoError(t, err)
	compiler := typst.NewCompiler(log, "typst", "../../assets/fonts", "../../assets/typst-templates", t.TempDir())
	data := &pdf.InvoiceData{
		ID: "inv_1", InvoiceStatus: string(status), InvoiceNumber: "INV-2026-00042",
		Currency: "€", CurrencyCode: "EUR", Precision: 2,
		IssuingDate: day("2026-12-01"), DueDate: day("2026-12-15"),
		PeriodStart: day("2026-11-01"), PeriodEnd: day("2026-11-30"),
		Subtotal: 49.00, TotalTax: 9.31, AmountDue: 58.31,
		Biller: &pdf.BillerInfo{
			Name: "Muster Software GmbH", Email: "billing@example.com",
			Address: pdf.AddressInfo{Street: "Hauptstraße 1", City: "Hannover", PostalCode: "30159", Country: "DE"},
			TaxIDs:  []pdf.TaxIDData{{Type: "eu_vat", Value: "DE123456789"}},
		},
		Recipient: &pdf.RecipientInfo{
			Name:    "Beispiel AG",
			Address: pdf.AddressInfo{Street: "Am Markt 5", City: "Berlin", PostalCode: "10117", Country: "DE"},
			TaxIDs:  []pdf.TaxIDData{{Type: "eu_vat", Value: "DE987654321"}},
		},
		LineItems:    []pdf.LineItemData{{DisplayName: "Business Plan", Amount: 49.00, Quantity: 1, Currency: "€"}},
		AppliedTaxes: []pdf.AppliedTaxData{{TaxName: "USt", TaxType: "Percentage", TaxRate: 19, TaxableAmount: 49.00, TaxAmount: 9.31}},
	}
	modify(data)
	return NewGenerator(nil, compiler, log).RenderInvoicePdf(context.Background(), data, nil)
}

func noBuyerCountry(d *pdf.InvoiceData) { d.Recipient.Address.Country = "" }

func TestRenderInvoicePdf_Finalized(t *testing.T) {
	out, err := renderFixture(t, types.InvoiceStatusFinalized, func(d *pdf.InvoiceData) {})
	require.NoError(t, err)
	if path := os.Getenv("ZUGFERD_PDF_OUT"); path != "" {
		require.NoError(t, os.WriteFile(path, out, 0o600))
	}
	s := string(out)
	assert.True(t, strings.Contains(s, "/AFRelationship/Alternative"), "/AFRelationship/Alternative")
	assert.True(t, strings.Contains(s, "(factur-x.xml)"), "(factur-x.xml)")
	assert.True(t, strings.Contains(s, "fx:ConformanceLevel"), "fx:ConformanceLevel")
}

func TestRenderInvoicePdf_Draft(t *testing.T) {
	out, err := renderFixture(t, types.InvoiceStatusDraft, func(d *pdf.InvoiceData) {})
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(out), "factur-x.xml"), "factur-x.xml")
	assert.True(t, strings.Contains(string(out), "<pdfaid:part>3</pdfaid:part>"), "<pdfaid:part>3</pdfaid:part>")
}

func TestRenderInvoicePdf_B2CInvalidXML(t *testing.T) {
	out, err := renderFixture(t, types.InvoiceStatusFinalized, func(d *pdf.InvoiceData) {
		noBuyerCountry(d)
		d.Recipient.TaxIDs = nil
	})
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(out), "factur-x.xml"), "factur-x.xml")
	assert.True(t, strings.Contains(string(out), "<pdfaid:part>3</pdfaid:part>"), "<pdfaid:part>3</pdfaid:part>")
}

func TestRenderInvoicePdf_B2CMissingSellerData(t *testing.T) {
	_, err := renderFixture(t, types.InvoiceStatusFinalized, func(d *pdf.InvoiceData) {
		d.Biller.Address = pdf.AddressInfo{}
		d.Recipient.TaxIDs = nil
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, einvoice.ErrSellerData)
}

func TestRenderInvoicePdf_B2BInvalidXML(t *testing.T) {
	_, err := renderFixture(t, types.InvoiceStatusFinalized, noBuyerCountry)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BR-11")
}
