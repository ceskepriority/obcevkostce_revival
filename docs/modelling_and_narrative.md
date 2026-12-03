# Modelled rates and generated text (demography)

Branch `dev`. Scope: the existing Demografie dashboard only.

## 1. Modelled rates — `ingest/model/`, migration `00011_modelled_rates.sql`

**Problem.** In small obce a few births, deaths or moves swing rates by tens of per cent.

**Model.** Gamma–Poisson empirical Bayes, one formula for every series
(`gp.py`). For each obec and 3-year window: events *y*, person-years *E*, prior rate *m*.

```
estimate = (y + k·m) / (E + k),   k = φ / (cv² · m)
posterior  Gamma(y/φ + 1/cv²,  E/φ + 1/(cv²·m))
```

- *cv²* (how much true rates differ around the prior) and *φ* (extra-Poisson dispersion: families
  move together) are fitted once per series × window from all obce, by moments
  (iterated weighted least squares on (y−μ)² = φμ + cv²μ²).
- Modelled series: births, deaths, arrivals, departures (total and 0–14 / 15–64 / 65+, the age
  ones per person-year of that age group). Natural increase and net migration are differences
  of modelled components, so they are never modelled directly.
- Window = 3 years, the same as the dashboard's moving averages, so "skutečnost" and "odhad" are
  directly comparable.

**Choosing the prior empirically** (`python -m ingest model backtest`). Estimate each obec's rate
from one window, score the next non-overlapping window by Poisson deviance (windows ending
2004–2022, all 10 series). Skill vs a national prior, mean over series:

| prior (`m`) | all obce | < 500 inh. | 500–2 000 |
|---|---|---|---|
| **size band × SO ORP, with φ** (chosen) | **8.9 %** | **12.2 %** | **13.4 %** |
| size band × okres, with φ | 8.7 % | 12.3 % | 12.8 % |
| size band × kraj, with φ | 8.3 % | 11.6 % | 11.7 % |
| size band only, with φ | 7.0 % | 10.2 % | 9.5 % |
| SO ORP only, with φ | 6.7 % | 7.8 % | 11.0 % |
| best without φ (size × okres) | 4.7 % | 7.5 % | 5.4 % |
| raw rate (no model) | −15.2 % | −26.9 % | −13.5 % |

- *Size × region* = the size band's rate × the region's observed/expected ratio given its obce's
  size bands (indirect standardisation). Both parts leave the obec itself out, which matters:
  Nové Město na Moravě is a third of its own ORP.
- Size and region both carry information; SO ORP edges out okres and is the unit municipalities
  know. φ is what makes migration work (fitted φ ≈ 5–6 for moves, ≈ 1.2–1.6 for births/deaths).
- Known weakness: for deaths the model costs ~1 % vs the no-φ variant, because death rates are
  mostly age structure, which the prior doesn't know. Accepted to keep one formula; an
  age-standardised prior is the obvious next step if deaths matter.

**Storage.** Derived data never goes into `observation`.
- `model_run`: model, params (prior, window, φ, interval level, series), git SHA, input release.
- `model_hyperparameter`: φ, cv² per series × window, so every estimate is explainable.
- `modelled_rate`: per obec × series × window: events, exposure, prior, k, estimate, 90 % interval,
  posterior shape/rate (for sums and differences).
- `current_modelled_rate`: the latest run. Two runs are kept (≈ 235 MB each, 1.5 M rows).
- Computed at refresh, not per release or per request: `python -m ingest model run`, also run
  automatically at the end of `czso load`. About 40 s.

**Apply:** `goose -dir migrations postgres "<owner>" up`, then `uv run python -m ingest model run`.
The web app works without it (no model → no estimate view, text without comparisons).

## 2. Generated article — `web/narrative/`

**The template is the article in `spec.md` ("Narativy / Demografie").** Four fixed paragraphs: population,
drivers, age, dependency index. Each bracketed fact of the template is one func in `demografie.go`
that returns a sentence, the numbers behind it, and (for comparisons) one `Cmp` per comparison territory.

**Comparisons** use every group of the user's selection (individual obce are left out of the text).
If the selection has no group, ČR is added, so there is always at least one. Each `Cmp` has a verdict
from a test, and `Phrase` names all of them, differences first and the strongest first:
"výrazně vyšší než v ČR, vyšší než v ORP a srovnatelná s podobně velkými obcemi".
- Rates (births, deaths, net migration): the obec's modelled rate against the group's observed rate
  over the same 3 years, three outcomes. Different if P > 90 %, "výrazně" if > 97.5 %. "Srovnatelná"
  only if the obec's *own* data (no prior; variance φ·(y + ½)/E², φ recovered from the stored
  posterior) put the true rate within ±1 ‰ (migration ±2 ‰) of the group with P > 90 %: an
  equivalence test, so that shrinkage cannot make a village look "the same". Otherwise "statisticky
  se neliší", with "na spolehlivé srovnání je … příliš málo" when no group could be told and the
  obec's data could not show closeness even in principle. Without a model run, a Poisson
  approximation of the observed rate is used instead.
- Stocks (age shares, average age, dependency index): exact counts, but a small obec's shares wobble.
  Different only if the gap is above 2 standard errors (binomial; ≈ 22 years / √N for average age) and
  at least 1 p.p. / 1 year / 2 points. "Výrazně" from 5 p.p. / 3 years / 8 points.
- Long-term trend: same or opposite direction (±2 % counts as stable) → "odpovídá vývoji … ale ne …".

**Czech.** Gendered past tense and locatives by obec type ("Ve městě …", "V obci …", "V Praze"),
plural forms, "roku/bodu" after decimals. Groups are named by role ("v ORP", "v kraji",
"v podobně velkých obcích", "v ČR"); the line above the text maps roles to full names. A second group of the
same type is named by its label.

**Deviations from the spec text.**
- "úhrnná porodnost" is the total fertility rate, which we don't have. The text says "porodnost
  (živě narození na 1 000 obyvatel)".
- "saldo zemřelých a živě narozených" is reordered to read naturally.
- The rank uses the first region of the selection (ORP for small obce, kraj from 5 000).

**Layout and charts.** The article is the opening text of the dashboard (a heading per paragraph,
a proportional font); the chart gallery follows under "Grafy". A fact can name the view of its chart:
`ChartTab` (a tab id of the spec) and `ChartFacet` (split into small multiples; the chart needs
`options.facet`). Within a paragraph each view gets one eye, on the last sentence that uses it, labelled
with the chart title and tab. The view is applied by `showChart` in `web/static/charts.js`, which clicks
Charta's own tab and facet buttons after rendering; a Charta option for the initial state would be cleaner.

**Review.** "Zobrazit všechna fakta" lists every fact with its numbers and each comparison with the test
that decided it.

**Flow.**
- Choosing an obec opens `/obec/{id}`, which redirects to the Demografie dashboard with the default
  comparison: SO ORP (< 5 000 inhabitants) or kraj (≥ 5 000), podobně velké obce, ČR.
- "Změnit srovnání" opens the existing picker, which returns to the dashboard.

**Known artefact.** The size bands are defined by today's population. A band's trend since 2000 is
therefore inflated: obce that grew into the band count as its growth (e.g. "podobně velké obce +17 %").
A fix is to define bands per year; until then the trend comparison with the band should be read loosely.

## Not done / known gaps

- Charta has no uncertainty band, so intervals live in tables and CSV only.
- The Excel export doesn't include estimates yet.
- Ranks query the size band on each (cached) dashboard build; fine at this scale.
- The text has been read for a handful of obce, not reviewed by a starosta.
