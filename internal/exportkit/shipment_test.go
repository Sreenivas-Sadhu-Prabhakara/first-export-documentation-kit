package exportkit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSampleTotalsAreExact(t *testing.T) {
	s := SampleShipment()
	// 600 bed covers at EUR 14.50 plus 1200 cushion covers at EUR 3.10.
	if got := s.GoodsValue(); got != 1_242_000 {
		t.Errorf("goods value = %d minor units, want 1242000 (EUR 12,420.00)", got)
	}
	// FOB: no freight or insurance is the seller's, so the invoice total is
	// the goods and the FOB value is the same figure.
	if got := s.InvoiceTotal(); got != 1_242_000 {
		t.Errorf("invoice total = %d, want 1242000", got)
	}
	if got := s.FOBValue(); got != 1_242_000 {
		t.Errorf("FOB value = %d, want 1242000", got)
	}
	if got := s.HomeFOBValue(); got != 114_264_000 {
		t.Errorf("rupee FOB value = %d paise, want 114264000", got)
	}
	if got := s.TotalCartons(); got != 30 {
		t.Errorf("cartons = %d, want 30", got)
	}
	if got := s.TotalNetGrams(); got != 378_000 {
		t.Errorf("net weight = %d g, want 378000", got)
	}
	if got := s.TotalGrossGrams(); got != 415_000 {
		t.Errorf("gross weight = %d g, want 415000", got)
	}
	if got := s.PackedQty(1); got != 600_000 {
		t.Errorf("line 1 packed = %d, want 600000", got)
	}
	if got := s.PackedQty(2); got != 1_200_000 {
		t.Errorf("line 2 packed = %d, want 1200000", got)
	}
}

func TestIncotermDecidesWhatIsInTheInvoiceValue(t *testing.T) {
	base := SampleShipment()
	base.Charges = Charges{Freight: 85_000, Insurance: 12_000}

	cases := []struct {
		term         string
		wantInvoice  int64
		wantFOB      int64
		sellerFreigt bool
		sellerIns    bool
	}{
		// Under FOB neither charge is the seller's, so neither belongs in the
		// invoice value — entering them is a problem the checks report, and
		// the value stays the goods.
		{"FOB", 1_242_000, 1_242_000, false, false},
		{"EXW", 1_242_000, 1_242_000, false, false},
		// Under CFR the freight is the seller's and goes in; the FOB value is
		// the invoice less that freight, which is the figure the declaration
		// wants.
		{"CFR", 1_327_000, 1_242_000, true, false},
		// Under CIF both go in.
		{"CIF", 1_339_000, 1_242_000, true, true},
		{"CIP", 1_339_000, 1_242_000, true, true},
		{"CPT", 1_327_000, 1_242_000, true, false},
		{"DDP", 1_327_000, 1_242_000, true, false},
	}
	for _, c := range cases {
		s := base
		s.IncotermCode = c.term
		if got := s.InvoiceTotal(); got != c.wantInvoice {
			t.Errorf("%s invoice total = %d, want %d", c.term, got, c.wantInvoice)
		}
		if got := s.FOBValue(); got != c.wantFOB {
			t.Errorf("%s FOB value = %d, want %d", c.term, got, c.wantFOB)
		}
		if got := s.Term().SellerPaysFreight(); got != c.sellerFreigt {
			t.Errorf("%s: seller pays freight = %v, want %v", c.term, got, c.sellerFreigt)
		}
		if got := s.Term().SellerInsures(); got != c.sellerIns {
			t.Errorf("%s: seller insures = %v, want %v", c.term, got, c.sellerIns)
		}
	}
}

func TestInvoiceTotalTakesTheDiscountAndTheOtherCharge(t *testing.T) {
	s := SampleShipment()
	s.Charges = Charges{Discount: 42_000, Other: 5_000, OtherWhat: "export packing"}
	if got := s.InvoiceTotal(); got != 1_242_000-42_000+5_000 {
		t.Errorf("invoice total with a discount and a charge = %d", got)
	}
}

func TestUnknownCodesFallBackRatherThanPanic(t *testing.T) {
	s := Shipment{IncotermCode: "ZZZ", Currency: "ZZZ", Market: "ZZ"}
	if s.Term().Code != "FOB" {
		t.Errorf("an unknown Incoterm fell back to %q", s.Term().Code)
	}
	if s.Cur().Code != "USD" {
		t.Errorf("an unknown currency fell back to %q", s.Cur().Code)
	}
	s.Normalise()
	if s.Market != India {
		t.Errorf("an unknown market normalised to %q", s.Market)
	}
	if s.Home().Code != "INR" {
		t.Errorf("the home currency of India is %q", s.Home().Code)
	}
	ph := Shipment{Market: Philippines}
	if ph.Home().Code != "PHP" {
		t.Errorf("the home currency of the Philippines is %q", ph.Home().Code)
	}
}

func TestNormaliseRenumbersAndStripsHSPunctuation(t *testing.T) {
	s := Shipment{
		Ref: "  R-1  ",
		Lines: []Line{
			{No: 9, Description: " cushion ", HSCode: "6304.92.90", Unit: " pcs ", Quantity: -5, UnitPrice: -1},
			{No: 9, Description: "bed cover", HSCode: "6304 19 20"},
		},
		Packages: []Package{
			{FromCarton: 21, ToCarton: 30, LineNo: 2},
			{FromCarton: 1, ToCarton: 20, LineNo: 1},
			{FromCarton: 5, ToCarton: 2, LineNo: 1},
		},
	}
	s.Normalise()
	if s.Ref != "R-1" {
		t.Errorf("the reference was not trimmed: %q", s.Ref)
	}
	if s.Lines[0].No != 1 || s.Lines[1].No != 2 {
		t.Errorf("lines were not renumbered: %d, %d", s.Lines[0].No, s.Lines[1].No)
	}
	if s.Lines[0].HSCode != "63049290" || s.Lines[1].HSCode != "63041920" {
		t.Errorf("HS punctuation survived: %q, %q", s.Lines[0].HSCode, s.Lines[1].HSCode)
	}
	if s.Lines[0].Description != "cushion" || s.Lines[0].Unit != "PCS" {
		t.Errorf("a line was not tidied: %+v", s.Lines[0])
	}
	if s.Lines[0].Quantity != 0 || s.Lines[0].UnitPrice != 0 {
		t.Error("a negative quantity or price survived normalisation")
	}
	if s.Packages[0].FromCarton != 1 {
		t.Errorf("carton runs were not sorted: %+v", s.Packages)
	}
	// A run whose end is before its start is repaired to a single carton,
	// rather than silently counting as a negative number of cartons.
	for _, pkg := range s.Packages {
		if pkg.Count() < 0 {
			t.Errorf("a run counts %d cartons", pkg.Count())
		}
	}
}

func TestValidateRefusesOnlyWhatCannotBeSaved(t *testing.T) {
	s := NewShipment(India)
	if err := s.Validate(); err == nil {
		t.Fatal("a shipment with no reference was accepted")
	}
	s.Ref = "R-1"
	if err := s.Validate(); err != nil {
		t.Fatalf("an empty but referenced shipment should save so it can be worked on: %v", err)
	}
	s.Lines = []Line{{No: 1, Quantity: MaxQty + 1}}
	if err := s.Validate(); err == nil {
		t.Fatal("an absurd quantity was accepted")
	}
}

func TestHeldTicksAreKeptSortedAndUnique(t *testing.T) {
	s := NewShipment(India)
	s.SetHeld("iec", true)
	s.SetHeld("ad-code", true)
	s.SetHeld("iec", true)
	if len(s.Held) != 2 {
		t.Fatalf("ticking twice produced %v", s.Held)
	}
	if s.Held[0] != "ad-code" {
		t.Errorf("ticks are not sorted: %v", s.Held)
	}
	if !s.Holds("iec") {
		t.Error("Holds does not see a tick it just set")
	}
	s.SetHeld("iec", false)
	if s.Holds("iec") {
		t.Error("unticking did not work")
	}
}

func TestRegistrationsAreNeverMarshalledIntoTheShipment(t *testing.T) {
	// The registrations hang off the kit, not off each shipment, so a data
	// file cannot end up with five copies of an IEC that drift apart.
	s := SampleShipment().WithRegistrations(Registrations{IEC: "AAAAA0000A"})
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "AAAAA0000A") {
		t.Error("the registrations were marshalled into the shipment")
	}
}

func TestConsigneeFallsBackToTheBuyer(t *testing.T) {
	s := SampleShipment()
	if s.ConsigneeOrBuyer().Name != s.Buyer.Name {
		t.Error("with no consignee given, the buyer is the consignee")
	}
	s.Consignee = Party{Name: "Warehouse GmbH", Address: "Dock 4"}
	if s.ConsigneeOrBuyer().Name != "Warehouse GmbH" {
		t.Error("a given consignee was ignored")
	}
}

func TestDestinationFallsBackToTheBuyersCountry(t *testing.T) {
	s := SampleShipment()
	s.DestinationCountry = ""
	if s.Destination() != "Germany" {
		t.Errorf("destination fell back to %q", s.Destination())
	}
	s.DestinationCountry = "Netherlands"
	if s.Destination() != "Netherlands" {
		t.Errorf("an explicit destination was ignored: %q", s.Destination())
	}
}

func TestPackageArithmetic(t *testing.T) {
	p := Package{FromCarton: 1, ToCarton: 20, QtyEach: 30_000, NetGrams: 13_500, GrossGrams: 14_800,
		LengthMM: 600, WidthMM: 400, HeightMM: 400}
	if p.Count() != 20 {
		t.Errorf("cartons 1 to 20 is %d cartons", p.Count())
	}
	if p.TotalQty() != 600_000 {
		t.Errorf("20 cartons of 30 is %s", FormatDecimal(p.TotalQty(), QtyPlaces, false))
	}
	if p.TotalNetGrams() != 270_000 || p.TotalGrossGrams() != 296_000 {
		t.Errorf("run weights: net %d, gross %d", p.TotalNetGrams(), p.TotalGrossGrams())
	}
	// 60 × 40 × 40 cm is 0.096 cubic metres a carton, 1.920 over twenty.
	if got := cbm(p.TotalVolumeCubicMM()); got != "1.920" {
		t.Errorf("the run's volume came out as %s CBM, want 1.920", got)
	}
	if got := p.Label(); got != "1–20" {
		t.Errorf("the carton label reads %q", got)
	}
	if got := (Package{FromCarton: 7, ToCarton: 7}).Label(); got != "7" {
		t.Errorf("a single carton labels as %q", got)
	}
}

func TestParsersRefuseNonsense(t *testing.T) {
	if _, err := ParseMarket("US"); err == nil {
		t.Error("ParseMarket accepted a market the tool does not cover")
	}
	if m, err := ParseMarket(" ph "); err != nil || m != Philippines {
		t.Errorf("ParseMarket(\" ph \") = %v, %v", m, err)
	}
	if _, err := ParseMode("train"); err == nil {
		t.Error("ParseMode accepted a mode the tool does not cover")
	}
	if _, err := ParsePayment("cash"); err == nil {
		t.Error("ParsePayment accepted a term the tool does not cover")
	}
	if p, err := ParsePayment("LC"); err != nil || p != CreditLC {
		t.Errorf("ParsePayment(\"LC\") = %v, %v", p, err)
	}
}

func TestBankExaminesTheDocumentsOnlyUnderACreditOrACollection(t *testing.T) {
	for term, want := range map[Payment]bool{
		CreditLC: true, DocsAgainstPay: true, DocsAgainstAcc: true,
		AdvancePayment: false, OpenAccount: false,
	} {
		if got := term.BankExamines(); got != want {
			t.Errorf("%s: bank examines = %v, want %v", term, got, want)
		}
	}
}
