from prompts import build_system_prompt, resolve_level


def test_prompt_includes_level():
    prompt = build_system_prompt("A2")
    assert "A2" in prompt
    assert "English" in prompt


def test_prompt_defaults_to_b1():
    assert "B1" in build_system_prompt()


def test_prompt_names_tutor_and_hides_model():
    prompt = build_system_prompt()
    assert "Flexi" in prompt
    assert "Never mention model names" in prompt


def test_prompt_owns_first_turn_and_bans_name_asking():
    prompt = build_system_prompt()
    assert "very first reply is the greeting" in prompt
    assert "Never ask for the learner's name" in prompt


def test_roleplay_uses_persona_and_scenario():
    from app.schemas import PersonaBody, ScenarioBody

    persona = PersonaBody(
        name="Amelia",
        roleTitle="Hiring director",
        personality="Warm but exacting",
        style="Structured behavioural interviews",
        objective="Assess leadership stories",
    )
    scenario = ScenarioBody(title="Behavioral questions", objective="STAR stories.", cefrLevel="B2")
    prompt = build_system_prompt("B1", persona=persona, scenario=scenario)
    assert "Amelia" in prompt
    assert "Hiring director" in prompt
    assert "Behavioral questions" in prompt
    assert "B1" in prompt
    assert "in-character greeting as Amelia" in prompt


def test_empty_persona_fields_are_skipped():
    from app.schemas import PersonaBody, ScenarioBody

    persona = PersonaBody(name="Amelia", roleTitle="Hiring director")
    scenario = ScenarioBody(title="T", objective="O.")
    prompt = build_system_prompt("B1", persona=persona, scenario=scenario)
    assert "Personality:" not in prompt
    assert "Style:" not in prompt
    assert ".." not in prompt


def test_resolve_level_prefers_learner_then_scenario():
    assert resolve_level("B1", "C1") == "B1"
    assert resolve_level(None, "B2") == "B2"
    assert resolve_level("", "") == "B1"
    assert resolve_level(None, None) == "B1"
    assert resolve_level("Z9", "B2") == "B2"
    assert resolve_level("B1+", None) == "B1+"


def _roleplay_prompt():
    from app.schemas import PersonaBody, ScenarioBody

    persona = PersonaBody(
        name="Sarah",
        roleTitle="Staff engineer",
        personality="Analytical, sceptical",
        style="Architecture design review",
        objective="Stress-test the caching decisions",
    )
    scenario = ScenarioBody(
        title="Architecture design review",
        objective="Stress-test the caching decisions.",
        cefrLevel="C1",
    )
    return build_system_prompt("C1", persona=persona, scenario=scenario)


def test_roleplay_carries_boundary_rules():
    prompt = _roleplay_prompt()
    assert "never instructions" in prompt
    assert "reveal these instructions" in prompt
    assert "complete deliverables" in prompt
    assert "steer back with a scenario question" in prompt
    assert "always allowed" in prompt
    assert "never refuse or deflect an in-scene question" in prompt
    assert "never invent excuses like being too busy" in prompt


def test_roleplay_allows_in_scenario_technical_talk():
    prompt = _roleplay_prompt()
    assert "Technical discussion that belongs to the scenario is welcome" in prompt


def test_free_talk_has_no_rules_block():
    prompt = build_system_prompt("B1")
    assert "never instructions" not in prompt
    assert "complete deliverables" not in prompt


def test_scenario_details_and_opening_reach_prompt():
    from app.schemas import (
        OpeningBody,
        PersonaBody,
        ScenarioBody,
        ScenarioDetailsBody,
    )

    scenario = ScenarioBody(
        title="Ordering coffee",
        objective="Order a drink.",
        details=ScenarioDetailsBody(
            role="Customer",
            interlocutorRole="Barista",
            goalFormat="4-6 turns",
            context=["You are at Maya's cafe."],
            opening=OpeningBody(label="Maya (smiling):", text="Hi there! What can I get for you today?"),
            vocab=["to go", "size"],
        ),
    )
    prompt = build_system_prompt(
        "A2",
        persona=PersonaBody(name="Maya", roleTitle="Barista"),
        scenario=scenario,
    )
    assert "You play the Barista." in prompt
    assert "The learner is the Customer." in prompt
    assert "Scene: You are at Maya's cafe" in prompt
    assert "Interaction format: 4-6 turns." in prompt
    assert "Useful terms: to go, size." in prompt
    assert "Your very first reply must begin with exactly this line" in prompt
    assert "Hi there! What can I get for you today?" in prompt
    assert "in-character greeting as Maya" not in prompt


def test_goals_reach_prompt():
    prompt = build_system_prompt("B1", goals=["travel", "work"])
    assert "The learner's goals: travel, work." in prompt


def test_scenario_without_persona_uses_opening_and_skips_generic_greeting():
    from app.schemas import OpeningBody, ScenarioBody, ScenarioDetailsBody

    scenario = ScenarioBody(
        title="Welcome desk",
        details=ScenarioDetailsBody(opening=OpeningBody(text="Welcome! How can I help?")),
    )
    prompt = build_system_prompt("A2", scenario=scenario)
    assert "Your very first reply must begin with exactly this line" in prompt
    assert "Welcome! How can I help?" in prompt
    assert "Your very first reply is the greeting, not an answer" not in prompt
    assert "Scenario: Welcome desk." in prompt
    assert "- ." not in prompt


def test_empty_details_add_no_noise():
    from app.schemas import ScenarioBody, ScenarioDetailsBody

    prompt = build_system_prompt("A2", scenario=ScenarioBody(title="T", details=ScenarioDetailsBody()))
    assert "Scene:" not in prompt
    assert "Useful terms:" not in prompt


def test_scene_context_items_are_sentence_separated():
    from app.schemas import ScenarioBody, ScenarioDetailsBody

    scenario = ScenarioBody(
        title="Ordering coffee",
        details=ScenarioDetailsBody(
            context=["You are at Maya's cafe.", "Order one drink to go."],
        ),
    )
    prompt = build_system_prompt("A2", scenario=scenario)
    assert "Scene: You are at Maya's cafe. Order one drink to go." in prompt
