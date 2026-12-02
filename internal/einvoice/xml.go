// Package einvoice builds the EN 16931 (ZUGFeRD / Factur-X) XML of an invoice.
package einvoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/flexprice/flexprice/internal/domain/pdf"
	ierr "github.com/flexprice/flexprice/internal/errors"
	"github.com/flexprice/flexprice/internal/types"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"github.com/speedata/einvoice"
)

// reverseChargeReason is the exemption reason German law asks for on a reverse charge invoice.
const reverseChargeReason = "Steuerschuldnerschaft des Leistungsempfängers"

// ErrSellerData marks an e-invoice that fails because of the tenant's own data; such invoices never fall back to a PDF without XML.
var ErrSellerData = errors.New("e-invoice seller data incomplete")

// BuildXML maps the invoice's PDF data to validated CII XML of the EN 16931 profile. Its totals
// must match the printed amount due to the cent. Error hints name the violated rules.
func BuildXML(data *pdf.InvoiceData) ([]byte, error) {
	if missing := missingSellerData(data.Biller); len(missing) > 0 {
		return nil, ierr.WithError(ErrSellerData).
			WithHintf("e-invoice: seller data missing: %s", strings.Join(missing, ", ")).
			Mark(ierr.ErrValidation)
	}
	inclusive := lo.SomeBy(data.AppliedTaxes, func(t pdf.AppliedTaxData) bool {
		return t.TaxBehavior == string(types.TaxBehaviorInclusive)
	})
	if inclusive && len(data.AppliedTaxes) > 1 {
		return nil, validationError("e-invoice: tax-inclusive invoices with several rates are not supported")
	}
	rates := lo.Uniq(lo.Map(data.AppliedTaxes, func(t pdf.AppliedTaxData, _ int) float64 { return t.TaxRate }))
	if len(rates) > 1 {
		// Several rates would need the rate per line item, which InvoiceData does not carry yet.
		return nil, validationError("e-invoice: more than one tax rate is not supported")
	}
	rate := decimal.Zero
	if len(rates) == 1 {
		rate = decimal.NewFromFloat(rates[0])
	}
	category, exemption := "E", types.TaxExemptionReasonCode(data.TaxExemptionReasonCode).DisplayLabel()
	switch {
	case rate.IsPositive():
		category, exemption = "S", ""
	case data.TaxExemptionReasonCode == string(types.TaxExemptionReasonReverseCharge):
		category, exemption = "AE", reverseChargeReason
	}

	// Amounts are net, so gross amounts of an inclusive rate are scaled by the net share of the taxable amount.
	net, netBasis := amount, decimal.Zero
	if inclusive {
		taxable := amount(data.AppliedTaxes[0].TaxableAmount)
		netBasis = taxable.Sub(amount(data.AppliedTaxes[0].TaxAmount))
		factor := decimal.Zero
		if taxable.IsPositive() {
			factor = netBasis.Div(taxable)
		}
		net = func(gross float64) decimal.Decimal { return decimal.NewFromFloat(gross).Mul(factor).Round(2) }
	}

	delivery := data.PeriodEnd.Time
	if delivery.IsZero() {
		delivery = data.IssuingDate.Time
	}
	inv := einvoice.Invoice{
		InvoiceNumber:   data.InvoiceNumber,
		InvoiceTypeCode: 380,
		GuidelineSpecifiedDocumentContextParameter: einvoice.SpecEN16931,
		InvoiceDate:                 data.IssuingDate.Time,
		InvoiceCurrencyCode:         data.CurrencyCode,
		BillingSpecifiedPeriodStart: data.PeriodStart.Time,
		BillingSpecifiedPeriodEnd:   data.PeriodEnd.Time,
		OccurrenceDateTime:          delivery,
		Seller:                      party(data.Biller.Name, data.Biller.Email, data.Biller.Address, data.Biller.TaxIDs),
		Buyer:                       party(data.Recipient.Name, data.Recipient.Email, data.Recipient.Address, data.Recipient.TaxIDs),
		TotalPrepaid:                amount(data.TotalPrepaidCreditsApplied),
	}
	if data.Biller.IBAN != "" {
		inv.PaymentMeans = []einvoice.PaymentMeans{{TypeCode: 58, PayeePartyCreditorFinancialAccountIBAN: data.Biller.IBAN}}
	}
	if !data.DueDate.IsZero() {
		inv.SpecifiedTradePaymentTerms = []einvoice.SpecifiedTradePaymentTerms{{DueDate: data.DueDate.Time}}
	}

	allowance := func(reason string, value float64) {
		inv.SpecifiedTradeAllowanceCharge = append(inv.SpecifiedTradeAllowanceCharge, einvoice.AllowanceCharge{
			ActualAmount: net(value), Reason: reason, CategoryTradeTaxType: "VAT",
			CategoryTradeTaxCategoryCode: category, CategoryTradeTaxRateApplicablePercent: rate,
		})
	}
	// Line item amounts are before discounts, line-level ones included, so every discount is a document allowance.
	for _, d := range data.AppliedDiscounts {
		allowance(d.DiscountName, d.DiscountAmount)
	}
	for _, l := range data.LineItems {
		if l.Amount < 0 {
			allowance(l.DisplayName, -l.Amount)
			continue
		}
		quantity, price := decimal.NewFromFloat(l.Quantity), decimal.Zero
		if quantity.IsZero() && l.Amount > 0 {
			quantity = decimal.NewFromInt(1)
		}
		if !quantity.IsZero() {
			price = lo.Ternary(inclusive, net(l.Amount), decimal.NewFromFloat(l.Amount)).Div(quantity).Round(4)
		}
		inv.InvoiceLines = append(inv.InvoiceLines, einvoice.InvoiceLine{
			LineID: strconv.Itoa(len(inv.InvoiceLines) + 1), ItemName: l.DisplayName,
			BilledQuantity: quantity, BilledQuantityUnit: "C62", NetPrice: price, Total: net(l.Amount),
			TaxTypeCode: "VAT", TaxCategoryCode: category, TaxRateApplicablePercent: rate,
			BillingSpecifiedPeriodStart: l.PeriodStart.Time, BillingSpecifiedPeriodEnd: l.PeriodEnd.Time,
		})
	}

	if inclusive && len(inv.InvoiceLines) > 0 {
		// The rounding remainder goes to the last line, so the net amounts add up to the taxable amount less its tax.
		sum := decimal.Zero
		for _, l := range inv.InvoiceLines {
			sum = sum.Add(l.Total)
		}
		for _, a := range inv.SpecifiedTradeAllowanceCharge {
			sum = sum.Sub(a.ActualAmount)
		}
		last := &inv.InvoiceLines[len(inv.InvoiceLines)-1]
		last.Total = last.Total.Add(netBasis.Sub(sum))
		if !last.BilledQuantity.IsZero() {
			last.NetPrice = last.Total.Div(last.BilledQuantity).Round(4)
		}
	}

	inv.UpdateApplicableTradeTax(map[string]string{category: exemption})
	if inclusive && len(inv.TradeTaxes) == 1 {
		// Flexprice extracts the tax from the gross amount, which can be a cent off basis × rate (EN 16931 tolerates it).
		inv.TradeTaxes[0].CalculatedAmount = amount(data.AppliedTaxes[0].TaxAmount)
	}
	inv.UpdateTotals()
	if err := inv.Validate(); err != nil {
		var ve *einvoice.ValidationError
		if !errors.As(err, &ve) {
			return nil, ierr.WithError(err).WithHint("e-invoice validation failed").Mark(ierr.ErrSystem)
		}
		// The library reads a zero quantity as a missing one; EN 16931 only requires BT-129 to be present.
		found := lo.FilterMap(ve.Violations(), func(v einvoice.SemanticError, _ int) (string, bool) {
			centOff := inclusive && (v.Rule.Code == "BR-CO-17" || v.Rule.Code == "BR-S-09")
			return v.Rule.Code + ": " + v.Text, v.Rule.Code != "BR-22" && !centOff
		})
		if len(found) > 0 {
			return nil, validationError("e-invoice violates EN 16931: " + strings.Join(found, "; "))
		}
	}
	// AmountDue is net of prepaid credits, so it is compared with the payable amount (BT-115).
	if due := amount(data.AmountDue); !inv.DuePayableAmount.Equal(due) {
		return nil, validationError(fmt.Sprintf("e-invoice payable amount %s does not match amount due %s", inv.DuePayableAmount, due))
	}

	buf := bytes.NewBufferString(xml.Header)
	if err := inv.Write(buf); err != nil {
		return nil, ierr.WithError(err).WithHint("e-invoice XML could not be written").Mark(ierr.ErrSystem)
	}
	return buf.Bytes(), nil
}

func amount(f float64) decimal.Decimal {
	return decimal.NewFromFloat(f).Round(2)
}

func party(name, email string, a pdf.AddressInfo, taxIDs []pdf.TaxIDData) einvoice.Party {
	p := einvoice.Party{
		Name: name,
		PostalAddress: &einvoice.PostalAddress{
			Line1: a.Street, City: a.City, PostcodeCode: a.PostalCode, CountrySubDivisionName: a.State, CountryID: a.Country,
		},
	}
	if email != "" {
		p.URIUniversalCommunication, p.URIUniversalCommunicationScheme = email, "EM"
	}
	if t, ok := lo.Find(taxIDs, func(t pdf.TaxIDData) bool { return t.Type == "eu_vat" }); ok {
		p.VATaxRegistration = t.Value
	}
	return p
}

// validationError carries its message as hint, which the API returns as the error message.
func validationError(msg string) error {
	return ierr.NewError(msg).WithHint(msg).Mark(ierr.ErrValidation)
}

// missingSellerData lists the seller fields EN 16931 requires that are empty (address: BR-08/BR-09, VAT ID: BR-S-02/BR-E-02).
func missingSellerData(biller *pdf.BillerInfo) []string {
	if biller == nil {
		return []string{"name", "billing address", "VAT ID"}
	}
	var missing []string
	if biller.Name == "" {
		missing = append(missing, "name")
	}
	if a := biller.Address; a.Street == "" || a.PostalCode == "" || a.City == "" || a.Country == "" {
		missing = append(missing, "billing address (street, postal code, city, country)")
	}
	if !lo.ContainsBy(biller.TaxIDs, func(t pdf.TaxIDData) bool { return t.Type == "eu_vat" && t.Value != "" }) {
		missing = append(missing, "VAT ID (tenant metadata vat_id)")
	}
	return missing
}
