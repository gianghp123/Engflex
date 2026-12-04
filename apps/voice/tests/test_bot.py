"""Pipeline entrypoint tests."""

from app.schemas import RunnerBody
from prompts import resolve_level


def test_level_precedence_learner_over_scenario():
    assert resolve_level("B1", "C1") == "B1"


def test_runner_body_carries_persona_and_scenario():
    body = RunnerBody.model_validate(
        {
            "userId": "u1",
            "conversationId": "c1",
            "maxDuration": 300,
            "persona": {"name": "Amelia", "roleTitle": "Hiring director"},
            "scenario": {"title": "T", "objective": "O.", "cefrLevel": "B2"},
            "learner": {"level": "B1"},
        }
    )
    assert body.persona is not None and body.persona.name == "Amelia"
    assert body.scenario is not None and body.scenario.cefrLevel == "B2"
    assert body.learner is not None and body.learner.level == "B1"
