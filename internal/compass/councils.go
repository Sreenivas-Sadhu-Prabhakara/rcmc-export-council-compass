package compass

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Council is a body that issues a registration-cum-membership certificate
// (RCMC) or an equivalent exporter registration: an export promotion council,
// a commodity board, a statutory development authority, or FIEO.
type Council struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Statute is the Act that sets the body up, where there is one. Empty for
	// councils registered as companies or societies.
	Statute string `json:"statute,omitempty"`
	// MandatoryToExport marks a body whose registration is needed to export
	// its products at all, scheme or no scheme.
	MandatoryToExport bool   `json:"mandatoryToExport"`
	MandatoryNote     string `json:"mandatoryNote,omitempty"`
	// FTPValidity marks an RCMC whose validity the tool can suggest from the
	// Foreign Trade Policy's five-year, financial-year-ending rule. Where it is
	// false the tool suggests nothing and asks for the date on the certificate.
	FTPValidity bool `json:"ftpValidity"`
	// Covers is a one-line description of the products the body looks after.
	Covers string `json:"covers"`
	Custom bool   `json:"custom,omitempty"`
}

// FIEO is the fallback for products allotted to no specific council and for
// exporters of many products.
const FIEO = "FIEO"

// DefaultCouncils is the built-in list. It is deliberately short — the bodies
// the exporters this tool is for most often need — and anything else can be
// added as a custom council.
func DefaultCouncils() []Council {
	return []Council{
		{
			Code: "APEDA", Name: "Agricultural and Processed Food Products Export Development Authority",
			Kind: "Statutory development authority", Statute: "APEDA Act, 1985",
			MandatoryToExport: true,
			MandatoryNote:     "The APEDA Act requires exporters of the products in its Schedule to register with APEDA. Which products are Scheduled changes by notification — check current rules.",
			FTPValidity:       true,
			Covers:            "Fresh fruit and vegetables, meat, dairy, cereals and rice, processed foods",
		},
		{
			Code: "MPEDA", Name: "Marine Products Export Development Authority",
			Kind: "Statutory development authority", Statute: "Marine Products Export Development Authority Act, 1972",
			MandatoryToExport: true,
			MandatoryNote:     "Exporters of marine products register with MPEDA as exporters under the MPEDA Act and its rules. Enter the validity printed on your certificate.",
			Covers:            "Fish, crustaceans, molluscs and their preparations",
		},
		{
			Code: "SPICES", Name: "Spices Board India",
			Kind: "Statutory commodity board", Statute: "Spices Board Act, 1986",
			MandatoryToExport: true,
			MandatoryNote:     "Exporters of the spices in the Act's Schedule need a Certificate of Registration as Exporter of Spices (CRES) from the Board. Enter the validity printed on your CRES.",
			Covers:            "Pepper, cardamom, ginger, turmeric, chilli, seed spices and other Scheduled spices",
		},
		{
			Code: "COFFEE", Name: "Coffee Board", Kind: "Statutory commodity board", Statute: "Coffee Act, 1942",
			FTPValidity: true, Covers: "Coffee",
		},
		{
			Code: "TEA", Name: "Tea Board India", Kind: "Statutory commodity board", Statute: "Tea Act, 1953",
			FTPValidity: true, Covers: "Tea",
		},
		{
			// Kept so saved CEPCI certificates still open; it no longer issues RCMCs for cashew.
			Code: CEPCI, Name: "The Cashew Export Promotion Council of India", Kind: "Export promotion council",
			FTPValidity: true, Covers: "Not cashew RCMCs any more: " + cashewCaution,
		},
		{
			Code: "EEPC", Name: "EEPC India (Engineering Export Promotion Council)", Kind: "Export promotion council",
			FTPValidity: true, Covers: "Engineering goods: articles of iron and steel, tools, machinery, vehicles and parts",
		},
		{
			Code: "AEPC", Name: "Apparel Export Promotion Council", Kind: "Export promotion council",
			FTPValidity: true, Covers: "Readymade garments, knitted and woven",
		},
		{
			Code: "TEXPROCIL", Name: "The Cotton Textiles Export Promotion Council", Kind: "Export promotion council",
			FTPValidity: true, Covers: "Cotton yarn, fabrics and made-ups",
		},
		{
			Code: "SRTEPC", Name: "The Synthetic & Rayon Textiles Export Promotion Council", Kind: "Export promotion council",
			FTPValidity: true, Covers: "Man-made filament and staple fibre yarns and fabrics",
		},
		{
			Code: FIEO, Name: "Federation of Indian Export Organisations", Kind: "Apex body",
			FTPValidity: true, Covers: "Multi-product exporters, and products not allotted to any specific council",
		},
	}
}

var councilCode = regexp.MustCompile(`^[A-Z][A-Z0-9-]{1,15}$`)

// Validate checks a custom council before it is saved.
func (c Council) Validate() error {
	if !councilCode.MatchString(c.Code) {
		return fmt.Errorf("council code %q must be 2–16 capital letters, digits or hyphens, starting with a letter", c.Code)
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("council %s needs a name", c.Code)
	}
	return nil
}

// APEDA issues the RCMC for cashew kernels, cashewnut shell liquid and
// kardanol: DGFT Public Notice 6/2015-2020 of 14 June 2021, withdrawn and
// replaced by Public Notice 33/2015-2020 of 25 October 2022 after cashew
// joined the APEDA Act schedule on 29 July 2022 (S.O. 3515(E));
// DGFT Appendix 2T as on 23 June 2023 lists them under APEDA. A CEPCI RCMC
// issued before 14 June 2021 stayed valid only to its own expiry. Sources:
// content.dgft.gov.in Appendix 2T (23.06.2023); taxguru.in DGFT notices on
// cashew RCMCs. Checked 22 December 2026.
const CEPCI = "CEPCI"

var cashewToAPEDA = NewDate(2021, time.June, 14)

const cashewCaution = "APEDA has issued the RCMC for cashew kernels, cashewnut shell liquid and kardanol since 14 June 2021 (DGFT Public Notice 6/2015-2020, withdrawn and replaced by Public Notice 33/2015-2020 of 25 October 2022; DGFT Appendix 2T). A CEPCI RCMC issued before that date counted only until its own expiry."

// hasCashewLine reports a cashew line (HS 0801.31 or 0801.32) routed to APEDA.
func hasCashewLine(lines []LineResult) bool {
	for _, l := range lines {
		if l.Council == "APEDA" && (strings.HasPrefix(l.Product.HS, "080131") || strings.HasPrefix(l.Product.HS, "080132")) {
			return true
		}
	}
	return false
}

// cashewCertCounts reports whether a CEPCI certificate can still cover cashew:
// only one issued before 14 June 2021 (an undated one cannot be vouched for).
func cashewCertCounts(c Cert) bool { return !c.IssuedOn.Zero() && c.IssuedOn.Before(cashewToAPEDA) }

// cashewCerts drops CEPCI certificates issued on or after 14 June 2021, or
// with no issue date, and names the ones it dropped.
func cashewCerts(certs []Cert) ([]Cert, string) {
	kept, dropped := []Cert{}, []string{}
	for _, c := range certs {
		if c.Council == CEPCI && !cashewCertCounts(c) {
			dropped = append(dropped, c.Number)
			continue
		}
		kept = append(kept, c)
	}
	return kept, strings.Join(dropped, ", ")
}

// CouncilIndex looks councils up by code.
type CouncilIndex map[string]Council

// Councils returns the built-in councils plus the register's custom ones, in
// a stable order. A custom council may not shadow a built-in code.
func (r *Register) Councils() []Council {
	all := DefaultCouncils()
	all = append(all, r.CustomCouncils...)
	return all
}

// CouncilIndex indexes Councils by code.
func (r *Register) CouncilIndex() CouncilIndex {
	idx := CouncilIndex{}
	for _, c := range r.Councils() {
		idx[c.Code] = c
	}
	return idx
}

// Name is the council's full name, or the code itself if it is unknown.
func (idx CouncilIndex) Name(code string) string {
	if c, ok := idx[code]; ok {
		return c.Name
	}
	return code
}

func sortedCodes(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
