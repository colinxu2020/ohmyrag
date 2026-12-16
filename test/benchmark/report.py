from typing import Dict, List, Optional

from .metrics import request_rates


def _fmt_seconds(value: Optional[float]) -> str:
    if value is None:
        return "n/a"
    return f"{value:.4f}s"


def _fmt_ms(value: Optional[float]) -> str:
    if value is None:
        return "n/a"
    return f"{value * 1000.0:.2f}ms"


def _fmt_qps(qps: Optional[float]) -> str:
    if qps is None:
        return "n/a"
    return f"{qps:.2f}"


def _request_rate_lines(success: int, failure: int, total_duration_s: float | None) -> list[str]:
    rates = request_rates(success, failure, total_duration_s)
    failure_rate = "n/a" if rates["failure_rate"] is None else f"{rates['failure_rate']:.2%}"
    return [
        f"QPS (requests / total duration): {_fmt_qps(rates['qps'])}",
        f"Successful QPS (success / total duration): {_fmt_qps(rates['success_qps'])}",
        f"Failure Rate: {failure_rate}",
    ]


def render_report(lines: List[str]) -> str:
    return "\n".join(lines).strip() + "\n"


def retrieval_report(
    *,
    interface: str,
    concurrency: int,
    total_duration_s: Optional[float],
    iterations: int,
    success: int,
    failure: int,
    stats: Dict[str, Optional[float]],
    errors: List[str],
    created: Dict[str, str],
    profile_ms: Optional[dict] = None,
) -> str:
    lines = [
        f"Interface: {interface}",
        f"Concurrency: {concurrency}",
        f"Iterations: {iterations}",
        f"Success: {success}",
        f"Failure: {failure}",
    ]
    for key, value in created.items():
        lines.append(f"{key}: {value}")
    lines.extend(
        [
            f"Latency: avg={_fmt_ms(stats['avg'])}, min={_fmt_ms(stats['min'])}, p50={_fmt_ms(stats['p50'])}, p90={_fmt_ms(stats['p90'])}, p95={_fmt_ms(stats['p95'])}",
            f"Total Duration: {_fmt_seconds(total_duration_s)}",
            *_request_rate_lines(success, failure, total_duration_s),
        ]
    )
    if profile_ms is not None:
        lines.append("Server retrieval timings (ms)" if profile_ms else "No server retrieval profiles returned")
        for name, timing in profile_ms.items():
            metrics = " ".join(f"{key}={timing[key]:.3f}" for key in ("avg", "min", "p50", "p90", "p95"))
            lines.append(f"  {name}  n={timing['count']} {metrics}")
    if errors:
        lines.append("Errors: " + "; ".join(errors[:5]))
    return render_report(lines)
