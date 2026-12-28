package compass

import (
	"encoding/json"
	"testing"
	"time"
)

func d(s string) Date {
	parsed, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestParseDate(t *testing.T) {
	if got := d("2025-03-31"); got != NewDate(2025, time.March, 31) {
		t.Fatalf("got %v", got)
	}
	if got, err := ParseDate("  "); err != nil || !got.Zero() {
		t.Fatalf("blank should be zero, got %v %v", got, err)
	}
	for _, bad := range []string{"31/03/2025", "2025-02-30", "2025-3-1"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestDateArithmetic(t *testing.T) {
	if got := d("2024-02-28").AddDays(1); got.String() != "2024-02-29" {
		t.Errorf("leap day: %s", got)
	}
	if n := d("2025-01-01").DaysUntil(d("2025-12-31")); n != 364 {
		t.Errorf("days: %d", n)
	}
	if n := d("2025-01-10").DaysUntil(d("2025-01-01")); n != -9 {
		t.Errorf("negative days: %d", n)
	}
}

func TestFinancialYear(t *testing.T) {
	cases := map[string]string{
		"2025-03-31": "2024-25",
		"2025-04-01": "2025-26",
		"2099-12-31": "2099-00",
		"2000-01-15": "1999-00",
	}
	for in, want := range cases {
		if got := d(in).FYLabel(); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestDateJSON(t *testing.T) {
	var got struct {
		A Date `json:"a"`
		B Date `json:"b"`
	}
	if err := json.Unmarshal([]byte(`{"a":"2026-04-01","b":""}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.A.String() != "2026-04-01" || !got.B.Zero() {
		t.Fatalf("got %+v", got)
	}
	raw, _ := json.Marshal(got)
	if string(raw) != `{"a":"2026-04-01","b":""}` {
		t.Fatalf("round trip: %s", raw)
	}
	if err := json.Unmarshal([]byte(`{"a":"1 April"}`), &got); err == nil {
		t.Fatal("bad date should fail")
	}
}

func TestParseRupees(t *testing.T) {
	cases := map[string]Paise{
		"12,50,000":   125000000,
		"1250000.5":   125000050,
		"₹ 4,999.99":  499999,
		"Rs. 10":      1000,
		"0.05":        5,
		".5":          50,
		"":            0,
		"1,00,00,000": 1000000000,
		"99999999.99": 9999999999,
	}
	for in, want := range cases {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("%q: got %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"-5", "1.234", "12a", "1.", "1e6", "99999999999999999999"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestPaiseString(t *testing.T) {
	cases := map[Paise]string{
		0:          "0.00",
		5:          "0.05",
		99900:      "999.00",
		100000:     "1,000.00",
		12345678:   "1,23,456.78",
		1000000000: "1,00,00,000.00",
		-150:       "-1.50",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("%d: got %s want %s", in, got, want)
		}
	}
}

func TestPaiseJSON(t *testing.T) {
	var p struct{ V Paise }
	if err := json.Unmarshal([]byte(`{"V":"2,50,000.25"}`), &p); err != nil || p.V != 25000025 {
		t.Fatalf("string: %d %v", p.V, err)
	}
	if err := json.Unmarshal([]byte(`{"V":300}`), &p); err != nil || p.V != 30000 {
		t.Fatalf("integer rupees: %d %v", p.V, err)
	}
	if err := json.Unmarshal([]byte(`{"V":1.5}`), &p); err == nil {
		t.Fatal("a JSON float must be refused, not rounded")
	}
	raw, _ := json.Marshal(struct{ V Paise }{25000025})
	if string(raw) != `{"V":"250000.25"}` {
		t.Fatalf("marshal: %s", raw)
	}
}

func TestNormaliseHS(t *testing.T) {
	cases := map[string]string{"0904.11 10": "09041110", "03": "03", "8708-99": "870899"}
	for in, want := range cases {
		if got, err := NormaliseHS(in); err != nil || got != want {
			t.Errorf("%q: got %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"9", "123456789", "09a1", ""} {
		if _, err := NormaliseHS(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestMatchLongestPrefix(t *testing.T) {
	rules := New().Rules()
	cases := map[string]string{
		"08013210": "APEDA",  // cashew kernels: APEDA since 14 June 2021, not CEPCI
		"08045020": "APEDA",  // mangoes
		"09041110": "SPICES", // pepper
		"09012110": "COFFEE",
		"03061710": "MPEDA",
		"16052100": "MPEDA",
		"10063020": "APEDA",
		"61091000": "AEPC",
		"73181500": "EEPC",
	}
	for hs, want := range cases {
		rule, ok := Match(rules, hs)
		if !ok || rule.Council != want {
			t.Errorf("%s: got %+v %v, want %s", hs, rule, ok, want)
		}
	}
	if _, ok := Match(rules, "39269099"); ok {
		t.Error("plastics have no default council and should fall through")
	}
}

func TestCustomRuleOverridesBuiltIn(t *testing.T) {
	r := New()
	if err := r.PutCustomCouncil(Council{Code: "PLEXCONCIL", Name: "Plastics Export Promotion Council"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutCustomRule(Rule{Prefix: "39", Council: "plexconcil"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutCustomRule(Rule{Prefix: "08", Council: "FIEO"}); err != nil {
		t.Fatal(err)
	}
	rules := r.Rules()
	if rule, _ := Match(rules, "39269099"); rule.Council != "PLEXCONCIL" || !rule.Custom {
		t.Errorf("custom rule not applied: %+v", rule)
	}
	if rule, _ := Match(rules, "08045020"); rule.Council != "FIEO" {
		t.Errorf("override of built-in 08 not applied: %+v", rule)
	}
	if !r.RemoveCustomRule("08") {
		t.Fatal("remove failed")
	}
	if rule, _ := Match(r.Rules(), "08045020"); rule.Council != "APEDA" {
		t.Errorf("built-in should apply again: %+v", rule)
	}
	if _, err := r.PutCustomRule(Rule{Prefix: "40", Council: "NOPE"}); err == nil {
		t.Error("a rule to an unknown council must be refused")
	}
	if err := r.PutCustomCouncil(Council{Code: "APEDA", Name: "x"}); err == nil {
		t.Error("a built-in council code must not be redefined")
	}
}
