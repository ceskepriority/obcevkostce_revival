import numpy as np

from ingest.model import gp


def synthetic(seed=1, n=4000, cv2=0.04, phi=1.0):
    """Obce of very different sizes in 20 regions with their own rates."""
    rng = np.random.default_rng(seed)
    region = rng.integers(0, 20, n)
    region_rate = 0.01 * np.exp(rng.normal(0, 0.15, 20))
    true = region_rate[region] * rng.gamma(1 / cv2, cv2, n)
    e = np.exp(rng.uniform(np.log(50), np.log(50000), n))
    mu = true * e
    if phi == 1.0:
        y = rng.poisson(mu).astype(float)
    else:  # clusters of phi events on average: variance ≈ phi·mu
        y = phi * rng.poisson(mu / phi).astype(float)
    return y, e, true, region


def test_shrinkage_beats_raw_rates():
    y, e, true, region = synthetic()
    valid = np.ones_like(y, dtype=bool)
    m = gp.prior_rate(y, e, valid, "region", region, np.zeros_like(region))
    d = gp.dispersion(y, e, m, valid, estimate_phi=False)
    post = gp.posterior(y, e, m, valid, d)
    raw = y / e
    assert np.mean((post.mean - true) ** 2) < 0.5 * np.mean((raw - true) ** 2)
    assert 0.02 < d.cv2 < 0.08


def test_large_obce_keep_their_own_rate():
    y, e, true, region = synthetic()
    valid = np.ones_like(y, dtype=bool)
    m = gp.prior_rate(y, e, valid, "region", region, np.zeros_like(region))
    post = gp.posterior(y, e, m, valid, gp.dispersion(y, e, m, valid, False))
    weight = e / (e + post.k)
    assert weight[e > 20000].min() > 0.8
    assert weight[e < 100].max() < 0.3


def test_prior_leaves_the_obec_out():
    y = np.array([1000.0, 0.0, 0.0])
    e = np.array([1000.0, 1000.0, 1000.0])
    valid = np.ones(3, dtype=bool)
    m = gp.prior_rate(y, e, valid, "region", np.zeros(3, dtype=int), np.zeros(3, dtype=int))
    assert m[0] == 0.0 and m[1] == 0.5


def test_size_and_region_prior():
    # region 0 has twice the rate of region 1 in every size band
    band = np.array([0, 0, 1, 1, 0, 0, 1, 1])
    region = np.array([0, 0, 0, 0, 1, 1, 1, 1])
    e = np.full(8, 1000.0)
    rate = np.where(band == 0, 0.01, 0.03) * np.where(region == 0, 2.0, 1.0)
    y = rate * e
    m = gp.prior_rate(y, e, np.ones(8, dtype=bool), "size+region", region, band)
    assert np.all(np.abs(m / rate - 1) < 0.35)  # leave-one-out: not exact, but in the right place
    assert m[0] > m[4] and m[2] > m[6]


def test_dispersion_is_estimated():
    y, e, true, region = synthetic(phi=5.0)
    valid = np.ones_like(y, dtype=bool)
    m = gp.prior_rate(y, e, valid, "region", region, np.zeros_like(region))
    d = gp.dispersion(y, e, m, valid, estimate_phi=True)
    assert 3.5 < d.phi < 6.5


def test_interval_covers_truth():
    y, e, true, region = synthetic(seed=7)
    valid = np.ones_like(y, dtype=bool)
    m = gp.prior_rate(y, e, valid, "region", region, np.zeros_like(region))
    post = gp.posterior(y, e, m, valid, gp.dispersion(y, e, m, valid, False))
    lo, hi = post.interval(0.9)
    coverage = np.mean((true >= lo) & (true <= hi))
    assert 0.85 < coverage < 0.95


def test_pool_needs_every_year():
    v = np.array([[1.0, 2.0, 3.0, np.nan, 5.0]])
    assert gp.pool(v, 3).tolist()[0][0] == 6.0
    assert np.isnan(gp.pool(v, 3)[0, 1])
