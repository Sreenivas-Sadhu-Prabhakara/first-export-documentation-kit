package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/first-export-documentation-kit/internal/exportkit"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: a shipment with four hundred lines is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's buyers and prices.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/shipment", s.handleGetShipment)
	s.mux.HandleFunc("GET /api/documents", s.handleDocuments)
	s.mux.HandleFunc("GET /api/drafts", s.handleDrafts)
	s.mux.HandleFunc("GET /api/documents.csv", s.handleDocumentsCSV)
	s.mux.HandleFunc("GET /api/packing.csv", s.handlePackingCSV)
	s.mux.HandleFunc("GET /api/draft.txt", s.handleDraftText)

	s.mux.HandleFunc("PUT /api/shipment", s.handlePutShipment)
	s.mux.HandleFunc("DELETE /api/shipment", s.handleDeleteShipment)
	s.mux.HandleFunc("PUT /api/held", s.handlePutHeld)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/sample", s.handleLoadSample)
}

// ---------- reads ----------

type stateResponse struct {
	Today      exportkit.Date          `json:"today"`
	DataFile   string                  `json:"dataFile"`
	Exporter   exportkit.Party         `json:"exporter"`
	Regs       exportkit.Registrations `json:"registrations"`
	Params     exportkit.Params        `json:"params"`
	Shipments  []shipmentSummary       `json:"shipments"`
	Markets    []labelled              `json:"markets"`
	Modes      []labelled              `json:"modes"`
	Payments   []labelled              `json:"payments"`
	Incoterms  []exportkit.Incoterm    `json:"incoterms"`
	Currencies []exportkit.Currency    `json:"currencies"`
	Stages     []labelled              `json:"stages"`
	CheckRules string                  `json:"checkRules"`
	Defaults   defaultsInfo            `json:"defaults"`
}

type labelled struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type shipmentSummary struct {
	Ref         string            `json:"ref"`
	Market      exportkit.Market  `json:"market"`
	Buyer       string            `json:"buyer"`
	InvoiceNo   string            `json:"invoiceNo"`
	InvoiceDate exportkit.Date    `json:"invoiceDate"`
	ShipBy      exportkit.Date    `json:"shipBy"`
	Total       string            `json:"total"`
	Summary     exportkit.Summary `json:"summary"`
	Problems    int               `json:"problems"`
}

type defaultsInfo struct {
	RealisationMonths        int `json:"realisationMonths"`
	RealisationMonths2026    int `json:"realisationMonths2026"`
	RealisationMonths2026INR int `json:"realisationMonths2026INR"`
	PresentationDays         int `json:"presentationDays"`
	QtyPlaces                int `json:"qtyPlaces"`
	RatePlaces               int `json:"ratePlaces"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{
		Today:      exportkit.Today(),
		DataFile:   s.store.Path(),
		Shipments:  []shipmentSummary{},
		Incoterms:  exportkit.Incoterms(),
		Currencies: exportkit.Currencies(),
		CheckRules: exportkit.CheckRules,
		Defaults: defaultsInfo{
			RealisationMonths:        exportkit.DefaultRealisationMonths,
			RealisationMonths2026:    exportkit.DefaultRealisationMonths2026,
			RealisationMonths2026INR: exportkit.DefaultRealisationMonths2026INR,
			PresentationDays:         exportkit.DefaultPresentationDays,
			QtyPlaces:                exportkit.QtyPlaces,
			RatePlaces:               exportkit.RatePlaces,
		},
	}
	for _, m := range exportkit.AllMarkets() {
		out.Markets = append(out.Markets, labelled{string(m), m.Label()})
	}
	for _, m := range exportkit.AllModes() {
		out.Modes = append(out.Modes, labelled{string(m), m.Label()})
	}
	for _, p := range exportkit.AllPayments() {
		out.Payments = append(out.Payments, labelled{string(p), p.Label()})
	}
	for _, stage := range exportkit.AllStages() {
		out.Stages = append(out.Stages, labelled{string(stage), stage.Label()})
	}

	s.store.Read(func(k *exportkit.Kit) {
		out.Exporter = k.Exporter
		out.Regs = k.Registrations
		out.Params = k.Params
		for _, shipment := range k.Shipments {
			reqs := exportkit.Requirements(shipment, k.Registrations, k.Params, asOf)
			checks := exportkit.Checks(shipment, k.Registrations, k.Params, asOf)
			problems := 0
			for _, c := range checks {
				if c.Severity == exportkit.Problem {
					problems++
				}
			}
			out.Shipments = append(out.Shipments, shipmentSummary{
				Ref:         shipment.Ref,
				Market:      shipment.Market,
				Buyer:       shipment.Buyer.Name,
				InvoiceNo:   shipment.InvoiceNo,
				InvoiceDate: shipment.InvoiceDate,
				ShipBy:      shipment.ShipBy,
				Total:       shipment.Cur().Amount(shipment.InvoiceTotal()),
				Summary:     exportkit.Summarise(reqs),
				Problems:    problems,
			})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetShipment(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	var out exportkit.Shipment
	found := false
	s.store.Read(func(k *exportkit.Kit) { out, found = k.Find(ref) })
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no shipment with the reference %q in this kit", ref))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type documentsResponse struct {
	Ref      string                  `json:"ref"`
	AsOf     exportkit.Date          `json:"asOf"`
	Requires []exportkit.Requirement `json:"requirements"`
	Summary  exportkit.Summary       `json:"summary"`
	Checks   []exportkit.Check       `json:"checks"`
	Blocking bool                    `json:"blocking"`
}

func (s *Server) handleDocuments(w http.ResponseWriter, r *http.Request) {
	ref, asOf, err := refAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := documentsResponse{Ref: ref, AsOf: asOf, Requires: []exportkit.Requirement{}, Checks: []exportkit.Check{}}
	var readErr error
	s.store.Read(func(k *exportkit.Kit) {
		reqs, err := k.Requirements(ref, asOf)
		if err != nil {
			readErr = err
			return
		}
		checks, err := k.Checks(ref, asOf)
		if err != nil {
			readErr = err
			return
		}
		out.Requires = append(out.Requires, reqs...)
		out.Checks = append(out.Checks, checks...)
		out.Summary = exportkit.Summarise(reqs)
		out.Blocking = exportkit.Blocking(checks)
	})
	if readErr != nil {
		writeError(w, http.StatusNotFound, readErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type draftsResponse struct {
	Ref    string            `json:"ref"`
	Drafts []exportkit.Draft `json:"drafts"`
}

func (s *Server) handleDrafts(w http.ResponseWriter, r *http.Request) {
	ref, asOf, err := refAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := draftsResponse{Ref: ref, Drafts: []exportkit.Draft{}}
	var readErr error
	s.store.Read(func(k *exportkit.Kit) {
		drafts, err := k.Drafts(ref, asOf)
		if err != nil {
			readErr = err
			return
		}
		out.Drafts = append(out.Drafts, drafts...)
	})
	if readErr != nil {
		writeError(w, http.StatusNotFound, readErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDocumentsCSV(w http.ResponseWriter, r *http.Request) {
	ref, asOf, err := refAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var reqs []exportkit.Requirement
	var readErr error
	s.store.Read(func(k *exportkit.Kit) { reqs, readErr = k.Requirements(ref, asOf) })
	if readErr != nil {
		writeError(w, http.StatusNotFound, readErr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="documents-needed.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export touches no data.
	_ = exportkit.WriteRequirementsCSV(w, ref, reqs)
}

func (s *Server) handlePackingCSV(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	var shipment exportkit.Shipment
	found := false
	s.store.Read(func(k *exportkit.Kit) { shipment, found = k.Find(ref) })
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no shipment with the reference %q in this kit", ref))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="packing-list.csv"`)
	_ = exportkit.WritePackingCSV(w, shipment)
}

func (s *Server) handleDraftText(w http.ResponseWriter, r *http.Request) {
	ref, asOf, err := refAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	var drafts []exportkit.Draft
	var readErr error
	s.store.Read(func(k *exportkit.Kit) { drafts, readErr = k.Drafts(ref, asOf) })
	if readErr != nil {
		writeError(w, http.StatusNotFound, readErr)
		return
	}
	for _, draft := range drafts {
		if draft.Code != code {
			continue
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_ = exportkit.WriteDraftText(w, draft)
		return
	}
	writeError(w, http.StatusNotFound, fmt.Errorf("this tool does not draft a %q", code))
}

// ---------- writes ----------

func (s *Server) handlePutShipment(w http.ResponseWriter, r *http.Request) {
	var in exportkit.Shipment
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved exportkit.Shipment
	if err := s.store.Write(func(k *exportkit.Kit) error {
		var err error
		saved, err = k.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteShipment(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if err := s.store.Write(func(k *exportkit.Kit) error {
		if !k.Remove(ref) {
			return fmt.Errorf("there is no shipment with the reference %q in this kit", ref)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": ref})
}

type heldRequest struct {
	Ref  string `json:"ref"`
	Code string `json:"code"`
	Held bool   `json:"held"`
}

func (s *Server) handlePutHeld(w http.ResponseWriter, r *http.Request) {
	var in heldRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.Code) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which document is in hand?"))
		return
	}
	var saved exportkit.Shipment
	if err := s.store.Write(func(k *exportkit.Kit) error {
		shipment, ok := k.Find(in.Ref)
		if !ok {
			return fmt.Errorf("there is no shipment with the reference %q in this kit", in.Ref)
		}
		shipment.SetHeld(in.Code, in.Held)
		var err error
		saved, err = k.Put(shipment)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsRequest struct {
	Exporter      *exportkit.Party         `json:"exporter"`
	Registrations *exportkit.Registrations `json:"registrations"`
	Params        *exportkit.Params        `json:"params"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(k *exportkit.Kit) error {
		if in.Exporter != nil {
			k.Exporter = *in.Exporter
		}
		if in.Registrations != nil {
			k.Registrations = *in.Registrations
		}
		if in.Params != nil {
			params := *in.Params
			params.Normalise()
			k.Params = params
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleLoadSample(w http.ResponseWriter, r *http.Request) {
	var saved exportkit.Shipment
	if err := s.store.Write(func(k *exportkit.Kit) error {
		// The worked example brings its own exporter and figures, but only
		// where nothing has been typed: it must never overwrite somebody's
		// real registration numbers with invented ones.
		exporter, regs := exportkit.SampleExporter()
		if k.Exporter.Blank() {
			k.Exporter = exporter
		}
		if strings.TrimSpace(k.Registrations.IEC) == "" && strings.TrimSpace(k.Registrations.TIN) == "" {
			k.Registrations = regs
			k.Params = exportkit.SampleParams()
		}
		var err error
		saved, err = k.Put(exportkit.SampleShipment())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead or back.
func asOfParam(r *http.Request) (exportkit.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return exportkit.Today(), nil
	}
	parsed, err := exportkit.ParseDate(raw)
	if err != nil {
		return exportkit.Date{}, err
	}
	if parsed.Zero() {
		return exportkit.Today(), nil
	}
	return parsed, nil
}

func refAndAsOf(r *http.Request) (string, exportkit.Date, error) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if ref == "" {
		return "", exportkit.Date{}, fmt.Errorf("which shipment? give a reference")
	}
	asOf, err := asOfParam(r)
	return ref, asOf, err
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
