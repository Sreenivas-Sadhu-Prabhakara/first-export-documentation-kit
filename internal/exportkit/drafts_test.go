package exportkit

import (
	"strings"
	"testing"
)

func buildSampleDrafts(t *testing.T) []Draft {
	t.Helper()
	exporter, regs := SampleExporter()
	s := SampleShipment()
	p := SampleParams()
	checks := Checks(s, regs, p, MustDate("2026-11-18"))
	return BuildDrafts(s, exporter, regs, p, checks)
}

func draftByCode(t *testing.T, drafts []Draft, code string) Draft {
	t.Helper()
	for _, d := range drafts {
		if d.Code == code {
			return d
		}
	}
	t.Fatalf("no draft %q", code)
	return Draft{}
}

// text flattens a draft into one searchable string.
func text(d Draft) string {
	var b strings.Builder
	b.WriteString(d.Title + "\n" + d.Subtitle + "\n" + d.Stamp + "\n")
	for _, problem := range d.Problems {
		b.WriteString(problem + "\n")
	}
	for _, block := range d.Blocks {
		b.WriteString(block.Heading + "\n")
		for _, pair := range block.Pairs {
			b.WriteString(pair.Label + ": " + pair.Value + " (" + pair.Hint + ")\n")
		}
	}
	for _, table := range d.Tables {
		b.WriteString(table.Heading + "\n")
		for _, column := range table.Columns {
			b.WriteString(column.Label + " | ")
		}
		b.WriteString("\n")
		for _, row := range table.Rows {
			b.WriteString(strings.Join(row, " | ") + "\n")
		}
		b.WriteString(strings.Join(table.Totals, " | ") + "\n")
	}
	for _, declaration := range d.Declarations {
		b.WriteString(declaration + "\n")
	}
	for _, note := range d.Notes {
		b.WriteString(note + "\n")
	}
	return b.String()
}

func TestAllFourDocumentsAreProduced(t *testing.T) {
	drafts := buildSampleDrafts(t)
	for _, code := range []string{"commercial-invoice", "packing-list", "origin-request", "declaration-sheet"} {
		d := draftByCode(t, drafts, code)
		if d.Title == "" || len(d.Blocks) == 0 {
			t.Errorf("%s is empty", code)
		}
	}
	// Two are documents you issue; two are data sheets for somebody else's
	// form, and they say so on their face rather than pretending otherwise.
	if !draftByCode(t, drafts, "commercial-invoice").Issue || !draftByCode(t, drafts, "packing-list").Issue {
		t.Error("the invoice and the packing list are documents you issue")
	}
	for _, code := range []string{"origin-request", "declaration-sheet"} {
		d := draftByCode(t, drafts, code)
		if d.Issue {
			t.Errorf("%s is not a document you issue", code)
		}
		if !strings.Contains(strings.ToLower(d.Subtitle), "not a") {
			t.Errorf("%s does not say on its face that it is not the document itself: %q", code, d.Subtitle)
		}
	}
}

func TestTheDraftsAgreeWithEachOtherBecauseTheyShareTheNumbers(t *testing.T) {
	drafts := buildSampleDrafts(t)
	invoice := text(draftByCode(t, drafts, "commercial-invoice"))
	packing := text(draftByCode(t, drafts, "packing-list"))
	declaration := text(draftByCode(t, drafts, "declaration-sheet"))

	// The invoice total appears on the invoice and on the declaration sheet,
	// to the paise, because there is only one of it.
	for _, where := range []struct {
		name, body string
	}{{"invoice", invoice}, {"declaration sheet", declaration}} {
		if !strings.Contains(where.body, "12,420.00") {
			t.Errorf("the %s does not carry the invoice total of EUR 12,420.00", where.name)
		}
	}
	// The weights appear on the packing list, the invoice and the declaration.
	for _, where := range []struct {
		name, body string
	}{{"packing list", packing}, {"invoice", invoice}, {"declaration sheet", declaration}} {
		if !strings.Contains(where.body, "378.000") {
			t.Errorf("the %s does not carry the net weight of 378.000 kg", where.name)
		}
		if !strings.Contains(where.body, "415.000") {
			t.Errorf("the %s does not carry the gross weight of 415.000 kg", where.name)
		}
	}
	// The carton count too.
	if !strings.Contains(packing, "30") || !strings.Contains(invoice, "30 cartons") {
		t.Error("the carton count does not appear on both documents")
	}
}

func TestTheInvoiceStatesTheTotalInWordsAsWellAsInFigures(t *testing.T) {
	body := text(draftByCode(t, buildSampleDrafts(t), "commercial-invoice"))
	if !strings.Contains(body, "Euros Twelve Thousand Four Hundred Twenty Only") {
		t.Error("the invoice does not state the total in words; a bank compares the two")
	}
}

func TestTheGSTEndorsementFollowsTheRouteChosen(t *testing.T) {
	exporter, regs := SampleExporter()
	s := SampleShipment()
	p := SampleParams()

	regs.UnderLUT = true
	body := text(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "commercial-invoice"))
	if !strings.Contains(body, "UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX") {
		t.Error("the LUT endorsement is missing from the invoice")
	}
	if strings.Contains(body, "ON PAYMENT OF INTEGRATED TAX") {
		t.Error("both endorsements appear at once")
	}

	regs.UnderLUT = false
	body = text(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "commercial-invoice"))
	if !strings.Contains(body, "SUPPLY MEANT FOR EXPORT ON PAYMENT OF INTEGRATED TAX") {
		t.Error("the on-payment endorsement is missing from the invoice")
	}

	// With no GSTIN at all the tool prints no endorsement and says why,
	// rather than printing one that may be false.
	regs.GSTIN = ""
	body = text(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "commercial-invoice"))
	if strings.Contains(body, "SUPPLY MEANT FOR EXPORT") {
		t.Error("an endorsement was printed with no GSTIN entered")
	}
	if !strings.Contains(body, "rule 46") {
		t.Error("the invoice does not explain why no endorsement was printed")
	}
}

func TestEveryDraftIsStampedWhileAProblemStands(t *testing.T) {
	exporter, regs := SampleExporter()
	s := SampleShipment()
	s.Packages[0].ToCarton = 19 // short pack
	p := SampleParams()
	checks := Checks(s, regs, p, MustDate("2026-11-18"))
	drafts := BuildDrafts(s, exporter, regs, p, checks)
	for _, d := range drafts {
		if d.Stamp != "DRAFT" {
			t.Errorf("%s is not stamped DRAFT despite an unresolved problem", d.Code)
		}
		if len(d.Problems) == 0 {
			t.Errorf("%s does not carry the problems on its face", d.Code)
		}
	}

	clean := BuildDrafts(SampleShipment(), exporter, regs, p, Checks(SampleShipment(), regs, p, MustDate("2026-11-18")))
	for _, d := range clean {
		if d.Stamp != "" {
			t.Errorf("%s is stamped %q although nothing is wrong", d.Code, d.Stamp)
		}
	}
}

func TestThePackingListCarriesItsOwnReconciliation(t *testing.T) {
	exporter, regs := SampleExporter()
	p := SampleParams()

	// agrees reads the last column of the "Invoiced against packed" table.
	agrees := func(d Draft) []string {
		var out []string
		for _, table := range d.Tables {
			if !strings.Contains(table.Heading, "against packed") {
				continue
			}
			for _, row := range table.Rows {
				out = append(out, row[len(row)-1])
			}
		}
		return out
	}

	good := agrees(draftByCode(t, BuildDrafts(SampleShipment(), exporter, regs, p, nil), "packing-list"))
	if len(good) != 2 {
		t.Fatalf("the reconciliation has %d rows, want one per invoice line", len(good))
	}
	for i, cell := range good {
		if cell != "yes" {
			t.Errorf("a balanced packing list reads %q on row %d", cell, i+1)
		}
	}

	s := SampleShipment()
	s.Packages[0].ToCarton = 19
	bad := agrees(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "packing-list"))
	if len(bad) == 0 || bad[0] != "NO" {
		t.Errorf("a short pack is not flagged on the face of the packing list: %v", bad)
	}
}

func TestTheDeclarationSheetNamesTheRightDocumentForTheMarketAndMode(t *testing.T) {
	exporter, regs := SampleExporter()
	p := SampleParams()
	cases := []struct {
		market Market
		mode   Mode
		want   string
	}{
		{India, BySea, "Shipping bill"},
		{India, ByAir, "Shipping bill"},
		{India, ByPost, "Postal bill of export"},
		{India, ByCourier, "Courier shipping bill"},
		{Philippines, BySea, "Export declaration"},
		{Philippines, ByCourier, "Export declaration"},
	}
	for _, c := range cases {
		s := SampleShipment()
		s.Market, s.Mode = c.market, c.mode
		d := draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "declaration-sheet")
		if !strings.HasPrefix(d.Title, c.want) {
			t.Errorf("%s by %s: the sheet is titled %q, want it to start with %q", c.market, c.mode, d.Title, c.want)
		}
	}
}

func TestTheDeclarationSheetStatesTheHomeCurrencyValueOrSaysItCannot(t *testing.T) {
	exporter, regs := SampleExporter()
	p := SampleParams()

	s := SampleShipment()
	body := text(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "declaration-sheet"))
	if !strings.Contains(body, "INR 11,42,640.00") {
		t.Error("the rupee value is missing or wrongly grouped on the declaration sheet")
	}
	if !strings.Contains(body, CheckRules) {
		t.Error("the exchange rate is not labelled as one to confirm")
	}

	s.ExchangeRate = 0
	body = text(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "declaration-sheet"))
	if !strings.Contains(body, "enter an exchange rate") {
		t.Error("with no rate the sheet should say so rather than print a zero")
	}
}

func TestTheRealisationPeriodFollowsTheDateOfExportAndTheCurrency(t *testing.T) {
	exporter, regs := SampleExporter()
	p := SampleParams()
	sheet := func(s Shipment, p Params) string {
		return text(draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "declaration-sheet"))
	}

	// 30 September 2026 is the last day of the 2015 Regulations: the period is
	// the user's own setting, and the sheet says to confirm it with the bank.
	s := SampleShipment()
	s.ShipBy = MustDate("2026-09-30")
	p.RealisationMonths = 15
	body := sheet(s, p)
	if !strings.Contains(body, "15 months from the date of export (due by 30 December 2027 on a shipment of 30 September 2026), as set in this tool for an export before 1 October 2026") ||
		!strings.Contains(body, FEMA2015Name) || !strings.Contains(body, "confirm it with your bank") {
		t.Errorf("a 30 September 2026 export should use the setting under the 2015 Regulations: %s", body)
	}
	if !strings.Contains(body, "30 December 2027") {
		t.Error("30 September 2026 plus fifteen months is 30 December 2027")
	}

	// 1 October 2026 is the first day of the 2026 Regulations: nine months for
	// a foreign-currency invoice, whatever the old setting says.
	s.ShipBy = MustDate("2026-10-01")
	body = sheet(s, p)
	// The due date sits right after the nine months it comes from, not after
	// the rupee period named later in the line (review, 29 December 2026).
	if !strings.Contains(body, "9 months from the date of shipment (due by 1 July 2027 on a shipment of 1 October 2026), under regulation 5 of the "+FEMA2026Name) {
		t.Errorf("a 1 October 2026 EUR export should get nine months under the 2026 Regulations: %s", body)
	}
	if !strings.Contains(body, "12 months if the export is invoiced or settled in rupees") || !strings.Contains(body, "1 July 2027") {
		t.Errorf("the EUR line should name the rupee period and fall due on 1 July 2027: %s", body)
	}
	if strings.Contains(body, "15 months") {
		t.Error("the pre-October setting leaked into a 2026-Regulations export")
	}

	// The same day, invoiced in rupees: twelve months.
	s.Currency = "INR"
	body = sheet(s, p)
	if !strings.Contains(body, "12 months from the date of shipment (due by 1 October 2027 on a shipment of 1 October 2026)") {
		t.Errorf("a rupee-invoiced export from 1 October 2026 gets twelve months, due 1 October 2027: %s", body)
	}

	// Both 2026 figures follow the settings rather than a constant.
	p.RealisationMonths2026INR = 18
	if !strings.Contains(sheet(s, p), "18 months from the date of shipment") {
		t.Error("the rupee period does not follow its setting")
	}
	if !strings.Contains(body, "the bank can extend the period") || !strings.Contains(body, CheckRules) {
		t.Error("the realisation period is stated without the warning that it can change")
	}
}

func TestRoDTEPIsFlaggedAfterTheLastNotifiedLetExportOrder(t *testing.T) {
	s := SampleShipment()
	s.ShipBy = MustDate("2026-12-31")
	if got := RoDTEPValidity(s); strings.Contains(got, "not confirmed for this shipment") || !strings.Contains(got, "31 December 2026") {
		t.Errorf("31 December 2026 is the last notified day: %s", got)
	}
	s.ShipBy = MustDate("2027-01-01")
	got := RoDTEPValidity(s)
	if !strings.Contains(got, "scheme validity not confirmed for this shipment") || !strings.Contains(got, "no extension had been found") || !strings.Contains(got, "Duty drawback is not affected") {
		t.Errorf("a 1 January 2027 shipment must be told RoDTEP is not confirmed: %s", got)
	}
	exporter, regs := SampleExporter()
	if body := text(draftByCode(t, BuildDrafts(s, exporter, regs, SampleParams(), nil), "declaration-sheet")); !strings.Contains(body, "scheme validity not confirmed") {
		t.Error("the declaration sheet does not carry the RoDTEP caution")
	}
	if r := find(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "scheme-claim"); !strings.Contains(r.Why, "scheme validity not confirmed") {
		t.Errorf("the scheme-claim requirement does not carry the RoDTEP caution: %+v", r)
	}
}

func TestThePhilippineInvoiceSaysToUseARegisteredInvoice(t *testing.T) {
	exporter, regs := SampleExporter()
	s := SampleShipment()
	s.Market = Philippines
	body := text(draftByCode(t, BuildDrafts(s, exporter, regs, SampleParams(), nil), "commercial-invoice"))
	if !strings.Contains(body, "registered invoice") {
		t.Error("a Philippine invoice draft should point at the BIR-registered invoice")
	}
	if strings.Contains(body, "SUPPLY MEANT FOR EXPORT") {
		t.Error("an Indian GST endorsement appeared on a Philippine invoice")
	}
}

func TestTheOriginRequestChangesWithThePreferentialClaim(t *testing.T) {
	exporter, regs := SampleExporter()
	p := SampleParams()

	s := SampleShipment()
	d := draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "origin-request")
	if !strings.Contains(d.Title, "non-preferential") {
		t.Errorf("the title reads %q", d.Title)
	}
	if !strings.Contains(text(d), "claims no duty concession") {
		t.Error("the non-preferential note is missing")
	}

	s.Origin.Preferential = true
	s.Origin.Agreement = "The agreement the buyer named"
	s.Origin.Criterion = "Wholly obtained"
	d = draftByCode(t, BuildDrafts(s, exporter, regs, p, nil), "origin-request")
	body := text(d)
	if strings.Contains(d.Title, "non-preferential") {
		t.Errorf("the title still reads %q", d.Title)
	}
	if !strings.Contains(body, "Wholly obtained") {
		t.Error("the origin criterion is missing from the request")
	}
	if !strings.Contains(body, "the buyer's customs will recover the duty from the buyer") {
		t.Error("the warning about a failed preferential claim is missing")
	}
}

func TestTheOriginRequestNamesRealIssuingBodiesForIndia(t *testing.T) {
	exporter, regs := SampleExporter()
	s := SampleShipment()
	s.Origin.IssuingBody = ""
	body := text(draftByCode(t, BuildDrafts(s, exporter, regs, SampleParams(), nil), "origin-request"))
	for _, name := range []string{"Export Promotion Council for Handicrafts", "Handloom Export Promotion Council"} {
		if !strings.Contains(body, name) {
			t.Errorf("the origin request does not name %s", name)
		}
	}
	if !strings.Contains(body, CheckRules) {
		t.Error("the issuing body is stated without telling the user to confirm it")
	}
}

func TestTheInvoiceShowsHowTheValueIsArrivedAt(t *testing.T) {
	exporter, regs := SampleExporter()
	s := SampleShipment()
	s.IncotermCode = "CIF"
	s.IncotermPlace = "Hamburg"
	s.Charges.Freight = 85_000
	s.Charges.Insurance = 12_000
	body := text(draftByCode(t, BuildDrafts(s, exporter, regs, SampleParams(), nil), "commercial-invoice"))
	for _, want := range []string{
		"the seller's cost under CIF",
		"the seller's obligation under CIF",
		"13,390.00", // 12,420 + 850 + 120
		"12,420.00", // the FOB value, unchanged by the onward charges
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the value build-up does not show %q", want)
		}
	}
}

func TestAnEmptyShipmentStillProducesDraftsRatherThanPanicking(t *testing.T) {
	s := NewShipment(Philippines)
	s.Ref = "R-1"
	drafts := BuildDrafts(s, Party{}, Registrations{}, DefaultParams(),
		Checks(s, Registrations{}, DefaultParams(), Today()))
	if len(drafts) != 4 {
		t.Fatalf("an empty shipment produced %d drafts", len(drafts))
	}
	for _, d := range drafts {
		if d.Stamp != "DRAFT" {
			t.Errorf("%s is not stamped", d.Code)
		}
		if strings.Contains(text(d), "%!") {
			t.Errorf("%s has a broken format verb in it", d.Code)
		}
	}
}

func TestRenderersHandleTheEmptyAndTheOdd(t *testing.T) {
	if orDash("  ") != "—" {
		t.Error("an empty field should render as a dash")
	}
	if kg(0) != "0.000 kg" {
		t.Errorf("zero grams renders as %q", kg(0))
	}
	if cbm(0) != "0.000" {
		t.Errorf("zero volume renders as %q", cbm(0))
	}
	if sizeCM(Package{}) != "—" {
		t.Error("a carton with no dimensions should render as a dash")
	}
	if got := sizeCM(Package{LengthMM: 600, WidthMM: 400, HeightMM: 350}); got != "60.0 × 40.0 × 35.0" {
		t.Errorf("carton size renders as %q", got)
	}
	if firstNonEmpty("", " ", "x") != "x" {
		t.Error("firstNonEmpty skipped a value")
	}
	if yesNo(true) != "yes" || yesNo(false) != "no" {
		t.Error("yesNo is wrong")
	}
}
