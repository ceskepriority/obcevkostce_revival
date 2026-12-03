# Larger features: what they entail (not implemented)

Noted 2026-12-03 from the persona reviews (`docs/product_review_2026-12.md`, items C5, E1, E2).
For later; nothing here is built yet.

## 1. Index stáří and births as counts (review C5) — done 2026-12-03

Built without new charts in the article: a "Přirozený přírůstek" tab (births and deaths per year; a "Migrace" tab beside it with arrivals and departures) in the
Populační růst chart; an "Index stáří" tab in the dependency comparison chart, with one sentence
under the dependency comparison ("Na 100 dětí připadá 96 seniorů (index stáří) – výrazně méně
než ve všech srovnávaných skupinách"; thresholds 5 / 15 points) and a glossary entry. The plan
as first written:

Grant applications and council materials ask for these, and the persona starostka looked for them.

- **Data.** Already in the database. Births are `czso.4355ZN` (the text now gives the 3-year count).
  The age structure is `OBY02E` (0–14 / 15–64 / 65+), and 5-year bands are in `OBY06A`. No new ingest.
- **Index stáří** = 65+ per 100 children aged 0–14. A new dependency-like function in
  `web/dash/demografie.go`, as a tab next to "Celková / Dětská / Seniorská" in the dependency charts,
  or as its own chart.
- **Births as counts.** A bar chart of live births per year (and deaths), next to "Populační růst".
  For small obce, counts are the honest view; rates are the model's job.
- **Text.** One sentence in "Věk" ("Na 100 dětí připadá 135 seniorů; v kraji 128."), compared like
  the dependency index (`stockCmp`: all inhabitants counted, thresholds instead of a chance test).
  Thresholds still to be decided (e.g. 5 / 15 points).
- **Effort.** Small: one chart, one fact, one glossary entry, tests.

## 2. Ranking table per kraj / SO ORP / size band (review E1)

The journalist's main request: "which obce in the kraj shrank most?" can't be answered today.

- **Page.** `/obec/{id}/{sel}/poradi/{ukazatel}?skupina=g.CZ063` shows a sortable table of every
  member obec of a group. Columns: obec, population, value, rank, percentile. The selected obec is
  highlighted. Linked from each chart's footer as "Pořadí v kraji".
- **Indicators to start with.** Population change since 2000 (%) and in the last 5 years, average
  age, share 65+, dependency index, and porodnost / úmrtnost / saldo migrace.
- **Rates rank by the model's estimate, not the raw rate.** Otherwise the top and bottom of every
  table are tiny villages with a few events: the noise problem the model exists for. Show the
  90 % interval, and treat ranks whose intervals overlap as ties ("mezi 10 % nejvyšších").
- **Data access.**
  - Members come from the group tables, values from `current_observation` and
    `current_modelled_rate`.
  - `obce.PopChangeRank` already ranks population change within a group; generalise it.
  - For speed, a materialised view per indicator × last year, refreshed with the data.
- **Exports.** CSV/xlsx of the table, with the same provenance line as the charts.
- **Care.** Rankings get quoted as league tables. The page should say what a rank means and cannot
  mean (size effects, census corrections, the refugee year 2022).
- **Effort.** Medium: SQL and a materialised view, one handler and template, sorting (htmx or
  client-side), tests on group completeness (review D3).

## 3. Neighbour suggestions in the comparison picker (review E2)

Today the user must know and type the names of neighbouring obce.

- **Data needed.** Municipal boundaries from RÚIAN (ČÚZK open data, "obce" polygons), loaded once
  per year. With PostGIS: `ST_Touches` for true neighbours, plus a distance to the ORP centre. Without
  PostGIS: precompute an adjacency table in the Python ingest (shapely) and store
  `municipality_neighbour(a, b)`.
- **Picker UI** (`/obec/{id}/vyber`). A row of one-click chips: "Sousední obce (6)", "Podobně velké
  obce ve stejném SO ORP", "Všechny obce SO ORP". Each adds either individual obce or a saved custom
  group.
- **Interaction with the text.** Individual obce appear only in charts, not in the generated text
  (decided earlier). Adding neighbours as one custom group ("sousední obce") would let the text
  compare with them as a group ("v sousedních obcích"). That needs a role name in
  `narrative.NewComparator`.
- **Later.** Statistical peer groups (review E3: Kolada / KOSTRA style clusters by size, age
  structure and distance to the ORP centre) would build on the same table.
- **Effort.** Medium–large: a new data source and ingest step, a migration, picker UI, and the
  text's naming of a neighbour group.
