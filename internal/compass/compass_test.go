package compass

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestCertValidOnBoundaries(t *testing.T) {
	c := Cert{IssuedOn: d("2024-04-10"), ValidTo: d("2029-03-31")}
	cases := map[string]bool{"2024-04-09": false, "2024-04-10": true, "2029-03-31": true, "2029-04-01": false}
	for day, want := range cases {
		if got := c.ValidOn(d(day)); got != want {
			t.Errorf("%s: got %v", day, got)
		}
	}
	if (Cert{}).ValidOn(d("2025-01-01")) {
		t.Error("an undated certificate is never valid")
	}
}

func TestStatusOfTiers(t *testing.T) {
	idx := New().CouncilIndex()
	tiers := []int{90, 60, 30}
	c := Cert{Council: "EEPC", ValidTo: d("2026-03-31")}
	cases := []struct {
		asOf  string
		state string
		level Level
		days  int
	}{
		{"2025-12-01", "valid", Green, 120},
		{"2026-01-01", "renew-soon", Amber, 89},
		{"2026-03-01", "renew-now", Red, 30},
		{"2026-03-31", "renew-now", Red, 0},
		{"2026-04-01", "expired", Red, -1},
	}
	for _, tc := range cases {
		st := StatusOf(c, idx, tiers, d(tc.asOf))
		if st.State != tc.state || st.Level != tc.level || st.DaysLeft != tc.days {
			t.Errorf("%s: got %s/%s/%d", tc.asOf, st.State, st.Level, st.DaysLeft)
		}
	}
	if st := StatusOf(Cert{Council: "FIEO"}, idx, tiers, d("2026-01-01")); st.State != "no-expiry" || st.Level != Grey {
		t.Errorf("undated: %+v", st)
	}
	if st := StatusOf(c, idx, tiers, d("2026-01-01")); st.CouncilName != "EEPC India (Engineering Export Promotion Council)" {
		t.Errorf("council name: %q", st.CouncilName)
	}
}

func TestIECAnnualUpdate(t *testing.T) {
	s := New().Settings
	b := Business{IEC: "ABCDE1234F", IECIssuedOn: d("2019-01-10")}
	cases := []struct {
		updated, asOf, state string
		level                Level
	}{
		{"2025-05-02", "2025-08-01", "updated", Green}, // updated in the 2025 window
		{"2025-05-02", "2026-03-31", "updated", Green}, // before the 2026 window, 2025 still counts
		{"2025-05-02", "2026-04-01", "due", Amber},     // 2026 window opened
		{"2025-05-02", "2026-06-30", "due", Amber},     // last day of the window
		{"2025-05-02", "2026-07-01", "overdue", Red},   // window closed with no update
		{"2026-07-15", "2026-07-20", "updated", Green}, // a late update still counts once recorded
		{"", "2026-02-01", "overdue", Red},             // never updated: 2025 window missed
	}
	for _, tc := range cases {
		b.IECUpdatedOn = d(tc.updated)
		st := IECOn(b, s, d(tc.asOf))
		if st.State != tc.state || st.Level != tc.level {
			t.Errorf("updated %s asOf %s: got %s/%s (%s)", tc.updated, tc.asOf, st.State, st.Level, st.Message)
		}
	}
	st := IECOn(b, s, d("2026-05-10"))
	if st.WindowOpens.String() != "2026-04-01" || st.WindowCloses.String() != "2026-06-30" || st.NextWindowOpens.String() != "2027-04-01" {
		t.Errorf("window: %+v", st)
	}
	fresh := Business{IEC: "ABCDE1234F", IECIssuedOn: d("2026-05-01")}
	if st := IECOn(fresh, s, d("2026-08-01")); st.State != "not-yet-due" {
		t.Errorf("new IEC: %+v", st)
	}
	if st := IECOn(Business{}, s, d("2026-08-01")); st.State != "missing" || st.Level != Red {
		t.Errorf("missing: %+v", st)
	}
	s.IECUpdateFrom, s.IECUpdateTo = time.February, time.February // owner-edited window
	if st := IECOn(Business{IEC: "ABCDE1234F"}, s, d("2028-02-29")); st.WindowCloses.String() != "2028-02-29" || st.State != "due" {
		t.Errorf("leap-year February window: %+v", st)
	}
}

func lines(r *Register) []LineResult {
	out := []LineResult{}
	for _, p := range r.Products {
		out = append(out, MapLine(p, r.Rules(), r.CouncilIndex()))
	}
	return out
}

func TestMapLine(t *testing.T) {
	r := New()
	idx := r.CouncilIndex()
	l := MapLine(Product{HS: "09041110"}, r.Rules(), idx)
	if l.Council != "SPICES" || l.Source != "rule" || l.RulePrefix != "0904" || !l.Mandatory {
		t.Errorf("pepper: %+v", l)
	}
	l = MapLine(Product{HS: "39269099"}, r.Rules(), idx)
	if l.Council != FIEO || l.Source != "fallback" || l.Mandatory {
		t.Errorf("plastics: %+v", l)
	}
	l = MapLine(Product{HS: "84819090", Council: "FIEO"}, r.Rules(), idx)
	if l.Council != FIEO || l.Source != "override" {
		t.Errorf("override: %+v", l)
	}
	if l := MapLine(Product{HS: "73181500"}, r.Rules(), idx); l.Mandatory {
		t.Error("EEPC is not a mandatory registration to export")
	}
}

func TestRecommend(t *testing.T) {
	idx := New().CouncilIndex()
	mk := func(entries ...any) []LineResult {
		var out []LineResult
		for i := 0; i < len(entries); i += 2 {
			out = append(out, LineResult{Council: entries[i].(string), Product: Product{ExportValue: Paise(entries[i+1].(int))}})
		}
		return out
	}
	if Recommend(nil, idx, 5000) != nil {
		t.Error("no lines, no recommendation")
	}

	rec := Recommend(mk("EEPC", 100, "EEPC", 300), idx, 5000)
	if rec.Council != "EEPC" || rec.Multi || rec.MainShareBP != 10000 {
		t.Errorf("single council: %+v", rec)
	}

	rec = Recommend(mk("SPICES", 600, "APEDA", 300, "FIEO", 100), idx, 5000)
	if rec.Council != "SPICES" || !rec.Multi || rec.MainShareBP != 6000 || rec.Alternatives[0] != FIEO {
		t.Errorf("main line over threshold: %+v", rec)
	}
	if !strings.Contains(rec.Reason, "60%") {
		t.Errorf("reason should state the share: %s", rec.Reason)
	}

	rec = Recommend(mk("SPICES", 400, "APEDA", 350, "MPEDA", 250), idx, 5000)
	if rec.Council != FIEO || rec.MainCouncil != "SPICES" || rec.Alternatives[0] != "SPICES" {
		t.Errorf("no dominant line: %+v", rec)
	}

	// Exactly at the threshold counts.
	if rec = Recommend(mk("AEPC", 500, "TEXPROCIL", 500), idx, 5000); rec.Council != "AEPC" {
		t.Errorf("tie at 50%%, alphabetical main line: %+v", rec)
	}

	// No values entered: count lines instead.
	if rec = Recommend(mk("EEPC", 0, "EEPC", 0, "AEPC", 0), idx, 5000); rec.Council != "EEPC" || rec.MainShareBP != 6666 {
		t.Errorf("by count: %+v", rec)
	}

	// Everything unallotted.
	if rec = Recommend(mk("FIEO", 10), idx, 5000); rec.Council != FIEO || rec.Multi {
		t.Errorf("all FIEO: %+v", rec)
	}
	// FIEO lines dominating a mix still give FIEO.
	if rec = Recommend(mk("FIEO", 900, "EEPC", 100), idx, 5000); rec.Council != FIEO || len(rec.Alternatives) != 0 {
		t.Errorf("FIEO main: %+v", rec)
	}
}

func TestFormatBP(t *testing.T) {
	cases := map[int]string{5000: "50%", 6250: "62.5%", 6666: "66.66%", 10000: "100%", 5: "0.05%"}
	for in, want := range cases {
		if got := formatBP(in); got != want {
			t.Errorf("%d: %s", in, got)
		}
	}
}

// spiceExporter is a worked example used across the tests below and in the
// README: a Kochi exporter of pepper, cardamom and frozen shrimp.
func spiceExporter() *Register {
	r := New()
	_ = r.SetBusiness(Business{Name: "Malabar Coast Exports", IEC: "AAPFM1234K", IECIssuedOn: d("2018-06-01"), IECUpdatedOn: d("2026-05-12")})
	_, _ = r.PutProduct(Product{HS: "09041110", Description: "Black pepper", ExportValue: 4_200_000_00})
	_, _ = r.PutProduct(Product{HS: "09083120", Description: "Cardamom", ExportValue: 1_800_000_00})
	_, _ = r.PutProduct(Product{HS: "03061720", Description: "Frozen shrimp", ExportValue: 2_000_000_00})
	_, _ = r.PutCert(Cert{Council: "SPICES", Number: "CRES-KL-0042", IssuedOn: d("2024-02-01"), ValidTo: d("2027-01-31")})
	_, _ = r.PutCert(Cert{Council: "FIEO", Number: "FIEO/2023/771", IssuedOn: d("2023-06-15"), ValidTo: d("2028-03-31")})
	_ = r.SetTargets([]Target{{Scheme: "AA", PlannedOn: d("2027-02-15")}, {Scheme: "EPCG"}})
	return r
}

func TestComputeWorkedExample(t *testing.T) {
	r := spiceExporter()
	rep := r.Compute(d("2026-12-08"))

	if rep.IEC.State != "updated" {
		t.Errorf("IEC: %+v", rep.IEC)
	}
	if len(rep.Lines) != 3 || rep.Lines[0].Council != "SPICES" || rep.Lines[2].Council != "MPEDA" {
		t.Fatalf("lines: %+v", rep.Lines)
	}
	// 60L of 80L (75%) is under the Spices Board, so its RCMC is the natural one.
	if rep.Recommendation.Council != "SPICES" || rep.Recommendation.MainShareBP != 7500 {
		t.Errorf("recommendation: %+v", rep.Recommendation)
	}

	// Two mandatory registrations: MPEDA (missing) and Spices Board (held, 54 days left).
	if len(rep.Requirements) != 2 {
		t.Fatalf("requirements: %+v", rep.Requirements)
	}
	mp, sp := rep.Requirements[0], rep.Requirements[1]
	if mp.Council != "MPEDA" || mp.Verdict != "missing" || mp.Level != Red {
		t.Errorf("MPEDA: %+v", mp)
	}
	if sp.Council != "SPICES" || sp.Verdict != "ok" || sp.Level != Amber || sp.Held.DaysLeft != 54 {
		t.Errorf("Spices: %+v", sp.Held)
	}
	if len(sp.Reasons) != 2 {
		t.Errorf("both spice lines should be reasons: %v", sp.Reasons)
	}

	// Advance Authorisation planned for 15 Feb 2027: the CRES has lapsed by
	// then, but FIEO's RCMC is accepted for a multi-product exporter.
	aa := rep.Schemes[0]
	if !aa.Covered || aa.CoveredBy.Cert.Council != FIEO || aa.Caution != "" {
		t.Errorf("AA: %+v", aa)
	}
	if strings.Join(aa.Accepts, ",") != "FIEO,MPEDA,SPICES" {
		t.Errorf("accepts: %v", aa.Accepts)
	}
	if ep := rep.Schemes[1]; !ep.Covered || ep.CheckOn != d("2026-12-08") {
		t.Errorf("EPCG today: %+v", ep)
	}

	// Board: soonest expiry first.
	if rep.Certs[0].Cert.Council != "SPICES" || rep.Certs[1].Cert.Council != FIEO {
		t.Errorf("board order: %+v", rep.Certs)
	}
	if rep.Counts.Red != 1 || rep.Counts.Amber != 1 || rep.Counts.Green != 3 {
		t.Errorf("counts: %+v", rep.Counts)
	}
}

func TestSchemeLapsesBeforeApplication(t *testing.T) {
	r := New()
	_, _ = r.PutProduct(Product{HS: "73181500", Description: "Bolts"})
	_, _ = r.PutCert(Cert{Council: "EEPC", Number: "E1", IssuedOn: d("2021-05-01"), ValidTo: d("2026-03-31")})
	_ = r.SetTargets([]Target{{Scheme: "EPCG", PlannedOn: d("2026-05-01")}})
	sc := r.Compute(d("2026-01-15")).Schemes[0]
	if sc.Covered || sc.Level != Amber || !strings.Contains(sc.Message, "lapses on 2026-03-31") {
		t.Errorf("lapses: %+v", sc)
	}
	sc = r.Compute(d("2026-04-15")).Schemes[0]
	if sc.Covered || sc.Level != Red || !strings.Contains(sc.Message, "not valid") {
		t.Errorf("expired: %+v", sc)
	}
	_, _ = r.PutCert(Cert{ID: "c1", Council: "EEPC", Number: "E1", IssuedOn: d("2021-05-01"), ValidTo: d("2031-03-31")})
	if sc = r.Compute(d("2026-04-15")).Schemes[0]; !sc.Covered {
		t.Errorf("renewed: %+v", sc)
	}
}

func TestSchemeWrongCouncilAndFIEOCaution(t *testing.T) {
	r := New()
	_, _ = r.PutProduct(Product{HS: "61091000", Description: "Cotton T-shirts"})
	_, _ = r.PutCert(Cert{Council: "EEPC", Number: "E9", ValidTo: d("2030-03-31")})
	_ = r.SetTargets([]Target{{Scheme: "AA"}})
	sc := r.Compute(d("2026-06-01")).Schemes[0]
	if sc.Covered || sc.Level != Red || !strings.Contains(sc.Message, "Apparel Export Promotion Council") {
		t.Errorf("an EEPC RCMC does not cover apparel: %+v", sc)
	}
	_, _ = r.PutCert(Cert{Council: "FIEO", Number: "F1", ValidTo: d("2030-03-31")})
	sc = r.Compute(d("2026-06-01")).Schemes[0]
	if !sc.Covered || sc.Caution == "" {
		t.Errorf("FIEO for a single-council exporter should come with a caution: %+v", sc)
	}
}

func TestSchemeNeedsVariants(t *testing.T) {
	r := New()
	_ = r.PutCustomScheme(Scheme{ID: "TRADEFAIR", Name: "Council trade fair stall", Needs: NeedAnyRCMC})
	_ = r.PutCustomScheme(Scheme{ID: "NONE", Name: "Something else", Needs: NeedNone})
	_ = r.SetTargets([]Target{{Scheme: "TRADEFAIR"}, {Scheme: "NONE"}, {Scheme: "AA"}})
	rep := r.Compute(d("2026-06-01"))
	if rep.Schemes[0].Covered || rep.Schemes[0].Level != Red || rep.Schemes[0].Accepts[0] != "any" {
		t.Errorf("any, none held: %+v", rep.Schemes[0])
	}
	if !rep.Schemes[1].Covered {
		t.Errorf("none: %+v", rep.Schemes[1])
	}
	if rep.Schemes[2].Level != Grey {
		t.Errorf("product scheme with no lines should ask for lines: %+v", rep.Schemes[2])
	}
	_, _ = r.PutCert(Cert{Council: "TEA", Number: "T1", ValidTo: d("2027-03-31")})
	if sc := r.Compute(d("2026-06-01")).Schemes[0]; !sc.Covered {
		t.Errorf("any RCMC should do: %+v", sc)
	}
}

func TestExpiredMandatoryRegistration(t *testing.T) {
	r := New()
	_, _ = r.PutProduct(Product{HS: "0306"})
	_, _ = r.PutCert(Cert{Council: "MPEDA", Number: "M-old", ValidTo: d("2024-01-31")})
	_, _ = r.PutCert(Cert{Council: "MPEDA", Number: "M-undated"})
	req := r.Compute(d("2026-01-01")).Requirements[0]
	if req.Verdict != "expired" || req.Held.Cert.Number != "M-old" || !strings.Contains(req.Message, "expired 701 days ago") {
		t.Errorf("expired: %+v", req)
	}
	_, _ = r.PutCert(Cert{Council: "MPEDA", Number: "M-new", ValidTo: d("2028-01-31")})
	if req = r.Compute(d("2026-01-01")).Requirements[0]; req.Verdict != "ok" || req.Held.Cert.Number != "M-new" {
		t.Errorf("valid one should win: %+v", req)
	}
}

func TestReminders(t *testing.T) {
	r := spiceExporter()
	asOf := d("2026-12-08")
	rep := r.Compute(asOf)
	rems := rep.Reminders
	if len(rems) == 0 {
		t.Fatal("no reminders")
	}
	for i := 1; i < len(rems); i++ {
		if rems[i].On.Before(rems[i-1].On) {
			t.Fatal("reminders out of order")
		}
	}
	for _, rem := range rems {
		if rem.On.Before(asOf) || rem.On.After(asOf.AddDays(ReminderHorizonDays)) {
			t.Errorf("outside horizon: %+v", rem)
		}
	}
	// CRES expires 2027-01-31: 90-day tier (2026-11-02) is past, 60 and 30 remain.
	want := []string{"2027-01-01", "2027-01-31", "2027-04-01"}
	for i, w := range want {
		if rems[i].On.String() != w {
			t.Errorf("reminder %d: got %s %q, want %s", i, rems[i].On, rems[i].Title, w)
		}
	}
	if rems[0].Title != "SPICES registration CRES-KL-0042 expires in 30 days" {
		t.Errorf("title: %q", rems[0].Title)
	}
	if rems[2].Kind != "iec-open" {
		t.Errorf("IEC window should follow: %+v", rems[2])
	}
}

func TestRemindersIECDue(t *testing.T) {
	r := New()
	_ = r.SetBusiness(Business{IEC: "AAPFM1234K", IECUpdatedOn: d("2025-04-10")})
	rep := r.Compute(d("2026-05-01"))
	if rep.IEC.State != "due" || rep.Reminders[0].Kind != "iec-close" || rep.Reminders[0].On.String() != "2026-06-30" {
		t.Errorf("due window: %+v %+v", rep.IEC, rep.Reminders)
	}
}

func TestWriteICS(t *testing.T) {
	rems := []Reminder{{
		On: d("2027-01-31"), Kind: "cert-expiry", Ref: "c1",
		Title:  "SPICES registration CRES; 42, expires",
		Detail: strings.Repeat("Renew with the Spices Board before then — ", 4),
	}}
	var buf bytes.Buffer
	if err := WriteICS(&buf, rems, d("2026-12-08")); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "DTSTART;VALUE=DATE:20270131\r\n", "DTEND;VALUE=DATE:20270201\r\n",
		`SUMMARY:SPICES registration CRES\; 42\, expires`, "UID:cert-expiry-c1-20270131@rcmc-export-council-compass",
		"DTSTAMP:20261208T000000Z", "END:VCALENDAR\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Errorf("line not folded (%d octets): %q", len(l), l)
		}
	}
	if !strings.Contains(out, "\r\n ") {
		t.Error("long description should have been folded")
	}
	// Unfolding gives back the escaped text, with no rune split.
	unfolded := strings.ReplaceAll(out, "\r\n ", "")
	if !strings.Contains(unfolded, "Spices Board before then — Renew") {
		t.Error("unfolding should restore the description")
	}
}
