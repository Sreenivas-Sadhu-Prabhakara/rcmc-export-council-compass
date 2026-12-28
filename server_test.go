package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/rcmc-export-council-compass/internal/compass"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui), path
}

func call(t *testing.T, s *Server, method, url, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func mustOK(t *testing.T, s *Server, method, url, body string) string {
	t.Helper()
	code, out := call(t, s, method, url, body)
	if code != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, url, code, out)
	}
	return out
}

func TestEndToEndFlowPersists(t *testing.T) {
	s, path := newTestServer(t)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("no file should exist until something is saved")
	}

	mustOK(t, s, "PUT", "/api/business", `{"name":"Malabar Coast Exports","iec":"aapfm1234k","iecIssuedOn":"2018-06-01","iecUpdatedOn":"2026-05-12"}`)
	mustOK(t, s, "PUT", "/api/product", `{"hs":"0904 11 10","description":"Black pepper","exportValue":"42,00,000"}`)
	mustOK(t, s, "PUT", "/api/product", `{"hs":"03061720","description":"Frozen shrimp","exportValue":"20,00,000"}`)
	mustOK(t, s, "PUT", "/api/cert", `{"council":"FIEO","number":"F1","issuedOn":"2023-06-15","validTo":"2028-03-31"}`)
	mustOK(t, s, "PUT", "/api/targets", `[{"scheme":"AA","plannedOn":"2027-02-15"}]`)

	var rep compass.Report
	if err := json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/report?asOf=2026-12-08", "")), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.IEC.State != "updated" || len(rep.Lines) != 2 || rep.Lines[0].Council != "SPICES" {
		t.Fatalf("report: %+v", rep)
	}
	if rep.Recommendation.Council != "SPICES" || !rep.Schemes[0].Covered {
		t.Fatalf("recommendation/scheme: %+v %+v", rep.Recommendation, rep.Schemes)
	}
	if len(rep.Requirements) != 2 || rep.Requirements[0].Verdict != "missing" {
		t.Fatalf("requirements: %+v", rep.Requirements)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file should be owner-only, got %v", info.Mode().Perm())
	}

	// Reopen from disk: everything is still there, money exact.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(reg *compass.Register) {
		if reg.Business.IEC != "AAPFM1234K" || len(reg.Products) != 2 || reg.Products[0].ExportValue != 4_200_000_00 {
			t.Errorf("reloaded: %+v", reg)
		}
	})
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"exportValue": "4200000.00"`) {
		t.Errorf("money should be stored as a decimal string:\n%s", raw)
	}
}

func TestValidationErrorsAre400AndDoNotSave(t *testing.T) {
	s, path := newTestServer(t)
	cases := []struct{ method, url, body string }{
		{"PUT", "/api/business", `{"iec":"short"}`},
		{"PUT", "/api/product", `{"hs":"abc"}`},
		{"PUT", "/api/product", `{"hs":"03","exportValue":"1.234"}`},
		{"PUT", "/api/product", `{"hs":"03","surprise":true}`},
		{"PUT", "/api/cert", `{"council":"NOPE"}`},
		{"PUT", "/api/cert", `{"council":"FIEO","validTo":"31-03-2029"}`},
		{"PUT", "/api/targets", `[{"scheme":"NOPE"}]`},
		{"PUT", "/api/settings", `{"tiers":[],"rcmcYears":5,"iecUpdateFrom":4,"iecUpdateTo":6,"mainLineShareBP":5000}`},
		{"PUT", "/api/rule", `{"prefix":"39","council":"NOPE"}`},
		{"PUT", "/api/council", `{"code":"EEPC","name":"again"}`},
		{"PUT", "/api/scheme", `{"id":"X1","name":"x","needs":"perhaps"}`},
		{"GET", "/api/report?asOf=tomorrow", ""},
		{"GET", "/api/lookup?hs=x", ""},
	}
	for _, c := range cases {
		code, body := call(t, s, c.method, c.url, c.body)
		if code != http.StatusBadRequest || !strings.Contains(body, `"error"`) {
			t.Errorf("%s %s %s: got %d %s", c.method, c.url, c.body, code, body)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a refused edit must not write the data file")
	}
	if code, _ := call(t, s, "DELETE", "/api/product?id=p9", ""); code != http.StatusNotFound {
		t.Errorf("delete missing: %d", code)
	}
}

func TestLookupSuggestAndCustomRule(t *testing.T) {
	s, _ := newTestServer(t)
	var line compass.LineResult
	_ = json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/lookup?hs=0801.32", "")), &line)
	if line.Council != "APEDA" || line.Source != "rule" || line.RulePrefix != "080132" {
		t.Errorf("lookup: %+v", line)
	}

	var sug suggestResponse
	_ = json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/suggest-valid-to?council=eepc&issuedOn=2024-08-10", "")), &sug)
	if !sug.Found || sug.ValidTo.String() != "2029-03-31" {
		t.Errorf("suggest: %+v", sug)
	}
	_ = json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/suggest-valid-to?council=MPEDA&issuedOn=2024-08-10", "")), &sug)
	if sug.Found {
		t.Errorf("MPEDA has no FTP suggestion: %+v", sug)
	}

	mustOK(t, s, "PUT", "/api/council", `{"code":"PLEXCONCIL","name":"Plastics Export Promotion Council"}`)
	mustOK(t, s, "PUT", "/api/rule", `{"prefix":"39","council":"PLEXCONCIL","note":"Plastics"}`)
	_ = json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/lookup?hs=39269099", "")), &line)
	if line.Council != "PLEXCONCIL" {
		t.Errorf("custom rule: %+v", line)
	}
	mustOK(t, s, "DELETE", "/api/rule?prefix=39", "")
	_ = json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/lookup?hs=39269099", "")), &line)
	if line.Council != compass.FIEO || line.Source != "fallback" {
		t.Errorf("after delete: %+v", line)
	}

	var st stateResponse
	_ = json.Unmarshal([]byte(mustOK(t, s, "GET", "/api/state", "")), &st)
	if len(st.Councils) != len(compass.DefaultCouncils())+1 || len(st.Schemes) != len(compass.DefaultSchemes()) {
		t.Errorf("state lists: %d councils %d schemes", len(st.Councils), len(st.Schemes))
	}
}

func TestICSDownload(t *testing.T) {
	s, _ := newTestServer(t)
	mustOK(t, s, "PUT", "/api/cert", `{"council":"EEPC","number":"E1","validTo":"2027-03-31"}`)
	req := httptest.NewRequest("GET", "/api/reminders.ics?asOf=2026-12-08", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/calendar") {
		t.Fatalf("%d %s", rec.Code, rec.Header())
	}
	body := rec.Body.String()
	if strings.Count(body, "BEGIN:VEVENT") != 4 { // 90, 60, 30 days and the day itself
		t.Errorf("events:\n%s", body)
	}
}

func TestSecurityHeadersAndUI(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

func TestCorruptDataFileIsReported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(path, []byte("{not json"), 0o600)
	if _, err := OpenStore(path); err == nil || !strings.Contains(err.Error(), "not valid JSON") {
		t.Fatalf("got %v", err)
	}
}
