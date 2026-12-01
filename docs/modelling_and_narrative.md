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

## 2. Generated text — `web/narrative/`

**Facts, not prose.** A theme computes candidate facts. Each one has its numbers, a slot in
the story, and a score:

```
total = policy weight × (deviation + change) × reliability
```

`Compose` keeps the best fact(s) per slot in a fixed order: state → change → driver → comparison
→ age → caveats. Below a threshold a fact is dropped. If no comparison fact survives, a "typical"
sentence says so rather than inflating a small difference.

**Demography facts** (`demografie.go`):
- population now vs 2000 and vs the comparison group
- the last 10 years (streaks)
- births / deaths / migration over 10 years and which dominated
- modelled birth, death and net-migration rates vs the group. Stated only if P(different) > 0.9:
  "spíše" > 0.9, "zřetelně" > 0.975.
- rank within the size band (top or bottom decile, on modelled rates)
- seniors vs children (crossover year, shares vs 2000 and vs the group)
- caveats: small obec, the 2021 census rebasing, the 2022 refugee registrations (only when the data
  show the jump)

**Choices:**
- **Deterministic.** Every number comes from the same data as the charts; no LLM.
- **The text follows the user's selection.** It compares with the first group in the selection.
- **Comparisons and ranks use modelled rates; stocks (age shares) use exact counts.**
- **Czech** via small helpers: plural forms, gendered past tense by obec type ("Obec … měla",
  "Město … mělo"). Group names are never declined; they go in parentheses.
- **Neutral verbs only.** Policy weights are editorial: births/children 1.2, seniors 1.1,
  migration 1.0, deaths 0.6. They live in `measures` and `ageFacts`; publish them on a
  methodology page eventually.

**UI.**
- A "Shrnutí" box above the charts. Each sentence has an eye button that opens its chart in
  place (drawn on first open). A fact can point to a dashboard chart or bring its own: the
  comparison facts get a bar chart with the obec's estimate, observed rate and group.
- "Zkopírovat text" copies the text plus source and URL. "Jak to měříme" shows only the
  explanations the text used.
- A switch "skutečné hodnoty | odhad modelem" (`?pohled=odhad`) swaps the two rate-comparison
  charts for versions where obce show the estimate, plus the obec's observed line. Intervals are
  in the table and CSV.

**Extending (not done, by design not blocked):**
- A new theme is a new `narrative/<theme>.go` returning `[]Fact`. Slots, scoring, Compose and
  rendering are shared.
- Fact charts are ordinary `dash.Chart`s served from the same `data/` endpoint.
- Golden-file tests on a fixed panel of obce are the next step once the wording settles.

## Not done / known gaps

- Charta has no uncertainty band, so intervals live in tables and CSV only.
- The Excel export doesn't include estimates yet.
- Ranks query the size band on each (cached) dashboard build; fine at this scale.
- The text has been read for a handful of obce, not reviewed by a starosta.
