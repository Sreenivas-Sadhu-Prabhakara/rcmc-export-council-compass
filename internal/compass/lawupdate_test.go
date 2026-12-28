package compass

import (
	"encoding/json"
	"strings"
	"testing"
)

func schemeCheck(t *testing.T, r *Register, id, planned, asOf string) SchemeCheck {
	t.Helper()
	r.Targets = []Target{{Scheme: id, PlannedOn: d(planned)}}
	for _, sc := range r.Compute(d(asOf)).Schemes {
		if sc.Scheme.ID == id {
			return sc
		}
	}
	t.Fatalf("no check for %s", id)
	return SchemeCheck{}
}

func spicesRegister(issued string) *Register {
	r := New()
	r.Products = []Product{{ID: "p1", HS: "09041110", ExportValue: 100}}
	r.Certs = []Cert{{ID: "c1", Council: "SPICES", Number: "S-1", IssuedOn: d(issued), ValidTo: d("2031-03-31")}}
	return r
}

func TestMAIClosedFromMASLaunch(t *testing.T) {
	r := spicesRegister("2025-04-01")
	// Last day of MAI: checked as before.
	if sc := schemeCheck(t, r, MAIID, "2025-12-30", "2025-12-01"); !sc.Covered || sc.Level != Green || sc.ReplacedBy != "" {
		t.Errorf("MAI on 2025-12-30: %+v", sc)
	}
	// First day of MAS: MAI is closed and points at its successor.
	sc := schemeCheck(t, r, MAIID, "2025-12-31", "2025-12-01")
	if sc.Covered || sc.Level != Red || sc.ReplacedBy != MASID || !strings.Contains(sc.Message, "Market Access Support") {
		t.Errorf("MAI on 2025-12-31: %+v", sc)
	}
	// No planned date: judged on the day of the report.
	if sc := schemeCheck(t, r, MAIID, "", "2026-12-29"); sc.Level != Red || sc.ReplacedBy != MASID {
		t.Errorf("MAI today: %+v", sc)
	}
	// MAS did not exist the day before its launch.
	if sc := schemeCheck(t, r, MASID, "2025-12-30", "2025-12-01"); sc.Covered || sc.Level != Grey {
		t.Errorf("MAS before launch: %+v", sc)
	}
}

func TestMASMembershipPeriodByDate(t *testing.T) {
	// RCMC issued 2026-08-17: 3 months reached on 2026-11-17, 6 months on 2027-02-17.
	r := spicesRegister("2026-08-17")
	if sc := schemeCheck(t, r, MASID, "2026-11-16", "2026-11-01"); sc.Covered || sc.Level != Amber || !strings.Contains(sc.Message, "6 months") || !strings.Contains(sc.Message, "2027-02-17") {
		t.Errorf("last day of the 6-month rule: %+v", sc)
	}
	if sc := schemeCheck(t, r, MASID, "2026-11-17", "2026-11-01"); !sc.Covered || sc.Level != Green {
		t.Errorf("first day of the 3-month rule: %+v", sc)
	}
	// One day short of 3 months.
	r = spicesRegister("2026-08-18")
	if sc := schemeCheck(t, r, MASID, "2026-11-17", "2026-11-01"); sc.Covered || sc.Level != Amber || !strings.Contains(sc.Message, "3 months") {
		t.Errorf("one day short: %+v", sc)
	}
	// No issue date: membership cannot be checked, so not green.
	r.Certs[0].IssuedOn = Date{}
	if sc := schemeCheck(t, r, MASID, "2026-12-29", "2026-12-01"); sc.Level != Amber || !strings.Contains(sc.Caution, "issue date") {
		t.Errorf("undated issue: %+v", sc)
	}
}

func TestCashewGoesToAPEDAAndOldCEPCIKeepsItsTerm(t *testing.T) {
	r := New()
	r.Products = []Product{{ID: "p1", HS: "08013210", ExportValue: 100}}
	if l := r.Compute(d("2026-12-29")).Lines[0]; l.Council != "APEDA" {
		t.Fatalf("cashew kernels: %+v", l)
	}
	// Issued the day before APEDA took over: counts until its own expiry.
	r.Certs = []Cert{{ID: "c1", Council: CEPCI, Number: "CE-OLD", IssuedOn: d("2021-06-13"), ValidTo: d("2026-03-31")}}
	if sc := schemeCheck(t, r, "AA", "2026-03-31", "2026-03-01"); !sc.Covered || sc.Caution != "" {
		t.Errorf("pre-transfer CEPCI RCMC on its last day: %+v", sc)
	}
	if sc := schemeCheck(t, r, "AA", "2026-04-01", "2026-03-01"); sc.Covered {
		t.Errorf("pre-transfer CEPCI RCMC after expiry: %+v", sc)
	}
	// Issued on the day APEDA took over: not counted, and the owner is told why.
	r.Certs = []Cert{{ID: "c1", Council: CEPCI, Number: "CE-NEW", IssuedOn: d("2021-06-14"), ValidTo: d("2027-03-31")}}
	sc := schemeCheck(t, r, "AA", "2026-12-29", "2026-12-01")
	if sc.Covered || sc.Level != Red || !strings.Contains(sc.Caution, "CE-NEW") || !strings.Contains(sc.Message, "Agricultural and Processed Food") {
		t.Errorf("post-transfer CEPCI RCMC: %+v", sc)
	}
}

func TestSavedMAITargetStillOpens(t *testing.T) {
	raw := `{"targets":[{"scheme":"MAI","plannedOn":"2027-01-15"}],"certs":[{"id":"c1","council":"CEPCI","number":"X","issuedOn":"2020-05-01","validTo":"2025-03-31"}]}`
	r := &Register{}
	if err := json.Unmarshal([]byte(raw), r); err != nil {
		t.Fatal(err)
	}
	r.Normalise()
	if err := r.SetTargets(r.Targets); err != nil {
		t.Fatalf("saved MAI target refused: %v", err)
	}
	rep := r.Compute(d("2026-12-29"))
	if len(rep.Schemes) != 1 || rep.Schemes[0].ReplacedBy != MASID || len(rep.Certs) != 1 {
		t.Errorf("saved register: %+v", rep.Schemes)
	}
	if r.Targets[0].PlannedOn != d("2027-01-15") {
		t.Error("the saved target must not change")
	}
}

// Review fix: membership was measured from the certificate that covers longest,
// so a recent second RCMC hid years of membership of another accepted council.
func TestMASMembershipCountsOldestRCMCInForce(t *testing.T) {
	r := spicesRegister("2026-10-15") // Spices Board RCMC, valid to 2031: chosen as cover
	r.Products = append(r.Products, Product{ID: "p2", HS: "08013210", ExportValue: 400})
	r.Certs = append(r.Certs, Cert{ID: "c2", Council: "APEDA", Number: "A-2024", IssuedOn: d("2024-04-01"), ValidTo: d("2029-03-31")})
	if sc := schemeCheck(t, r, MASID, "", "2026-12-29"); !sc.Covered || sc.Level != Green {
		t.Errorf("APEDA member since 2024 applying today: %+v", sc)
	}
	// With only the recent certificate, the 3-month rule still holds it back.
	r.Certs = r.Certs[:1]
	if sc := schemeCheck(t, r, MASID, "", "2026-12-29"); sc.Covered || sc.Level != Amber || !strings.Contains(sc.Message, "2027-01-15") {
		t.Errorf("Spices member since 2026-10-15 applying today: %+v", sc)
	}
}

// Review fix: reminders told a cashew exporter to renew a CEPCI RCMC, and the
// board showed a post-transfer CEPCI certificate as green.
func TestCEPCICertNotRenewedOrShownInOrderForCashew(t *testing.T) {
	r := New()
	r.Products = []Product{{ID: "p1", HS: "08013210", ExportValue: 100}}
	r.Certs = []Cert{
		{ID: "late", Council: CEPCI, Number: "CE-2022", IssuedOn: d("2022-04-01"), ValidTo: d("2027-03-31")},
		{ID: "early", Council: CEPCI, Number: "CE-2021", IssuedOn: d("2021-06-13"), ValidTo: d("2031-03-31")},
	}
	rep := r.Compute(d("2026-12-29"))
	seen := 0
	for _, rem := range rep.Reminders {
		if rem.Ref == "late" || rem.Ref == "early" {
			seen++
			if strings.Contains(rem.Detail, "Renew with the council") || !strings.Contains(rem.Detail, "register with APEDA") {
				t.Errorf("CEPCI reminder sends the owner back to CEPCI: %+v", rem)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no CEPCI reminder was produced, so nothing was checked")
	}
	for _, st := range rep.Certs {
		if !strings.Contains(st.Message, "APEDA") {
			t.Errorf("board says nothing of the cashew transfer: %+v", st)
		}
		if want := map[string]Level{"late": Amber, "early": Green}[st.Cert.ID]; st.Level != want {
			t.Errorf("%s on the board: level %s, want %s", st.Cert.ID, st.Level, want)
		}
	}
}
