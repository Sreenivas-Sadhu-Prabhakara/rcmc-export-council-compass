package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/rcmc-export-council-compass/internal/compass"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address; there is no other origin and no outbound request of any kind.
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
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/lookup", s.handleLookup)
	s.mux.HandleFunc("GET /api/suggest-valid-to", s.handleSuggest)
	s.mux.HandleFunc("GET /api/reminders.ics", s.handleICS)

	s.mux.HandleFunc("PUT /api/business", s.handleBusiness)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("PUT /api/product", s.handlePutProduct)
	s.mux.HandleFunc("DELETE /api/product", s.handleDeleteProduct)
	s.mux.HandleFunc("PUT /api/cert", s.handlePutCert)
	s.mux.HandleFunc("DELETE /api/cert", s.handleDeleteCert)
	s.mux.HandleFunc("PUT /api/targets", s.handleTargets)
	s.mux.HandleFunc("PUT /api/council", s.handleCouncil)
	s.mux.HandleFunc("PUT /api/rule", s.handlePutRule)
	s.mux.HandleFunc("DELETE /api/rule", s.handleDeleteRule)
	s.mux.HandleFunc("PUT /api/scheme", s.handleScheme)
}

// ---------- reads ----------

type stateResponse struct {
	Today    compass.Date      `json:"today"`
	DataFile string            `json:"dataFile"`
	Register *compass.Register `json:"register"`
	Councils []compass.Council `json:"councils"`
	Rules    []compass.Rule    `json:"rules"`
	Schemes  []compass.Scheme  `json:"schemes"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: compass.Today(), DataFile: s.store.Path()}
	s.store.Read(func(reg *compass.Register) {
		// A copy through JSON, so the response never aliases the live register.
		raw, _ := json.Marshal(reg)
		out.Register = compass.New()
		_ = json.Unmarshal(raw, out.Register)
		out.Councils = reg.Councils()
		out.Rules = reg.Rules()
		out.Schemes = reg.Schemes()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out compass.Report
	s.store.Read(func(reg *compass.Register) { out = reg.Compute(asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	hs, err := compass.NormaliseHS(r.URL.Query().Get("hs"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out compass.LineResult
	s.store.Read(func(reg *compass.Register) {
		out = compass.MapLine(compass.Product{HS: hs}, reg.Rules(), reg.CouncilIndex())
	})
	writeJSON(w, http.StatusOK, out)
}

type suggestResponse struct {
	ValidTo compass.Date `json:"validTo"`
	Found   bool         `json:"found"`
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	issued, err := compass.ParseDate(query.Get("issuedOn"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out suggestResponse
	s.store.Read(func(reg *compass.Register) {
		out.ValidTo, out.Found = reg.SuggestValidTo(strings.ToUpper(strings.TrimSpace(query.Get("council"))), issued)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleICS(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var reminders []compass.Reminder
	s.store.Read(func(reg *compass.Register) { reminders = reg.Compute(asOf).Reminders })
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rcmc-reminders.ics"`)
	// The status line goes out with the first byte; a failed write can only
	// stop, and the owner downloads it again.
	_ = compass.WriteICS(w, reminders, compass.Today())
}

// ---------- writes ----------

// write decodes the body into in, runs fn under the store's write lock, and
// answers with whatever fn returns.
func write[T any](s *Server, w http.ResponseWriter, r *http.Request, fn func(reg *compass.Register, in T) (any, error)) {
	var in T
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out any
	if err := s.store.Write(func(reg *compass.Register) error {
		var err error
		out, err = fn(reg, in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBusiness(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Business) (any, error) {
		err := reg.SetBusiness(in)
		return reg.Business, err
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Settings) (any, error) {
		if err := in.Validate(); err != nil {
			return nil, err
		}
		reg.Settings = in
		reg.Normalise()
		return reg.Settings, nil
	})
}

func (s *Server) handlePutProduct(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Product) (any, error) { return reg.PutProduct(in) })
}

func (s *Server) handlePutCert(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Cert) (any, error) { return reg.PutCert(in) })
}

func (s *Server) handleTargets(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in []compass.Target) (any, error) {
		err := reg.SetTargets(in)
		return reg.Targets, err
	})
}

func (s *Server) handleCouncil(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Council) (any, error) {
		err := reg.PutCustomCouncil(in)
		return reg.Councils(), err
	})
}

func (s *Server) handlePutRule(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Rule) (any, error) { return reg.PutCustomRule(in) })
}

func (s *Server) handleScheme(w http.ResponseWriter, r *http.Request) {
	write(s, w, r, func(reg *compass.Register, in compass.Scheme) (any, error) {
		err := reg.PutCustomScheme(in)
		return reg.Schemes(), err
	})
}

// remove deletes by a query parameter, answering 404 when nothing matched.
func (s *Server) remove(w http.ResponseWriter, r *http.Request, param, what string, fn func(reg *compass.Register, key string) bool) {
	key := strings.TrimSpace(r.URL.Query().Get(param))
	if err := s.store.Write(func(reg *compass.Register) error {
		if !fn(reg, key) {
			return fmt.Errorf("no %s %q", what, key)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": key})
}

func (s *Server) handleDeleteProduct(w http.ResponseWriter, r *http.Request) {
	s.remove(w, r, "id", "product line", (*compass.Register).RemoveProduct)
}

func (s *Server) handleDeleteCert(w http.ResponseWriter, r *http.Request) {
	s.remove(w, r, "id", "certificate", (*compass.Register).RemoveCert)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	s.remove(w, r, "prefix", "custom rule for prefix", (*compass.Register).RemoveCustomRule)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about; absent means today.
func asOfParam(r *http.Request) (compass.Date, error) {
	parsed, err := compass.ParseDate(r.URL.Query().Get("asOf"))
	if err != nil {
		return compass.Date{}, err
	}
	if parsed.Zero() {
		return compass.Today(), nil
	}
	return parsed, nil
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
