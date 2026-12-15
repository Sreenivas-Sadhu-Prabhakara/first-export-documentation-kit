package exportkit

import (
	"strings"
	"testing"
)

// hasCheck reports whether any finding of the given severity mentions a phrase.
func hasCheck(checks []Check, sev Severity, phrase string) bool {
	for _, c := range checks {
		if c.Severity == sev && strings.Contains(strings.ToLower(c.Where+" "+c.Message), strings.ToLower(phrase)) {
			return true
		}
	}
	return false
}

func sampleKit() (Shipment, Registrations, Params) {
	exporter, regs := SampleExporter()
	_ = exporter
	return SampleShipment(), regs, SampleParams()
}

func TestTheWorkedExampleHasNoProblems(t *testing.T) {
	s, regs, p := sampleKit()
	checks := Checks(s, regs, p, MustDate("2026-11-18"))
	for _, c := range checks {
		if c.Severity == Problem {
			t.Errorf("the worked example should balance, but: %s — %s", c.Where, c.Message)
		}
	}
	if Blocking(checks) {
		t.Error("the worked example blocks the drafts")
	}
}

func TestTheWorkedExampleWarnsAboutTheCreditExpiry(t *testing.T) {
	// Shipping on 12 December leaves until 2 January to present at twenty-one
	// days, and the credit expires on 31 December. That is a caution worth
	// having and it is exactly the trap a first-time exporter falls into.
	s, regs, p := sampleKit()
	checks := Checks(s, regs, p, MustDate("2026-11-18"))
	if !hasCheck(checks, Caution, "the credit expires on") {
		t.Errorf("the credit expiry squeeze was not reported: %v", checks)
	}
}

func TestPackedMustEqualInvoiced(t *testing.T) {
	s, regs, p := sampleKit()
	s.Packages[0].ToCarton = 19 // 570 pieces packed against 600 invoiced
	s.Normalise()
	checks := Checks(s, regs, p, Date{})
	if !hasCheck(checks, Problem, "the cartons hold") {
		t.Errorf("a short pack was not reported: %v", checks)
	}
	if !Blocking(checks) {
		t.Error("a short pack should stamp the drafts DRAFT")
	}
}

func TestNothingPackedAgainstALineIsItsOwnMessage(t *testing.T) {
	s, regs, p := sampleKit()
	s.Packages = s.Packages[:1] // line 2 is now unpacked
	checks := Checks(s, regs, p, Date{})
	if !hasCheck(checks, Problem, "nothing is packed against it") {
		t.Errorf("an unpacked line was not reported: %v", checks)
	}
}

func TestCartonNumbersMustNotOverlapAndGapsAreFlagged(t *testing.T) {
	s, regs, p := sampleKit()
	s.Packages[1].FromCarton = 15 // overlaps 1–20
	s.Packages[1].ToCarton = 24
	s.Normalise()
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "both number carton 15") {
		t.Error("an overlapping carton number was not reported")
	}

	gap, regs2, p2 := sampleKit()
	gap.Packages[1].FromCarton = 25
	gap.Packages[1].ToCarton = 34
	gap.Normalise()
	if !hasCheck(Checks(gap, regs2, p2, Date{}), Caution, "cartons 21 to 24 are not in any run") {
		t.Errorf("a gap in the numbering was not reported: %v", Checks(gap, regs2, p2, Date{}))
	}
}

func TestGrossBelowNetIsAProblem(t *testing.T) {
	s, regs, p := sampleKit()
	s.Packages[0].GrossGrams = 10_000 // below a net of 13.5 kg
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "gross weight is below the net") {
		t.Error("a gross weight below the net was not reported")
	}
}

func TestChargesAreCheckedAgainstTheDeliveryTerm(t *testing.T) {
	// Freight on an FOB invoice inflates the value declared for export. It is
	// the commonest error on a first invoice and it is a problem, not a note.
	s, regs, p := sampleKit()
	s.Charges.Freight = 85_000
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "under FOB the main carriage is the buyer's cost") {
		t.Error("freight under FOB was not reported")
	}

	// And the other way round: CFR with no freight entered.
	cfr, regs2, p2 := sampleKit()
	cfr.IncotermCode = "CFR"
	if !hasCheck(Checks(cfr, regs2, p2, Date{}), Problem, "no freight has been entered") {
		t.Error("CFR with no freight was not reported")
	}

	// Insurance is the seller's obligation only under CIF and CIP.
	cif, regs3, p3 := sampleKit()
	cif.IncotermCode = "CIF"
	cif.Charges.Freight = 85_000
	if !hasCheck(Checks(cif, regs3, p3, Date{}), Problem, "no insurance has been entered") {
		t.Error("CIF with no insurance was not reported")
	}
}

func TestASeaOnlyTermOnAnAirShipmentIsReported(t *testing.T) {
	s, regs, p := sampleKit()
	s.Mode = ByAir // the sample is FOB, a maritime-only term
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "written for sea and inland waterway") {
		t.Error("FOB on an air shipment was not reported")
	}
	// FCA is the any-mode equivalent and raises nothing.
	s.IncotermCode = "FCA"
	if hasCheck(Checks(s, regs, p, Date{}), Problem, "written for sea and inland waterway") {
		t.Error("FCA by air should be fine")
	}
}

func TestHSCodeLengthIsJudgedNotInvented(t *testing.T) {
	s, regs, p := sampleKit()
	s.Lines[0].HSCode = ""
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "no hs code") {
		t.Error("a missing HS code was not reported")
	}
	s.Lines[0].HSCode = "6304"
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "is 4 digits") {
		t.Error("a four-digit HS code was not reported")
	}
	s.Lines[0].HSCode = "630419"
	if !hasCheck(Checks(s, regs, p, Date{}), Caution, "six-digit international heading") {
		t.Error("a six-digit HS code should be a caution, not silence")
	}
	s.Lines[0].HSCode = "63041920"
	if hasCheck(Checks(s, regs, p, Date{}), Problem, "hs code") {
		t.Error("a full eight-digit code should raise nothing")
	}
}

func TestTheLUTValidityIsCheckedAgainstTheInvoiceDate(t *testing.T) {
	s, regs, p := sampleKit()
	regs.UnderLUT = true
	p.LUTValidTo = MustDate("2026-10-31") // the invoice is dated 18 November
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "letter of undertaking entered runs only to") {
		t.Error("an invoice outside the LUT validity was not reported")
	}

	// With no date entered the tool says it cannot check, rather than passing.
	p.LUTValidTo = Date{}
	checks := Checks(s, regs, p, Date{})
	if !hasCheck(checks, Caution, "no validity date has been entered") {
		t.Error("an unknown LUT validity was not reported")
	}
	if !hasCheck(checks, Caution, CheckRules) {
		t.Error("the LUT caution does not tell the user to check the current position")
	}
}

func TestTheGSTINShapeIsCheckedAgainstThePAN(t *testing.T) {
	s, regs, p := sampleKit()
	regs.GSTIN = "37BBBBB1111B1Z5" // characters 3–12 are not the PAN entered
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "are the pan, and they do not match") {
		t.Error("a GSTIN whose PAN segment does not match was not reported")
	}
	regs.GSTIN = "37AAAAA0000A1Z"
	if !hasCheck(Checks(s, regs, p, Date{}), Problem, "a gstin is fifteen") {
		t.Error("a short GSTIN was not reported")
	}
}

func TestAMissingIECIsAProblemAndADeactivatedOneToo(t *testing.T) {
	s, _, p := sampleKit()
	if !hasCheck(Checks(s, Registrations{}, p, Date{}), Problem, "no iec") {
		t.Error("a missing IEC was not reported")
	}
	_, regs := SampleExporter()
	p.IECUpdatedOn = MustDate("2025-05-14") // more than a year before the asOf below
	if !hasCheck(Checks(s, regs, p, MustDate("2026-11-18")), Problem, "more than a year ago") {
		t.Error("an IEC that has not been updated for over a year was not reported")
	}
}

func TestThePhilippinesChecksItsOwnRegistrations(t *testing.T) {
	s, _, p := sampleKit()
	s.Market = Philippines
	s.Origin.Country = "Philippines"
	checks := Checks(s, Registrations{}, p, Date{})
	if !hasCheck(checks, Problem, "no tin") {
		t.Error("a missing TIN was not reported")
	}
	if !hasCheck(checks, Problem, "client profile") {
		t.Error("a missing Bureau of Customs client profile was not reported")
	}
	// The Indian checks do not run on a Philippine shipment.
	if hasCheck(checks, Problem, "no iec") {
		t.Error("an Indian check leaked into a Philippine shipment")
	}
}

func TestCITESWithoutAPermitBlocksEverything(t *testing.T) {
	s, regs, p := sampleKit()
	s.Attributes.CITESListed = true
	checks := Checks(s, regs, p, Date{})
	if !hasCheck(checks, Problem, "cannot be fixed after the goods have left") {
		t.Error("a CITES-listed shipment with no permit in hand was not blocked")
	}
	s.SetHeld("cites", true)
	if hasCheck(Checks(s, regs, p, Date{}), Problem, "cannot be fixed after the goods have left") {
		t.Error("ticking the permit as in hand should clear it")
	}
}

func TestAPreferentialClaimNeedsAnAgreementAndACriterion(t *testing.T) {
	s, regs, p := sampleKit()
	s.Origin.Preferential = true
	checks := Checks(s, regs, p, Date{})
	if !hasCheck(checks, Problem, "no trade agreement named") {
		t.Error("a preferential claim with no agreement was not reported")
	}
	if !hasCheck(checks, Problem, "no origin criterion") {
		t.Error("a preferential claim with no criterion was not reported")
	}
	s.Origin.Agreement = "An agreement the buyer named"
	s.Origin.Criterion = "Wholly obtained"
	if hasCheck(Checks(s, regs, p, Date{}), Problem, "preferential certificate is being claimed") {
		t.Error("a complete preferential claim should raise nothing")
	}
}

func TestOriginAndDestinationMustDiffer(t *testing.T) {
	s, regs, p := sampleKit()
	s.DestinationCountry = "India"
	if !hasCheck(Checks(s, regs, p, Date{}), Caution, "read the same") {
		t.Error("origin equal to destination was not reported")
	}
}

func TestAnEmptyShipmentIsAllProblemsAndNoPanic(t *testing.T) {
	s := NewShipment(India)
	s.Ref = "R-1"
	checks := Checks(s, Registrations{}, DefaultParams(), Today())
	if !Blocking(checks) {
		t.Fatal("an empty shipment should block")
	}
	for _, phrase := range []string{"no invoice lines", "has no number", "has no date", "there is no buyer"} {
		if !hasCheck(checks, Problem, phrase) {
			t.Errorf("an empty shipment did not report %q", phrase)
		}
	}
}

func TestProblemsSortAheadOfCautions(t *testing.T) {
	s := NewShipment(India)
	s.Ref = "R-1"
	s.Lines = []Line{{No: 1, Description: "x", HSCode: "630419", Quantity: 1000, UnitPrice: 100}}
	checks := Checks(s, Registrations{}, DefaultParams(), Today())
	seenCaution := false
	for _, c := range checks {
		if c.Severity == Caution {
			seenCaution = true
		} else if seenCaution {
			t.Fatal("a problem appears after a caution")
		}
	}
}
