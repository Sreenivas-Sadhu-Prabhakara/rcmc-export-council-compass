package compass

import (
	"fmt"
	"sort"
	"strings"
)

// Rule allots every ITC-HS code that starts with Prefix to a council. The
// longest matching prefix wins, so "0801" can go one way and "080131" another.
type Rule struct {
	Prefix  string `json:"prefix"`
	Council string `json:"council"`
	Note    string `json:"note,omitempty"`
	// Custom is true for a rule the owner added or changed; it overrides a
	// built-in rule with the same prefix.
	Custom bool `json:"custom,omitempty"`
}

// NormaliseHS strips the dots and spaces people type into an ITC-HS code
// ("0904.11 10" → "09041110") and checks it is 2 to 8 digits.
func NormaliseHS(raw string) (string, error) {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == ' ' || r == '-':
		default:
			return "", fmt.Errorf("%q is not an ITC-HS code: use digits only, such as 0904 or 09041110", raw)
		}
	}
	code := b.String()
	if len(code) < 2 || len(code) > 8 {
		return "", fmt.Errorf("%q is not an ITC-HS code: give 2 to 8 digits", raw)
	}
	return code, nil
}

// DefaultRules is the built-in allotment. It is indicative: DGFT publishes
// which products each council looks after, the lists overlap, and they change.
// The owner can override any prefix.
func DefaultRules() []Rule {
	r := func(prefix, council, note string) Rule { return Rule{Prefix: prefix, Council: council, Note: note} }
	return []Rule{
		r("02", "APEDA", "Meat and edible offal"),
		r("03", "MPEDA", "Fish, crustaceans, molluscs"),
		r("04", "APEDA", "Dairy produce, eggs, natural honey"),
		r("07", "APEDA", "Edible vegetables"),
		r("08", "APEDA", "Edible fruit and nuts"),
		r("080131", "APEDA", "Cashew nuts in shell: APEDA since 14 June 2021 (not named separately in DGFT Appendix 2T; confirm with APEDA)"),
		r("080132", "APEDA", "Cashew kernels: APEDA since 14 June 2021 (DGFT Appendix 2T), not CEPCI"),
		r("0901", "COFFEE", "Coffee"),
		r("0902", "TEA", "Tea"),
		r("0904", "SPICES", "Pepper; dried capsicum and chilli"),
		r("0905", "SPICES", "Vanilla"),
		r("0906", "SPICES", "Cinnamon"),
		r("0907", "SPICES", "Cloves"),
		r("0908", "SPICES", "Nutmeg, mace, cardamom"),
		r("0909", "SPICES", "Seed spices: anise, coriander, cumin, fennel"),
		r("0910", "SPICES", "Ginger, saffron, turmeric and other spices"),
		r("10", "APEDA", "Cereals, including rice"),
		r("11", "APEDA", "Products of the milling industry"),
		r("1604", "MPEDA", "Prepared or preserved fish"),
		r("1605", "MPEDA", "Prepared or preserved crustaceans and molluscs"),
		r("19", "APEDA", "Preparations of cereals, flour, bakery products"),
		r("20", "APEDA", "Preparations of vegetables, fruit, nuts"),
		r("52", "TEXPROCIL", "Cotton yarn and woven fabrics"),
		r("54", "SRTEPC", "Man-made filaments"),
		r("55", "SRTEPC", "Man-made staple fibres"),
		r("61", "AEPC", "Apparel, knitted or crocheted"),
		r("62", "AEPC", "Apparel, not knitted or crocheted"),
		r("73", "EEPC", "Articles of iron or steel"),
		r("82", "EEPC", "Tools, implements, cutlery of base metal"),
		r("84", "EEPC", "Machinery and mechanical appliances"),
		r("87", "EEPC", "Vehicles and parts"),
	}
}

// Rules is the effective table: built-in rules with the owner's custom rules
// laid over them by prefix, sorted by prefix.
func (r *Register) Rules() []Rule {
	byPrefix := map[string]Rule{}
	for _, rule := range DefaultRules() {
		byPrefix[rule.Prefix] = rule
	}
	for _, rule := range r.CustomRules {
		rule.Custom = true
		byPrefix[rule.Prefix] = rule
	}
	out := make([]Rule, 0, len(byPrefix))
	for _, rule := range byPrefix {
		out = append(out, rule)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Prefix < out[j].Prefix })
	return out
}

// Match finds the rule with the longest prefix of hs. ok is false when no
// rule covers the code, which sends the product to FIEO.
func Match(rules []Rule, hs string) (Rule, bool) {
	var best Rule
	found := false
	for _, rule := range rules {
		if strings.HasPrefix(hs, rule.Prefix) && (!found || len(rule.Prefix) > len(best.Prefix)) {
			best, found = rule, true
		}
	}
	return best, found
}
