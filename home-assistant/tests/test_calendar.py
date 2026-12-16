"""The calendars of the meal plan."""

from __future__ import annotations

from typing import Any

from pytest_homeassistant_custom_component.common import MockConfigEntry

from homeassistant.core import HomeAssistant
from homeassistant.helpers import entity_registry as er

from .conftest import URL

CALENDAR = "calendar.mealie_family_meal_plan"


async def _events(
    hass: HomeAssistant, entity_id: str, start: str, end: str
) -> list[Any]:
    response = await hass.services.async_call(
        "calendar",
        "get_events",
        {"entity_id": entity_id, "start_date_time": start, "end_date_time": end},
        blocking=True,
        return_response=True,
    )
    return response[entity_id]["events"]


async def test_the_plan_is_one_calendar(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    events = await _events(hass, CALENDAR, "2026-12-16 00:00:00", "2026-12-18 00:00:00")
    assert [(e["summary"], e["start"], e["end"]) for e in events] == [
        ("Snack: Granola", "2026-12-14", "2026-12-21"),
        ("Breakfast: Overnight Oats", "2026-12-16", "2026-12-17"),
        ("Lunch: Leftovers", "2026-12-16", "2026-12-17"),
        ("Dinner: Chicken Tikka Masala", "2026-12-16", "2026-12-17"),
        ("Dinner: Greek Salad", "2026-12-16", "2026-12-17"),
        ("Dinner: Greek Salad", "2026-12-17", "2026-12-18"),
    ]
    curry = events[3]
    assert curry["description"] == (
        "Start the rice\n\nAbout Chicken Tikka Masala.\n\n"
        f"{URL}/recipe/chicken-tikka-masala"
    )


async def test_the_state_is_the_event_of_now(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    state = hass.states.get(CALENDAR)
    assert state.state == "on"
    assert state.attributes["all_day"] is True


async def test_a_calendar_of_one_meal(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    registry = er.async_get(hass)
    dinner = "calendar.mealie_family_dinner"
    assert (
        registry.async_get(dinner).disabled_by is er.RegistryEntryDisabler.INTEGRATION
    )
    registry.async_update_entity(dinner, disabled_by=None)
    await hass.config_entries.async_reload(loaded_entry.entry_id)
    await hass.async_block_till_done()

    events = await _events(hass, dinner, "2026-12-15 00:00:00", "2026-12-20 00:00:00")
    assert [(e["summary"], e["start"]) for e in events] == [
        ("Greek Salad", "2026-12-15"),
        ("Chicken Tikka Masala", "2026-12-16"),
        ("Greek Salad", "2026-12-16"),
        ("Greek Salad", "2026-12-17"),
        ("Pizza night", "2026-12-19"),
    ]
    state = hass.states.get(dinner)
    assert state.attributes["message"] == "Chicken Tikka Masala"
