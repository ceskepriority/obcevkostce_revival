"""Compute the modelled rates of every obec and write them as one model run.

The prior is the one the backtest chose (see backtest.py and
docs/modelling_and_narrative.md): the obec's size band, adjusted by how its
SO ORP differs from what its obce's size bands imply, never counting the obec
itself; counts may be over-dispersed (φ estimated). One formula for every series.
"""

from __future__ import annotations

from datetime import date

import numpy as np
from psycopg.types.json import Jsonb

from ..db import copy_rows
from . import gp
from .data import Panel, SPECS

MODEL = "gamma_poisson"
LOADING_CODE = "ingest/model/run.py"
WINDOW = 3          # years pooled, as the dashboard's moving averages
PRIOR = ("size+region", "SO ORP")
ESTIMATE_PHI = True
LEVEL = 0.9         # credible interval
KEEP_RUNS = 2       # older runs of the model are deleted


def params() -> dict:
    return {
        "window": WINDOW,
        "prior": "size band × SO ORP (indirect standardisation, without the obec itself)",
        "prior_scheme": list(PRIOR),
        "dispersion": "phi estimated" if ESTIMATE_PHI else "Poisson",
        "interval_level": LEVEL,
        "series": {s.name: {"indicator": s.indicator, "breakdown": s.breakdown,
                            "exposure": s.exposure_label()} for s in SPECS},
    }


def compute(p: Panel):
    """Yields (spec, window end year, Dispersion, valid mask, Y, E, Posterior, lo, hi)."""
    pop = gp.pool(p.exposure["narozeni"], WINDOW) / WINDOW
    band = gp.size_band(pop, p.size_bounds)
    region = p.groups[PRIOR[1]]
    ends = p.years[WINDOW - 1:]
    for spec in SPECS:
        Y = gp.pool(p.events[spec.name], WINDOW)
        E = gp.pool(p.exposure[spec.name], WINDOW)
        for j, end in enumerate(ends):
            y, e = Y[:, j], E[:, j]
            valid = np.isfinite(y) & np.isfinite(e) & (e > 0)
            if valid.sum() < 100:
                continue
            m = gp.prior_rate(y, e, valid, PRIOR[0], region, band[:, j])
            d = gp.dispersion(y, e, m, valid, ESTIMATE_PHI)
            post = gp.posterior(y, e, m, valid, d)
            lo, hi = post.interval(LEVEL)
            yield spec, int(end), d, valid, y, e, post, lo, hi


def write(conn, p: Panel, sha: str) -> int:
    cur = conn.cursor()
    run_id = cur.execute(
        """INSERT INTO model_run (model, params, loading_code, code_version, max_release_id)
           VALUES (%s, %s, %s, %s, %s) RETURNING model_run_id""",
        (MODEL, Jsonb(params()), LOADING_CODE, sha, p.max_release_id)).fetchone()[0]
    hyper, n = [], 0

    def rows():
        nonlocal n
        for spec, end, d, valid, y, e, post, lo, hi in compute(p):
            period = f"[{date(end - WINDOW + 1, 1, 1)},{date(end + 1, 1, 1)})"
            sk = p.series_key[spec.name]
            hyper.append((run_id, sk, period, d.phi, d.cv2, int(valid.sum())))
            for i in np.flatnonzero(valid):
                n += 1
                yield (run_id, sk, int(p.obce[i]), period, float(y[i]), float(e[i]),
                       float(post.prior[i]), float(post.k[i]), float(post.mean[i]),
                       float(lo[i]), float(hi[i]), float(post.shape[i]), float(post.rate[i]))

    copy_rows(cur, "modelled_rate",
              ["model_run_id", "series_key", "municipality_id", "period", "events", "exposure",
               "prior_rate", "prior_weight", "rate", "rate_lo", "rate_hi", "post_shape", "post_rate"],
              rows())
    copy_rows(cur, "model_hyperparameter",
              ["model_run_id", "series_key", "period", "phi", "cv2", "n_obce"], hyper)
    cur.execute("""DELETE FROM model_run WHERE model = %s AND model_run_id NOT IN (
                       SELECT model_run_id FROM model_run WHERE model = %s
                       ORDER BY model_run_id DESC LIMIT %s)""", (MODEL, MODEL, KEEP_RUNS))
    conn.commit()
    print(f"model run {run_id}: {n} estimates, {len(hyper)} series × windows")
    return run_id
