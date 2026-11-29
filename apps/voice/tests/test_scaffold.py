"""Scaffold smoke tests: config, RunnerBody DTO, no-DSN observability."""

import pytest
from pydantic import ValidationError

from app.schemas import RunnerBody
from config import settings
from observability import bind_session, get_metrics, init_sentry


def test_runner_body_round_trip():
    b = RunnerBody.model_validate({"userId": "u1", "conversationId": "c1", "maxDuration": 60})
    assert b.maxDuration == 60


def test_runner_body_defaults():
    b = RunnerBody.model_validate({"userId": "u1", "conversationId": "c1"})
    assert b.maxDuration == 300


@pytest.mark.parametrize("value", [30, 300, 3600])
def test_runner_body_bounds_accepted(value):
    b = RunnerBody.model_validate({"userId": "u", "conversationId": "c", "maxDuration": value})
    assert b.maxDuration == value


@pytest.mark.parametrize("value", [29, 3601])
def test_runner_body_bounds_rejected(value):
    with pytest.raises(ValidationError):
        RunnerBody.model_validate({"userId": "u", "conversationId": "c", "maxDuration": value})


def test_settings_defaults():
    assert settings.api_url == "http://localhost:8000"
    assert settings.llm_model == "gpt-4o-mini"
    assert settings.max_duration_sec == 3600
    assert settings.idle_timeout_sec == 300


def test_observability_no_dsn():
    assert settings.sentry_dsn == ""
    init_sentry()  # must no-op without a DSN
    assert get_metrics() is None
    log = bind_session("u1", "c1")
    assert log is not None


def test_runner_body_accepts_scenario_details_and_learner():
    b = RunnerBody.model_validate(
        {
            "userId": "u",
            "conversationId": "c",
            "scenario": {
                "title": "T",
                "details": {
                    "role": "Customer",
                    "opening": {"label": "Maya", "text": "Hi!"},
                    "vocab": ["to go"],
                },
            },
            "learner": {"level": "A2", "goals": ["travel"]},
        }
    )
    assert b.scenario is not None
    assert b.scenario.details is not None
    assert b.scenario.details.opening.text == "Hi!"
    assert b.scenario.details.vocab == ["to go"]
    assert b.learner is not None
    assert b.learner.level == "A2"
