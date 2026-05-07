#!/usr/bin/env python3
import argparse
import json
import math
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent.parent


def read_metric(summary, name, key, default=0.0):
    try:
        return float(summary["metrics"][name]["values"][key])
    except Exception:
        return default


def resolve_input_path(path_str: str) -> Path:
    path = Path(path_str)
    if path.is_absolute():
        return path

    cwd_path = Path.cwd() / path
    if cwd_path.exists():
        return cwd_path

    return ROOT_DIR / path


def main():
    parser = argparse.ArgumentParser(description="Simple SLO-based capacity and cost estimator")
    parser.add_argument("--summary", required=True, help="k6 summary json path")
    parser.add_argument("--target-rps", type=float, required=True, help="Target average RPS")
    parser.add_argument("--current-instances", type=int, default=1, help="Current number of app instances used during test")
    parser.add_argument("--instance-hourly-cost", type=float, default=0.12, help="Cost per instance per hour")
    parser.add_argument("--safety-factor", type=float, default=1.3, help="Traffic safety factor")
    parser.add_argument("--slo-p95-ms", type=float, default=1000, help="SLO target p95 latency in ms")
    parser.add_argument("--slo-error-rate", type=float, default=0.01, help="SLO target error rate (0-1)")
    args = parser.parse_args()

    path = resolve_input_path(args.summary)
    data = json.loads(path.read_text())

    observed_rps = read_metric(data, "http_reqs", "rate")
    p95 = read_metric(data, "http_req_duration", "p(95)")
    error_rate = read_metric(data, "http_req_failed", "rate")

    throughput_per_instance = observed_rps / max(args.current_instances, 1)
    required_rps = args.target_rps * args.safety_factor
    required_instances = max(1, math.ceil(required_rps / max(throughput_per_instance, 0.0001)))

    monthly_cost = required_instances * args.instance_hourly_cost * 24 * 30

    print("=== Capacity Plan ===")
    print(f"Summary file          : {path}")
    print(f"Observed RPS          : {observed_rps:.2f}")
    print(f"Observed p95 latency  : {p95:.2f} ms")
    print(f"Observed error rate   : {error_rate:.4f}")
    print(f"Throughput/instance   : {throughput_per_instance:.2f} RPS")
    print()
    print(f"Target RPS            : {args.target_rps:.2f}")
    print(f"Safety factor         : {args.safety_factor:.2f}")
    print(f"Required effective RPS: {required_rps:.2f}")
    print(f"Recommended instances : {required_instances}")
    print(f"Estimated monthly cost: ${monthly_cost:,.2f}")
    print()

    slo_ok = p95 <= args.slo_p95_ms and error_rate <= args.slo_error_rate
    print("=== SLO Check ===")
    print(f"p95 <= {args.slo_p95_ms:.2f} ms     : {'OK' if p95 <= args.slo_p95_ms else 'FAILED'}")
    print(f"error <= {args.slo_error_rate:.4f} : {'OK' if error_rate <= args.slo_error_rate else 'FAILED'}")
    print(f"Overall SLO          : {'PASS' if slo_ok else 'FAIL'}")


if __name__ == "__main__":
    main()
