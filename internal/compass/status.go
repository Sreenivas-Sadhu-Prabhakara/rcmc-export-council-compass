package compass

import "fmt"

// Level is a traffic light.
type Level string

const (
	Green Level = "green"
	Amber Level = "amber"
	Red   Level = "red"
	Grey  Level = "grey"
)

// CertStatus is one certificate's position on a given day.
type CertStatus struct {
	Cert        Cert   `json:"cert"`
	CouncilName string `json:"councilName"`
	Level       Level  `json:"level"`
	// State is one of: valid, renew-soon, renew-now, expired, no-expiry.
	State string `json:"state"`
	// DaysLeft counts to the expiry date; 0 on the last valid day, negative
	// once it has passed. Meaningless when State is no-expiry.
	DaysLeft int    `json:"daysLeft"`
	Message  string `json:"message"`
}

// ValidOn reports whether a certificate is in force on day d. A certificate
// is valid through the whole of its expiry date. One with no expiry recorded
// is never treated as valid: nobody can vouch for a date that was not typed.
func (c Cert) ValidOn(d Date) bool {
	if c.ValidTo.Zero() {
		return false
	}
	if !c.IssuedOn.Zero() && d.Before(c.IssuedOn) {
		return false
	}
	return !d.After(c.ValidTo)
}

// StatusOf grades a certificate on day asOf against the reminder tiers
// (furthest first).
func StatusOf(c Cert, councils CouncilIndex, tiers []int, asOf Date) CertStatus {
	out := CertStatus{Cert: c, CouncilName: councils.Name(c.Council)}
	if c.ValidTo.Zero() {
		out.Level, out.State = Grey, "no-expiry"
		out.Message = "No expiry date recorded — enter the date printed on the certificate"
		return out
	}
	out.DaysLeft = asOf.DaysUntil(c.ValidTo)
	nearest, furthest := 0, 0
	if len(tiers) > 0 {
		furthest, nearest = tiers[0], tiers[len(tiers)-1]
	}
	switch {
	case out.DaysLeft < 0:
		out.Level, out.State = Red, "expired"
		out.Message = fmt.Sprintf("Expired %d day%s ago, on %s", -out.DaysLeft, plural(-out.DaysLeft), c.ValidTo)
	case out.DaysLeft <= nearest:
		out.Level, out.State = Red, "renew-now"
		out.Message = fmt.Sprintf("Expires in %d day%s, on %s — renew now", out.DaysLeft, plural(out.DaysLeft), c.ValidTo)
	case out.DaysLeft <= furthest:
		out.Level, out.State = Amber, "renew-soon"
		out.Message = fmt.Sprintf("Expires in %d days, on %s — start the renewal", out.DaysLeft, c.ValidTo)
	default:
		out.Level, out.State = Green, "valid"
		out.Message = fmt.Sprintf("Valid to %s (%d days)", c.ValidTo, out.DaysLeft)
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// IECStatus is where the annual IEC update stands on a given day.
type IECStatus struct {
	IEC   string `json:"iec"`
	Level Level  `json:"level"`
	// State is one of: missing, updated, due, overdue, not-yet-due.
	State        string `json:"state"`
	WindowOpens  Date   `json:"windowOpens"`
	WindowCloses Date   `json:"windowCloses"`
	// NextWindowOpens is the start of the following year's window.
	NextWindowOpens Date   `json:"nextWindowOpens"`
	Message         string `json:"message"`
}

// iecWindow is the update window in calendar year y.
func (s Settings) iecWindow(y int) (Date, Date) {
	open := NewDate(y, s.IECUpdateFrom, 1)
	closes := NewDate(y, s.IECUpdateTo+1, 1).AddDays(-1) // last day of the closing month
	return open, closes
}

// IECOn grades the annual IEC update on day asOf. The window considered is
// the latest one that has opened by asOf. An update on or after that window
// opened satisfies it; an IEC issued after the window opened is not due until
// the next one.
func IECOn(b Business, s Settings, asOf Date) IECStatus {
	out := IECStatus{IEC: b.IEC}
	if b.IEC == "" {
		out.Level, out.State = Red, "missing"
		out.Message = "No IEC recorded. An export needs an Importer-Exporter Code from the DGFT."
		return out
	}
	year := asOf.Year
	open, closes := s.iecWindow(year)
	if asOf.Before(open) {
		year--
		open, closes = s.iecWindow(year)
	}
	out.WindowOpens, out.WindowCloses = open, closes
	out.NextWindowOpens, _ = s.iecWindow(year + 1)

	switch {
	case !b.IECIssuedOn.Zero() && !b.IECIssuedOn.Before(open):
		out.Level, out.State = Green, "not-yet-due"
		out.Message = fmt.Sprintf("Issued after the %d update window opened; the first annual update falls in the window opening %s", year, out.NextWindowOpens)
	case !b.IECUpdatedOn.Zero() && !b.IECUpdatedOn.Before(open):
		out.Level, out.State = Green, "updated"
		out.Message = fmt.Sprintf("Updated on %s for %d; the next window opens %s", b.IECUpdatedOn, year, out.NextWindowOpens)
	case !asOf.After(closes):
		left := asOf.DaysUntil(closes)
		out.Level, out.State = Amber, "due"
		out.Message = fmt.Sprintf("The %d annual update is due: the window closes %s (%d day%s). Update or confirm the IEC on the DGFT portal, even if nothing changed.", year, closes, left, plural(left))
	default:
		out.Level, out.State = Red, "overdue"
		out.Message = fmt.Sprintf("No update recorded in the %d window (%s to %s). An IEC not updated may be de-activated — update it on the DGFT portal, then record the date here.", year, open, closes)
	}
	return out
}
