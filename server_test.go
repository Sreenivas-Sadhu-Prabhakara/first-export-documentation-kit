package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/first-export-documentation-kit/internal/exportkit"
)

func testServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, os.DirFS(dir)), store
}

func call(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestStateIsUsableOnAnEmptyKit(t *testing.T) {
	s, _ := testServer(t)
	rec := call(t, s, "GET", "/api/state", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state returned %d: %s", rec.Code, rec.Body)
	}
	out := decode[stateResponse](t, rec)
	if len(out.Shipments) != 0 {
		t.Errorf("an empty kit reports %d shipments", len(out.Shipments))
	}
	if len(out.Markets) != 2 || len(out.Modes) != 4 || len(out.Incoterms) < 10 || len(out.Currencies) < 10 {
		t.Errorf("the pickers are incomplete: %+v", out)
	}
	if out.CheckRules != exportkit.CheckRules {
		t.Errorf("the check-rules label is %q", out.CheckRules)
	}
	if out.Params.RealisationMonths != exportkit.DefaultRealisationMonths {
		t.Errorf("the default realisation period came through as %d", out.Params.RealisationMonths)
	}
	if out.DataFile == "" {
		t.Error("the state does not say where the data file is")
	}
}

func TestSecurityHeadersAreSetOnEveryResponse(t *testing.T) {
	s, _ := testServer(t)
	rec := call(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestTheWholeRoundTrip(t *testing.T) {
	s, store := testServer(t)

	// Load the worked example.
	rec := call(t, s, "POST", "/api/sample", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/sample returned %d: %s", rec.Code, rec.Body)
	}
	saved := decode[exportkit.Shipment](t, rec)
	if saved.Ref != "EXAMPLE-001" {
		t.Fatalf("the sample saved as %q", saved.Ref)
	}

	// It is on the board with its figures worked out.
	state := decode[stateResponse](t, call(t, s, "GET", "/api/state?asOf=2026-11-18", nil))
	if len(state.Shipments) != 1 {
		t.Fatalf("the board shows %d shipments", len(state.Shipments))
	}
	row := state.Shipments[0]
	if row.Total != "EUR 12,420.00" {
		t.Errorf("the board shows a total of %q", row.Total)
	}
	if row.Problems != 0 {
		t.Errorf("the worked example shows %d problems", row.Problems)
	}
	if row.Summary.Required == 0 {
		t.Error("the board shows no required documents")
	}

	// The document list and the drafts come back for it.
	docs := decode[documentsResponse](t, call(t, s, "GET", "/api/documents?ref=EXAMPLE-001&asOf=2026-11-18", nil))
	if len(docs.Requires) == 0 {
		t.Fatal("no requirements came back")
	}
	if docs.Blocking {
		t.Error("the worked example is reported as blocking")
	}
	drafts := decode[draftsResponse](t, call(t, s, "GET", "/api/drafts?ref=EXAMPLE-001&asOf=2026-11-18", nil))
	if len(drafts.Drafts) != 4 {
		t.Fatalf("%d drafts came back", len(drafts.Drafts))
	}

	// Ticking a document as in hand sticks, and the file on disk changes.
	rec = call(t, s, "PUT", "/api/held", heldRequest{Ref: "EXAMPLE-001", Code: "iec", Held: true})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/held returned %d: %s", rec.Code, rec.Body)
	}
	docs = decode[documentsResponse](t, call(t, s, "GET", "/api/documents?ref=EXAMPLE-001&asOf=2026-11-18", nil))
	for _, req := range docs.Requires {
		if req.Code == "iec" && !req.Held {
			t.Error("the tick did not stick")
		}
	}
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
	if !strings.Contains(string(raw), `"iec"`) {
		t.Error("the tick is not in the data file")
	}

	// And deleting it empties the kit.
	if rec = call(t, s, "DELETE", "/api/shipment?ref=EXAMPLE-001", nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE returned %d: %s", rec.Code, rec.Body)
	}
	state = decode[stateResponse](t, call(t, s, "GET", "/api/state", nil))
	if len(state.Shipments) != 0 {
		t.Errorf("%d shipments remain after a delete", len(state.Shipments))
	}
}

func TestTheSampleNeverOverwritesRealRegistrationNumbers(t *testing.T) {
	s, _ := testServer(t)
	mine := exportkit.Registrations{IEC: "ZZZZZ9999Z", BankName: "My own bank"}
	if rec := call(t, s, "PUT", "/api/settings", settingsRequest{Registrations: &mine}); rec.Code != http.StatusOK {
		t.Fatalf("saving settings returned %d: %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, "POST", "/api/sample", nil); rec.Code != http.StatusOK {
		t.Fatalf("loading the sample returned %d: %s", rec.Code, rec.Body)
	}
	state := decode[stateResponse](t, call(t, s, "GET", "/api/state", nil))
	if state.Regs.IEC != "ZZZZZ9999Z" {
		t.Errorf("the sample overwrote a real IEC with %q", state.Regs.IEC)
	}
}

func TestMissingOrUnknownShipmentsAreNotFoundNotPanics(t *testing.T) {
	s, _ := testServer(t)
	for _, target := range []string{
		"/api/shipment?ref=nope",
		"/api/documents?ref=nope",
		"/api/drafts?ref=nope",
		"/api/documents.csv?ref=nope",
		"/api/packing.csv?ref=nope",
		"/api/draft.txt?ref=nope&code=commercial-invoice",
	} {
		if rec := call(t, s, "GET", target, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", target, rec.Code)
		}
	}
	if rec := call(t, s, "DELETE", "/api/shipment?ref=nope", nil); rec.Code != http.StatusNotFound {
		t.Errorf("deleting a shipment that does not exist returned %d", rec.Code)
	}
}

func TestAMissingReferenceIsABadRequest(t *testing.T) {
	s, _ := testServer(t)
	for _, target := range []string{"/api/documents", "/api/drafts", "/api/documents.csv"} {
		if rec := call(t, s, "GET", target, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s with no reference returned %d, want 400", target, rec.Code)
		}
	}
}

func TestABadDateIsRefusedWithAReadableMessage(t *testing.T) {
	s, _ := testServer(t)
	rec := call(t, s, "GET", "/api/state?asOf=2026-02-30", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an impossible date returned %d", rec.Code)
	}
	out := decode[map[string]string](t, rec)
	if !strings.Contains(out["error"], "not a date") {
		t.Errorf("the error reads %q", out["error"])
	}
}

func TestASaveWithoutAReferenceIsRefused(t *testing.T) {
	s, _ := testServer(t)
	shipment := exportkit.NewShipment(exportkit.India)
	rec := call(t, s, "PUT", "/api/shipment", shipment)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a shipment with no reference returned %d: %s", rec.Code, rec.Body)
	}
	out := decode[map[string]string](t, rec)
	if !strings.Contains(out["error"], "reference") {
		t.Errorf("the error reads %q", out["error"])
	}
}

func TestUnknownFieldsInABodyAreRefusedRatherThanIgnored(t *testing.T) {
	// A typo in a field name that is silently dropped is how a tool quietly
	// stops saving something.
	s, _ := testServer(t)
	req := httptest.NewRequest("PUT", "/api/held", strings.NewReader(`{"ref":"x","kode":"iec"}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown field returned %d, want 400", rec.Code)
	}
}

func TestAnOversizedBodyIsRefused(t *testing.T) {
	s, _ := testServer(t)
	huge := strings.Repeat("a", maxBodyBytes+1024)
	req := httptest.NewRequest("PUT", "/api/shipment", strings.NewReader(`{"ref":"`+huge+`"}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Error("an oversized body was accepted")
	}
}

func TestTheCSVsComeBackAsFiles(t *testing.T) {
	s, _ := testServer(t)
	call(t, s, "POST", "/api/sample", nil)

	rec := call(t, s, "GET", "/api/documents.csv?ref=EXAMPLE-001&asOf=2026-11-18", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("the document CSV returned %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "documents-needed.csv") {
		t.Errorf("the document CSV is not offered as a download: %q", rec.Header().Get("Content-Disposition"))
	}
	if !strings.Contains(rec.Body.String(), "Importer-Exporter Code") {
		t.Error("the document CSV is missing the IEC row")
	}

	rec = call(t, s, "GET", "/api/packing.csv?ref=EXAMPLE-001", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("the packing CSV returned %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "378.000") {
		t.Error("the packing CSV is missing the net weight")
	}
}

func TestADraftComesBackAsPlainText(t *testing.T) {
	s, _ := testServer(t)
	call(t, s, "POST", "/api/sample", nil)
	rec := call(t, s, "GET", "/api/draft.txt?ref=EXAMPLE-001&code=packing-list&asOf=2026-11-18", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("the draft text returned %d: %s", rec.Code, rec.Body)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("the draft text came back as %q", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "PACKING LIST") {
		t.Error("the draft text is not the packing list")
	}
	if rec = call(t, s, "GET", "/api/draft.txt?ref=EXAMPLE-001&code=nonsense", nil); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown draft returned %d", rec.Code)
	}
}

func TestSettingsSaveAndComeBackInTheState(t *testing.T) {
	s, _ := testServer(t)
	exporter := exportkit.Party{Name: "A Craft Cooperative", City: "Pedana", Country: "India"}
	params := exportkit.DefaultParams()
	params.RealisationMonths = 15
	params.LUTValidTo = exportkit.MustDate("2027-03-31")

	rec := call(t, s, "PUT", "/api/settings", settingsRequest{Exporter: &exporter, Params: &params})
	if rec.Code != http.StatusOK {
		t.Fatalf("saving settings returned %d: %s", rec.Code, rec.Body)
	}
	out := decode[stateResponse](t, rec)
	if out.Exporter.Name != "A Craft Cooperative" {
		t.Errorf("the exporter came back as %q", out.Exporter.Name)
	}
	if out.Params.RealisationMonths != 15 {
		t.Errorf("the realisation period came back as %d", out.Params.RealisationMonths)
	}
	if out.Params.LUTValidTo.String() != "2027-03-31" {
		t.Errorf("the LUT date came back as %q", out.Params.LUTValidTo)
	}
}

func TestBrokenSettingsAreRepairedRatherThanStored(t *testing.T) {
	s, _ := testServer(t)
	params := exportkit.Params{RealisationMonths: -5, PresentationDays: 99999}
	rec := call(t, s, "PUT", "/api/settings", settingsRequest{Params: &params})
	if rec.Code != http.StatusOK {
		t.Fatalf("saving settings returned %d: %s", rec.Code, rec.Body)
	}
	out := decode[stateResponse](t, rec)
	if out.Params.RealisationMonths != exportkit.DefaultRealisationMonths {
		t.Errorf("a negative realisation period was stored as %d", out.Params.RealisationMonths)
	}
	if out.Params.PresentationDays != exportkit.DefaultPresentationDays {
		t.Errorf("an absurd presentation period was stored as %d", out.Params.PresentationDays)
	}
}

func TestTheInterfaceIsServedFromTheBinary(t *testing.T) {
	// The real server serves the embedded web directory; here we only check
	// that the route exists and does not fall through to the API.
	store, err := OpenStore(filepath.Join(t.TempDir(), "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fsSubWeb()
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, ui)
	rec := call(t, s, "GET", "/", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / returned %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<title>") {
		t.Error("the page served from the binary has no title")
	}
	// The embedded interface must not fetch anything from anywhere. Plain-text
	// addresses are allowed and are there to be copied out by hand; a src, an
	// href or a url() pointing off the machine is not.
	body := rec.Body.String()
	for _, forbidden := range []string{`src="http`, `href="http`, `url(http`, `@import`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("the interface loads something from outside the binary: %q", forbidden)
		}
	}
	if !strings.Contains(body, "Content-Security-Policy") {
		t.Error("the interface has no content security policy")
	}
}
