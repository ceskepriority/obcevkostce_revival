"""Gamma–Poisson (empirical Bayes) estimates of an obec's underlying event rate.

For each obec i and window of W years:

    events  y_i ~ Poisson(E_i · θ_i)  (with extra dispersion φ for clustered events)
    rate    θ_i ~ Gamma(mean m_i, relative variance cv²)

m_i is the rate of comparable obce (the prior, from the peer group, never using
obec i itself) and cv² how much obce really differ from their prior. Both φ and
cv² are estimated once per series and window from all obce. The posterior is

    Gamma(shape = y/φ + 1/cv²,  rate = E/φ + 1/(cv²·m))

with mean (y + k·m) / (E + k), k = φ / (cv²·m): the obec's own events plus k
person-years at the peer rate.
"""

from __future__ import annotations

from dataclasses import dataclass

import numpy as np
from numpy.lib.stride_tricks import sliding_window_view
from scipy import stats

MIN_EXPOSURE = 1.0  # person-years; below that a group is treated as empty


def pool(values: np.ndarray, window: int) -> np.ndarray:
    """Sums over trailing windows: column j covers years j .. j+window-1. NaN if any is missing."""
    return sliding_window_view(values, window, axis=1).sum(axis=-1)


def size_band(mean_pop: np.ndarray, bounds) -> np.ndarray:
    """Index of the size band (in `bounds` order) of each value; -1 if unknown."""
    out = np.full(mean_pop.shape, -1)
    for i, (_, lo, hi) in enumerate(bounds):
        out[(mean_pop >= lo) & (mean_pop < hi)] = i
    return out


def _loo_rate(y, e, valid, g, fallback):
    """Rate of each obec's group without the obec itself (fallback where the group is empty)."""
    ok = valid & (g >= 0)
    n = g.max() + 1 if ok.any() else 0
    gy = np.bincount(g[ok], weights=y[ok], minlength=n)
    ge = np.bincount(g[ok], weights=e[ok], minlength=n)
    gi = np.where(g >= 0, g, 0)
    own_y, own_e = np.where(ok, y, 0.0), np.where(ok, e, 0.0)
    num = np.where(g >= 0, gy[gi] - own_y, 0.0)
    den = np.where(g >= 0, ge[gi] - own_e, 0.0)
    return np.where(den > MIN_EXPOSURE, num / np.maximum(den, MIN_EXPOSURE), fallback)


def prior_rate(y, e, valid, scheme: str, region: np.ndarray | None, band: np.ndarray) -> np.ndarray:
    """Prior mean rate of every obec in one window.

    scheme: "national"; "region" (the obec's region, e.g. kraj); "size" (size band);
    "size+region" (size band rate × the region's ratio of observed to expected
    events given its obce's size bands — indirect standardisation).
    """
    yv, ev = np.where(valid, y, 0.0), np.where(valid, e, 0.0)
    ty, te = yv.sum(), ev.sum()
    national = (ty - yv) / (te - ev)
    if scheme == "national":
        return national
    if scheme == "region":
        return _loo_rate(y, e, valid, region, national)
    by_size = _loo_rate(y, e, valid, band, national)
    if scheme == "size":
        return by_size
    if scheme == "size+region":
        # expected events of each obec at its band's (full) rate
        ok = valid & (band >= 0)
        nb = band.max() + 1
        rb = np.bincount(band[ok], weights=yv[ok], minlength=nb) / np.maximum(
            np.bincount(band[ok], weights=ev[ok], minlength=nb), MIN_EXPOSURE)
        x = np.where(band >= 0, ev * rb[np.where(band >= 0, band, 0)], 0.0)
        ratio = _loo_rate(y, x, valid & (band >= 0), region, np.ones_like(y))
        return by_size * ratio
    raise ValueError(scheme)


@dataclass
class Dispersion:
    phi: float  # extra-Poisson dispersion of the counts (1 = Poisson)
    cv2: float  # relative variance of true rates around the prior


def dispersion(y, e, m, valid, estimate_phi: bool, iters: int = 20) -> Dispersion:
    """Method of moments: E[(y − μ)²] = φ·μ + cv²·μ², μ = E·m, fitted by iterated weighted least squares."""
    ok = valid & (m > 0)
    mu = e[ok] * m[ok]
    r2 = (y[ok] - mu) ** 2
    phi, cv2 = 1.0, 0.01
    for _ in range(iters):
        w = 1.0 / (phi * mu + cv2 * mu ** 2) ** 2
        if estimate_phi:
            X = np.column_stack([mu, mu ** 2]) * np.sqrt(w)[:, None]
            phi, cv2 = np.linalg.lstsq(X, r2 * np.sqrt(w), rcond=None)[0]
            phi = max(phi, 1.0)
        else:
            cv2 = np.sum(w * (r2 - mu) * mu ** 2) / np.sum(w * mu ** 4)
        cv2 = max(cv2, 1e-6)
    return Dispersion(float(phi), float(cv2))


@dataclass
class Posterior:
    shape: np.ndarray
    rate: np.ndarray   # Gamma rate parameter (1 / scale), per person-year
    prior: np.ndarray  # prior mean rate m
    k: np.ndarray      # prior weight in person-years

    @property
    def mean(self) -> np.ndarray:
        return self.shape / self.rate

    def interval(self, level: float = 0.9) -> tuple[np.ndarray, np.ndarray]:
        q = (1 - level) / 2
        lo = stats.gamma.ppf(q, self.shape, scale=1 / self.rate)
        hi = stats.gamma.ppf(1 - q, self.shape, scale=1 / self.rate)
        return lo, hi


def posterior(y, e, m, valid, d: Dispersion) -> Posterior:
    a = 1.0 / d.cv2
    m = np.maximum(m, 1e-9)
    shape = np.where(valid, y / d.phi + a, np.nan)
    rate = np.where(valid, e / d.phi + a / m, np.nan)
    k = np.where(valid, d.phi * a / m, np.nan)
    return Posterior(shape, rate, np.where(valid, m, np.nan), k)
