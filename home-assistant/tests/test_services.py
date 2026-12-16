"""The actions."""

from __future__ import annotations

from typing import Any

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ServiceValidationError

from .conftest import CURRY, CURRY_ID, SALAD, TODAY, URL, plan_entry
from custom_components.mealie_go.const import DOMAIN


async def _call(hass: HomeAssistant, name: str, data: dict[str, Any]) -> dict[str, Any]:
    return await hass.services.async_call(
        DOMAIN, name, data, blocking=True, return_response=True
    )


async def test_get_meal_plan(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    response = await _call(hass, "get_meal_plan", {})
    assert response["start_date"] == "2026-12-16"
    assert response["end_date"] == "2026-12-22"
    assert [(e["day"], e["meal"], e["name"]) for e in response["entries"]] == [
        ("2026-12-14", "snack", "Granola"),
        ("2026-12-16", "breakfast", "Overnight Oats"),
        ("2026-12-16", "lunch", "Leftovers"),
        ("2026-12-16", "dinner", "Chicken Tikka Masala"),
        ("2026-12-16", "dinner", "Greek Salad"),
        ("2026-12-17", "dinner", "Greek Salad"),
        ("2026-12-19", "dinner", "Pizza night"),
    ]

    response = await _call(
        hass,
        "get_meal_plan",
        {
            "config_entry_id": loaded_entry.entry_id,
            "start_date": "2026-12-15",
            "end_date": "2026-12-15",
        },
    )
    assert [e["name"] for e in response["entries"]] == ["Granola", "Greek Salad"]

    with pytest.raises(ServiceValidationError):
        await _call(
            hass,
            "get_meal_plan",
            {"start_date": "2026-12-15", "end_date": "2026-12-01"},
        )
    with pytest.raises(ServiceValidationError):
        await _call(
            hass,
            "get_meal_plan",
            {"start_date": "2026-01-01", "end_date": "2027-06-01"},
        )


async def test_get_recipe(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    by_slug = await _call(hass, "get_recipe", {"recipe": "chicken-tikka-masala"})
    by_id = await _call(hass, "get_recipe", {"recipe": CURRY_ID})
    assert by_slug == by_id
    recipe = by_slug["recipe"]
    assert recipe["name"] == "Chicken Tikka Masala"
    assert [i["text"] for i in recipe["ingredients"]] == [
        "1 cup plain yogurt",
        "2 onions, diced",
    ]

    half = await _call(hass, "get_recipe", {"recipe": CURRY_ID, "scale": 0.5})
    assert half["recipe"]["servings"] == 2
    assert half["recipe"]["ingredients"][0]["text"] == "½ cup plain yogurt"

    server.get(f"{URL}/api/v1/recipes/slug/nothing", status=404, json={"detail": "No."})
    with pytest.raises(ServiceValidationError):
        await _call(hass, "get_recipe", {"recipe": "nothing"})


async def test_add_meal(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    server: AiohttpClientMocker,
    plan: list[dict[str, Any]],
) -> None:
    async def add(method: str, url: Any, data: Any) -> Any:
        from pytest_homeassistant_custom_component.test_util.aiohttp import (
            AiohttpClientMockResponse,
        )

        item = plan_entry(
            30,
            TODAY,
            data["entryType"],
            recipe=CURRY if data.get("recipeId") == CURRY_ID else None,
            title=data["title"],
            note=data["note"],
            scale=data["recipeScale"],
            position=8,
        )
        plan.append(item)
        return AiohttpClientMockResponse("POST", url, status=201, json=item)

    server.post(f"{URL}/api/v1/meal-plan/entries", side_effect=add)

    response = await _call(
        hass,
        "add_meal",
        {
            "day": "2026-12-16",
            "meal": "dessert",
            "recipe": "chicken-tikka-masala",
            "note": "For the guests",
            "scale": 2,
        },
    )
    assert response["entry"]["name"] == "Chicken Tikka Masala"
    method, url, body, _headers = server.mock_calls[-2]
    assert (method, url.path) == ("POST", "/api/v1/meal-plan/entries")
    assert body == {
        "day": "2026-12-16",
        "entryType": "dessert",
        "wholeWeek": False,
        "title": "",
        "note": "For the guests",
        "recipeScale": 2.0,
        "recipeId": CURRY_ID,
    }
    await hass.async_block_till_done()
    assert hass.states.get("sensor.mealie_family_meals_today").state == "6"

    with pytest.raises(ServiceValidationError):
        await _call(hass, "add_meal", {"day": "2026-12-16", "meal": "dinner"})


async def test_add_random_meal(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    server.post(
        f"{URL}/api/v1/meal-plan/entries/random",
        status=201,
        json=plan_entry(31, TODAY, "dinner", recipe=SALAD),
    )
    response = await _call(
        hass, "add_random_meal", {"day": "2026-12-16", "meal": "dinner"}
    )
    assert response["entry"]["recipe"]["name"] == "Greek Salad"

    server.clear_requests()
    server.post(
        f"{URL}/api/v1/meal-plan/entries/random",
        status=409,
        json={"status": 409, "detail": "No recipe fits the rules."},
    )
    with pytest.raises(ServiceValidationError, match="No recipe fits the rules"):
        await _call(hass, "add_random_meal", {"day": "2026-12-16", "meal": "dinner"})
