"""GET /metrics over HTTP, and the dispatcher observations behind it."""

import asyncio

import pytest
from fastapi.testclient import TestClient
from prometheus_client.parser import text_string_to_metric_families
from server_fakes import FakeHandler

from config import Settings
from server import create_app

SECRET = "test-secret"


def _config(**overrides) -> Settings:
    cfg = Settings.model_validate({})
    cfg.internal_secret = SECRET
    cfg.drain_grace_sec = 1
    for key, value in overrides.items():
        setattr(cfg, key, value)
    return cfg


def _samples(client: TestClient) -> dict[tuple[str, tuple], float]:
    text = client.get("/metrics").text
    out: dict[tuple[str, tuple], float] = {}
    for family in text_string_to_metric_families(text):
        for sample in family.samples:
            out[(sample.name, tuple(sorted(sample.labels.items())))] = sample.value
    return out


def _value(samples: dict, name: str, **labels) -> float:
    return samples.get((name, tuple(sorted(labels.items()))), 0.0)


def _auth() -> dict:
    return {"X-Internal-Secret": SECRET}


def _start(client: TestClient, conversation: str = "c1"):
    return client.post(
        "/start",
        json={
            "transport": "webrtc",
            "enableDefaultIceServers": False,
            "body": {"userId": "u1", "conversationId": conversation, "maxDuration": 300},
        },
        headers=_auth(),
    )


def _offer(client: TestClient, session_id: str):
    return client.post(
        f"/sessions/{session_id}/api/offer",
        json={"sdp": "v=0 offer", "type": "offer"},
        headers=_auth(),
    )


@pytest.fixture
def captured():
    return []


def _client(monkeypatch, captured, **overrides) -> TestClient:
    async def fake_run_session(runner_args, *, registry, metrics=None):
        captured.append(runner_args)
        try:
            await asyncio.Event().wait()
        except asyncio.CancelledError:
            registry.end_live(runner_args.session_id, reason="cancelled")
            raise

    monkeypatch.setattr("server.run_session", fake_run_session)
    return TestClient(create_app(config=_config(**overrides), handler=FakeHandler()))


def test_session_counters_move_with_the_lifecycle(monkeypatch, captured):
    with _client(monkeypatch, captured) as client:
        assert _start(client).status_code == 200
        samples = _samples(client)
        assert _value(samples, "voice_sessions_pending") == 1
        assert _value(samples, "voice_sessions_started_total") == 1

        session_id = _start(client).json()["sessionId"]
        assert _offer(client, session_id).status_code == 200
        samples = _samples(client)
        assert _value(samples, "voice_sessions_active") == 1
        assert _value(samples, "voice_sessions_pending") == 0
        assert _value(samples, "voice_session_start_seconds_count") == 1
        assert _value(samples, "voice_offer_seconds_count") == 1


def test_rejection_reason_is_labeled(monkeypatch, captured):
    with _client(monkeypatch, captured, max_sessions=1) as client:
        assert _start(client).status_code == 200
        assert _start(client, "c2").status_code == 429
        samples = _samples(client)
        assert _value(samples, "voice_sessions_rejected_total", reason="max_sessions") == 1


def test_offer_failure_is_observed_and_releases_lease(monkeypatch, captured):
    with _client(monkeypatch, captured) as client:
        session_id = _start(client).json()["sessionId"]

        async def exploding(request, webrtc_connection_callback):
            raise RuntimeError("sdp negotiation failed")

        client.app.state.handler.handle_web_request = exploding
        with pytest.raises(RuntimeError):
            _offer(client, session_id)
        samples = _samples(client)
        assert _value(samples, "voice_offer_seconds_count") == 1
        assert _value(samples, "voice_sessions_dropped_total") == 1
        assert _value(samples, "voice_sessions_pending") == 0


def test_no_identifiers_in_metrics(monkeypatch, captured):
    with _client(monkeypatch, captured) as client:
        _start(client, "conv-secret-123")
        assert "conv-secret-123" not in client.get("/metrics").text


def test_lease_invariant_on_scrape(monkeypatch, captured):
    with _client(monkeypatch, captured) as client:
        session_id = _start(client).json()["sessionId"]
        assert _offer(client, session_id).status_code == 200
        samples = _samples(client)
        started = _value(samples, "voice_sessions_started_total")
        released = (
            _value(samples, "voice_sessions_completed_total")
            + _value(samples, "voice_sessions_expired_total")
            + _value(samples, "voice_sessions_dropped_total")
            + _value(samples, "voice_drain_pending_cancelled_total")
        )
        held = _value(samples, "voice_sessions_active") + _value(samples, "voice_sessions_pending")
        assert started - released - held == 0
