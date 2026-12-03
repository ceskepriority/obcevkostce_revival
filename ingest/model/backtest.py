"""Which prior predicts best? Estimate each obec's rate from one window and score
the prediction of the next, non-overlapping window (Poisson deviance of its counts).

Candidates differ in the prior (national, a region, size band, or size band
adjusted by region) and in whether the counts get an extra dispersion φ.
"""

from __future__ import annotations

import numpy as np

from . import gp
from .data import Panel, SPECS

PRIORS = [
    ("national", None),
    ("region", "kraj"), ("region", "okres"), ("region", "SO ORP"),
    ("size", None),
    ("size+region", "kraj"), ("size+region", "okres"), ("size+region", "SO ORP"),
]
SIZE_STRATA = [(0, 500), (500, 2000), (2000, 10000), (10000, np.inf)]


def candidate_name(scheme: str, region: str | None, phi: bool) -> str:
    base = scheme if region is None else scheme.replace("region", region)
    return base + (" +φ" if phi else "")


def deviance(y, mu):
    """Poisson deviance per obec (y log(y/μ) with 0·log 0 = 0)."""
    with np.errstate(divide="ignore", invalid="ignore"):
        t = np.where(y > 0, y * np.log(y / mu), 0.0)
    return 2 * (t - (y - mu))


def estimate(p: Panel, name: str, window: int, scheme: str, region: str | None, phi: bool):
    """Posterior for every window end; returns (window end years, list of Posterior, dispersions)."""
    Y = gp.pool(p.events[name], window)
    E = gp.pool(p.exposure[name], window)
    pop = gp.pool(p.exposure["narozeni"], window) / window  # mean mid-year population
    band = gp.size_band(pop, p.size_bounds)
    reg = p.groups[region] if region else None
    posts, disps = [], []
    for j in range(Y.shape[1]):
        y, e = Y[:, j], E[:, j]
        valid = np.isfinite(y) & np.isfinite(e) & (e > 0)
        m = gp.prior_rate(y, e, valid, scheme, reg, band[:, j])
        d = gp.dispersion(y, e, m, valid, phi)
        posts.append(gp.posterior(y, e, m, valid, d))
        disps.append(d)
    return p.years[window - 1:], posts, disps


def run(p: Panel, window: int = 3, first_end: int = 2004) -> dict:
    """Total deviance by series, candidate and size stratum, over all anchor windows."""
    results = {}
    candidates = [(s, r, phi) for s, r in PRIORS for phi in (False, True)]
    for spec in SPECS:
        Y = gp.pool(p.events[spec.name], window)
        E = gp.pool(p.exposure[spec.name], window)
        pop = gp.pool(p.exposure["narozeni"], window) / window
        ends = p.years[window - 1:]
        anchors = [j for j, t in enumerate(ends) if t >= first_end and j + window < len(ends)]
        per = {}
        # raw rate with a continuity correction, as a reference
        raw = np.zeros(len(SIZE_STRATA) + 1)
        for j in anchors:
            raw += _score(Y[:, j + window], E[:, j + window], (Y[:, j] + 0.5) / E[:, j], pop[:, j])
        per["raw (y+0.5)/E"] = raw
        for scheme, region, phi in candidates:
            _, posts, _ = estimate(p, spec.name, window, scheme, region, phi)
            tot = np.zeros(len(SIZE_STRATA) + 1)
            for j in anchors:
                tot += _score(Y[:, j + window], E[:, j + window], posts[j].mean, pop[:, j])
            per[candidate_name(scheme, region, phi)] = tot
        results[spec.name] = per
        print(f"  {spec.name}: done", flush=True)
    return results


def _score(y_next, e_next, rate, pop):
    """Deviance of next-window counts: [total, per size stratum]."""
    ok = np.isfinite(y_next) & np.isfinite(e_next) & (e_next > 0) & np.isfinite(rate) & np.isfinite(pop)
    d = deviance(y_next[ok], np.maximum(rate[ok], 1e-12) * e_next[ok])
    out = [d.sum()]
    for lo, hi in SIZE_STRATA:
        s = (pop[ok] >= lo) & (pop[ok] < hi)
        out.append(d[s].sum())
    return np.array(out)


def report(results: dict) -> str:
    """Skill vs the national prior (1 − D/D_national, %), per series and averaged."""
    names = list(next(iter(results.values())))
    head = ["candidate", *results.keys(), "mean", "mean <500", "mean 500–2000"]
    rows = []
    for c in names:
        sk, sk_small, sk_mid = [], [], []
        for per in results.values():
            nat = per["national"]
            v = per[c]
            sk.append(100 * (1 - v[0] / nat[0]))
            sk_small.append(100 * (1 - v[1] / nat[1]))
            sk_mid.append(100 * (1 - v[2] / nat[2]))
        rows.append([c, *[f"{x:6.2f}" for x in sk], f"{np.mean(sk):6.2f}",
                     f"{np.mean(sk_small):6.2f}", f"{np.mean(sk_mid):6.2f}"])
    rows.sort(key=lambda r: -float(r[-3]))
    widths = [max(len(str(r[i])) for r in [head, *rows]) for i in range(len(head))]
    fmt = lambda r: " | ".join(str(v).ljust(w) for v, w in zip(r, widths))
    return "\n".join([fmt(head), "-" * (sum(widths) + 3 * len(widths)), *map(fmt, rows)])
