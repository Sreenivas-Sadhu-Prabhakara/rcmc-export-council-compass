package compass

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Paise is an amount of Indian rupees in paise. Export values are only ever
// compared and added here, never multiplied by a rate, but they are still kept
// as whole paise so a sum is exact.
type Paise int64

// maxRupees keeps a typed amount well inside int64 paise.
const maxRupees = 1_000_000_000_000_000 // ₹10^15, far beyond any MSME's exports

// ParseRupees reads an amount such as "12,50,000", "1250000.5" or "₹ 4,999.99"
// into paise. Commas in any grouping are ignored; at most two decimal places
// are accepted; negative amounts are refused.
func ParseRupees(raw string) (Paise, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₹")
	s = strings.TrimPrefix(strings.TrimSpace(s), "Rs.")
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, nil
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if hasFrac && (len(frac) == 0 || len(frac) > 2) {
		return 0, fmt.Errorf("%q: give rupees with at most two decimal places", raw)
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not an amount in rupees", raw)
			}
		}
	}
	rupees, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || rupees > maxRupees {
		return 0, fmt.Errorf("%q is too large an amount", raw)
	}
	paise := int64(0)
	if frac != "" {
		if len(frac) == 1 {
			frac += "0"
		}
		paise, _ = strconv.ParseInt(frac, 10, 64)
	}
	return Paise(rupees*100 + paise), nil
}

// String formats with Indian digit grouping, e.g. 1234567.5 rupees reads
// "12,34,567.50".
func (p Paise) String() string {
	neg := p < 0
	if neg {
		p = -p
	}
	rupees := strconv.FormatInt(int64(p)/100, 10)
	out := rupees
	if len(rupees) > 3 {
		head, tail := rupees[:len(rupees)-3], rupees[len(rupees)-3:]
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		out = strings.Join(groups, ",") + "," + tail
	}
	out = fmt.Sprintf("%s.%02d", out, int64(p)%100)
	if neg {
		return "-" + out
	}
	return out
}

// MarshalJSON writes the amount as a plain decimal string of rupees, e.g.
// "1250000.50", so no consumer has to go through a binary float.
func (p Paise) MarshalJSON() ([]byte, error) {
	return json.Marshal(fmt.Sprintf("%d.%02d", int64(p)/100, int64(p)%100))
}

// UnmarshalJSON accepts a rupee string ("12,50,000.50") or a bare JSON integer
// of whole rupees.
func (p *Paise) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		var n int64
		if err := json.Unmarshal(raw, &n); err != nil {
			return fmt.Errorf("an amount must be a string of rupees such as \"125000.50\"")
		}
		s = strconv.FormatInt(n, 10)
	}
	parsed, err := ParseRupees(s)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}
