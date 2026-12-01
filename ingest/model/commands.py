"""Dispatch of `python -m ingest model ...` commands."""

from __future__ import annotations

import json
from datetime import datetime

from ..config import Config, git_sha
from ..db import connect


def run_model(conn, sha: str) -> int:
    from . import data, run
    return run.write(conn, data.load(conn), sha)


def run(args, cfg: Config) -> int:
    if args.command == "run":
        sha = git_sha(allow_dirty=args.allow_dirty)
        with connect(cfg) as conn:
            run_model(conn, sha)
        return 0
    if args.command == "backtest":
        from . import backtest, data
        with connect(cfg) as conn:
            panel = data.load(conn)
        results = backtest.run(panel, window=args.window)
        table = backtest.report(results)
        print(table)
        directory = cfg.data_folder / "model" / "_reports"
        directory.mkdir(parents=True, exist_ok=True)
        path = directory / f"{datetime.now():%Y%m%dT%H%M%S}_backtest.json"
        path.write_text(json.dumps({"window": args.window, "table": table,
                                    "deviance": {s: {c: v.tolist() for c, v in per.items()}
                                                 for s, per in results.items()}},
                                   ensure_ascii=False, indent=1), encoding="utf-8")
        print(f"report: {path}")
        return 0
    raise SystemExit(f"unknown command {args.command!r}")
