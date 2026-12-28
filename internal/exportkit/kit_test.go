package exportkit

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func loadedKit() *Kit {
	k := New()
	k.Exporter, k.Registrations = SampleExporter()
	k.Params = SampleParams()
	_, _ = k.Put(SampleShipment())
	return k
}

func TestPutIsSaveOrEditOnTheReference(t *testing.T) {
	k := loadedKit()
	if len(k.Shipments) != 1 {
		t.Fatalf("the kit holds %d shipments", len(k.Shipments))
	}

	edited := SampleShipment()
	edited.InvoiceNo = "KC/EXP/002"
	if _, err := k.Put(edited); err != nil {
		t.Fatal(err)
	}
	if len(k.Shipments) != 1 {
		t.Fatalf("saving under the same reference added a shipment: %d", len(k.Shipments))
	}
	saved, ok := k.Find("EXAMPLE-001")
	if !ok || saved.InvoiceNo != "KC/EXP/002" {
		t.Errorf("the edit did not stick: %+v", saved)
	}

	// A different reference is a different shipment, and the reference match
	// ignores case because nobody types a reference the same way twice.
	second := SampleShipment()
	second.Ref = "EXAMPLE-002"
	if _, err := k.Put(second); err != nil {
		t.Fatal(err)
	}
	if len(k.Shipments) != 2 {
		t.Fatalf("a new reference did not add a shipment: %d", len(k.Shipments))
	}
	if _, ok := k.Find("example-001"); !ok {
		t.Error("the reference lookup is case-sensitive")
	}
}

func TestPutRefusesWhatCannotBeSaved(t *testing.T) {
	k := New()
	if _, err := k.Put(NewShipment(India)); err == nil {
		t.Error("a shipment with no reference was saved")
	}
}

func TestFindCarriesTheKitsRegistrations(t *testing.T) {
	k := loadedKit()
	s, ok := k.Find("EXAMPLE-001")
	if !ok {
		t.Fatal("the sample is missing")
	}
	if s.registrations().IEC != "AAAAA0000A" {
		t.Error("a shipment found in the kit does not carry the kit's registrations")
	}
}

func TestRemove(t *testing.T) {
	k := loadedKit()
	if !k.Remove("EXAMPLE-001") {
		t.Fatal("removing the sample reported nothing to remove")
	}
	if len(k.Shipments) != 0 {
		t.Errorf("%d shipments remain", len(k.Shipments))
	}
	if k.Remove("EXAMPLE-001") {
		t.Error("removing it twice reported a second removal")
	}
}

func TestKitAnswersByReferenceAndSaysSoWhenThereIsNone(t *testing.T) {
	k := loadedKit()
	if _, err := k.Requirements("nope", Today()); err == nil {
		t.Error("requirements were produced for a shipment that does not exist")
	}
	if _, err := k.Checks("nope", Today()); err == nil {
		t.Error("checks were produced for a shipment that does not exist")
	}
	if _, err := k.Drafts("nope", Today()); err == nil {
		t.Error("drafts were produced for a shipment that does not exist")
	}
	reqs, err := k.Requirements("EXAMPLE-001", MustDate("2026-11-18"))
	if err != nil || len(reqs) == 0 {
		t.Fatalf("no requirements for the sample: %v", err)
	}
	drafts, err := k.Drafts("EXAMPLE-001", MustDate("2026-11-18"))
	if err != nil || len(drafts) != 4 {
		t.Fatalf("the sample produced %d drafts: %v", len(drafts), err)
	}
}

func TestNormaliseSurvivesAHandEditedFile(t *testing.T) {
	raw := `{"exporter":{"name":"  Spaced  "},"params":{"realisationMonths":-1},
	 "shipments":[{"ref":"B","market":"ZZ","currency":"","lines":[{"no":7,"hsCode":"6304.19.20"}]},
	               {"ref":"A","invoiceDate":"2026-12-01"}]}`
	k := New()
	if err := json.Unmarshal([]byte(raw), k); err != nil {
		t.Fatal(err)
	}
	k.Normalise()
	if k.Exporter.Name != "Spaced" {
		t.Errorf("the exporter name was not trimmed: %q", k.Exporter.Name)
	}
	if k.Params.RealisationMonths != DefaultRealisationMonths {
		t.Errorf("a broken realisation period survived: %d", k.Params.RealisationMonths)
	}
	// Newest invoice first, so the one dated December sorts ahead of the one
	// with no date.
	if k.Shipments[0].Ref != "A" {
		t.Errorf("shipments sorted as %s then %s", k.Shipments[0].Ref, k.Shipments[1].Ref)
	}
	b, _ := k.Find("B")
	if b.Market != India || b.Currency != "USD" {
		t.Errorf("a broken shipment was not repaired: market %q, currency %q", b.Market, b.Currency)
	}
	if b.Lines[0].No != 1 || b.Lines[0].HSCode != "63041920" {
		t.Errorf("a line was not repaired: %+v", b.Lines[0])
	}
}

func TestKitRoundTripsThroughJSON(t *testing.T) {
	k := loadedKit()
	raw, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()
	before, _ := k.Find("EXAMPLE-001")
	after, ok := back.Find("EXAMPLE-001")
	if !ok {
		t.Fatal("the shipment did not survive the round trip")
	}
	if before.InvoiceTotal() != after.InvoiceTotal() || before.TotalNetGrams() != after.TotalNetGrams() {
		t.Error("the figures changed across a save and a load")
	}
	if back.Registrations.IEC != k.Registrations.IEC {
		t.Error("the registrations did not survive")
	}
	if !back.Params.LUTValidTo.Equal(k.Params.LUTValidTo) {
		t.Error("a parameter date did not survive")
	}
}

func TestRequirementsCSVCarriesTheBasisAndTheStatus(t *testing.T) {
	k := loadedKit()
	reqs, err := k.Requirements("EXAMPLE-001", MustDate("2026-11-18"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteRequirementsCSV(&buf, "EXAMPLE-001", reqs); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != len(reqs)+1 {
		t.Errorf("the CSV has %d lines for %d requirements", len(lines), len(reqs))
	}
	if !strings.HasPrefix(lines[0], "shipment,stage,status,statutory") {
		t.Errorf("the header reads %q", lines[0])
	}
	for _, want := range []string{"Importer-Exporter Code (IEC)", "Foreign Trade (Development and Regulation) Act, 1992", "EXAMPLE-001"} {
		if !strings.Contains(out, want) {
			t.Errorf("the CSV does not carry %q", want)
		}
	}
}

func TestPackingCSVTotalsTheRuns(t *testing.T) {
	s := SampleShipment()
	var buf bytes.Buffer
	if err := WritePackingCSV(&buf, s); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 4 { // header, two runs, totals
		t.Fatalf("the packing CSV has %d lines: %v", len(lines), lines)
	}
	totals := lines[3]
	// 20 cartons of 60×40×40 cm is 1.920 m³ and 10 of 60×40×35 cm is 0.840.
	for _, want := range []string{"TOTAL", "30", "378.000", "415.000", "2.760"} {
		if !strings.Contains(totals, want) {
			t.Errorf("the totals row does not carry %q: %s", want, totals)
		}
	}
	// A run names the line it is packed against, by description.
	if !strings.Contains(lines[1], "bed cover") {
		t.Errorf("the first run does not name its line: %s", lines[1])
	}
}

func TestDraftTextIsPlainAndComplete(t *testing.T) {
	k := loadedKit()
	drafts, err := k.Drafts("EXAMPLE-001", MustDate("2026-11-18"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteDraftText(&buf, drafts[0]); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"COMMERCIAL INVOICE", "Kalamkari Collective", "12,420.00", "Euros Twelve Thousand"} {
		if !strings.Contains(out, want) {
			t.Errorf("the plain text is missing %q", want)
		}
	}
	if strings.Contains(out, "DRAFT —") {
		t.Error("a clean shipment's text carries a DRAFT stamp")
	}
}

func TestDraftTextStampsAndListsTheProblems(t *testing.T) {
	exporter, regs := SampleExporter()
	s := SampleShipment()
	s.Packages = nil
	p := SampleParams()
	drafts := BuildDrafts(s, exporter, regs, p, Checks(s, regs, p, Today()))
	var buf bytes.Buffer
	if err := WriteDraftText(&buf, drafts[0]); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "DRAFT — the problems listed below are unresolved") {
		t.Error("the text is not stamped")
	}
	if !strings.Contains(out, "  ! ") {
		t.Error("the problems are not listed in the text")
	}
}

func TestAFileSavedBeforeThe2026SplitKeepsItsFigureForEarlierExports(t *testing.T) {
	// A data file from before 29 December 2026 has one realisationMonths and
	// none of the 2026 keys. Its figure is kept, for exports before 1 October
	// 2026; the 2026 periods arrive at the regulation's 9 and 12.
	raw := `{"params":{"realisationMonths":15},"shipments":[]}`
	k := New()
	if err := json.Unmarshal([]byte(raw), k); err != nil {
		t.Fatal(err)
	}
	k.Normalise()
	if k.Params.RealisationMonths != 15 {
		t.Errorf("the saved figure changed to %d", k.Params.RealisationMonths)
	}
	if k.Params.RealisationMonths2026 != 9 || k.Params.RealisationMonths2026INR != 12 {
		t.Errorf("the 2026 periods came up as %d and %d", k.Params.RealisationMonths2026, k.Params.RealisationMonths2026INR)
	}
}
