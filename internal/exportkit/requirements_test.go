package exportkit

import (
	"strings"
	"testing"
)

// find returns the requirement with a code, or fails the test.
func find(t *testing.T, reqs []Requirement, code string) Requirement {
	t.Helper()
	for _, req := range reqs {
		if req.Code == code {
			return req
		}
	}
	t.Fatalf("no requirement %q on the list; got %v", code, codes(reqs))
	return Requirement{}
}

// absent asserts a code is not on the list.
func absent(t *testing.T, reqs []Requirement, code string) {
	t.Helper()
	for _, req := range reqs {
		if req.Code == code {
			t.Fatalf("requirement %q should not be on this list", code)
		}
	}
}

func codes(reqs []Requirement) []string {
	out := make([]string, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, req.Code)
	}
	return out
}

func TestIndiaAlwaysNeedsAnIECAndTheDeclaration(t *testing.T) {
	s := SampleShipment()
	reqs := Requirements(s, Registrations{}, DefaultParams(), MustDate("2026-11-18"))

	iec := find(t, reqs, "iec")
	if iec.Status != Required || !iec.Statutory {
		t.Errorf("the IEC should be required and statutory, got %s / %v", iec.Status, iec.Statutory)
	}
	if iec.Stage != StageRegister {
		t.Errorf("the IEC belongs in the registrations stage, not %s", iec.Stage)
	}
	if !strings.Contains(iec.Basis, "Foreign Trade (Development and Regulation) Act, 1992") {
		t.Errorf("the IEC's basis does not name the Act: %q", iec.Basis)
	}

	bill := find(t, reqs, "shipping-bill")
	if bill.Status != Required || bill.Stage != StageCustoms || !bill.Drafted {
		t.Errorf("the shipping bill should be a required, drafted, customs-stage document: %+v", bill)
	}
	if !strings.Contains(bill.Basis, "Customs Act, 1962") {
		t.Errorf("the shipping bill's basis does not name the Act: %q", bill.Basis)
	}

	// The invoice and the packing list are always on the list and always
	// drafted by this tool.
	for _, code := range []string{"commercial-invoice", "packing-list"} {
		req := find(t, reqs, code)
		if req.Status != Required || !req.Drafted {
			t.Errorf("%s should be required and drafted: %+v", code, req)
		}
	}
}

func TestTheTransportDocumentFollowsTheMode(t *testing.T) {
	cases := map[Mode]string{
		BySea:     "bill-of-lading",
		ByAir:     "air-waybill",
		ByCourier: "courier-note",
		ByPost:    "postal-docs",
	}
	others := []string{"bill-of-lading", "air-waybill", "courier-note", "postal-docs"}
	for mode, want := range cases {
		s := SampleShipment()
		s.Mode = mode
		reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})
		if req := find(t, reqs, want); req.Status != Required {
			t.Errorf("%s: %s is %s, want required", mode, want, req.Status)
		}
		for _, other := range others {
			if other != want {
				absent(t, reqs, other)
			}
		}
	}
}

func TestTheCustomsDeclarationFollowsTheModeInIndia(t *testing.T) {
	cases := map[Mode]string{
		BySea:     "shipping-bill",
		ByAir:     "shipping-bill",
		ByCourier: "courier-shipping-bill",
		ByPost:    "postal-bill-of-export",
	}
	for mode, want := range cases {
		s := SampleShipment()
		s.Mode = mode
		reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})
		if req := find(t, reqs, want); req.Status != Required {
			t.Errorf("%s: %s is %s, want required", mode, want, req.Status)
		}
	}
	// An AD code is firmly required for a sea or air shipment and only a
	// question for a courier or postal one, where somebody else declares.
	for mode, want := range map[Mode]Status{BySea: Required, ByAir: Required, ByCourier: Conditional, ByPost: Conditional} {
		s := SampleShipment()
		s.Mode = mode
		reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})
		if got := find(t, reqs, "ad-code").Status; got != want {
			t.Errorf("%s: the AD code is %s, want %s", mode, got, want)
		}
	}
}

func TestInsuranceIsOwedOnlyUnderCIFAndCIP(t *testing.T) {
	for _, term := range []string{"CIF", "CIP"} {
		s := SampleShipment()
		s.IncotermCode = term
		s.Charges.Freight = 85_000
		s.Charges.Insurance = 12_000
		req := find(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "insurance")
		if req.Status != Required {
			t.Errorf("under %s insurance is %s, want required", term, req.Status)
		}
		if !strings.Contains(req.Why, term) {
			t.Errorf("under %s the reason does not name the term: %q", term, req.Why)
		}
	}
	for _, term := range []string{"FOB", "EXW", "CFR", "DAP"} {
		s := SampleShipment()
		s.IncotermCode = term
		req := find(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "insurance")
		if req.Status != Recommended {
			t.Errorf("under %s insurance is %s, want recommended", term, req.Status)
		}
	}
}

func TestCITESIsRaisedAtTheTopAndNeverQuietly(t *testing.T) {
	s := SampleShipment()
	absent(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "cites")

	s.Attributes.CITESListed = true
	reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})
	cites := find(t, reqs, "cites")
	if cites.Status != Required || cites.Stage != StageRegister || !cites.Statutory {
		t.Errorf("a CITES permit should be required, statutory and in the first stage: %+v", cites)
	}
	if cites.LeadDays < 30 {
		t.Errorf("the CITES lead time of %d days is too short to be useful as a warning", cites.LeadDays)
	}
	if !strings.Contains(cites.Basis, "CITES") {
		t.Errorf("the basis does not name the Convention: %q", cites.Basis)
	}
}

func TestProductAttributesRaiseTheirOwnDocuments(t *testing.T) {
	cases := []struct {
		set  func(*Attributes)
		code string
	}{
		{func(a *Attributes) { a.WoodPackaging = true }, "ispm15"},
		{func(a *Attributes) { a.PlantMaterial = true }, "phyto"},
		{func(a *Attributes) { a.PlantMaterial = true }, "fumigation"},
		{func(a *Attributes) { a.Wood = true }, "fumigation"},
		{func(a *Attributes) { a.Dangerous = true }, "dangerous-goods"},
		{func(a *Attributes) { a.Antique = true }, "antiquity"},
		{func(a *Attributes) { a.Wood = true }, "wood-export-policy"},
		{func(a *Attributes) { a.Sample = true }, "sample-declaration"},
	}
	for _, c := range cases {
		clean := SampleShipment()
		clean.Attributes = Attributes{}
		absent(t, Requirements(clean, Registrations{}, DefaultParams(), Date{}), c.code)

		dirty := SampleShipment()
		dirty.Attributes = Attributes{}
		c.set(&dirty.Attributes)
		if req := find(t, Requirements(dirty, Registrations{}, DefaultParams(), Date{}), c.code); req.Status == NotNeeded {
			t.Errorf("%s was not raised", c.code)
		}
	}
}

func TestISPM15IsAboutThePackagingNotTheGoods(t *testing.T) {
	// A wooden carving in a corrugated carton is not an ISPM 15 question; the
	// same carving in a plywood-and-batten crate may be. The two flags are
	// separate on purpose.
	s := SampleShipment()
	s.Attributes = Attributes{Wood: true}
	absent(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "ispm15")
	s.Attributes.WoodPackaging = true
	find(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "ispm15")
}

func TestTheLUTOnlyAppearsWhenThatRouteIsChosen(t *testing.T) {
	s := SampleShipment()
	absent(t, Requirements(s, Registrations{UnderLUT: false}, DefaultParams(), Date{}), "lut")
	req := find(t, Requirements(s, Registrations{UnderLUT: true}, DefaultParams(), Date{}), "lut")
	if req.Status != Required {
		t.Errorf("under an LUT the undertaking is %s, want required", req.Status)
	}
	if !strings.Contains(req.Basis, "Rule 96A") {
		t.Errorf("the LUT's basis does not name the rule: %q", req.Basis)
	}
	if !strings.Contains(req.Basis, CheckRules) {
		t.Errorf("the LUT's basis does not tell the user to check the current position: %q", req.Basis)
	}
}

func TestTheGSTEndorsementSoftensWhenThereIsNoGSTIN(t *testing.T) {
	s := SampleShipment()
	withGST := find(t, Requirements(s, Registrations{GSTIN: "37AAAAA0000A1Z5"}, DefaultParams(), Date{}), "gst-export-invoice")
	if withGST.Status != Required {
		t.Errorf("with a GSTIN the endorsement is %s, want required", withGST.Status)
	}
	without := find(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), "gst-export-invoice")
	if without.Status != Recommended {
		t.Errorf("with no GSTIN the endorsement is %s, want recommended — the tool does not know whether they are registered", without.Status)
	}
}

func TestThePhilippinesGetsItsOwnList(t *testing.T) {
	s := SampleShipment()
	s.Market = Philippines
	s.Origin.Country = "Philippines"
	reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})

	for _, code := range []string{"bir-registration", "cprs", "export-declaration"} {
		if req := find(t, reqs, code); req.Status != Required {
			t.Errorf("%s is %s in the Philippines, want required", code, req.Status)
		}
	}
	declaration := find(t, reqs, "export-declaration")
	if !strings.Contains(declaration.Basis, "Republic Act No. 10863") {
		t.Errorf("the export declaration's basis does not name the CMTA: %q", declaration.Basis)
	}
	// No Indian rule leaks in.
	for _, code := range []string{"iec", "shipping-bill", "lut", "eway-bill", "ebrc"} {
		absent(t, reqs, code)
	}
}

func TestPhilippineAttributesRaisePhilippineAuthorities(t *testing.T) {
	cases := []struct {
		set  func(*Attributes)
		code string
	}{
		{func(a *Attributes) { a.PlantMaterial = true }, "phyto-ph"},
		{func(a *Attributes) { a.Wood = true }, "denr-forest"},
		{func(a *Attributes) { a.PhilippineFibre = true }, "philfida"},
		{func(a *Attributes) { a.EcozoneLocator = true }, "peza"},
	}
	for _, c := range cases {
		s := SampleShipment()
		s.Market = Philippines
		s.Attributes = Attributes{}
		absent(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), c.code)
		c.set(&s.Attributes)
		find(t, Requirements(s, Registrations{}, DefaultParams(), Date{}), c.code)
	}
}

func TestEveryUncertainFigureCarriesTheCheckRulesLabel(t *testing.T) {
	// The catalogue's logged defect was a tool that hardcoded a realisation
	// period which later changed. Anything in this tool that rests on a fee, a
	// validity or a period says so, in the same words everywhere.
	mustLabel := map[string]bool{
		"iec-update": true, "lut": true, "eway-bill": true, "scheme-claim": true,
		"ebrc": true, "cprs": true, "denr-forest": true, "philfida": true,
		"peza": true, "proceeds-ph": true, "wood-export-policy": true,
		"handloom-mark": true, "postal-bill-of-export": true, "courier-shipping-bill": true,
		"dti-business-name": true,
	}
	seen := map[string]bool{}
	for _, market := range AllMarkets() {
		for _, mode := range AllModes() {
			s := SampleShipment()
			s.Market = market
			s.Mode = mode
			s.Attributes = Attributes{Wood: true, PhilippineFibre: true, EcozoneLocator: true,
				Handloom: true, Antique: true, WoodPackaging: true, PlantMaterial: true, Dangerous: true, CITESListed: true}
			for _, req := range Requirements(s, Registrations{UnderLUT: true}, DefaultParams(), Date{}) {
				if mustLabel[req.Code] {
					seen[req.Code] = true
					if !strings.Contains(req.Basis, CheckRules) {
						t.Errorf("%s rests on a figure the tool cannot state, and its basis does not say %q: %s", req.Code, CheckRules, req.Basis)
					}
				}
			}
		}
	}
	for code := range mustLabel {
		if !seen[code] {
			t.Errorf("%s was never raised by any combination, so the label was never checked", code)
		}
	}
}

func TestEveryRequirementSaysWhoIssuesItAndWhy(t *testing.T) {
	for _, market := range AllMarkets() {
		for _, mode := range AllModes() {
			for _, payment := range AllPayments() {
				s := SampleShipment()
				s.Market, s.Mode, s.PaymentTerm = market, mode, payment
				s.Attributes = Attributes{Wood: true, CITESListed: true, Sample: true, Antique: true}
				for _, req := range Requirements(s, Registrations{}, DefaultParams(), Date{}) {
					if strings.TrimSpace(req.Name) == "" {
						t.Errorf("%s has no name", req.Code)
					}
					if strings.TrimSpace(req.Issuer) == "" {
						t.Errorf("%s does not say who issues it", req.Code)
					}
					if strings.TrimSpace(req.Why) == "" {
						t.Errorf("%s does not say why it is on the list", req.Code)
					}
					if strings.TrimSpace(req.Basis) == "" {
						t.Errorf("%s does not say what the requirement rests on", req.Code)
					}
				}
			}
		}
	}
}

func TestStartByDatesWorkBackFromTheShipmentDate(t *testing.T) {
	s := SampleShipment() // ships 12 December 2026
	reqs := Requirements(s, Registrations{}, DefaultParams(), MustDate("2026-11-18"))
	iec := find(t, reqs, "iec")
	if iec.LeadDays != 30 {
		t.Fatalf("the IEC lead is %d days", iec.LeadDays)
	}
	if iec.StartBy.String() != "2026-11-12" {
		t.Errorf("an IEC with a thirty-day lead on a 12 December shipment starts by %s, want 2026-11-12", iec.StartBy)
	}
	if !iec.Late {
		t.Error("on 18 November, a start-by of 12 November has gone — it should be marked late")
	}
	// Ticking it as in hand stops it nagging.
	s.SetHeld("iec", true)
	if find(t, Requirements(s, Registrations{}, DefaultParams(), MustDate("2026-11-18")), "iec").Late {
		t.Error("a requirement in hand is not late")
	}
}

func TestStartByIsBlankWhenNoShipmentDateIsSet(t *testing.T) {
	s := SampleShipment()
	s.ShipBy = Date{}
	for _, req := range Requirements(s, Registrations{}, DefaultParams(), Today()) {
		if !req.StartBy.Zero() || req.Late {
			t.Fatalf("%s has a start date with no shipment date set", req.Code)
		}
	}
}

func TestTheBuyersOwnDocumentsGoOnTheList(t *testing.T) {
	s := SampleShipment()
	s.BuyerRequires = []string{"Certificate of inspection by the buyer's nominated agency", "Beneficiary's certificate"}
	reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})
	// "Certificate of inspection" matches the inspection rule already on the
	// list, so it does not produce a second row; the beneficiary's
	// certificate is unknown to the tool and goes on in the buyer's words.
	found := false
	for _, req := range reqs {
		if req.Name == "Beneficiary's certificate" {
			found = true
			if req.Status != Conditional {
				t.Errorf("a buyer's document is %s, want conditional", req.Status)
			}
		}
	}
	if !found {
		t.Errorf("the buyer's own document is not on the list: %v", codes(reqs))
	}
	if find(t, reqs, "inspection").Status != Conditional {
		t.Error("asking for an inspection should make the inspection certificate conditional, not recommended")
	}
}

func TestTheListIsOrderedByStageThenUrgency(t *testing.T) {
	s := SampleShipment()
	s.Attributes.CITESListed = true
	reqs := Requirements(s, Registrations{}, DefaultParams(), Date{})
	lastStage, lastRank := -1, -1
	for _, req := range reqs {
		stage := stageOrder(req.Stage)
		if stage < lastStage {
			t.Fatalf("%s is in stage %s, out of order", req.Code, req.Stage)
		}
		if stage > lastStage {
			lastStage, lastRank = stage, -1
		}
		if req.Status.Rank() < lastRank {
			t.Fatalf("%s is %s, after a softer requirement in the same stage", req.Code, req.Status)
		}
		lastRank = req.Status.Rank()
	}
}

func TestSummariseCountsWhatIsOutstanding(t *testing.T) {
	s := SampleShipment()
	reqs := Requirements(s, Registrations{}, DefaultParams(), MustDate("2026-11-18"))
	before := Summarise(reqs)
	if before.Required == 0 || before.Outstanding == 0 {
		t.Fatalf("nothing is outstanding on a fresh shipment: %+v", before)
	}
	if before.NextStart.Zero() || before.NextName == "" {
		t.Error("the summary does not say what has to be started first")
	}

	for _, req := range reqs {
		s.SetHeld(req.Code, true)
	}
	after := Summarise(Requirements(s, Registrations{}, DefaultParams(), MustDate("2026-11-18")))
	if after.Outstanding != 0 || after.Late != 0 {
		t.Errorf("with everything ticked, %d are outstanding and %d late", after.Outstanding, after.Late)
	}
	if after.Held == 0 {
		t.Error("nothing counted as held")
	}
}

func TestParamsNormaliseRepairsNonsense(t *testing.T) {
	p := Params{RealisationMonths: -4, PresentationDays: 9999, IECUpdateFromMonth: 0, IECUpdateToMonth: 99}
	p.Normalise()
	if p.RealisationMonths != DefaultRealisationMonths {
		t.Errorf("a negative realisation period normalised to %d", p.RealisationMonths)
	}
	if p.PresentationDays != DefaultPresentationDays {
		t.Errorf("an absurd presentation period normalised to %d", p.PresentationDays)
	}
	if p.IECUpdateFromMonth != DefaultIECFromMonth || p.IECUpdateToMonth != DefaultIECToMonth {
		t.Errorf("the IEC window normalised to %d–%d", p.IECUpdateFromMonth, p.IECUpdateToMonth)
	}
	if p.Lead("iec") != 30 {
		t.Errorf("the IEC lead filled in as %d", p.Lead("iec"))
	}
	if p.Lead("something-unknown") != 7 {
		t.Errorf("an unknown code's lead is %d, want the fallback of 7", p.Lead("something-unknown"))
	}
	// A lead the user set is kept; one they broke goes back to the default.
	p.LeadDays["coo"] = 3
	p.LeadDays["cites"] = -1
	p.Normalise()
	if p.Lead("coo") != 3 {
		t.Errorf("a lead the user set was overwritten: %d", p.Lead("coo"))
	}
	if p.Lead("cites") != defaultLeadDays["cites"] {
		t.Errorf("a broken lead was not repaired: %d", p.Lead("cites"))
	}
}
