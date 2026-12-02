package einvoice

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	cockroach "github.com/cockroachdb/errors"
	"github.com/flexprice/flexprice/internal/domain/pdf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func day(s string) pdf.CustomTime {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return pdf.CustomTime{Time: t}
}

// standardInvoice is a domestic B2B invoice: 49.00 x 1 and 20.00 at quantity 2, 19 % VAT.
func standardInvoice() *pdf.InvoiceData {
	return &pdf.InvoiceData{
		CurrencyCode:  "EUR",
		InvoiceNumber: "INV-2026-00042",
		IssuingDate:   day("2026-12-01"),
		DueDate:       day("2026-12-15"),
		PeriodStart:   day("2026-11-01"),
		PeriodEnd:     day("2026-11-30"),
		Subtotal:      69.00,
		TotalTax:      13.11,
		AmountDue:     82.11,
		Biller: &pdf.BillerInfo{
			Name:    "Muster Software GmbH",
			Email:   "billing@example.com",
			Address: pdf.AddressInfo{Street: "Hauptstraße 1", City: "Hannover", PostalCode: "30159", Country: "DE"},
			TaxIDs:  []pdf.TaxIDData{{Type: "eu_vat", Value: "DE123456789"}},
			IBAN:    "DE02120300000000202051",
		},
		Recipient: &pdf.RecipientInfo{
			Name:    "Beispiel AG",
			Email:   "ap@beispiel.example",
			Address: pdf.AddressInfo{Street: "Am Markt 5", City: "Berlin", PostalCode: "10117", Country: "DE"},
			TaxIDs:  []pdf.TaxIDData{{Type: "eu_vat", Value: "DE987654321"}},
		},
		LineItems: []pdf.LineItemData{
			{DisplayName: "Business Plan", Amount: 49.00, Quantity: 1, PeriodStart: day("2026-11-01"), PeriodEnd: day("2026-11-30")},
			{DisplayName: "Extra User", Amount: 20.00, Quantity: 2, PeriodStart: day("2026-11-01"), PeriodEnd: day("2026-11-30")},
		},
		AppliedTaxes: []pdf.AppliedTaxData{{TaxName: "USt", TaxType: "Percentage", TaxRate: 19, TaxableAmount: 69.00, TaxAmount: 13.11}},
	}
}

func TestBuildXML(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(d *pdf.InvoiceData)
		want    []string
		notWant []string
		wantErr string
	}{
		{
			name:   "standard_19",
			modify: func(d *pdf.InvoiceData) {},
			want: []string{
				`<ram:TaxBasisTotalAmount>69.00</ram:TaxBasisTotalAmount>`,
				`<ram:TaxTotalAmount currencyID="EUR">13.11</ram:TaxTotalAmount>`,
				`<ram:GrandTotalAmount>82.11</ram:GrandTotalAmount>`,
				`<ram:ActualDeliverySupplyChainEvent><ram:OccurrenceDateTime><udt:DateTimeString format="102">20261130</udt:DateTimeString>`,
				`<ram:ID schemeID="VA">DE987654321</ram:ID></ram:SpecifiedTaxRegistration></ram:BuyerTradeParty>`,
				`<ram:TypeCode>58</ram:TypeCode>`,
				`<ram:IBANID>DE02120300000000202051</ram:IBANID>`,
				`<ram:CategoryCode>S</ram:CategoryCode>`,
			},
		},
		{
			name: "discount",
			modify: func(d *pdf.InvoiceData) {
				d.AppliedDiscounts = []pdf.AppliedDiscountData{{DiscountName: "WELCOME10", Type: "Percentage", Value: 10, DiscountAmount: 6.90, LineItemRef: "--"}}
				d.TotalDiscount, d.TotalTax, d.AmountDue = 6.90, 11.80, 73.90
			},
			want: []string{
				`<ram:ChargeIndicator><udt:Indicator>false</udt:Indicator></ram:ChargeIndicator><ram:ActualAmount>6.90</ram:ActualAmount><ram:Reason>WELCOME10</ram:Reason><ram:CategoryTradeTax><ram:TypeCode>VAT</ram:TypeCode><ram:CategoryCode>S</ram:CategoryCode><ram:RateApplicablePercent>19</ram:RateApplicablePercent>`,
				`<ram:AllowanceTotalAmount>6.90</ram:AllowanceTotalAmount>`,
				`<ram:TaxBasisTotalAmount>62.10</ram:TaxBasisTotalAmount>`,
				`<ram:GrandTotalAmount>73.90</ram:GrandTotalAmount>`,
			},
		},
		{
			name: "prepaid_credits",
			modify: func(d *pdf.InvoiceData) {
				// Flexprice taxes the full net amount and deducts prepaid credits from amount_due afterwards.
				d.TotalPrepaidCreditsApplied, d.AmountDue = 10.00, 72.11
			},
			want: []string{
				`<ram:GrandTotalAmount>82.11</ram:GrandTotalAmount>`,
				`<ram:TotalPrepaidAmount>10.00</ram:TotalPrepaidAmount>`,
				`<ram:DuePayableAmount>72.11</ram:DuePayableAmount>`,
			},
		},
		{
			name: "b2c_no_vat_id",
			modify: func(d *pdf.InvoiceData) {
				d.Recipient.TaxIDs = nil
				d.Biller.IBAN = ""
			},
			notWant: []string{"DE987654321", "SpecifiedTradeSettlementPaymentMeans"},
		},
		{
			name: "reverse_charge",
			modify: func(d *pdf.InvoiceData) {
				d.Recipient.Address = pdf.AddressInfo{Street: "Ring 1", City: "Wien", PostalCode: "1010", Country: "AT"}
				d.Recipient.TaxIDs = []pdf.TaxIDData{{Type: "eu_vat", Value: "ATU12345678"}}
				d.TaxExemptionReasonCode = "reverse_charge"
				d.AppliedTaxes = []pdf.AppliedTaxData{{TaxName: "USt", TaxType: "Percentage", TaxRate: 0, TaxableAmount: 69.00}}
				d.TotalTax, d.AmountDue = 0, 69.00
			},
			want: []string{
				`<ram:ExemptionReason>Steuerschuldnerschaft des Leistungsempfängers</ram:ExemptionReason>`,
				`<ram:CategoryCode>AE</ram:CategoryCode>`,
				`<ram:GrandTotalAmount>69.00</ram:GrandTotalAmount>`,
			},
		},
		{
			name: "zero_tax_other",
			modify: func(d *pdf.InvoiceData) {
				d.TaxExemptionReasonCode = "not_subject_to_tax"
				d.AppliedTaxes = nil
				d.TotalTax, d.AmountDue = 0, 69.00
			},
			want: []string{
				`<ram:ExemptionReason>Not subject to tax in this jurisdiction</ram:ExemptionReason>`,
				`<ram:CategoryCode>E</ram:CategoryCode>`,
			},
		},
		{
			name: "zero_quantity_line",
			modify: func(d *pdf.InvoiceData) {
				d.LineItems = append(d.LineItems,
					pdf.LineItemData{DisplayName: "API Calls", Amount: 0, Quantity: 0},
					pdf.LineItemData{DisplayName: "Setup Fee", Amount: 5.00, Quantity: 0},
				)
				d.Subtotal, d.TotalTax, d.AmountDue = 74.00, 14.06, 88.06
			},
			want: []string{
				`<ram:ChargeAmount>0</ram:ChargeAmount></ram:NetPriceProductTradePrice></ram:SpecifiedLineTradeAgreement><ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="C62">0.0000</ram:BilledQuantity>`,
				`<ram:ChargeAmount>5</ram:ChargeAmount></ram:NetPriceProductTradePrice></ram:SpecifiedLineTradeAgreement><ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="C62">1.0000</ram:BilledQuantity>`,
				`<ram:GrandTotalAmount>88.06</ram:GrandTotalAmount>`,
			},
		},
		{
			name: "negative_line",
			modify: func(d *pdf.InvoiceData) {
				d.LineItems = append(d.LineItems, pdf.LineItemData{DisplayName: "Loyalty Discount", Amount: -9.00, Quantity: 1})
				d.TotalTax, d.AmountDue = 11.40, 71.40
			},
			want: []string{
				`<ram:ActualAmount>9.00</ram:ActualAmount><ram:Reason>Loyalty Discount</ram:Reason>`,
				`<ram:LineTotalAmount>69.00</ram:LineTotalAmount>`,
				`<ram:AllowanceTotalAmount>9.00</ram:AllowanceTotalAmount>`,
				`<ram:GrandTotalAmount>71.40</ram:GrandTotalAmount>`,
			},
			notWant: []string{"<ram:LineID>3</ram:LineID>"},
		},
		{
			name: "no_period",
			modify: func(d *pdf.InvoiceData) {
				// A one-off invoice has no billing period; delivery falls back to the issue date.
				d.PeriodStart, d.PeriodEnd = pdf.CustomTime{}, pdf.CustomTime{}
				for i := range d.LineItems {
					d.LineItems[i].PeriodStart, d.LineItems[i].PeriodEnd = pdf.CustomTime{}, pdf.CustomTime{}
				}
			},
			want: []string{
				`<ram:ActualDeliverySupplyChainEvent><ram:OccurrenceDateTime><udt:DateTimeString format="102">20261201</udt:DateTimeString>`,
			},
			notWant: []string{"BillingSpecifiedPeriod"},
		},
		{
			name: "inclusive_19",
			modify: func(d *pdf.InvoiceData) {
				// 62.10 gross after discount holds 9.92 tax; 52.18 × 19 % alone would round to 9.91.
				d.AppliedTaxes = []pdf.AppliedTaxData{{TaxName: "USt", TaxType: "Percentage", TaxRate: 19, TaxableAmount: 62.10, TaxAmount: 9.92, TaxBehavior: "inclusive"}}
				d.AppliedDiscounts = []pdf.AppliedDiscountData{{DiscountName: "WELCOME10", Type: "Percentage", Value: 10, DiscountAmount: 6.90, LineItemRef: "--"}}
				d.TotalDiscount, d.TotalTax, d.AmountDue = 6.90, 9.92, 62.10
			},
			want: []string{
				`<ram:LineTotalAmount>57.98</ram:LineTotalAmount>`,
				`<ram:AllowanceTotalAmount>5.80</ram:AllowanceTotalAmount>`,
				`<ram:TaxBasisTotalAmount>52.18</ram:TaxBasisTotalAmount>`,
				`<ram:TaxTotalAmount currencyID="EUR">9.92</ram:TaxTotalAmount>`,
				`<ram:GrandTotalAmount>62.10</ram:GrandTotalAmount>`,
			},
		},
		{
			name: "inclusive_several_rates",
			modify: func(d *pdf.InvoiceData) {
				d.AppliedTaxes = []pdf.AppliedTaxData{
					{TaxName: "USt", TaxRate: 19, TaxBehavior: "inclusive"},
					{TaxName: "Abgabe", TaxRate: 2, TaxBehavior: "inclusive"},
				}
			},
			wantErr: "tax-inclusive invoices with several rates are not supported",
		},
		{
			name:    "total_mismatch",
			modify:  func(d *pdf.InvoiceData) { d.AmountDue = 82.10 },
			wantErr: "does not match amount due 82.1",
		},
		{
			name:    "missing_seller_address",
			modify:  func(d *pdf.InvoiceData) { d.Biller.Address = pdf.AddressInfo{} },
			wantErr: "seller data missing: billing address",
		},
		{
			name:    "missing_seller_vat_id",
			modify:  func(d *pdf.InvoiceData) { d.Biller.TaxIDs = nil },
			wantErr: "seller data missing: VAT ID",
		},
		{
			name:    "missing_buyer_country",
			modify:  func(d *pdf.InvoiceData) { d.Recipient.Address.Country = "" },
			wantErr: "BR-11",
		},
		{
			name: "multiple_tax_rates",
			modify: func(d *pdf.InvoiceData) {
				d.AppliedTaxes = append(d.AppliedTaxes, pdf.AppliedTaxData{TaxName: "USt ermäßigt", TaxType: "Percentage", TaxRate: 7})
			},
			wantErr: "more than one tax rate",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := standardInvoice()
			tt.modify(data)

			got, err := BuildXML(data)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, cockroach.FlattenHints(err), tt.wantErr) // the hint is the API's error message
				assert.Equal(t, strings.HasPrefix(tt.name, "missing_seller"), errors.Is(err, ErrSellerData))
				return
			}
			require.NoError(t, err)

			xml := string(got)
			assert.True(t, strings.HasPrefix(xml, "<?xml"), "XML declaration missing")
			compact := regexp.MustCompile(`>\s+<`).ReplaceAllString(xml, "><")
			for _, w := range tt.want {
				assert.Contains(t, compact, w)
			}
			for _, w := range tt.notWant {
				assert.NotContains(t, compact, w)
			}

			golden := filepath.Join("testdata", tt.name+".xml")
			if *update {
				require.NoError(t, os.WriteFile(golden, got, 0o644))
			}
			want, err := os.ReadFile(golden)
			require.NoError(t, err)
			// A Windows checkout may store the golden files with CRLF line endings.
			assert.Equal(t, strings.ReplaceAll(string(want), "\r\n", "\n"), xml)
		})
	}
}
