package compass

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Which RCMC a scheme will accept.
const (
	// NeedProductCouncil: an RCMC from the council concerned with the product
	// exported (or FIEO for a multi-product exporter).
	NeedProductCouncil = "product"
	// NeedAnyRCMC: any valid RCMC.
	NeedAnyRCMC = "any"
	// NeedNone: the scheme does not ask for an RCMC; listed so the owner can
	// record that they checked.
	NeedNone = "none"
)

// ftpGeneralNote is the basis shared by the built-in FTP schemes.
const ftpGeneralNote = "The Foreign Trade Policy asks an exporter applying for an authorisation or any other benefit under the FTP to hold a valid RCMC from the council concerned with the product. Confirm the current requirement in the FTP and Handbook of Procedures — check current rules."

// Scheme is a benefit or authorisation an exporter means to apply for.
type Scheme struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Needs  string `json:"needs"`
	Note   string `json:"note,omitempty"`
	Custom bool   `json:"custom,omitempty"`

	// Built-in schemes only, never saved: the first day a scheme takes
	// applications, the first day it no longer does and what replaced it, and
	// the council membership it asks for, by date.
	opensOn    Date
	closedFrom Date
	replacedBy string
	membership []datedMonths
}

// datedMonths is a number of months that applies from a date onwards.
type datedMonths struct {
	from   Date
	months int
}

// Market Access Support (MAS) under the Export Promotion Mission (Niryat Disha)
// replaced the Market Access Initiative (MAI); launched 31 December 2025, the
// government now calls MAI "erstwhile" and only clears its arrears. MAS asks
// for Export Promotion Council membership of 6 months, cut to 3 months by the
// amendment of 17 November 2026. Claims go through trade.gov.in. Checked 22
// December 2026: rules b-export-promotion-mission, f-india-export-promotion-mission.
var (
	masLaunch     = NewDate(2025, time.December, 31)
	masMembership = []datedMonths{{masLaunch, 6}, {NewDate(2026, time.November, 17), 3}}
)

// MASID is the built-in Market Access Support scheme; MAIID the closed MAI.
const (
	MASID = "EPM-MAS"
	MAIID = "MAI"
)

// membershipOn is the months of council membership the scheme asks for on day
// d, or 0 when it asks for none.
func (s Scheme) membershipOn(d Date) int {
	months := 0
	for _, m := range s.membership {
		if !d.Before(m.from) {
			months = m.months
		}
	}
	return months
}

// DefaultSchemes is the built-in list of DGFT schemes that rest on an RCMC.
func DefaultSchemes() []Scheme {
	return []Scheme{
		{ID: "AA", Name: "Advance Authorisation", Needs: NeedProductCouncil, Note: ftpGeneralNote},
		{ID: "EPCG", Name: "Export Promotion Capital Goods (EPCG) authorisation", Needs: NeedProductCouncil, Note: ftpGeneralNote},
		{ID: "STATUS", Name: "Status holder certificate", Needs: NeedProductCouncil, Note: ftpGeneralNote},
		{ID: MASID, Name: "Market Access Support (MAS), Export Promotion Mission", Needs: NeedProductCouncil,
			Note: fmt.Sprintf("Replaced the Market Access Initiative from %s. Claims go through trade.gov.in and need Export Promotion Council membership of at least %d months from %s (%d months before). Check current rules.",
				masLaunch, masMembership[1].months, masMembership[1].from, masMembership[0].months),
			opensOn: masLaunch, membership: masMembership},
		// Kept so registers that saved an MAI target still open; reported as closed from masLaunch.
		{ID: MAIID, Name: "Market Access Initiative (MAI) assistance (closed, replaced by MAS)", Needs: NeedProductCouncil,
			Note:       fmt.Sprintf("Closed to new applications: Market Access Support under the Export Promotion Mission replaced it from %s, and only MAI arrears are being cleared.", masLaunch),
			closedFrom: masLaunch, replacedBy: MASID},
	}
}

var schemeID = regexp.MustCompile(`^[A-Z][A-Z0-9-]{1,15}$`)

// Validate checks a custom scheme before it is saved.
func (s Scheme) Validate() error {
	if !schemeID.MatchString(s.ID) {
		return fmt.Errorf("scheme id %q must be 2–16 capital letters, digits or hyphens, starting with a letter", s.ID)
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("scheme %s needs a name", s.ID)
	}
	switch s.Needs {
	case NeedProductCouncil, NeedAnyRCMC, NeedNone:
		return nil
	}
	return fmt.Errorf("scheme %s: needs must be %q, %q or %q", s.ID, NeedProductCouncil, NeedAnyRCMC, NeedNone)
}

// Schemes is the built-in list plus the owner's own.
func (r *Register) Schemes() []Scheme {
	return append(DefaultSchemes(), r.CustomSchemes...)
}

func (r *Register) scheme(id string) (Scheme, bool) {
	for _, s := range r.Schemes() {
		if s.ID == id {
			return s, true
		}
	}
	return Scheme{}, false
}
