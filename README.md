# RCMC & Export-Council Compass

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer: <https://sreenivas-sadhu-prabhakara.github.io/rcmc-export-council-compass/>

A single-binary tool for Indian exporters. It maps each product line, by ITC-HS code, to the export promotion council, commodity board or development authority that registers it (APEDA, MPEDA, Spices Board, EEPC, FIEO and others); tells you which registrations you need to export at all and which RCMC to hold for scheme benefits; checks your target DGFT schemes against the RCMCs you hold on the day you plan to apply; and tracks the IEC annual update and every RCMC's validity with reminders before renewal.

It runs on your own machine, serves a small web interface from the binary, and stores everything in one local JSON file. It makes no outbound network call.

## What it does

- **Product → council.** A longest-prefix ITC-HS table: `0801.32` (cashew) goes to CEPCI though the rest of chapter 08 goes to APEDA; codes no row covers go to FIEO. Built-in rows are indicative; add councils of your own and override any row.
- **Registrations needed to export at all.** MPEDA for marine products, the Spices Board (CRES) for Scheduled spices, APEDA for its Scheduled products — each listed as missing, expired, undated or held, with the product lines that need it.
- **Which RCMC to hold for scheme benefits.** One council for everything → that council. Several → the main line's council if it carries at least 50% of export value (a setting; this is the tool's convention, not a rule), otherwise FIEO, which registers multi-product exporters.
- **Target scheme check.** Advance Authorisation, EPCG, status holder certificate, MAI assistance, or schemes you add (needing the product's council, any RCMC, or none). For each, whether an accepted RCMC is valid on the planned application date, whether one lapses in between, and a caution when the only cover is FIEO although all your lines sit under one specific council.
- **IEC annual update.** Updated, due (with days left) or overdue, against an April–June window you can change.
- **Reminders.** 90/60/30 days before each expiry (editable), the expiry day, and the IEC window — on screen and as an `.ics` calendar download.
- **Validity suggestion.** For councils that follow the Foreign Trade Policy, suggests 31 March of the licensing year in which a five-year RCMC ends. For MPEDA and the Spices Board it suggests nothing — enter the date on your certificate.

### Worked example

A Kochi exporter on 8 December 2026: black pepper (0904 11 10, ₹42 lakh), cardamom (0908 31 20, ₹18 lakh), frozen shrimp (0306 17 20, ₹20 lakh); Spices Board CRES valid to 31 January 2027; FIEO RCMC valid to 31 March 2028; IEC updated May 2026; Advance Authorisation planned for 15 February 2027.

```
Recommended RCMC  SPICES — main line 75% of export value; FIEO the alternative
Needed to export  MPEDA   missing (you export HS 03061720)
                  SPICES  CRES expires in 54 days, on 2027-01-31
Schemes           Advance Authorisation on 2027-02-15 — covered by FIEO RCMC to 2028-03-31
Reminders         2027-01-01 CRES 30 days · 2027-01-31 CRES expires · 2027-04-01 IEC window opens
```

This exact case is a test (`TestComputeWorkedExample`).

## Who it's for

Small Indian exporters without a compliance officer — agri and processed-food exporters under APEDA, spice and marine exporters, engineering goods exporters under EEPC, and textile and apparel exporters — and the CAs and freight forwarders who keep their papers.

## The named rules it implements

| Rule | Instrument | How the tool treats it |
| --- | --- | --- |
| No import or export without an Importer-Exporter Code | Foreign Trade (Development and Regulation) Act, 1992, section 7 | No IEC recorded is a red item |
| IEC details to be updated or confirmed every year, April–June; IECs not updated are de-activated | DGFT requirement (introduced 2021) | Window is a setting — *check current rules* |
| RCMC from the council concerned is needed to obtain an authorisation or other benefit under the FTP; FIEO registers multi-product exporters and unallotted products | Foreign Trade Policy 2023 and its Handbook of Procedures | Built-in schemes need the product's council or FIEO — *check current rules* |
| RCMC valid for five years, to 31 March of the final licensing year | Foreign Trade Policy Handbook of Procedures | Years are a setting; the date on the certificate wins |
| Exporters of Scheduled products register with APEDA | Agricultural and Processed Food Products Export Development Authority Act, 1985 | APEDA lines create a "needed to export" item |
| Exporters of marine products register with MPEDA | Marine Products Export Development Authority Act, 1972 | MPEDA lines create a "needed to export" item; no validity suggested |
| Exporters of Scheduled spices hold a CRES | Spices Board Act, 1986 | Spices lines create a "needed to export" item; no validity suggested |

The product-to-council rows (`internal/compass/rules.go`) are indicative mappings, not a reproduction of DGFT's list.

## Install and run

Go 1.25 or later, nothing outside the standard library.

```sh
go build -o rcmc-export-council-compass .
./rcmc-export-council-compass                       # http://127.0.0.1:8080/
./rcmc-export-council-compass -addr 127.0.0.1:8137 -data ~/exports/rcmc.json

gofmt -l . && go vet ./... && go test ./...
```

It binds to loopback. The data file is written atomically with owner-only permissions; back it up by copying it. Export values are stored as exact decimal rupee strings and handled in whole paise.

Layout: `main.go` (flags), `server.go` (JSON API + embedded `web/`), `store.go` (one JSON file), `internal/compass/` (all logic, with tests), `docs/` (the Pages explainer).

## Scope and accuracy

- **Indicative mapping.** DGFT and the councils publish which products each council looks after; the lists overlap (electronics, chemicals, processed foods) and change. The built-in table covers the councils this tool's users most often need and is deliberately short. Override any row; confirm with the council.
- **Short scheme list.** Four built-in DGFT schemes; add others. Not every export incentive requires an RCMC, and this tool does not decide eligibility for any scheme or check any scheme condition other than the RCMC.
- **APEDA Scheduled products** change by notification; the tool's APEDA rows (chapters 02, 04, 07, 08, 10, 11, 19, 20) are a starting point.
- **Not checked:** fees, the documents a council asks for, status-holder thresholds, preferential certificates of origin, or anything on the DGFT portal. The tool never contacts any portal.
- **The 50% main-line threshold** for preferring a council over FIEO is this tool's convention, editable in settings.
- **Decisions made in building it:** MPEDA and Spices Board validity is never guessed; an undated certificate is never treated as valid; a certificate is valid through the whole of its expiry date; the IEC update window considered is the latest one that has opened, and any update recorded on or after it opened satisfies it.

This is a planning aid, not legal advice.

## License

MIT — see [LICENSE](LICENSE).
