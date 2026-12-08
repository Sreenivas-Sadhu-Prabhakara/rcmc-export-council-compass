package compass

import (
	"fmt"
	"regexp"
	"strings"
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
}

// DefaultSchemes is the built-in list of DGFT schemes that rest on an RCMC.
func DefaultSchemes() []Scheme {
	return []Scheme{
		{ID: "AA", Name: "Advance Authorisation", Needs: NeedProductCouncil, Note: ftpGeneralNote},
		{ID: "EPCG", Name: "Export Promotion Capital Goods (EPCG) authorisation", Needs: NeedProductCouncil, Note: ftpGeneralNote},
		{ID: "STATUS", Name: "Status holder certificate", Needs: NeedProductCouncil, Note: ftpGeneralNote},
		{ID: "MAI", Name: "Market Access Initiative (MAI) assistance", Needs: NeedProductCouncil,
			Note: "MAI assistance to individual exporters is routed through, and conditioned on membership of, the council concerned. Check the current MAI guidelines — check current rules."},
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
