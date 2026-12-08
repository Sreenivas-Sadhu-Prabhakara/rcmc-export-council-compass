package compass

import (
	"testing"
	"time"
)

func TestNewHasDefaults(t *testing.T) {
	r := New()
	s := r.Settings
	if s.RCMCYears != 5 || s.IECUpdateFrom != time.April || s.IECUpdateTo != time.June || s.MainLineShareBP != 5000 {
		t.Fatalf("defaults: %+v", s)
	}
	if len(s.Tiers) != 3 || s.Tiers[0] != 90 || s.Tiers[2] != 30 {
		t.Fatalf("tiers: %v", s.Tiers)
	}
	if r.Products == nil || r.Certs == nil || r.Targets == nil {
		t.Fatal("slices must not be nil, so the JSON is [] not null")
	}
}

func TestNormaliseTiers(t *testing.T) {
	r := &Register{Settings: Settings{Tiers: []int{7, 30, 7, 60}}}
	r.Normalise()
	want := []int{60, 30, 7}
	for i := range want {
		if r.Settings.Tiers[i] != want[i] {
			t.Fatalf("got %v want %v", r.Settings.Tiers, want)
		}
	}
}

func TestSettingsValidate(t *testing.T) {
	good := New().Settings
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []func(*Settings){
		func(s *Settings) { s.Tiers = nil },
		func(s *Settings) { s.Tiers = []int{0} },
		func(s *Settings) { s.RCMCYears = 0 },
		func(s *Settings) { s.IECUpdateFrom, s.IECUpdateTo = time.July, time.June },
		func(s *Settings) { s.IECUpdateTo = 13 },
		func(s *Settings) { s.MainLineShareBP = 10001 },
	}
	for i, mutate := range bad {
		s := New().Settings
		mutate(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("case %d should fail: %+v", i, s)
		}
	}
}

func TestSetBusiness(t *testing.T) {
	r := New()
	if err := r.SetBusiness(Business{Name: " Kerala Spice Co ", IEC: "abcde1234f"}); err != nil {
		t.Fatal(err)
	}
	if r.Business.IEC != "ABCDE1234F" || r.Business.Name != "Kerala Spice Co" {
		t.Fatalf("not normalised: %+v", r.Business)
	}
	if err := r.SetBusiness(Business{IEC: "ABC123"}); err == nil {
		t.Error("short IEC should fail")
	}
	if err := r.SetBusiness(Business{IEC: "0123456789", IECIssuedOn: d("2020-05-01"), IECUpdatedOn: d("2019-05-01")}); err == nil {
		t.Error("update before issue should fail")
	}
}

func TestProductsCRUD(t *testing.T) {
	r := New()
	p1, err := r.PutProduct(Product{HS: "0904.11", Description: " Black pepper ", ExportValue: 100})
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := r.PutProduct(Product{HS: "0910"})
	if p1.ID != "p1" || p2.ID != "p2" || p1.HS != "090411" || p1.Description != "Black pepper" {
		t.Fatalf("got %+v %+v", p1, p2)
	}
	p1.ExportValue = 500
	if _, err := r.PutProduct(p1); err != nil || r.Products[0].ExportValue != 500 {
		t.Fatalf("update: %v %+v", err, r.Products)
	}
	if !r.RemoveProduct("p1") || r.RemoveProduct("p1") {
		t.Fatal("remove should succeed once")
	}
	p3, _ := r.PutProduct(Product{HS: "03"})
	if p3.ID != "p3" {
		t.Fatalf("ids must not be reused while p2 exists: %s", p3.ID)
	}
	if _, err := r.PutProduct(Product{ID: "p99", HS: "03"}); err == nil {
		t.Error("unknown id should fail")
	}
	if _, err := r.PutProduct(Product{HS: "03", Council: "XYZ"}); err == nil {
		t.Error("unknown override council should fail")
	}
	if _, err := r.PutProduct(Product{HS: "03", ExportValue: -1}); err == nil {
		t.Error("negative value should fail")
	}
}

func TestCertsCRUD(t *testing.T) {
	r := New()
	c, err := r.PutCert(Cert{Council: "spices", Number: " CRES/123 ", IssuedOn: d("2024-01-01"), ValidTo: d("2026-12-31")})
	if err != nil || c.ID != "c1" || c.Council != "SPICES" || c.Number != "CRES/123" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := r.PutCert(Cert{Council: "NOPE"}); err == nil {
		t.Error("unknown council should fail")
	}
	if _, err := r.PutCert(Cert{Council: "FIEO", IssuedOn: d("2025-01-01"), ValidTo: d("2024-01-01")}); err == nil {
		t.Error("expiry before issue should fail")
	}
	if !r.RemoveCert("c1") || len(r.Certs) != 0 {
		t.Fatal("remove")
	}
}

func TestSetTargets(t *testing.T) {
	r := New()
	if err := r.SetTargets([]Target{{Scheme: "AA"}, {Scheme: "EPCG", PlannedOn: d("2026-06-01")}}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetTargets([]Target{{Scheme: "AA"}, {Scheme: "AA"}}); err == nil {
		t.Error("duplicate should fail")
	}
	if err := r.SetTargets([]Target{{Scheme: "RODTEP"}}); err == nil {
		t.Error("unknown scheme should fail until added as custom")
	}
	if err := r.PutCustomScheme(Scheme{ID: "rodtep", Name: "My own entry", Needs: NeedNone}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetTargets([]Target{{Scheme: "RODTEP"}}); err != nil {
		t.Fatal(err)
	}
	if err := r.PutCustomScheme(Scheme{ID: "AA", Name: "x", Needs: NeedNone}); err == nil {
		t.Error("built-in scheme must not be redefined")
	}
	if err := r.PutCustomScheme(Scheme{ID: "ZZ", Name: "x", Needs: "maybe"}); err == nil {
		t.Error("bad needs must fail")
	}
}

func TestSuggestValidTo(t *testing.T) {
	r := New()
	cases := []struct {
		council, issued, want string
		ok                    bool
	}{
		{"EEPC", "2024-08-10", "2029-03-31", true}, // FY 2024-25 + 5
		{"FIEO", "2025-03-31", "2029-03-31", true}, // last day of FY 2024-25
		{"FIEO", "2025-04-01", "2030-03-31", true}, // first day of FY 2025-26
		{"MPEDA", "2024-08-10", "", false},         // no FTP suggestion
		{"SPICES", "2024-08-10", "", false},
		{"EEPC", "", "", false},
	}
	for _, c := range cases {
		got, ok := r.SuggestValidTo(c.council, d(c.issued))
		if ok != c.ok || got.String() != c.want {
			t.Errorf("%s %s: got %s %v want %s %v", c.council, c.issued, got, ok, c.want, c.ok)
		}
	}
	r.Settings.RCMCYears = 3
	if got, _ := r.SuggestValidTo("EEPC", d("2024-08-10")); got.String() != "2027-03-31" {
		t.Errorf("custom years: %s", got)
	}
}
