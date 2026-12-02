package pdf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/flexprice/flexprice/internal/config"
	"github.com/flexprice/flexprice/internal/domain/pdf"
	"github.com/flexprice/flexprice/internal/einvoice"
	ierr "github.com/flexprice/flexprice/internal/errors"
	"github.com/flexprice/flexprice/internal/logger"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/flexprice/flexprice/internal/typst"
	"github.com/samber/lo"
)

// Generator defines the interface for PDF generation operations
type Generator interface {
	RenderInvoicePdf(ctx context.Context, data *pdf.InvoiceData, templateName *types.TemplateName) ([]byte, error)
}

type Config struct {
}

type service struct {
	config Config
	typst  typst.Compiler
	logger *logger.Logger
}

// NewGenerator creates a new PDF service
func NewGenerator(config *config.Configuration, typst typst.Compiler, logger *logger.Logger) Generator {
	return &service{
		config: Config{},
		typst:  typst,
		logger: logger,
	}
}

// RenderPdf implements Service.RenderPdf
func (s *service) RenderInvoicePdf(ctx context.Context, data *pdf.InvoiceData, templateName *types.TemplateName) ([]byte, error) {
	// todo: template management from caller
	template := types.TemplateInvoiceDefault
	if templateName != nil {
		template = lo.FromPtr(templateName)
	}

	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, ierr.WithError(err).
			WithHint("failed to marshal invoice data").
			Mark(ierr.ErrSystem)
	}

	opts := []typst.CompileOptsBuilder{
		typst.WithOutputFile(fmt.Sprintf("invoice-%s.pdf", data.ID)),
		typst.WithPDFStandard("a-3b"),
	}
	xmlPath, err := s.writeEInvoiceXML(ctx, data)
	if err != nil {
		return nil, err
	}
	if xmlPath != "" {
		defer os.Remove(xmlPath)
		opts = append(opts, typst.WithInput("xml", xmlPath))
	}

	pdf, err := s.typst.CompileTemplate(template, jsonData, opts...)
	if err != nil {
		return nil, ierr.WithError(err).
			WithHint("failed to compile invoice template").
			Mark(ierr.ErrSystem)
	}
	if xmlPath == "" {
		return pdf, nil
	}
	return einvoice.AddFacturXMetadata(pdf)
}

// writeEInvoiceXML writes the ZUGFeRD XML of a finalized or voided invoice to a temp file and returns
// its path. Without a buyer VAT ID an XML the customer's data makes invalid is skipped, so B2C invoices still render.
func (s *service) writeEInvoiceXML(ctx context.Context, data *pdf.InvoiceData) (string, error) {
	if data.InvoiceStatus != string(types.InvoiceStatusFinalized) && data.InvoiceStatus != string(types.InvoiceStatusVoided) {
		return "", nil
	}
	xmlData, err := einvoice.BuildXML(data)
	if err != nil {
		hasBuyerVATID := data.Recipient != nil &&
			lo.ContainsBy(data.Recipient.TaxIDs, func(t pdf.TaxIDData) bool { return t.Type == "eu_vat" })
		if hasBuyerVATID || errors.Is(err, einvoice.ErrSellerData) {
			return "", err
		}
		s.logger.Info(ctx, "rendering invoice without e-invoice XML", "invoice_id", data.ID, "error", err)
		return "", nil
	}
	f, err := os.CreateTemp("", "factur-x-*.xml")
	if err != nil {
		return "", ierr.WithError(err).WithHint("failed to create e-invoice XML file").Mark(ierr.ErrSystem)
	}
	_, err = f.Write(xmlData)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name()) // #nosec G104 -- best-effort cleanup
		return "", ierr.WithError(err).WithHint("failed to write e-invoice XML file").Mark(ierr.ErrSystem)
	}
	return f.Name(), nil
}
