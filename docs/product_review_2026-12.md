# Product review — Obce v kostce web app (2026-12-01)

Audience: coding agents picking up work on this repo. Human-readable version: `docs/product_review_2026-12.html`.

Scope: the Go web app (`web/`, http://localhost:8080). The static demo (`demo/`) was removed in this
round at the owner's request; do not recreate it. Primary users are non-technical and semi-technical
people in municipalities (starosta, zastupitel, referent rozvoje), secondarily journalists/researchers.

Method: three persona walkthroughs (mayor of a 616-person village — Radešínská Svratka 596531;
strategy officer of an ORP town — Žďár nad Sázavou 595209; opposition councillor — Bystřice pod
Hostýnem 588393 — and a regional journalist), one technical QA pass, one desk-research pass on
comparable tools in CZ and abroad, plus headless-Chrome screenshots at 1280px and 390px.
`go test ./...` and `uv run pytest` (7 tests) pass.

## Verdict

The core is sound: search → comparison → dashboard is fast (3 clicks), URLs are shareable permalinks,
every chart has Graf/Tabulka, CSV and PNG, numbers match ČSÚ exactly at obec, ORP, kraj, ČR and
custom-set level (spot-checked against the DataStat API), and release metadata in the DB is thorough.

It does **not yet work for the primary audience**. The dashboard is a wall of 10 neutral charts with no
text: a mayor has to interpret index charts, ‰ rates and 3-year moving averages unaided, and small
obce get misleading noise. The analyst can't cite correctly (wrong "Aktualizováno" date, no definitions).
The journalist can't answer "which obce shrank most" at all. Several datasets already in the DB
(finance, business register, unemployment, housing, land use) are invisible in the UI.

## Backlog

IDs are stable; reference them in commits. Severity: B = blocker for the primary audience,
M = major, m = minor.

### Data correctness

| ID | Sev | Problem | Evidence / location | Fix |
|---|---|---|---|---|
| D1 | M | "Aktualizováno" on every chart and PNG is the request date, not the data release date. Users will cite the wrong date. | `web/dash/chart.go:73` `LastUpdated: time.Now()` | Use the latest `release.published_at` of the series in the chart; label it "Data ČSÚ zveřejněna …". Also show the last data year ("data za rok 2025"). |
| D2 | M | 14 merged/abolished obce (e.g. Malesice 559199, Lhota 557978, old-code Častolovice 544311) and 4 military újezdy (Hradiště 555177, Boletice, Libavá, Březina; 0 inhabitants) appear in search with stale data and no ORP. "Česko" counts 6271 obcí vs ČSÚ 6258. | `web/obce/obce.go:67-74` loads every `municipality` row | Add validity (valid_from/valid_to or `active`) to `municipality`; exclude inactive from search, size bands and "Česko"; keep them reachable by direct URL with a "zaniklá obec, sloučena s …" banner. Decide separately whether újezdy belong in the directory. |
| D3 | M | Group rates are biased when members lack a value: numerator sums only obce with data, denominator includes all. E.g. ČR 2024 natural increase covers 6256 obce vs 6258 for population. `n_values` is never read. | `web/obce/values.go:30-34`; note text `web/handlers.go:308` | Select `n_values`; compute rates over members that have both numerator and denominator, or flag the group-year as incomplete when `n_values < members`. Surface the count in the table view. |
| D4 | M | One missing component blanks the whole year: Rychnov nad Kněžnou 576069 lacks 2024 natural increase, so the growth chart drops 2024 entirely (including the migration that exists) and the 3-year rates for 2024–25. No visible note. | `web/dash/demografie.go` | Draw available components; mark gaps explicitly. Investigate ingestion — population figures imply −35, so the source value may exist. |
| D5 | m | Known series breaks not annotated: 2021 census rebasing; 2022–23 registration of Ukrainian temporary-protection holders (inflates "growth" — a mayor can misuse it). Unexplained large spikes (e.g. NMNM 2009 net migration ≈ −260). | population and migration charts | Add a per-indicator `breaks` table (year + short Czech note) and render as chart annotations + text caveat. |
| D6 | m | The xlsx contains two different tables both titled "Počet obyvatel k 31. 12." (two sources). | `web/export/xlsx.go:45` | Disambiguate titles or drop the secondary one. |
| D7 | m | Praha's default comparison is itself (1-obec kraj/okres); no SO ORP, no městské části. | `/obec/554782/vyber` | Special-case Praha: default to ČR + statutory cities band; plan MČ data later. |

### Comprehension (primary audience)

| ID | Sev | Problem | Fix |
|---|---|---|---|
| C1 | B | No narrative text at all. Users must write the takeaways themselves; the main use (zpravodaj paragraph, council podklad, grant justification) is unserved. | Generated summary — see "Narrative design" below. |
| C2 | M | Small-obec noise: Vysoká Lhota (16 inh.) shows +190 ‰ net migration; Radešín (126 inh.) swings −81…+118 ‰ and stretches the axis so the ORP/kraj lines flatten; for a 600-person village most growth bars are 0–2 people shown as "−0.16 %". No warning. | "Small-obec mode" below ~1 000 inh.: absolute counts and 5-year sums instead of ‰; visible caveat; clamp or exclude individual obce lines whose range would dominate the y-axis (with a note). |
| C3 | M | Index chart "rok 2000 = 100" is misread as people. | Lead with absolute and % change in text; keep index chart but subtitle it in words ("100 = stav v roce 2000; 95 = o 5 % méně"). |
| C4 | M | Jargon unexplained: SO ORP, index závislosti, saldo migrace, ‰, klouzavý průměr, "četnostní jednotka". Methodology hidden behind hover-only "ⓘ Poznámka k datům" (unreachable on touch for most users). | Glossary page "Jak číst grafy"; inline one-sentence explanations under section headings; make notes visible text, not tooltips. |
| C5 | M | Indicators that grant forms actually ask for are missing from the page: births (counts), 0–5 / 80+ age bands, index stáří, průměrný věk. OBY06A 5-year bands and average age are already loaded. | Add charts; "Index stáří" alongside or instead of dependency ratio. |
| C6 | m | Chart titles are neutral labels ("Populační růst" for a shrinking town). | Generated takeaway titles (see narrative design), neutral label as subtitle. |

### Comparison & exploration

| ID | Sev | Problem | Fix |
|---|---|---|---|
| E1 | B (journalists) / M | No ranking/outlier view. "Which obce in the kraj shrank most?" is unanswerable; `/clenove/` lists names without values; max 6 lines. | Ranking table per group (kraj/ORP/size band) × indicator, sortable, with the selected obec highlighted and percentile shown; link from each chart ("Pořadí v kraji"). Later a choropleth map. |
| E2 | M | No neighbour suggestions; user must know and search names one by one. Custom-group builder ("sečte se do jedné čáry") too technical for mayors. | Suggest adjacent obce (needs RÚIAN adjacency or centroid distance) and "similar obce in the same ORP"; one-click add. |
| E3 | M | Size bands are the only "similar obce" notion. | Statistical peer groups (cluster on size, age structure, distance to ORP centre, tax revenue per capita) — cf. Kolada, KOSTRA, CIPFA, Wegweiser Demografietypen. |
| E4 | m | Saved custom groups can't be edited; can't add a whole ORP into a group; obec can be compared with itself (duplicate line); member lists not sorted in Czech collation; search capped at 20 results without a "more" hint. | — |
| E5 | m | 6-line cap blocks the common "4 peers + ORP + kraj + ČR" setup. | Raise to ~8 with a palette check, or allow a "peer set shown as band (min–max)" line. |

### Export, citation, sharing

| ID | Sev | Problem | Fix |
|---|---|---|---|
| X1 | M | Definitions (all 53 filled in DB) never reach UI, JSON or xlsx. | Show in table view / glossary; add to xlsx Info and per-table header. |
| X2 | M | xlsx is hard to use: ~30 tables stacked on one sheet with blank rows; unrounded values in General format; custom group appears as "vlastní skupina (5 obcí)" without members or a link back; "za skupiny se nepočítá" unexplained; three themes (Nezaměstnanost, Bydlení, Využití půdy) present that the UI doesn't show; sheet dimension tag is "A1". | Add a tidy long-format "Data" sheet (obec/group, indicator, breakdown, year, value, unit, source, release date) for pivots; list group members and the permalink on Info; number formats; a "Souhrn" sheet with headline figures. |
| X3 | M | No API / bulk download (`/api` → 404). Spec layer 5. | Read-only JSON/CSV endpoints mirroring chart data + a bulk dump per dataset release. |
| X4 | M | PNG export has no site name, URL, dataset code or data year (Charta `address`/`logo` unset in `web/static/charts.js`). Charts get reused in zpravodaje and press without provenance. | Set Charta branding; footer "Zdroj: ČSÚ, OBY01B01 (zveřejněno …) · obcevkostce.cz/…". |
| X5 | M | No OG/meta description tags; links shared on Facebook/WhatsApp have no preview. `<title>` on home is "Obce v kostce · Obce v kostce". | Per-obec OG title/description; ideally a generated OG image of the headline chart. |
| X6 | m | No ready-to-paste citation sentence; no print/Word one-pager. | "Citovat" button; printable summary page (also serves C1). |
| X7 | m | No embed (iframe) for town websites and media. | `/embed/…` chart route. |

### Hygiene

| ID | Sev | Problem | Fix |
|---|---|---|---|
| H1 | m | Errors are bare text, mixed language: English "404 page not found"; "Neplatné srovnání: invalid selection: …" (`web/handlers.go:157`); `/obec/{id}/` without selection → 404 instead of redirect to `/vyber`; unknown `/clenove/…` → 200 empty; `/obec/0596230/vyber` → 200 duplicate. | Czech error page with search box; redirects; canonical ids. |
| H2 | m | Accessibility: search/name inputs lack `<label>` (`web/views/pick.templ:23,108,111,112`); "+", "×", "(?)" lack accessible names; search results lack `aria-live`. Good: `lang="cs"`, heading order, contrast, table alternative for charts. | — |
| H3 | m | ~662 kB uncompressed JS/CSS on dashboard (d3 280 kB, plot 209 kB); no gzip, no cache headers; favicon and robots.txt 404. Uncached dashboard 1.0–2.5 s; chart cache unbounded. | gzip middleware, immutable cache headers on `/static` and `/lib`, LRU cap. |
| H4 | m | Comparison picker on `/vyber` relies on Alpine to pre-tick ORP + kraj; without JS (and for crawlers/curl) it shows "Nic nevybráno." | Render the defaults server-side. |

## Narrative design (C1, C6)

Problem: the takeaway differs for each of ~6 250 obce and for each comparison the user picks, so
text can't be hand-written. Recommended approach: **deterministic, rule-based generation** from
computed facts. Not an LLM at request time — every sentence must be traceable to numbers on the
page, and the same page will be read by a mayor and by their opposition.

1. **Fact extraction** (Go, per theme, per obec × selection; cache like charts). A fixed catalogue of
   fact types, each a struct with the numbers it used:
   - `level` — latest value + year (e.g. 616 obyvatel k 31. 12. 2025).
   - `change` — absolute and % change over 5 / 10 / 25 years; also for comparison items.
   - `relative` — gap vs each comparison item ("rostla rychleji než ORP": obec +6 %, ORP −1.5 %).
   - `rank` — percentile/rank within ORP, kraj, size band (from `group_observation` members).
   - `crossover` — two series crossed (65+ now outnumber 0–14; year it happened).
   - `streak` — n consecutive years of decline/growth.
   - `driver` — decomposition (growth = natural increase + migration; which dominated over 5 years).
   - `break` — a known series break inside the window (2021 census, 2022 refugees) → caveat.
2. **Salience scoring.** Each fact gets a score: |deviation from peers| in percentile terms, magnitude,
   recency, and a penalty when the underlying counts are small. Keep the top 3–4, at most one per
   fact type, always including a `level` fact first.
3. **Czech templates.** One or two templates per fact type with slots; handle plural forms
   (1 / 2–4 / 5+ obyvatel/obyvatelé), "o X % více/méně", rounding rules (no "0,16 %": below
   a threshold say "počet obyvatel se téměř nezměnil"). Avoid declining obec names — use the
   nominative in a fixed frame ("Obec Radešínská Svratka měla …") or "obec/město" pronouns.
4. **Guardrails.**
   - Small-obec mode (< ~1 000 inh.): counts and multi-year sums only, never ‰; append a fixed
     caveat ("Malá čísla: meziroční výkyvy o několik lidí nejsou trend.").
   - Neutral, descriptive verbs only (roste/klesá/je vyšší než); no evaluative words (lepší/horší,
     bohužel, příznivý).
   - Suppress a `relative`/`rank` fact when the group is incomplete (`n_values` < members, see D3).
   - Insert `break` caveats automatically when the window spans one.
5. **Rendering.** A "Shrnutí" box at the top of each theme page: 3–5 sentences, each linking to its
   chart (anchor) and showing its numbers on hover/tap; a "Zkopírovat text" button that copies
   plain text plus a citation line. Chart titles become the takeaway of their top fact
   ("Podíl seniorů se od roku 2000 téměř zdvojnásobil (11 % → 18 %)") with the neutral label as
   subtitle.
6. **Text follows the user's comparison.** Facts are computed against the selection in the URL;
   if the selection is empty or only individual obce, use ORP and kraj as the default baseline.
7. **Testing.** Golden-file tests for a fixed panel of obce: tiny (Vysoká Lhota), small (Radešínská
   Svratka), mid (Bystřice pod Hostýnem), ORP town (Žďár n. S.), statutory city, Praha, an obec with
   missing data (Rychnov 576069). Review the generated texts with a real starosta before launch.
8. **Optional LLM use**, offline only: draft template variants, or produce a review sample for
   tone; never generate per-obec numbers.

Worked example (Radešínská Svratka 596531, vs ORP Nové Město na Moravě and kraj):
> Obec měla k 31. 12. 2025 celkem 616 obyvatel, o 36 (6 %) více než v roce 2000. ORP Nové Město
> na Moravě za stejnou dobu ubylo 1,5 % obyvatel. Děti do 14 let tvoří 18 % obyvatel, víc než
> v ORP (16 %) i kraji (15 %). Lidí nad 65 let přibylo z 63 na 108. V obci se rodí 7–8 dětí
> ročně a zhruba stejně lidí zemře, o růstu tak rozhoduje stěhování. *Malá čísla: meziroční výkyvy
> o několik lidí nejsou trend.*

Precedents: ONS "How your area has changed in 10 years: Census 2021" (templated article per local
authority); RADAR / PA Media automated local news; Wegweiser Kommune plain-language
Demografietyp descriptions; USAFacts plain-language state pages.

## Expansion: policy areas

Low-hanging fruit first: **already loaded in the DB but not in the UI** — `FIN01A` (Hospodaření
obcí), `RES01ROBCE`/`RES02ROBCE` (business register), `REGUAP` (unemployment `5973UAP`, housing
`3103UAP`/`3113UAP`, land use `4582UAP`/`5594UAP`). Configured in `ingest/czso/datasets.yaml` but not
loaded: housing construction, social services, tourism, census (SLD*), elections (VOL*).

Prioritised by municipal competence (samostatná působnost first) and data availability:

| # | Theme | Key indicators | Source (granularity, freq.) | Feasibility |
|---|---|---|---|---|
| 1 | Finance & debt | revenue & tax revenue per capita; capital spending share; operating balance; debt per capita and debt / 4-yr avg revenue (60 % rule, z. 23/2017); grants as % of revenue; financial-health traffic light (cf. INEKO −3…+3, KDZ Quicktest) | MF Monitor státní pokladny (obec, quarterly/annual) + `FIN01A` | easy–medium |
| 2 | Housing & development | dwellings completed/started per 1 000 (5-yr sum); vacancy & stock age (SLDB 2021); building permits; land-use change; prices | ČSÚ DataStat/MOS (obec, annual), SLDB, ČÚZK; prices ČSÚ (okres) | easy (prices hard) |
| 3 | Labour market | podíl nezaměstnaných; long-term (12m+); seekers per vacancy; 50+/under-25 | ČSÚ obec series 2015–2024 (already loaded); since 2025 MPSV open data https://data.mpsv.cz — **verify obec breakdown** | easy–medium |
| 4 | Education (MŠ/ZŠ capacity) | places vs children 3–5 / 6–14; pupils per class; out-commuting pupils; cost per pupil (Monitor); ČŠI findings | MŠMT rejstřík + statistical returns (school), ČŠI InspIS; combine with births/projections | medium |
| 5 | Waste, land, air | mixed waste kg/cap; sorting rate (drives landfill-fee discount under the 2021 waste act); waste cost per capita (Monitor §3722/3725); land shares; air-limit exceedance; drought | ISOH/MŽP (obec, annual), ČÚZK, ČHMÚ grids, InterSucho | medium |
| 6 | Social situation & debt | ISV score; people in exekuce per 100 adults; housing-allowance / hmotná nouze recipients; social-service capacity per 65+ | MMR ISV (obec; **latest 2023, continuation uncertain**); EKČR (**kraj/okres only**); Mapa zadlužení (**ORP only**); MPSV | medium–hard |
| 7 | Health access | GPs, paediatricians, dentists per 1 000; distance to nearest; pharmacy; life expectancy (ORP) | NRPZS (address level), ČSÚ | medium |
| 8 | Elections & participation | turnout vs peers (municipal, parliamentary, EU); candidates per seat; women elected; independents | ČSÚ volby (obec/okrsek), `VOL*` already configured | easy |
| 9 | Safety | crimes per 1 000 by type (3-yr sums); clear-up rate; injury accidents | Policie ČR open crime data (locality→obec, monthly), CDV nehody | medium |
| 10 | Economy & tourism | active businesses per 1 000; new vs dissolved; beds & overnight stays; local accommodation fee revenue | ČSÚ RES (loaded), ARES, ČSÚ HUZ (small obce suppressed) | easy |
| 11 | Grants & procurement | EU/national grants per capita (5-yr); projects; contract-register volume; single-bid share | CEDR/DotaceInfo, dotaceeu.cz, ISVZ, Hlídač státu API | medium |
| 12 | Transport & connectivity | out-commuting share & destination (SLDB); weekday PT connections to ORP centre; ≥100 Mbit coverage | SLDB 2021 flows, CIS JŘ, ČTÚ | hard / easy / medium |
| 13 | Climate & energy | PV/RES capacity per capita; NZÚ / Modernisation Fund grants; energy spend per capita | ERÚ, SFŽP, Monitor | hard |

**Spec corrections from research:** EKČR open data is not obec-level (spec lists it as "number of
debtors per obec"); the social exclusion index may be discontinued; label granularity honestly
("tento údaj je za celé ORP").

## Comparable tools (what to borrow)

- **Kolada (SE)** — ~6 000 KPIs; topic-specific "liknande kommuner" peer sets; quartile green/yellow/red; open API. https://www.kolada.se
- **KOSTRA (NO, SSB)** — official peer groups (KOSTRA-grupper); **Kommunebarometeret** (Kommunal Rapport) ranking used in budget debates.
- **Waarstaatjegemeente.nl (NL, VNG)** — themed dashboards, AMIGO "truly comparable" benchmark, municipalities add local survey data.
- **LG Inform (UK, LGA)** — ready-made council reports, CIPFA nearest neighbours, report builder, API. Oflog's explorer was withdrawn when Oflog closed — politically-mandated tools die; archive sources.
- **Wegweiser Kommune (DE, Bertelsmann)** — 11 Demografietypen with plain-language descriptions, population projections to 2040, PDF reports.
- **Nøgletal.dk (DK)**, **Kuntien avainluvut / Sotkanet (FI)**, **BDL + SMUP (PL)** — SMUP is the closest model for service-cost-per-resident indicators.
- **Moja obec / DATAcube (SK)**; **hospodarenieobci.sk (INEKO)** — budgets + financial-health score.
- **offenerhaushalt.at (AT, KDZ)** — budgets + KDZ Quicktest traffic light.
- **City Health Dashboard, USAFacts (US)** — plain-language explanations, similar-city comparisons.
- **CZ:** ČSÚ MOS (official profiles), RISY.cz (ROI), Monitor státní pokladny, Obce v datech (AQE; ORP quality-of-life index), Index prosperity (Česká spořitelna + Evropa v datech; ORP index since 2025), Hlídač státu, Mapa zadlužení. rozpocetobce.cz is dead.

Cross-cutting features to copy, in rough priority: automated plain-language summary (C1);
quartile traffic lights vs peers with "higher is better/worse" metadata per indicator; statistical
peer groups (E3); a per-obec "15 key numbers" overview page across themes; one-click council PDF;
per-obec population projections (feeds MŠ/ZŠ capacity); API + embeds; honest granularity labels;
careful rankings framing; source snapshots.

## Suggested order of work

1. D1, D2, D3, D4 (trust: wrong dates and biased groups undermine everything else).
2. C1 + C6 narrative for Demografie, with C2 small-obec mode and C3/C4 explanations.
3. C5 indicators already in the DB (births, 0–5/80+, index stáří, průměrný věk).
4. X4 + X5 + X1 (provenance on everything that leaves the site).
5. E1 rankings, E2 neighbour suggestions.
6. New themes from data already loaded: Nezaměstnanost, Bydlení & využití půdy, Rozpočet (FIN01A, then Monitor), Ekonomika (RES).
7. X2 tidy xlsx, X3 API; then E3 peer groups, overview page, PDF.

Raw persona/QA/research notes from this review (not committed) were in the session scratchpad;
everything actionable is above.
