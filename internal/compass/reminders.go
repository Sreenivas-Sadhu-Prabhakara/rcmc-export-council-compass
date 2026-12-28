package compass

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// ReminderHorizonDays is how far ahead reminders are listed and exported.
const ReminderHorizonDays = 730

// Reminder is one dated nudge.
type Reminder struct {
	On     Date   `json:"on"`
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Level  Level  `json:"level"`
}

// Reminders lists every reminder from asOf to the horizon, soonest first:
// each reminder tier and the expiry day of every dated certificate, and the
// opening and closing of the IEC update windows.
func (r *Register) Reminders(asOf Date, iec IECStatus) []Reminder {
	councils := r.CouncilIndex()
	until := asOf.AddDays(ReminderHorizonDays)
	out := []Reminder{}
	add := func(rem Reminder) {
		if !rem.On.Before(asOf) && !rem.On.After(until) {
			out = append(out, rem)
		}
	}

	for _, c := range r.Certs {
		if c.ValidTo.Zero() {
			continue
		}
		name := c.Council + " registration"
		if c.Number != "" {
			name += " " + c.Number
		}
		detail := fmt.Sprintf("%s (%s) expires on %s. Renew with the council before then.", name, councils.Name(c.Council), c.ValidTo)
		if c.Council == CEPCI {
			// CEPCI no longer issues cashew RCMCs: never send the owner back to renew there.
			detail = fmt.Sprintf("%s (%s) expires on %s. Do not renew it for cashew: register with APEDA instead. %s", name, councils.Name(c.Council), c.ValidTo, cashewCaution)
		}
		for i, tier := range r.Settings.Tiers {
			level := Amber
			if i == len(r.Settings.Tiers)-1 {
				level = Red
			}
			add(Reminder{
				On: c.ValidTo.AddDays(-tier), Kind: "cert-tier", Ref: c.ID, Level: level,
				Title:  fmt.Sprintf("%s expires in %d days", name, tier),
				Detail: detail,
			})
		}
		add(Reminder{On: c.ValidTo, Kind: "cert-expiry", Ref: c.ID, Level: Red,
			Title: name + " expires today", Detail: detail})
	}

	if r.Business.IEC != "" {
		iecName := "IEC " + r.Business.IEC
		if iec.State == "due" {
			add(Reminder{On: iec.WindowCloses, Kind: "iec-close", Ref: "iec", Level: Red,
				Title:  iecName + ": annual update window closes",
				Detail: "Update or confirm the IEC on the DGFT portal today if it has not been done."})
		}
		// Every window that opens inside the horizon.
		for y := asOf.Year; y <= until.Year; y++ {
			open, closes := r.Settings.iecWindow(y)
			if !open.After(asOf) {
				continue // the current window is covered by the status itself
			}
			add(Reminder{On: open, Kind: "iec-open", Ref: "iec", Level: Amber,
				Title:  iecName + ": annual update window opens",
				Detail: fmt.Sprintf("Update or confirm the IEC on the DGFT portal between %s and %s.", open, closes)})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].On != out[j].On {
			return out[i].On.Before(out[j].On)
		}
		return out[i].Title < out[j].Title
	})
	return out
}

// WriteICS writes the reminders as an iCalendar file of all-day events, for
// the owner to import into whatever calendar they already use. stamp is the
// date the file was made, which keeps the output reproducible.
func WriteICS(w io.Writer, reminders []Reminder, stamp Date) error {
	var b strings.Builder
	line := func(s string) { b.WriteString(foldICS(s)); b.WriteString("\r\n") }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Open MSME//RCMC & Export-Council Compass//EN")
	line("CALSCALE:GREGORIAN")
	for _, rem := range reminders {
		day := strings.ReplaceAll(rem.On.String(), "-", "")
		next := strings.ReplaceAll(rem.On.AddDays(1).String(), "-", "")
		line("BEGIN:VEVENT")
		line(fmt.Sprintf("UID:%s-%s-%s@rcmc-export-council-compass", rem.Kind, rem.Ref, day))
		line("DTSTAMP:" + strings.ReplaceAll(stamp.String(), "-", "") + "T000000Z")
		line("DTSTART;VALUE=DATE:" + day)
		line("DTEND;VALUE=DATE:" + next)
		line("SUMMARY:" + escapeICS(rem.Title))
		line("DESCRIPTION:" + escapeICS(rem.Detail))
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	_, err := io.WriteString(w, b.String())
	return err
}

// escapeICS escapes TEXT values per RFC 5545.
func escapeICS(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(s)
}

// foldICS splits a content line into 75-octet pieces, never inside a UTF-8
// character, continuing each with a single space.
func foldICS(s string) string {
	if len(s) <= 75 {
		return s
	}
	var b strings.Builder
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > 0 && s[cut]&0xC0 == 0x80 { // do not split a multi-byte rune
			cut--
		}
		b.WriteString(s[:cut])
		b.WriteString("\r\n ")
		s = s[cut:]
		limit = 74 // the leading space counts
	}
	b.WriteString(s)
	return b.String()
}
