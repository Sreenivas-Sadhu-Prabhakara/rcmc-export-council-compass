package compass

import (
	"fmt"
	"sort"
	"strings"
)

// LineResult is one product line and the council it maps to.
type LineResult struct {
	Product     Product `json:"product"`
	Council     string  `json:"council"`
	CouncilName string  `json:"councilName"`
	// Source says how the council was found: "override" (set on the line),
	// "rule" (the HS rule table) or "fallback" (no rule: FIEO).
	Source        string `json:"source"`
	RulePrefix    string `json:"rulePrefix,omitempty"`
	RuleNote      string `json:"ruleNote,omitempty"`
	Mandatory     bool   `json:"mandatory"`
	MandatoryNote string `json:"mandatoryNote,omitempty"`
}

// Recommendation is which council's RCMC to hold for scheme benefits.
type Recommendation struct {
	Council     string `json:"council"`
	CouncilName string `json:"councilName"`
	// Multi is true when the product lines fall under more than one council.
	Multi bool `json:"multi"`
	// MainCouncil is the council with the largest share of export value (or,
	// with no values entered, of product lines), and MainShareBP that share in
	// basis points.
	MainCouncil  string   `json:"mainCouncil"`
	MainShareBP  int      `json:"mainShareBP"`
	Alternatives []string `json:"alternatives"`
	Reason       string   `json:"reason"`
}

// Requirement is a registration the exporter needs to export at all.
type Requirement struct {
	Council     string      `json:"council"`
	CouncilName string      `json:"councilName"`
	Reasons     []string    `json:"reasons"`
	Held        *CertStatus `json:"held"`
	// Verdict is one of: ok, missing, expired, no-expiry.
	Verdict string `json:"verdict"`
	Level   Level  `json:"level"`
	Message string `json:"message"`
}

// SchemeCheck is whether the business holds the RCMC a target scheme needs on
// the day it plans to apply.
type SchemeCheck struct {
	Scheme    Scheme      `json:"scheme"`
	PlannedOn Date        `json:"plannedOn"`
	CheckOn   Date        `json:"checkOn"`
	Accepts   []string    `json:"accepts"`
	Covered   bool        `json:"covered"`
	CoveredBy *CertStatus `json:"coveredBy"`
	Level     Level       `json:"level"`
	Message   string      `json:"message"`
	Caution   string      `json:"caution,omitempty"`
	// ReplacedBy is set when the scheme was closed on the day checked: the id
	// of the scheme that took its place, so the owner can switch in one step.
	ReplacedBy string `json:"replacedBy,omitempty"`
}

// Counts summarises the traffic lights on the report.
type Counts struct {
	Red   int `json:"red"`
	Amber int `json:"amber"`
	Green int `json:"green"`
	Grey  int `json:"grey"`
}

func (c *Counts) add(l Level) {
	switch l {
	case Red:
		c.Red++
	case Amber:
		c.Amber++
	case Green:
		c.Green++
	default:
		c.Grey++
	}
}

// Report is the whole compass reading on one day.
type Report struct {
	AsOf           Date            `json:"asOf"`
	IEC            IECStatus       `json:"iec"`
	Lines          []LineResult    `json:"lines"`
	Recommendation *Recommendation `json:"recommendation"`
	Requirements   []Requirement   `json:"requirements"`
	Schemes        []SchemeCheck   `json:"schemes"`
	Certs          []CertStatus    `json:"certs"`
	Reminders      []Reminder      `json:"reminders"`
	Counts         Counts          `json:"counts"`
}

// MapLine finds the council for one product line.
func MapLine(p Product, rules []Rule, councils CouncilIndex) LineResult {
	out := LineResult{Product: p}
	switch rule, ok := Match(rules, p.HS); {
	case p.Council != "":
		out.Council, out.Source = p.Council, "override"
	case ok:
		out.Council, out.Source, out.RulePrefix, out.RuleNote = rule.Council, "rule", rule.Prefix, rule.Note
	default:
		out.Council, out.Source = FIEO, "fallback"
	}
	out.CouncilName = councils.Name(out.Council)
	if c, ok := councils[out.Council]; ok && c.MandatoryToExport {
		out.Mandatory, out.MandatoryNote = true, c.MandatoryNote
	}
	return out
}

// Recommend picks the council whose RCMC to hold for scheme benefits. One
// council for everything: that council. Several: the main line's council if
// its share of export value reaches thresholdBP, otherwise FIEO, which takes
// multi-product exporters. Lines with no council of their own count as FIEO.
func Recommend(lines []LineResult, councils CouncilIndex, thresholdBP int) *Recommendation {
	if len(lines) == 0 {
		return nil
	}
	value := map[string]Paise{}
	count := map[string]int{}
	var total Paise
	for _, l := range lines {
		value[l.Council] += l.Product.ExportValue
		count[l.Council]++
		total += l.Product.ExportValue
	}
	codes := make([]string, 0, len(count))
	for code := range count {
		codes = append(codes, code)
	}
	// Largest first; ties by code so the answer does not wobble.
	weight := func(code string) int64 {
		if total > 0 {
			return int64(value[code])
		}
		return int64(count[code])
	}
	sort.Slice(codes, func(i, j int) bool {
		if weight(codes[i]) != weight(codes[j]) {
			return weight(codes[i]) > weight(codes[j])
		}
		return codes[i] < codes[j]
	})
	main := codes[0]
	share := 10000
	if total > 0 {
		share = int(int64(value[main]) * 10000 / int64(total))
	} else {
		share = count[main] * 10000 / len(lines)
	}
	rec := &Recommendation{MainCouncil: main, MainShareBP: share, Multi: len(codes) > 1, Alternatives: []string{}}

	switch {
	case !rec.Multi:
		rec.Council = main
		if main == FIEO {
			rec.Reason = "None of your product lines is allotted to a specific council, so FIEO is the council for your RCMC."
		} else {
			rec.Reason = fmt.Sprintf("Every product line falls under %s, so hold its RCMC.", councils.Name(main))
		}
	case main != FIEO && share >= thresholdBP:
		rec.Council = main
		rec.Alternatives = append(rec.Alternatives, FIEO)
		rec.Reason = fmt.Sprintf("Your products fall under %d councils. %s covers your main line (%s of export value), so its RCMC is the natural one; FIEO registers multi-product exporters and is the alternative.",
			len(codes), councils.Name(main), formatBP(share))
	default:
		rec.Council = FIEO
		if main != FIEO {
			rec.Alternatives = append(rec.Alternatives, main)
		}
		rec.Reason = fmt.Sprintf("Your products fall under %d councils and no single council's line reaches %s of export value, so FIEO, which registers multi-product exporters, is the natural RCMC.",
			len(codes), formatBP(thresholdBP))
	}
	rec.CouncilName = councils.Name(rec.Council)
	return rec
}

// formatBP renders basis points as a percentage: 6250 → "62.5%".
func formatBP(bp int) string {
	whole, frac := bp/100, bp%100
	switch {
	case frac == 0:
		return fmt.Sprintf("%d%%", whole)
	case frac%10 == 0:
		return fmt.Sprintf("%d.%d%%", whole, frac/10)
	}
	return fmt.Sprintf("%d.%02d%%", whole, frac)
}

// bestCert picks, among certs from the given councils, the one valid on day d
// that runs longest; failing that, the one that ran or runs latest. ok is false
// when no certificate from those councils exists at all.
func bestCert(certs []Cert, accept map[string]bool, d Date) (Cert, bool) {
	var best Cert
	found, bestValid := false, false
	for _, c := range certs {
		if !accept[c.Council] {
			continue
		}
		valid := c.ValidOn(d)
		switch {
		case !found:
		case valid && !bestValid:
		case valid == bestValid && c.ValidTo.After(best.ValidTo):
		default:
			continue
		}
		best, found, bestValid = c, true, valid
	}
	return best, found
}

// oldestIssued is the accepted certificate in force on day d with the earliest
// issue date; false when none of them has an issue date.
func oldestIssued(certs []Cert, accept map[string]bool, d Date) (Cert, bool) {
	var best Cert
	found := false
	for _, c := range certs {
		if accept[c.Council] && c.ValidOn(d) && !c.IssuedOn.Zero() && (!found || c.IssuedOn.Before(best.IssuedOn)) {
			best, found = c, true
		}
	}
	return best, found
}

// Compute reads the whole register on day asOf.
func (r *Register) Compute(asOf Date) Report {
	councils := r.CouncilIndex()
	rules := r.Rules()
	tiers := r.Settings.Tiers
	out := Report{
		AsOf:         asOf,
		IEC:          IECOn(r.Business, r.Settings, asOf),
		Lines:        []LineResult{},
		Requirements: []Requirement{},
		Schemes:      []SchemeCheck{},
		Certs:        []CertStatus{},
	}
	out.Counts.add(out.IEC.Level)

	for _, p := range r.Products {
		out.Lines = append(out.Lines, MapLine(p, rules, councils))
	}
	out.Recommendation = Recommend(out.Lines, councils, r.Settings.MainLineShareBP)

	// Registrations needed to export at all, one per council.
	reasons := map[string][]string{}
	for _, l := range out.Lines {
		if l.Mandatory {
			label := "HS " + l.Product.HS
			if l.Product.Description != "" {
				label += " " + l.Product.Description
			}
			reasons[l.Council] = append(reasons[l.Council], "You export "+label)
		}
	}
	for _, code := range sortedCodes(keysOf(reasons)) {
		req := Requirement{Council: code, CouncilName: councils.Name(code), Reasons: reasons[code]}
		cert, ok := bestCert(r.Certs, map[string]bool{code: true}, asOf)
		switch {
		case !ok:
			req.Verdict, req.Level = "missing", Red
			req.Message = fmt.Sprintf("No registration with %s recorded. %s", req.CouncilName, councils[code].MandatoryNote)
		default:
			st := StatusOf(cert, councils, tiers, asOf)
			req.Held = &st
			switch {
			case cert.ValidTo.Zero():
				req.Verdict, req.Level, req.Message = "no-expiry", Grey, st.Message
			case st.State == "expired":
				req.Verdict, req.Level = "expired", Red
				req.Message = fmt.Sprintf("Your %s registration %s. Renew it before the next shipment.", code, strings.ToLower(st.Message[:1])+st.Message[1:])
			default:
				req.Verdict, req.Level, req.Message = "ok", st.Level, st.Message
			}
		}
		out.Counts.add(req.Level)
		out.Requirements = append(out.Requirements, req)
	}

	for _, t := range r.Targets {
		s, ok := r.scheme(t.Scheme)
		if !ok {
			continue
		}
		check := r.checkScheme(s, t, out.Lines, out.Recommendation, councils, asOf)
		out.Counts.add(check.Level)
		out.Schemes = append(out.Schemes, check)
	}

	for _, c := range r.Certs {
		st := StatusOf(c, councils, tiers, asOf)
		if c.Council == CEPCI && st.State != "expired" {
			st.Message += ". Not an RCMC for cashew unless issued before 14 June 2021: APEDA issues those"
			if st.Level == Green && !cashewCertCounts(c) {
				st.Level = Amber
			}
		}
		out.Certs = append(out.Certs, st)
	}
	sort.SliceStable(out.Certs, func(i, j int) bool { return worse(out.Certs[i], out.Certs[j]) })

	out.Reminders = r.Reminders(asOf, out.IEC)
	return out
}

func keysOf(m map[string][]string) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

// worse orders the certificate board: expired first, then soonest to expire,
// with undated ones last.
func worse(a, b CertStatus) bool {
	if a.Cert.ValidTo.Zero() != b.Cert.ValidTo.Zero() {
		return !a.Cert.ValidTo.Zero()
	}
	return a.DaysLeft < b.DaysLeft
}

func (r *Register) checkScheme(s Scheme, t Target, lines []LineResult, rec *Recommendation, councils CouncilIndex, asOf Date) SchemeCheck {
	check := SchemeCheck{Scheme: s, PlannedOn: t.PlannedOn, CheckOn: t.PlannedOn, Accepts: []string{}}
	if check.CheckOn.Zero() {
		check.CheckOn = asOf
	}
	when := "on " + check.CheckOn.String()
	if t.PlannedOn.Zero() {
		when = "today"
	}
	if !s.closedFrom.Zero() && !check.CheckOn.Before(s.closedFrom) {
		next, _ := r.scheme(s.replacedBy)
		check.Level, check.ReplacedBy = Red, s.replacedBy
		check.Message = fmt.Sprintf("%s takes no new applications %s: it closed on %s and %s replaced it. Switch this target to %s.", s.Name, when, s.closedFrom, next.Name, next.Name)
		return check
	}
	if !s.opensOn.Zero() && check.CheckOn.Before(s.opensOn) {
		check.Level = Grey
		check.Message = fmt.Sprintf("%s starts on %s, after the date you plan to apply (%s).", s.Name, s.opensOn, check.CheckOn)
		return check
	}

	accept := map[string]bool{}
	switch s.Needs {
	case NeedNone:
		check.Covered, check.Level = true, Green
		check.Message = "Recorded as not needing an RCMC."
		return check
	case NeedAnyRCMC:
		for code := range councils {
			accept[code] = true
		}
	default:
		if len(lines) == 0 {
			check.Level = Grey
			check.Message = "Add your product lines to see which council's RCMC this scheme needs."
			return check
		}
		for _, l := range lines {
			accept[l.Council] = true
		}
		accept[FIEO] = true
	}
	check.Accepts = sortedCodes(accept)
	if s.Needs == NeedAnyRCMC {
		check.Accepts = []string{"any"}
	}
	certs, setAside := r.Certs, ""
	if s.Needs == NeedProductCouncil && !accept[CEPCI] && hasCashewLine(lines) {
		// A CEPCI RCMC issued before APEDA took over cashew keeps counting until its own expiry.
		accept[CEPCI] = true
		certs, setAside = cashewCerts(r.Certs)
	}

	cert, found := bestCert(certs, accept, check.CheckOn)
	if found && cert.ValidOn(check.CheckOn) {
		st := StatusOf(cert, councils, r.Settings.Tiers, asOf)
		check.Covered, check.CoveredBy, check.Level = true, &st, Green
		check.Message = fmt.Sprintf("Covered %s by %s RCMC %s, valid to %s.", when, cert.Council, cert.Number, cert.ValidTo)
		if st.Level == Red && st.State != "expired" {
			check.Level = Amber
		}
		if s.Needs == NeedProductCouncil && cert.Council == FIEO && rec != nil && !rec.Multi && rec.MainCouncil != FIEO {
			check.Caution = fmt.Sprintf("FIEO's RCMC is meant for multi-product exporters and products with no council of their own. All your lines fall under %s — confirm this scheme accepts FIEO's RCMC.", councils.Name(rec.MainCouncil))
		}
		if cert.Council == CEPCI && !cert.IssuedOn.Before(cashewToAPEDA) {
			check.Caution = cashewCaution
		}
		if months := s.membershipOn(check.CheckOn); months > 0 {
			// Membership counts from the oldest accepted RCMC in force, not from the one that covers longest.
			member, dated := oldestIssued(certs, accept, check.CheckOn)
			switch {
			case !dated:
				check.Level = Amber
				check.Caution = fmt.Sprintf("%s needs %d months of council membership by the day you apply. Enter the issue date of %s RCMC %s to check it.", s.Name, months, cert.Council, cert.Number)
			case member.IssuedOn.AddMonths(months).After(check.CheckOn):
				check.Covered, check.Level = false, Amber
				check.Message = fmt.Sprintf("%s needs %d months of council membership by the day you apply (%s). %s RCMC %s was issued on %s, so it reaches %d months on %s. Count earlier membership of the same council if you had it — check with the council.",
					s.Name, months, check.CheckOn, member.Council, member.Number, member.IssuedOn, months, member.IssuedOn.AddMonths(months))
			}
		}
		return check
	}

	target := ""
	if rec != nil {
		target = rec.Council
	}
	if s.Needs == NeedAnyRCMC && target == "" {
		target = FIEO
	}
	// Held, valid now, but lapses before the application date.
	if now, ok := bestCert(certs, accept, asOf); ok && now.ValidOn(asOf) {
		st := StatusOf(now, councils, r.Settings.Tiers, asOf)
		check.CoveredBy, check.Level = &st, Amber
		check.Message = fmt.Sprintf("%s RCMC %s lapses on %s, before you apply on %s. Renew it first.", now.Council, now.Number, now.ValidTo, check.CheckOn)
		return check
	}
	check.Level = Red
	if found {
		st := StatusOf(cert, councils, r.Settings.Tiers, asOf)
		check.CoveredBy = &st
		check.Message = fmt.Sprintf("Your %s RCMC %s is not valid %s (%s). Renew it with %s.", cert.Council, cert.Number, when, strings.ToLower(st.Message[:1])+st.Message[1:], councils.Name(cert.Council))
		return check
	}
	check.Message = fmt.Sprintf("No RCMC from an accepted council is recorded. Register with %s.", councils.Name(target))
	if setAside != "" {
		check.Caution = fmt.Sprintf("Your CEPCI RCMC %s is not counted for cashew: %s", setAside, cashewCaution)
	}
	return check
}
