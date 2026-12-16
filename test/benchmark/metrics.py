import math
from dataclasses import dataclass
from typing import Any, List, Optional


@dataclass
class RetrievalSample:
    t0: float
    t1: Optional[float]
    error: Optional[str] = None
    response: Optional[Any] = None

    @property
    def latency(self) -> Optional[float]:
        if self.t1 is None:
            return None
        return self.t1 - self.t0


def _percentile(sorted_values: List[float], p: float) -> Optional[float]:
    if not sorted_values:
        return None
    n = len(sorted_values)
    k = max(0, math.ceil((p / 100.0) * n) - 1)
    return sorted_values[k]


def summarize(values: List[float]) -> dict:
    if not values:
        return {
            "count": 0,
            "avg": None,
            "min": None,
            "p50": None,
            "p90": None,
            "p95": None,
        }
    sorted_vals = sorted(values)
    return {
        "count": len(values),
        "avg": sum(values) / len(values),
        "min": sorted_vals[0],
        "p50": _percentile(sorted_vals, 50),
        "p90": _percentile(sorted_vals, 90),
        "p95": _percentile(sorted_vals, 95),
    }


def summarize_profiles(samples: List[RetrievalSample]) -> dict:
    """Use one accumulated duration per stage per successful request."""
    durations: dict[str, list[float]] = {}
    for sample in samples:
        if sample.error is not None or not isinstance(sample.response, dict):
            continue
        data = sample.response.get("data")
        profile = data.get("profile") if isinstance(data, dict) else None
        if not isinstance(profile, dict) or not isinstance(profile.get("stages"), list):
            continue
        values = {"total": profile.get("total_ms")}
        for stage in profile["stages"]:
            if isinstance(stage, dict) and isinstance(stage.get("name"), str):
                values.setdefault(stage["name"], stage.get("duration_ms"))
        for name, ms in values.items():
            if type(ms) in (int, float) and math.isfinite(ms) and ms >= 0:
                durations.setdefault(name, []).append(ms)
    return {name: summarize(values) for name, values in durations.items()}


def request_rates(success: int, failure: int, total_duration_s: float | None) -> dict:
    """Separate attempted throughput from successfully completed work."""
    total = success + failure
    timed = total_duration_s is not None and total_duration_s > 0
    return {
        "qps": total / total_duration_s if timed else None,
        "success_qps": success / total_duration_s if timed else None,
        "failure_rate": failure / total if total else None,
    }
