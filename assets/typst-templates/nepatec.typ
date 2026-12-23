// German nepatec invoice layout, used by invoice.typ instead of the upstream layout in default.typ (kept unchanged).
#import "default.typ": parse-date, format-number, format-currency

// Upstream formats numbers as 1,234.56
#let german(s) = s.replace(",", "_").replace(".", ",").replace("_", ".")
#let date(s) = parse-date(s).display("[day].[month].[year]")
// Quantities and rates without trailing zeros, e.g. 30.973 or 7,5
#let number(n) = german(format-number(n, precision: 4)).replace(regex(",?0+$"), "")
#let lines(s) = s.split("\n").filter(l => l != "").join(linebreak())

#let nepatec-invoice(
  currency: "€",
  precision: 2,
  invoice-status: "DRAFT",
  invoice-type: "",
  invoice-number: "",
  po-number: "",
  issuing-date: "",
  due-date: "",
  biller: (:),
  recipient: (:),
  items: (),
  applied-taxes: (),
  applied-discounts: (),
  tax-notice: "",
  amount-due: 0,
  discount: 0,
  total-prepaid-credits-applied: 0,
  tax: 0,
  amount-paid: 0,
  amount-remaining: 0,
  notes: "",
  description: "",
  ..unused, // Upstream parameters this layout does not print
  doc,
) = {
  let money(n) = [#if n < 0 [-]#german(format-currency(calc.abs(n), precision: precision))~#currency]
  let credit = invoice-type == "CREDIT"
  let sum-label = if credit [Gutschriftsumme] else [Rechnungssumme]
  let issued = if issuing-date != "" { parse-date(issuing-date) } else { datetime.today() }
  let vat-ids(party) = {
    let ids = party.at("tax_ids", default: none)
    if ids == none { "" } else { ids.map(id => id.value).join(", ", default: "") }
  }
  let place-line(address) = (address.postal-code, address.city).filter(p => p != "").join(" ", default: "")
  let sender = (biller.address.street.trim().replace("\n", ", "), place-line(biller.address)).filter(p => p != "").join(" · ")
  let small = text.with(size: 7pt, fill: rgb("#404040"))

  set document(
    title: (if credit { "Gutschrift " } else { "Rechnung " }) + invoice-number,
    date: issued,
  )
  set text(font: "Inter", size: 9.5pt, lang: "de")
  set page(
    paper: "a4",
    margin: (top: 20mm, bottom: 32mm, left: 25mm, right: 28mm),
    background: place(bottom + right, image("nepatec-ornament.png", width: 28mm)),
    footer: small({
      set par(leading: 0.6em)
      [*#biller.name* · Amtsgericht Hannover · HRB 200954 · *Geschäftsführer:* Burkhard Gerlts · Claudius Grieser · Oliver Hackert \
        *Steuernummer:* 25/211/05583]
      let vat-id = vat-ids(biller)
      if vat-id != "" [ · *USt-IdNr.:* #vat-id]
      if biller.payment-instructions != "" { linebreak(); biller.payment-instructions }
      context if counter(page).final().first() > 1 {
        linebreak()
        [Seite #counter(page).display() von #counter(page).final().first()]
      }
    }),
  )

  // Letterhead and address, positioned for a window envelope
  block(height: 82mm, width: 100%, {
    place(top + left, dx: 121mm, dy: -7mm, image("nepatec-logo.png", width: 52mm))
    place(top + left, dx: 121mm, dy: 20mm, box(width: 60mm, small({
      set par(leading: 0.7em)
      [*#biller.name* \ #sender \ Tel. +49 (0)511-93 59 46 51 · Fax #"-93" 59 46 57 \ info\@nepatec.de · www.nepatec.de]
    })))
    place(top + left, dy: 32mm, small[#biller.name · #sender])
    place(top + left, dy: 40mm, text(size: 11pt, {
      recipient.name
      linebreak()
      lines(recipient.address.street)
      linebreak()
      place-line(recipient.address)
      if recipient.address.country not in ("", "DE") { linebreak(); recipient.address.country }
    }))
  })

  grid(
    columns: (1fr, auto),
    text(size: 11pt, strong(if credit [Gutschrift] else [Rechnung])),
    text(size: 10.5pt, (biller.address.city, issued.display("[day].[month].[year]")).filter(p => p != "").join(", ")),
  )
  v(4mm)

  let details = (
    (if credit [Gutschrift-Nr.] else [Rechnungs-Nr.], invoice-number),
    ([Bestellauftrag], po-number),
    ([Fällig am], if due-date != "" and not credit { date(due-date) } else { "" }),
    ([Ihre USt-IdNr.], vat-ids(recipient)),
  ).filter(d => d.last() != "")
  grid(
    columns: details.map(_ => 1fr),
    column-gutter: 4mm,
    row-gutter: 2.5mm,
    ..details.map(d => strong(d.first())),
    ..details.map(d => d.last()),
  )
  v(4mm)

  // The period is printed once below the items if it is the same for all of them
  let period(item) = {
    let (start, end) = (item.at("period_start", default: ""), item.at("period_end", default: ""))
    if start == "" or end == "" { none }
    else if start == end [Leistungsdatum: #date(start)]
    else [Laufzeit: #date(start) – #date(end)]
  }
  let periods = items.map(period).dedup()

  let rows = ()
  let last-group = "--"
  for item in items {
    let group = item.at("group", default: "--")
    if group not in ("", "--", last-group) { rows.push(table.cell(colspan: 3, strong(group))) }
    last-group = group

    let plan = item.at("plan_display_name", default: "")
    rows.push({
      if plan not in ("", item.display_name) [#plan – ]
      item.display_name
      if periods.len() > 1 and period(item) != none { linebreak(); period(item) }
    })
    rows.push(number(item.quantity))
    rows.push(money(item.amount))

    let breakdown = item.at("usage_breakdown", default: none)
    for usage in if breakdown == none { () } else { breakdown } {
      let by = usage.at("grouped_by", default: none)
      if by == none { continue }
      let name = ("resource_name", "type", "feature_id", "source").map(k => by.at(k, default: none)).find(n => n != none)
      let value(key) = { let v = usage.at(key, default: none); if v == none { 0.0 } else { float(str(v)) } }
      rows.push(pad(left: 4mm, text(size: 8.5pt, if name == none { "—" } else { name })))
      rows.push(text(size: 8.5pt, number(value("usage"))))
      rows.push(text(size: 8.5pt, money(value("cost"))))
    }
  }
  if periods.len() == 1 and periods.first() != none { rows.push(table.cell(colspan: 3, periods.first())) }

  let total-row(label, value) = (table.cell(colspan: 2, label), value)
  let sum-row(label, value) = (
    table.cell(colspan: 2, fill: rgb("#d9d9d9"), strong(label)),
    table.cell(fill: rgb("#d9d9d9"), strong(value)),
  )
  for d in applied-discounts { rows += total-row(d.discount_name, money(-d.discount_amount)) }
  if applied-discounts.len() == 0 and discount > 0 { rows += total-row([Rabatt], money(-discount)) }

  // The amount due is already reduced by the prepaid credits. Inclusive taxes are part of the item amounts, so the net
  // sum is always calculated from the gross sum.
  let gross = amount-due + total-prepaid-credits-applied
  let inclusive = applied-taxes.any(t => t.at("tax_behavior", default: "") == "inclusive")
  let totals = sum-row([#sum-label (netto)], money(gross - tax))
  if applied-taxes.len() > 0 or tax != 0 {
    for t in applied-taxes {
      let rate = if t.tax_type == "percentage" and "%" not in t.tax_name [ #number(t.tax_rate)%]
      totals += total-row([#t.tax_name#rate], money(t.tax_amount))
    }
    if applied-taxes.len() == 0 { totals += total-row([MwSt.], money(tax)) }
    totals += sum-row([#sum-label gesamt (brutto)], money(gross))
  }
  if total-prepaid-credits-applied > 0 {
    totals += total-row([Eingelöstes Guthaben], money(-total-prepaid-credits-applied))
  }
  if amount-paid > 0 { totals += total-row([Bereits gezahlt], money(-amount-paid)) }
  if total-prepaid-credits-applied > 0 or amount-paid > 0 {
    totals += sum-row([Offener Betrag], money(amount-remaining))
  }

  let columns = (1fr, auto, 32mm)
  let table = table.with(columns: columns, align: (left, right, right), stroke: none, inset: (x: 1.5mm, y: 1.6mm))
  table(
    std.table.header(..([Leistungsbeschreibung], [Menge], if inclusive [Betrag (brutto)] else [Betrag]).map(h =>
      std.table.cell(fill: rgb("#d9d9d9"), strong(h)))),
    ..rows,
  )
  block(above: 0pt, breakable: false, table(..totals))
  v(2mm)

  set par(leading: 0.7em, spacing: 1.4em)
  // Only set for reverse charge; German law requires this wording.
  if tax-notice != "" [Steuerschuldnerschaft des Leistungsempfängers (Reverse Charge). #parbreak()]
  if invoice-status == "FINALIZED" and not credit {
    if amount-remaining > 0 [
      Der Betrag ist #if due-date != "" [bis zum #date(due-date)] else [fällig und] zu zahlen. Bitte geben Sie bei einer
      Überweisung die Rechnungsnummer an.
    ] else [Der Rechnungsbetrag ist bereits beglichen.]
    parbreak()
  }
  // Flexprice generates an English description with the subscription id for subscription invoices
  if description != "" and invoice-type != "SUBSCRIPTION" { lines(description); parbreak() }
  if notes != "" { lines(notes); parbreak() }
  block(breakable: false)[
    Mit freundlichen Grüßen

    #biller.name
  ]

  doc
}
