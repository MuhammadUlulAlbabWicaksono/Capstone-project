#!/usr/bin/env python3
import argparse
import json
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent.parent


def read_metric(data, metric, key, default=0.0):
    try:
        m = data["metrics"][metric]
        return float(m["values"][key] if "values" in m else m[key])
    except Exception:
        return default


def pct_improvement(old, new):
    if old <= 0:
        return 0.0
    return ((old - new) / old) * 100.0


def resolve_input_path(path_str: str) -> Path:
    path = Path(path_str)
    if path.is_absolute():
        return path

    cwd_path = Path.cwd() / path
    if cwd_path.exists():
        return cwd_path

    return ROOT_DIR / path


def main():
    parser = argparse.ArgumentParser(description="Compare baseline vs optimized k6 summaries")
    parser.add_argument("--baseline", required=True)
    parser.add_argument("--optimized", required=True)
    args = parser.parse_args()

    base = json.loads(resolve_input_path(args.baseline).read_text())
    opt = json.loads(resolve_input_path(args.optimized).read_text())

    base_p95 = read_metric(base, "http_req_duration", "p(95)")
    opt_p95 = read_metric(opt, "http_req_duration", "p(95)")

    base_p99 = read_metric(base, "http_req_duration", "p(99)")
    opt_p99 = read_metric(opt, "http_req_duration", "p(99)")

    base_rps = read_metric(base, "http_reqs", "rate")
    opt_rps = read_metric(opt, "http_reqs", "rate")

    base_err = read_metric(base, "http_req_failed", "rate")
    opt_err = read_metric(opt, "http_req_failed", "rate")

    print("=== Baseline vs Optimized ===")
    print(f"p95 latency (ms): {base_p95:.2f} -> {opt_p95:.2f} (improvement {pct_improvement(base_p95, opt_p95):.2f}%)")
    print(f"p99 latency (ms): {base_p99:.2f} -> {opt_p99:.2f} (improvement {pct_improvement(base_p99, opt_p99):.2f}%)")
    print(f"RPS            : {base_rps:.2f} -> {opt_rps:.2f}")
    print(f"Error rate     : {base_err:.4f} -> {opt_err:.4f}")


if __name__ == "__main__":
    main()
