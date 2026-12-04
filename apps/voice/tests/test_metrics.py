"""Metrics registry, collector, and observer bridge.

Rendering is parsed back with the Prometheus text parser so assertions pin
the wire contract (names, labels, values), not Python internals.
"""

import asyncio

import pytest
from prometheus_client.parser import text_string_to_metric_families

from metrics import Metrics, build_observers, normalize_service
from session import CapacityFull, SessionRegistry

CATALOG = {
    "voice_info",
    "voice_sessions_active",
    "voice_sessions_pending",
    "voice_sessions_capacity",
    "voice_sessions_pending_capacity",
    "voice_draining",
    "voice_sessions_started_total",
    "voice_sessions_completed_total",
    "voice_sessions_expired_total",
    "voice_sessions_dropped_total",
    "voice_sessions_rejected_total",
    "voice_session_start_seconds",
    "voice_offer_seconds",
    "voice_session_duration_seconds",
    "voice_drain_seconds",
    "voice_drain_pending_cancelled_total",
    "voice_sweep_runs_total",
    "voice_sweep_failures_total",
    "voice_user_bot_latency_seconds",
    "voice_ttfb_seconds",
    "voice_ttfat_seconds",
    "voice_ttfa_seconds",
    "voice_startup_seconds",
    "voice_usage_total",
    "voice_turns_total",
}


def _registry(**overrides) -> SessionRegistry:
    params = {
        "max_sessions": 4,
        "max_pending": 2,
        "pending_ttl_sec": 120,
        "drain_grace_sec": 1,
        "max_duration_sec": 300,
    }
    params.update(overrides)
    return SessionRegistry(**params)


def _samples(text: str) -> dict[tuple[str, tuple], float]:
    out: dict[tuple[str, tuple], float] = {}
    for family in text_string_to_metric_families(text):
        for sample in family.samples:
            out[(sample.name, tuple(sorted(sample.labels.items())))] = sample.value
    return out


def _value(samples: dict, name: str, **labels) -> float:
    return samples.get((name, tuple(sorted(labels.items()))), 0.0)


def test_render_exposes_the_full_catalog():
    metrics = Metrics("9.9.9")
    metrics.attach(_registry())
    # Labeled series are created on first use in prometheus_client (spec §6);
    # exercise every label set so the wire catalog is fully materialised.
    metrics.observe_ttfb("deepgram_stt_service", 0.1)
    metrics.observe_ttfat("openai_llm_service", 0.1)
    metrics.observe_ttfa("fish_tts_service", 0.1)
    metrics.observe_startup("processors", 0.1)
    samples = _samples(metrics.render().decode())

    def has(name: str) -> bool:
        return any(
            sample_name == name or sample_name.startswith(name + "_")
            for sample_name, _ in samples
        )

    missing = sorted(name for name in CATALOG if not has(name))
    assert not missing, f"missing catalog metrics: {missing}"


def test_collector_mirrors_the_registry():
    async def scenario():
        registry = _registry()
        metrics = Metrics("9.9.9")
        metrics.attach(registry)
        await registry.start("c1", {}, None)
        await registry.start("c2", {}, None)
        samples = _samples(metrics.render().decode())
        assert _value(samples, "voice_sessions_pending") == 2
        assert _value(samples, "voice_sessions_started_total") == 2
        assert _value(samples, "voice_sessions_capacity") == 4
        assert _value(samples, "voice_sessions_pending_capacity") == 2
        assert _value(samples, "voice_draining") == 0

    asyncio.run(scenario())


def test_lease_invariant_is_exact():
    async def scenario():
        registry = _registry(max_sessions=4, max_pending=4, pending_ttl_sec=1)
        metrics = Metrics("9.9.9")
        metrics.attach(registry)

        live = await registry.start("c-live", {}, None)
        task = asyncio.create_task(asyncio.Event().wait())
        await registry.mark_live(live.session_id, "pc-1", object(), task)

        expired = await registry.start("c-expired", {}, None)
        await asyncio.sleep(1.1)
        assert registry.get_pending(expired.session_id) is None

        dropped = await registry.start("c-dropped", {}, None)
        registry.drop_pending(dropped.session_id)

        samples = _samples(metrics.render().decode())
        started = _value(samples, "voice_sessions_started_total")
        released = (
            _value(samples, "voice_sessions_completed_total")
            + _value(samples, "voice_sessions_expired_total")
            + _value(samples, "voice_sessions_dropped_total")
            + _value(samples, "voice_drain_pending_cancelled_total")
        )
        held = _value(samples, "voice_sessions_active") + _value(samples, "voice_sessions_pending")
        assert started - released - held == 0

        task.cancel()
        try:
            await task
        except asyncio.CancelledError:
            pass

    asyncio.run(scenario())


def test_rejections_are_labeled_by_reason():
    async def scenario():
        registry = _registry(max_sessions=1, max_pending=1)
        metrics = Metrics("9.9.9")
        metrics.attach(registry)
        await registry.start("c1", {}, None)
        with pytest.raises(CapacityFull):
            await registry.start("c2", {}, None)
        samples = _samples(metrics.render().decode())
        assert _value(samples, "voice_sessions_rejected_total", reason="max_sessions") == 1
        assert _value(samples, "voice_sessions_rejected_total", reason="max_pending") == 0

    asyncio.run(scenario())


def test_observations_record_histogram_counts():
    metrics = Metrics("9.9.9")
    metrics.observe_offer(0.4)
    metrics.observe_session_start(1.2)
    metrics.observe_session_duration(90.0)
    metrics.observe_drain(12.0)
    metrics.observe_user_bot_latency(1.1)
    metrics.observe_ttfb("deepgram_stt_service", 0.21)
    metrics.observe_ttfat("openai_llm_service", 0.8)
    metrics.observe_ttfa("fish_tts_service", 0.15)
    metrics.observe_startup("processors", 1.4)
    metrics.add_usage("llm_completion_tokens", 120)
    metrics.observe_turn("completed")
    metrics.sweeper_run(failed=False)
    metrics.sweeper_run(failed=True)

    samples = _samples(metrics.render().decode())
    assert _value(samples, "voice_offer_seconds_count") == 1
    assert _value(samples, "voice_session_start_seconds_count") == 1
    assert _value(samples, "voice_session_duration_seconds_count") == 1
    assert _value(samples, "voice_drain_seconds_count") == 1
    assert _value(samples, "voice_user_bot_latency_seconds_count") == 1
    assert _value(samples, "voice_ttfb_seconds_count", service="deepgram_stt_service") == 1
    assert _value(samples, "voice_ttfat_seconds_count", service="openai_llm_service") == 1
    assert _value(samples, "voice_ttfa_seconds_count", service="fish_tts_service") == 1
    assert _value(samples, "voice_startup_seconds_count", phase="processors") == 1
    assert _value(samples, "voice_usage_total", kind="llm_completion_tokens") == 120
    assert _value(samples, "voice_turns_total", result="completed") == 1
    assert _value(samples, "voice_sweep_runs_total") == 2
    assert _value(samples, "voice_sweep_failures_total") == 1


def test_no_identifiers_in_rendered_metrics():
    async def scenario():
        registry = _registry()
        metrics = Metrics("9.9.9")
        metrics.attach(registry)
        pending = await registry.start("conv-secret-123", {"userId": "user-secret"}, None)
        text = metrics.render().decode()
        assert "conv-secret-123" not in text
        assert "user-secret" not in text
        assert pending.session_id not in text

    asyncio.run(scenario())


def test_normalize_service_collapses_pipeline_suffixes():
    assert normalize_service("DeepgramSTTService#0") == "deepgram_stt_service"
    assert normalize_service("OpenAILLMService#3") == "open_ai_llm_service"
    assert normalize_service("DeepgramSTTService#7") == normalize_service("DeepgramSTTService#0")


def test_build_observers_returns_the_four_bridges():
    observers = build_observers(Metrics("9.9.9"))
    assert len(observers) == 4
    names = {type(o).__name__ for o in observers}
    assert names == {
        "ServiceMetricsObserver",
        "StartupTimingObserver",
        "UserBotLatencyObserver",
        "TurnTrackingObserver",
    }
