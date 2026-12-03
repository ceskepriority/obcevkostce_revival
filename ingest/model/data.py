"""The inputs of the rate model: event counts and exposures by obec and year,
and the groups an obec belongs to.

A modelled series is an event count (births, deaths, arrivals, departures,
optionally by age group) over an exposure in person-years: the mid-year
population, or for an age group the mean of its 1. 1. and 31. 12. counts.
"""

from __future__ import annotations

import json
from dataclasses import dataclass, field

import numpy as np

AGES = ["0 - 14 let", "15 - 64 let", "65 a více let"]
MID = "czso.9379W"  # population at 1. 7.
AGE_START, AGE_END = "czso.2406P", "czso.2406K2"


@dataclass(frozen=True)
class Spec:
    """One modelled series: events of `indicator` with `breakdown`, per person-year of
    the total mid-year population (age=None) or of the age group."""
    name: str
    indicator: str
    breakdown: dict = field(default_factory=dict)

    @property
    def age(self) -> str | None:
        return self.breakdown.get("věk")

    def exposure_label(self) -> str:
        if self.age is None:
            return "obyvatelé k 1. 7."
        return f"obyvatelé {self.age}, průměr stavů k 1. 1. a 31. 12."


SPECS = [
    Spec("narozeni", "czso.4355ZN"),
    Spec("zemreli", "czso.5393"),
    Spec("pristehovali", "czso.5403"),
    Spec("vystehovali", "czso.5404"),
    *[Spec(f"pristehovali_{i}", "czso.5403", {"věk": a}) for i, a in enumerate(AGES)],
    *[Spec(f"vystehovali_{i}", "czso.5404", {"věk": a}) for i, a in enumerate(AGES)],
]


@dataclass
class Panel:
    """Values on an obce × years grid (NaN = missing)."""
    obce: np.ndarray                 # municipality ids, sorted
    years: np.ndarray                # calendar years, consecutive
    events: dict[str, np.ndarray]    # spec name -> counts
    exposure: dict[str, np.ndarray]  # spec name -> person-years
    series_key: dict[str, int]       # spec name -> series_key of its event series
    groups: dict[str, np.ndarray]    # group type -> group index per obec (-1 = none)
    group_ids: dict[str, list[str]]  # group type -> group id per index
    size_bounds: list[tuple[str, float, float]]  # (group id, lower, upper) of the size bands
    max_release_id: int


def _key(indicator: str, breakdown: dict) -> str:
    return indicator + json.dumps(breakdown, sort_keys=True, ensure_ascii=False)


def load(conn) -> Panel:
    wanted = {(s.indicator, json.dumps(s.breakdown, sort_keys=True)) for s in SPECS}
    wanted.add((MID, "{}"))
    for a in AGES:
        for ind in (AGE_START, AGE_END):
            wanted.add((ind, json.dumps({"věk": a}, sort_keys=True)))
    series = {}  # series_key -> (indicator, breakdown)
    for key, ind, br in conn.execute("SELECT series_key, indicator_id, breakdown FROM series"):
        if (ind, json.dumps(br, sort_keys=True)) in wanted:
            series[key] = (ind, br)
    missing = wanted - {(i, json.dumps(b, sort_keys=True)) for i, b in series.values()}
    if missing:
        raise SystemExit(f"series missing in the database: {sorted(missing)}")

    raw: dict[str, dict[tuple[int, int], float]] = {_key(i, b): {} for i, b in series.values()}
    by_key = {k: _key(i, b) for k, (i, b) in series.items()}
    obce, years = set(), set()
    with conn.cursor() as cur:
        with cur.copy("""COPY (
                SELECT series_key, municipality_id, extract(year FROM lower(period))::int, value
                FROM current_observation
                WHERE series_key = ANY(%s) AND upper(period) - lower(period) BETWEEN 365 AND 366
            ) TO STDOUT""", (list(series),)) as copy:
            for sk, m, y, v in copy.rows():
                m, y = int(m), int(y)
                raw[by_key[int(sk)]][(m, y)] = float(v)
                obce.add(m)
                years.add(y)
    obce_a = np.array(sorted(obce))
    years_a = np.arange(min(years), max(years) + 1)
    oi = {m: i for i, m in enumerate(obce_a)}
    y0 = years_a[0]

    def grid(key: str) -> np.ndarray:
        g = np.full((len(obce_a), len(years_a)), np.nan)
        for (m, y), v in raw[key].items():
            g[oi[m], y - y0] = v
        return g

    mid = grid(_key(MID, {}))
    events, exposure, skeys = {}, {}, {}
    for s in SPECS:
        events[s.name] = grid(_key(s.indicator, s.breakdown))
        if s.age is None:
            exposure[s.name] = mid
        else:
            b = {"věk": s.age}
            exposure[s.name] = (grid(_key(AGE_START, b)) + grid(_key(AGE_END, b))) / 2
        skeys[s.name] = next(k for k, v in series.items() if v == (s.indicator, s.breakdown))

    groups, group_ids = {}, {}
    for gtype in ("kraj", "okres", "SO ORP"):
        idx = np.full(len(obce_a), -1)
        ids: list[str] = []
        pos: dict[str, int] = {}
        for gid, m in conn.execute(
                """SELECT g.group_id, gm.municipality_id FROM municipality_group g
                   JOIN municipality_group_member gm USING (group_id)
                   WHERE g.group_type = %s ORDER BY 1, 2""", (gtype,)):
            if m in oi:
                if gid not in pos:
                    pos[gid] = len(ids)
                    ids.append(gid)
                idx[oi[m]] = pos[gid]
        groups[gtype], group_ids[gtype] = idx, ids
    bounds = [(g, float(lo), float(hi) if hi is not None else np.inf) for g, lo, hi in conn.execute(
        "SELECT group_id, lower_bound, upper_bound FROM size_band ORDER BY lower_bound")]
    max_release = conn.execute("SELECT max(release_id) FROM current_observation").fetchone()[0]
    return Panel(obce_a, years_a, events, exposure, skeys, groups, group_ids, bounds, max_release)
