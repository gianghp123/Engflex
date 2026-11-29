"""Prometheus metrics for the voice dispatcher and its pipelines.

`Metrics` owns one CollectorRegistry per app instance (no default-registry
coupling), renders GET /metrics, and provides the observation points used by
the dispatcher. Session gauges and lifecycle counters are NOT mirrored here:
`SessionCollector` reads SessionRegistry at scrape time, so the registry stays
the single source of truth and the lease invariant is directly observable.

`build_observers` wires the Pipecat observers (verified against pipecat
1.11.0) into the same Metrics instance, producing the voice-quality series.
"""

from __future__ import annotations

import re
from typing import Any

from prometheus_client import (
    CONTENT_TYPE_LATEST,
    CollectorRegistry,
    Counter,
    Gauge,
    Histogram,
    generate_latest,
)
from prometheus_client.core import CounterMetricFamily, GaugeMetricFamily
from prometheus_client.registry import Collector

from session import SessionRegistry

_CAMEL_BOUNDARY = re.compile(r"(?<=[a-z0-9])(?=[A-Z])|(?<=[A-Z])(?=[A-Z][a-z])")
_SERVICE_ACRONYM = re.compile(r"(LLM|STT|TTS)")

_START_BUCKETS = (0.1, 0.25, 0.5, 1, 2, 5, 10)
_OFFER_BUCKETS = (0.05, 0.1, 0.25, 0.5, 1, 2, 5)
_DURATION_BUCKETS = (30, 60, 120, 180, 300, 420)
_DRAIN_BUCKETS = (1, 5, 15, 30, 60, 120, 300, 360)
_LATENCY_BUCKETS = (0.25, 0.5, 0.75, 1, 1.5, 2, 3, 5)
_TTFB_BUCKETS = (0.05, 0.1, 0.2, 0.5, 1, 2, 5)
_TTFA_BUCKETS = (0.05, 0.1, 0.2, 0.5, 1, 2)
_STARTUP_BUCKETS = (0.5, 1, 2, 3, 5, 10)

_USAGE_KINDS = (
    "llm_prompt_tokens",
    "llm_completion_tokens",
    "tts_characters",
    "stt_audio_seconds",
)
_TURN_RESULTS = ("completed", "interrupted", "timeout")


def normalize_service(processor: str) -> str:
    """Stable `service` label from a Pipecat processor name.

    `DeepgramSTTService#0` and `DeepgramSTTService#3` must collapse to one
    value so cardinality does not grow with concurrent pipelines.
    """
    base = processor.split("#", 1)[0]
    # Split known pipeline acronyms out of an all-caps run first:
    # "OpenAILLMService" -> "OpenAI_LLMService" -> "open_ai_llm_service".
    base = _SERVICE_ACRONYM.sub(r"_\1", base).strip("_")
    return _CAMEL_BOUNDARY.sub("_", base).lower()


class SessionCollector(Collector):
    """Exports SessionRegistry state at scrape time."""

    def __init__(self, registry: SessionRegistry) -> None:
        self._registry = registry

    def collect(self):
        registry = self._registry
        yield GaugeMetricFamily(
            "voice_sessions_active", "Sessions currently LIVE", value=registry.live_count()
        )
        yield GaugeMetricFamily(
            "voice_sessions_pending",
            "Pending sessions awaiting an offer",
            value=registry.pending_count(),
        )
        yield GaugeMetricFamily(
            "voice_sessions_capacity",
            "Configured MAX_SESSIONS",
            value=registry.max_sessions,
        )
        yield GaugeMetricFamily(
            "voice_sessions_pending_capacity",
            "Configured MAX_PENDING",
            value=registry.max_pending,
        )
        yield GaugeMetricFamily(
            "voice_draining",
            "1 while the worker is draining, else 0",
            value=int(registry.draining),
        )
        yield CounterMetricFamily(
            "voice_sessions_started_total",
            "Sessions admitted (leases created)",
            value=registry.started_total,
        )
        yield CounterMetricFamily(
            "voice_sessions_completed_total",
            "LIVE sessions released",
            value=registry.completed_total,
        )
        yield CounterMetricFamily(
            "voice_sessions_expired_total",
            "Pending sessions expired by TTL, sweep or drain",
            value=registry.expired_total,
        )
        yield CounterMetricFamily(
            "voice_sessions_dropped_total",
            "Pending sessions dropped after an offer failure",
            value=registry.dropped_total,
        )
        rejected = CounterMetricFamily(
            "voice_sessions_rejected_total",
            "Sessions refused by admission, by cause",
            labels=["reason"],
        )
        rejected.add_metric(["max_sessions"], registry.rejected_max_sessions)
        rejected.add_metric(["max_pending"], registry.rejected_max_pending)
        yield rejected


class Metrics:
    """Per-app Prometheus registry and observation points."""

    def __init__(self, version: str) -> None:
        self.registry = CollectorRegistry()
        self._attached = False

        Gauge(
            "voice_info",
            "Voice dispatcher build info",
            labelnames=["version"],
            registry=self.registry,
        ).labels(version=version).set(1)

        self._offer = Histogram(
            "voice_offer_seconds",
            "Offer POST handling duration (all attempts)",
            buckets=_OFFER_BUCKETS,
            registry=self.registry,
        )
        self._session_start = Histogram(
            "voice_session_start_seconds",
            "Time from /start lease to LIVE",
            buckets=_START_BUCKETS,
            registry=self.registry,
        )
        self._session_duration = Histogram(
            "voice_session_duration_seconds",
            "LIVE session duration",
            buckets=_DURATION_BUCKETS,
            registry=self.registry,
        )
        self._drain = Histogram(
            "voice_drain_seconds",
            "Drain duration (gate flip to last live session)",
            buckets=_DRAIN_BUCKETS,
            registry=self.registry,
        )
        self._drain_pending_cancelled = Counter(
            "voice_drain_pending_cancelled_total",
            "Pending sessions cancelled by drain",
            registry=self.registry,
        )
        self._sweep_runs = Counter(
            "voice_sweep_runs_total",
            "Completed sweeper passes",
            registry=self.registry,
        )
        self._sweep_failures = Counter(
            "voice_sweep_failures_total",
            "Failed sweeper passes",
            registry=self.registry,
        )
        self._user_bot_latency = Histogram(
            "voice_user_bot_latency_seconds",
            "User stopped speaking to bot starting to speak",
            buckets=_LATENCY_BUCKETS,
            registry=self.registry,
        )
        self._ttfb = Histogram(
            "voice_ttfb_seconds",
            "Service time to first byte",
            labelnames=["service"],
            buckets=_TTFB_BUCKETS,
            registry=self.registry,
        )
        self._ttfat = Histogram(
            "voice_ttfat_seconds",
            "LLM time to first answer token",
            labelnames=["service"],
            buckets=_TTFB_BUCKETS,
            registry=self.registry,
        )
        self._ttfa = Histogram(
            "voice_ttfa_seconds",
            "TTS time to first audio",
            labelnames=["service"],
            buckets=_TTFA_BUCKETS,
            registry=self.registry,
        )
        self._startup = Histogram(
            "voice_startup_seconds",
            "Pipeline startup phases",
            labelnames=["phase"],
            buckets=_STARTUP_BUCKETS,
            registry=self.registry,
        )
        self._usage = Counter(
            "voice_usage_total",
            "Provider usage reported by Pipecat",
            labelnames=["kind"],
            registry=self.registry,
        )
        for kind in _USAGE_KINDS:
            self._usage.labels(kind=kind).inc(0)
        self._turns = Counter(
            "voice_turns_total",
            "Conversation turns by result",
            labelnames=["result"],
            registry=self.registry,
        )
        for result in _TURN_RESULTS:
            self._turns.labels(result=result).inc(0)

    @property
    def content_type(self) -> str:
        return CONTENT_TYPE_LATEST

    def render(self) -> bytes:
        return generate_latest(self.registry)

    def attach(self, registry: SessionRegistry) -> None:
        """Register the session collector once for this Metrics instance."""
        if self._attached:
            return
        self.registry.register(SessionCollector(registry))
        self._attached = True

    def observe_offer(self, seconds: float) -> None:
        self._offer.observe(seconds)

    def observe_session_start(self, seconds: float) -> None:
        self._session_start.observe(seconds)

    def observe_session_duration(self, seconds: float) -> None:
        self._session_duration.observe(seconds)

    def observe_drain(self, seconds: float) -> None:
        self._drain.observe(seconds)

    def count_drain_pending_cancelled(self, count: int) -> None:
        if count > 0:
            self._drain_pending_cancelled.inc(count)

    def sweeper_run(self, *, failed: bool) -> None:
        self._sweep_runs.inc()
        if failed:
            self._sweep_failures.inc()

    def observe_user_bot_latency(self, seconds: float) -> None:
        self._user_bot_latency.observe(seconds)

    def observe_ttfb(self, service: str, seconds: float) -> None:
        self._ttfb.labels(service=service).observe(seconds)

    def observe_ttfat(self, service: str, seconds: float) -> None:
        self._ttfat.labels(service=service).observe(seconds)

    def observe_ttfa(self, service: str, seconds: float) -> None:
        self._ttfa.labels(service=service).observe(seconds)

    def observe_startup(self, phase: str, seconds: float) -> None:
        self._startup.labels(phase=phase).observe(seconds)

    def add_usage(self, kind: str, value: float) -> None:
        self._usage.labels(kind=kind).inc(value)

    def observe_turn(self, result: str) -> None:
        self._turns.labels(result=result).inc()


def build_observers(metrics: Metrics) -> list[Any]:
    """Wire the Pipecat observers into one Metrics instance.

    Only structured observers are used (no MetricsLogObserver): events feed
    histograms/counters directly, so voice-quality data never depends on log
    parsing and never floods the logs.
    """
    from pipecat.observers.service_metrics_observer import (
        ServiceLatencyKind,
        ServiceMetricsObserver,
        ServiceUsageKind,
    )
    from pipecat.observers.startup_timing_observer import StartupTimingObserver
    from pipecat.observers.turn_tracking_observer import TurnTrackingObserver
    from pipecat.observers.user_bot_latency_observer import UserBotLatencyObserver

    service = ServiceMetricsObserver()

    @service.event_handler("on_service_latency")
    async def _on_service_latency(_observer, record) -> None:
        name = normalize_service(record.processor)
        if record.kind == ServiceLatencyKind.TTFB:
            metrics.observe_ttfb(name, record.seconds)
        elif record.kind == ServiceLatencyKind.TTFAT:
            metrics.observe_ttfat(name, record.seconds)
        elif record.kind == ServiceLatencyKind.TTFA:
            metrics.observe_ttfa(name, record.seconds)

    @service.event_handler("on_service_usage")
    async def _on_service_usage(_observer, record) -> None:
        if record.kind == ServiceUsageKind.LLM:
            if record.prompt_tokens is not None:
                metrics.add_usage("llm_prompt_tokens", record.prompt_tokens)
            if record.completion_tokens is not None:
                metrics.add_usage("llm_completion_tokens", record.completion_tokens)
        elif record.kind == ServiceUsageKind.TTS and record.characters is not None:
            metrics.add_usage("tts_characters", record.characters)
        elif record.kind == ServiceUsageKind.STT and record.audio_seconds is not None:
            metrics.add_usage("stt_audio_seconds", record.audio_seconds)

    startup = StartupTimingObserver()

    @startup.event_handler("on_startup_timing_report")
    async def _on_startup_report(_observer, report) -> None:
        metrics.observe_startup("processors", report.total_duration_secs)

    @startup.event_handler("on_transport_timing_report")
    async def _on_transport_report(_observer, report) -> None:
        if report.bot_connected_secs is not None:
            metrics.observe_startup("transport", report.bot_connected_secs)
        if report.client_connected_secs is not None:
            metrics.observe_startup("client", report.client_connected_secs)

    latency = UserBotLatencyObserver()

    @latency.event_handler("on_latency_measured")
    async def _on_latency(_observer, latency_seconds) -> None:
        metrics.observe_user_bot_latency(latency_seconds)

    turns = TurnTrackingObserver()

    @turns.event_handler("on_turn_ended")
    async def _on_turn(_observer, _turn_count, _duration, was_interrupted) -> None:
        metrics.observe_turn("interrupted" if was_interrupted else "completed")

    return [service, startup, latency, turns]


_DEFAULT: Metrics | None = None


def default_metrics(version: str) -> Metrics:
    """Process-default Metrics for the dev runner (production injects its own)."""
    global _DEFAULT
    if _DEFAULT is None:
        _DEFAULT = Metrics(version)
    return _DEFAULT
