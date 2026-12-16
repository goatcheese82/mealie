"""The sensors of the meals of today."""

from __future__ import annotations

from typing import Any

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry

from homeassistant.core import HomeAssistant
from homeassistant.helpers import entity_registry as er

from .conftest import CURRY_ID, TODAY, URL


async def test_dinner_has_the_recipe_with_its_scale(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    state = hass.states.get("sensor.mealie_family_dinner_today")
    assert state.state == "Chicken Tikka Masala, Greek Salad"
    attributes = state.attributes
    assert attributes["day"] == TODAY.isoformat()
    assert attributes["meal"] == "dinner"
    assert attributes["config_entry_id"] == loaded_entry.entry_id
    assert attributes["recipe"] == "Chicken Tikka Masala"
    assert attributes["recipe_url"] == f"{URL}/recipe/chicken-tikka-masala"
    assert attributes["note"] == "Start the rice"
    assert attributes["total_time"] == "55 minutes"
    # The entry is a double batch.
    assert attributes["servings"] == 8
    assert attributes["ingredients"] == ["2 cups plain yogurt", "4 onions, diced"]
    assert attributes["instructions"] == ["Brown the chicken.", "Simmer the sauce."]
    image = f"/api/mealie_go/{loaded_entry.entry_id}/recipes/{CURRY_ID}/image"
    assert attributes["image"] == f"{image}/medium?v=abc123"

    first, second = attributes["entries"]
    assert first["scale"] == 2
    assert first["recipe"]["ingredients"][0] == {
        "title": "Sauce",
        "text": "2 cups plain yogurt",
    }
    assert first["recipe"]["notes"] == [{"title": "Tip", "text": "Good with naan."}]
    assert first["recipe"]["image"] == f"{image}/small?v=abc123"
    assert second["name"] == "Greek Salad"
    assert second["recipe"]["servings"] == 4


async def test_a_meal_with_only_a_title(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    state = hass.states.get("sensor.mealie_family_lunch_today")
    assert state.state == "Leftovers"
    assert state.attributes["entries"][0]["recipe"] is None
    assert "recipe" not in state.attributes


async def test_a_recipe_without_an_image(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    state = hass.states.get("sensor.mealie_family_breakfast_today")
    assert state.state == "Overnight Oats"
    assert state.attributes["image"] is None


@pytest.mark.parametrize("plan", [[]])
async def test_a_day_without_a_plan(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    state = hass.states.get("sensor.mealie_family_dinner_today")
    assert state.state == "unknown"
    assert state.attributes["entries"] == []
    assert hass.states.get("sensor.mealie_family_meals_today").state == "0"


async def test_meals_today_lists_the_next_days(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    state = hass.states.get("sensor.mealie_family_meals_today")
    # Four entries for the day and one for the week.
    assert state.state == "5"
    days: list[dict[str, Any]] = state.attributes["days"]
    assert [day["day"] for day in days] == [
        f"2026-12-{number}" for number in range(16, 23)
    ]
    assert [e["name"] for e in days[0]["entries"]] == [
        "Overnight Oats",
        "Leftovers",
        "Chicken Tikka Masala",
        "Greek Salad",
    ]
    assert [e["name"] for e in days[1]["entries"]] == ["Greek Salad"]
    assert days[2]["entries"] == []
    assert [e["name"] for e in days[3]["entries"]] == ["Pizza night"]
    assert [e["name"] for e in state.attributes["week_entries"]] == ["Granola"]
    # The plan of the days has no ingredients: they are on the meal sensors.
    assert "ingredients" not in days[0]["entries"][2]["recipe"]


async def test_the_small_meals_start_off(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    registry = er.async_get(hass)
    assert hass.states.get("sensor.mealie_family_snack_today") is None
    entry = registry.async_get("sensor.mealie_family_snack_today")
    assert entry is not None
    assert entry.disabled_by is er.RegistryEntryDisabler.INTEGRATION
