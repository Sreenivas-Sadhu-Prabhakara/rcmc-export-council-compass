package compass

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Defaults for the owner-editable settings. Every one is shown in the
// interface and can be changed there.
const (
	// DefaultRCMCYears is the RCMC validity the Foreign Trade Policy sets:
	// five years, counted in licensing (financial) years. Check current rules.
	DefaultRCMCYears = 5
	// DefaultIECUpdateFrom and DefaultIECUpdateTo bound the annual IEC update
	// window DGFT runs, April to June. Check current rules.
	DefaultIECUpdateFrom = time.April
	DefaultIECUpdateTo   = time.June
	// DefaultMainLineShareBP is this tool's own convention: if one council's
	// products are at least half of export value, recommend that council's RCMC
	// rather than FIEO's. In basis points (5000 = 50%).
	DefaultMainLineShareBP = 5000
)

// DefaultTiers are the reminder points before an expiry, in days. This tool's
// convention: an RCMC renewal needs the council's fee and documents, so start
// early.
func DefaultTiers() []int { return []int{90, 60, 30} }

// Business is who the exporter is.
type Business struct {
	Name string `json:"name"`
	// IEC is the ten-character Importer-Exporter Code granted by the DGFT.
	IEC         string `json:"iec"`
	IECIssuedOn Date   `json:"iecIssuedOn"`
	// IECUpdatedOn is the last time the IEC details were updated or confirmed
	// on the DGFT portal.
	IECUpdatedOn Date `json:"iecUpdatedOn"`
}

// Settings are the figures the owner can change.
type Settings struct {
	Tiers           []int      `json:"tiers"`
	RCMCYears       int        `json:"rcmcYears"`
	IECUpdateFrom   time.Month `json:"iecUpdateFrom"`
	IECUpdateTo     time.Month `json:"iecUpdateTo"`
	MainLineShareBP int        `json:"mainLineShareBP"`
}

// Product is one line the business exports.
type Product struct {
	ID          string `json:"id"`
	HS          string `json:"hs"`
	Description string `json:"description"`
	// ExportValue is the line's export value over whatever period the owner
	// chooses (a year is usual); only the proportions between lines matter.
	ExportValue Paise `json:"exportValue"`
	// Council, if set, overrides the rule table for this line.
	Council string `json:"council,omitempty"`
}

// Cert is a registration the business holds: an RCMC, an MPEDA exporter
// registration, a Spices Board CRES and so on.
type Cert struct {
	ID       string `json:"id"`
	Council  string `json:"council"`
	Number   string `json:"number"`
	IssuedOn Date   `json:"issuedOn"`
	ValidTo  Date   `json:"validTo"`
	// Where is a note of where the paper is kept. The tool never stores the
	// certificate itself.
	Where string `json:"where,omitempty"`
}

// Target is a scheme the business means to apply for, and when.
type Target struct {
	Scheme    string `json:"scheme"`
	PlannedOn Date   `json:"plannedOn"`
}

// Register is everything the tool stores.
type Register struct {
	Business       Business  `json:"business"`
	Settings       Settings  `json:"settings"`
	Products       []Product `json:"products"`
	Certs          []Cert    `json:"certs"`
	Targets        []Target  `json:"targets"`
	CustomCouncils []Council `json:"customCouncils"`
	CustomRules    []Rule    `json:"customRules"`
	CustomSchemes  []Scheme  `json:"customSchemes"`
}

// New is an empty register with default settings.
func New() *Register {
	r := &Register{}
	r.Normalise()
	return r
}

// Normalise fills defaults and replaces nil slices, so a hand-edited or older
// data file still loads.
func (r *Register) Normalise() {
	s := &r.Settings
	if len(s.Tiers) == 0 {
		s.Tiers = DefaultTiers()
	}
	s.Tiers = normaliseTiers(s.Tiers)
	if s.RCMCYears <= 0 {
		s.RCMCYears = DefaultRCMCYears
	}
	if s.IECUpdateFrom < time.January || s.IECUpdateFrom > time.December {
		s.IECUpdateFrom = DefaultIECUpdateFrom
	}
	if s.IECUpdateTo < time.January || s.IECUpdateTo > time.December {
		s.IECUpdateTo = DefaultIECUpdateTo
	}
	if s.MainLineShareBP <= 0 || s.MainLineShareBP > 10000 {
		s.MainLineShareBP = DefaultMainLineShareBP
	}
	if r.Products == nil {
		r.Products = []Product{}
	}
	if r.Certs == nil {
		r.Certs = []Cert{}
	}
	if r.Targets == nil {
		r.Targets = []Target{}
	}
	if r.CustomCouncils == nil {
		r.CustomCouncils = []Council{}
	}
	if r.CustomRules == nil {
		r.CustomRules = []Rule{}
	}
	if r.CustomSchemes == nil {
		r.CustomSchemes = []Scheme{}
	}
}

// normaliseTiers sorts tiers furthest-first and drops duplicates.
func normaliseTiers(tiers []int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, t := range tiers {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

// Validate checks settings before they are saved.
func (s Settings) Validate() error {
	if len(s.Tiers) == 0 || len(s.Tiers) > 6 {
		return fmt.Errorf("give between one and six reminder points")
	}
	for _, t := range s.Tiers {
		if t < 1 || t > 730 {
			return fmt.Errorf("a reminder point of %d days is outside 1 to 730", t)
		}
	}
	if s.RCMCYears < 1 || s.RCMCYears > 20 {
		return fmt.Errorf("an RCMC validity of %d years is outside 1 to 20", s.RCMCYears)
	}
	if s.IECUpdateFrom < time.January || s.IECUpdateFrom > time.December ||
		s.IECUpdateTo < time.January || s.IECUpdateTo > time.December {
		return fmt.Errorf("the IEC update window must be given as months 1 to 12")
	}
	if s.IECUpdateTo < s.IECUpdateFrom {
		return fmt.Errorf("the IEC update window must end in or after the month it starts")
	}
	if s.MainLineShareBP < 1 || s.MainLineShareBP > 10000 {
		return fmt.Errorf("the main-line share must be between 0.01%% and 100%%")
	}
	return nil
}

// iecPattern: the IEC is ten characters; since IECs became PAN-based it is
// normally the PAN, and older IECs are ten digits. Both shapes pass.
var iecPattern = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// SetBusiness validates and saves the business details.
func (r *Register) SetBusiness(b Business) error {
	b.Name = strings.TrimSpace(b.Name)
	b.IEC = strings.ToUpper(strings.TrimSpace(b.IEC))
	if b.IEC != "" && !iecPattern.MatchString(b.IEC) {
		return fmt.Errorf("an IEC is ten letters or digits; %q is not", b.IEC)
	}
	if !b.IECIssuedOn.Zero() && !b.IECUpdatedOn.Zero() && b.IECUpdatedOn.Before(b.IECIssuedOn) {
		return fmt.Errorf("the IEC cannot have been updated (%s) before it was issued (%s)", b.IECUpdatedOn, b.IECIssuedOn)
	}
	r.Business = b
	return nil
}

// nextID gives the next free id with the prefix: p1, p2, …
func nextID(prefix string, taken []string) string {
	max := 0
	for _, id := range taken {
		if n, err := strconv.Atoi(strings.TrimPrefix(id, prefix)); err == nil && strings.HasPrefix(id, prefix) && n > max {
			max = n
		}
	}
	return prefix + strconv.Itoa(max+1)
}

// PutProduct adds a product line, or replaces the one with the same id.
func (r *Register) PutProduct(p Product) (Product, error) {
	hs, err := NormaliseHS(p.HS)
	if err != nil {
		return Product{}, err
	}
	p.HS = hs
	p.Description = strings.TrimSpace(p.Description)
	p.Council = strings.ToUpper(strings.TrimSpace(p.Council))
	if p.ExportValue < 0 {
		return Product{}, fmt.Errorf("an export value cannot be negative")
	}
	if p.Council != "" {
		if _, ok := r.CouncilIndex()[p.Council]; !ok {
			return Product{}, fmt.Errorf("no council with code %q: add it as a custom council first", p.Council)
		}
	}
	if p.ID == "" {
		ids := make([]string, len(r.Products))
		for i, q := range r.Products {
			ids[i] = q.ID
		}
		p.ID = nextID("p", ids)
		r.Products = append(r.Products, p)
		return p, nil
	}
	for i := range r.Products {
		if r.Products[i].ID == p.ID {
			r.Products[i] = p
			return p, nil
		}
	}
	return Product{}, fmt.Errorf("no product line with id %q", p.ID)
}

// RemoveProduct deletes a product line.
func (r *Register) RemoveProduct(id string) bool {
	for i := range r.Products {
		if r.Products[i].ID == id {
			r.Products = append(r.Products[:i], r.Products[i+1:]...)
			return true
		}
	}
	return false
}

// PutCert adds a registration, or replaces the one with the same id.
func (r *Register) PutCert(c Cert) (Cert, error) {
	c.Council = strings.ToUpper(strings.TrimSpace(c.Council))
	c.Number = strings.TrimSpace(c.Number)
	c.Where = strings.TrimSpace(c.Where)
	if _, ok := r.CouncilIndex()[c.Council]; !ok {
		return Cert{}, fmt.Errorf("no council with code %q", c.Council)
	}
	if !c.IssuedOn.Zero() && !c.ValidTo.Zero() && c.ValidTo.Before(c.IssuedOn) {
		return Cert{}, fmt.Errorf("a certificate cannot expire (%s) before it was issued (%s)", c.ValidTo, c.IssuedOn)
	}
	if c.ID == "" {
		ids := make([]string, len(r.Certs))
		for i, q := range r.Certs {
			ids[i] = q.ID
		}
		c.ID = nextID("c", ids)
		r.Certs = append(r.Certs, c)
		return c, nil
	}
	for i := range r.Certs {
		if r.Certs[i].ID == c.ID {
			r.Certs[i] = c
			return c, nil
		}
	}
	return Cert{}, fmt.Errorf("no certificate with id %q", c.ID)
}

// RemoveCert deletes a registration.
func (r *Register) RemoveCert(id string) bool {
	for i := range r.Certs {
		if r.Certs[i].ID == id {
			r.Certs = append(r.Certs[:i], r.Certs[i+1:]...)
			return true
		}
	}
	return false
}

// SetTargets replaces the list of schemes the business is aiming at.
func (r *Register) SetTargets(targets []Target) error {
	seen := map[string]bool{}
	for _, t := range targets {
		if _, ok := r.scheme(t.Scheme); !ok {
			return fmt.Errorf("no scheme with id %q", t.Scheme)
		}
		if seen[t.Scheme] {
			return fmt.Errorf("scheme %s is listed twice", t.Scheme)
		}
		seen[t.Scheme] = true
	}
	r.Targets = append([]Target{}, targets...)
	return nil
}

// PutCustomCouncil adds or replaces a council of the owner's own.
func (r *Register) PutCustomCouncil(c Council) error {
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	c.Name = strings.TrimSpace(c.Name)
	if err := c.Validate(); err != nil {
		return err
	}
	for _, d := range DefaultCouncils() {
		if d.Code == c.Code {
			return fmt.Errorf("%s is a built-in council and cannot be redefined", c.Code)
		}
	}
	c.Custom = true
	for i := range r.CustomCouncils {
		if r.CustomCouncils[i].Code == c.Code {
			r.CustomCouncils[i] = c
			return nil
		}
	}
	r.CustomCouncils = append(r.CustomCouncils, c)
	return nil
}

// PutCustomRule adds or replaces the owner's allotment for an HS prefix.
func (r *Register) PutCustomRule(rule Rule) (Rule, error) {
	prefix, err := NormaliseHS(rule.Prefix)
	if err != nil {
		return Rule{}, err
	}
	rule.Prefix = prefix
	rule.Council = strings.ToUpper(strings.TrimSpace(rule.Council))
	rule.Note = strings.TrimSpace(rule.Note)
	if _, ok := r.CouncilIndex()[rule.Council]; !ok {
		return Rule{}, fmt.Errorf("no council with code %q", rule.Council)
	}
	rule.Custom = true
	for i := range r.CustomRules {
		if r.CustomRules[i].Prefix == prefix {
			r.CustomRules[i] = rule
			return rule, nil
		}
	}
	r.CustomRules = append(r.CustomRules, rule)
	return rule, nil
}

// RemoveCustomRule drops the owner's rule for a prefix; a built-in rule for
// the same prefix, if any, applies again.
func (r *Register) RemoveCustomRule(prefix string) bool {
	for i := range r.CustomRules {
		if r.CustomRules[i].Prefix == prefix {
			r.CustomRules = append(r.CustomRules[:i], r.CustomRules[i+1:]...)
			return true
		}
	}
	return false
}

// PutCustomScheme adds or replaces a scheme of the owner's own.
func (r *Register) PutCustomScheme(s Scheme) error {
	s.ID = strings.ToUpper(strings.TrimSpace(s.ID))
	s.Name = strings.TrimSpace(s.Name)
	if err := s.Validate(); err != nil {
		return err
	}
	for _, d := range DefaultSchemes() {
		if d.ID == s.ID {
			return fmt.Errorf("%s is a built-in scheme and cannot be redefined", s.ID)
		}
	}
	s.Custom = true
	for i := range r.CustomSchemes {
		if r.CustomSchemes[i].ID == s.ID {
			r.CustomSchemes[i] = s
			return nil
		}
	}
	r.CustomSchemes = append(r.CustomSchemes, s)
	return nil
}

// SuggestValidTo proposes an expiry for a certificate issued on issuedOn. For
// a council whose RCMC follows the Foreign Trade Policy, that is 31 March of
// the licensing year in which the validity ends: issued in FY 2024-25 with a
// five-year validity, it runs to 31 March 2029. For any other body ok is false
// and the date on the certificate is the only answer.
func (r *Register) SuggestValidTo(council string, issuedOn Date) (Date, bool) {
	c, known := r.CouncilIndex()[council]
	if !known || !c.FTPValidity || issuedOn.Zero() {
		return Date{}, false
	}
	return NewDate(issuedOn.FYStart()+r.Settings.RCMCYears, time.March, 31), true
}
