"""The actions."""

from __future__ import annotations

from typing import Any

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry
from pytest_homeassistant_custom_component.test_util.aiohttp import (
    AiohttpClientMocker,
    AiohttpClientMockResponse,
)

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


def _entry_id(number: int) -> str:
    return f"0199cccc-0000-7000-8000-{number:012d}"


async def test_update_meal_keeps_the_fields_that_the_call_leaves_out(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    server: AiohttpClientMocker,
    plan: list[dict[str, Any]],
) -> None:
    curry = next(item for item in plan if item["id"] == _entry_id(4))

    async def change(method: str, url: Any, data: Any) -> Any:
        curry.update(
            day=data["day"],
            entryType=data["entryType"],
            title=data["title"],
            note=data["note"],
            recipeScale=data["recipeScale"],
        )
        if "recipeId" not in data:
            curry.pop("recipe", None)
        return AiohttpClientMockResponse("PUT", url, json=curry)

    server.get(f"{URL}/api/v1/meal-plan/entries/{_entry_id(4)}", json=dict(curry))
    server.put(f"{URL}/api/v1/meal-plan/entries/{_entry_id(4)}", side_effect=change)

    response = await _call(
        hass, "update_meal", {"meal_id": _entry_id(4), "day": "2026-12-17"}
    )
    assert response["entry"]["day"] == "2026-12-17"
    body = next(call[2] for call in reversed(server.mock_calls) if call[0] == "PUT")
    assert body == {
        "day": "2026-12-17",
        "entryType": "dinner",
        "wholeWeek": False,
        "title": "",
        "note": "Start the rice",
        "recipeScale": 2,
        "recipeId": CURRY_ID,
    }
    await hass.async_block_till_done()
    assert hass.states.get("sensor.mealie_family_dinner_today").state == "Greek Salad"

    # An empty recipe takes the recipe off, and then the entry needs a title.
    server.get(f"{URL}/api/v1/meal-plan/entries/{_entry_id(4)}", json=dict(curry))
    with pytest.raises(ServiceValidationError):
        await _call(hass, "update_meal", {"meal_id": _entry_id(4), "recipe": ""})
    response = await _call(
        hass,
        "update_meal",
        {"meal_id": _entry_id(4), "recipe": "", "title": "Takeout", "meal": "lunch"},
    )
    assert response["entry"]["recipe"] is None
    body = next(call[2] for call in reversed(server.mock_calls) if call[0] == "PUT")
    assert "recipeId" not in body
    assert (body["title"], body["entryType"]) == ("Takeout", "lunch")


async def test_update_and_remove_refuse_an_id_that_the_plan_does_not_have(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    missing = _entry_id(99)
    server.get(f"{URL}/api/v1/meal-plan/entries/{missing}", status=404, json={})
    server.delete(f"{URL}/api/v1/meal-plan/entries/{missing}", status=404, json={})
    for name, data in (
        ("update_meal", {"meal_id": missing, "note": "x"}),
        ("update_meal", {"meal_id": "../../recipes", "note": "x"}),
    ):
        with pytest.raises(ServiceValidationError, match="no entry with that id"):
            await _call(hass, name, data)
    with pytest.raises(ServiceValidationError, match="no entry with that id"):
        await hass.services.async_call(
            DOMAIN, "remove_meal", {"meal_id": missing}, blocking=True
        )


async def test_remove_meal(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    server: AiohttpClientMocker,
    plan: list[dict[str, Any]],
) -> None:
    async def remove(method: str, url: Any, data: Any) -> Any:
        plan[:] = [item for item in plan if item["id"] != _entry_id(5)]
        return AiohttpClientMockResponse("DELETE", url, status=204)

    server.delete(f"{URL}/api/v1/meal-plan/entries/{_entry_id(5)}", side_effect=remove)
    await hass.services.async_call(
        DOMAIN, "remove_meal", {"meal_id": _entry_id(5)}, blocking=True
    )
    await hass.async_block_till_done()
    assert hass.states.get("sensor.mealie_family_dinner_today").state == (
        "Chicken Tikka Masala"
    )


async def test_find_recipes(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    server.get(f"{URL}/api/v1/recipes?limit=5&q=salad", json={"items": [SALAD]})
    server.get(f"{URL}/api/v1/recipes?limit=10", json={"items": [CURRY, SALAD]})

    response = await _call(hass, "find_recipes", {"query": " salad ", "limit": 5})
    assert [recipe["name"] for recipe in response["recipes"]] == ["Greek Salad"]
    assert response["recipes"][0]["image"].endswith("/image/small?v=abc123")
    assert "ingredients" not in response["recipes"][0]

    response = await _call(hass, "find_recipes", {})
    assert [recipe["name"] for recipe in response["recipes"]] == [
        "Chicken Tikka Masala",
        "Greek Salad",
    ]
