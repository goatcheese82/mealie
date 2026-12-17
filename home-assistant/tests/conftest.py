"""Fixtures: a server with a meal plan, as the API of Mealie (Go) answers."""

from __future__ import annotations

from collections.abc import Iterator
from datetime import date, timedelta
from typing import TYPE_CHECKING, Any

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from homeassistant.const import CONF_API_TOKEN, CONF_URL
from homeassistant.core import HomeAssistant

from custom_components.mealie_go.const import CONF_VERIFY_SSL, DOMAIN

if TYPE_CHECKING:
    from .shopping import ShoppingServer

URL = "http://mealie.test:9000"
TOKEN = "secret-token"
HOUSEHOLD_ID = "0199aaaa-0000-7000-8000-000000000001"
TODAY = date(2026, 12, 16)
NOW = "2026-12-16 15:00:00+00:00"

CURRY_ID = "0199bbbb-0000-7000-8000-000000000001"
OATS_ID = "0199bbbb-0000-7000-8000-000000000002"
SALAD_ID = "0199bbbb-0000-7000-8000-000000000003"

CUP = {
    "id": "u1",
    "name": "cup",
    "pluralName": "cups",
    "abbreviation": "c",
    "pluralAbbreviation": "",
    "useAbbreviation": False,
    "fraction": True,
}


def recipe_summary(recipe_id: str, name: str, slug: str, **more: Any) -> dict[str, Any]:
    """Return a recipe as an entry of the meal plan has it."""
    return {
        "id": recipe_id,
        "name": name,
        "slug": slug,
        "description": f"About {name}.",
        "prepTime": "20 minutes",
        "performTime": "35 minutes",
        "totalTime": "55 minutes",
        "servings": 4,
        "yieldQuantity": 0,
        "yieldText": "",
        "sourceUrl": "",
        "tags": [],
        "categories": [],
        "tools": [],
        "image": {
            size: f"/api/v1/recipes/{recipe_id}/images/{size}.webp?v=abc123"
            for size in ("original", "medium", "small")
        },
        "updatedAt": "2026-12-10T10:00:00Z",
        **more,
    }


CURRY = recipe_summary(CURRY_ID, "Chicken Tikka Masala", "chicken-tikka-masala")
OATS = recipe_summary(OATS_ID, "Overnight Oats", "overnight-oats", image=None)
SALAD = recipe_summary(SALAD_ID, "Greek Salad", "greek-salad")

CURRY_FULL = {
    **CURRY,
    "ingredients": [
        {
            "id": "i1",
            "title": "Sauce",
            "quantity": 1,
            "unit": CUP,
            "food": {"id": "f1", "name": "plain yogurt", "pluralName": ""},
            "note": "",
            "originalText": "",
            "substitutions": [],
        },
        {
            "id": "i2",
            "title": "",
            "quantity": 2,
            "food": {"id": "f2", "name": "onion", "pluralName": "onions"},
            "note": "diced",
            "originalText": "",
            "substitutions": [],
        },
    ],
    "instructions": [
        {
            "id": "s1",
            "title": "",
            "summary": "",
            "text": "Brown the chicken.",
            "ingredientIds": [],
        },
        {
            "id": "s2",
            "title": "",
            "summary": "",
            "text": "Simmer the sauce.",
            "ingredientIds": [],
        },
    ],
    "notes": [{"id": "n1", "title": "Tip", "text": "Good with naan."}],
}
OATS_FULL = {**OATS, "ingredients": [], "instructions": [], "notes": []}


def plan_entry(
    number: int,
    day: date,
    meal: str,
    *,
    recipe: dict[str, Any] | None = None,
    title: str = "",
    note: str = "",
    scale: float = 1,
    whole_week: bool = False,
    position: int = 0,
) -> dict[str, Any]:
    """Return an entry as the server gives it."""
    entry: dict[str, Any] = {
        "id": f"0199cccc-0000-7000-8000-{number:012d}",
        "day": day.isoformat(),
        "wholeWeek": whole_week,
        "entryType": meal,
        "position": position,
        "title": title,
        "note": note,
        "recipeScale": scale,
    }
    if recipe:
        entry["recipe"] = recipe
    return entry


def default_plan() -> list[dict[str, Any]]:
    """Return a plan for yesterday, today and the next days."""
    return [
        plan_entry(1, TODAY - timedelta(days=1), "dinner", recipe=SALAD),
        plan_entry(2, TODAY, "breakfast", recipe=OATS),
        plan_entry(3, TODAY, "lunch", title="Leftovers", position=1),
        plan_entry(
            4, TODAY, "dinner", recipe=CURRY, note="Start the rice", scale=2, position=2
        ),
        plan_entry(5, TODAY, "dinner", recipe=SALAD, position=3),
        plan_entry(6, TODAY + timedelta(days=1), "dinner", recipe=SALAD),
        plan_entry(7, TODAY + timedelta(days=3), "dinner", title="Pizza night"),
        plan_entry(
            8, TODAY - timedelta(days=2), "snack", title="Granola", whole_week=True
        ),
    ]


@pytest.fixture(autouse=True)
def auto_enable_custom_integrations(enable_custom_integrations: None) -> None:
    """Let Home Assistant load the integration from custom_components."""


@pytest.fixture
def plan() -> list[dict[str, Any]]:
    """Return the entries that the mocked server has. A test can change them."""
    return default_plan()


@pytest.fixture
def shopping() -> ShoppingServer:
    """Return the shopping lists that the mocked server has: none at the start."""
    from .shopping import ShoppingServer

    return ShoppingServer()


@pytest.fixture
def server(
    aioclient_mock: AiohttpClientMocker,
    plan: list[dict[str, Any]],
    shopping: ShoppingServer,
) -> Iterator[AiohttpClientMocker]:
    """Mock the API of the server."""
    shopping.mock(aioclient_mock)

    async def entries(method: str, url: Any, data: Any) -> Any:
        first = date.fromisoformat(url.query["from"])
        last = date.fromisoformat(url.query["to"])
        items = []
        for item in plan:
            start = date.fromisoformat(item["day"])
            end = start + timedelta(days=6 if item["wholeWeek"] else 0)
            if start <= last and end >= first:
                items.append(item)
        return _json_response(aioclient_mock, {"items": items})

    aioclient_mock.get(
        f"{URL}/api/v1/health", json={"status": "ok", "version": "1.2.3"}
    )
    aioclient_mock.get(
        f"{URL}/api/v1/me",
        json={
            "id": "0199dddd-0000-7000-8000-000000000001",
            "username": "ben",
            "household": {"id": HOUSEHOLD_ID, "name": "Family"},
            "group": {"id": "0199eeee-0000-7000-8000-000000000001", "name": "Home"},
        },
    )
    aioclient_mock.get(
        f"{URL}/api/v1/households/self",
        json={"id": HOUSEHOLD_ID, "name": "Family", "firstDayOfWeek": 1},
    )
    aioclient_mock.get(f"{URL}/api/v1/meal-plan/entries", side_effect=entries)
    aioclient_mock.get(f"{URL}/api/v1/recipes/{CURRY_ID}", json=CURRY_FULL)
    aioclient_mock.get(f"{URL}/api/v1/recipes/{OATS_ID}", json=OATS_FULL)
    aioclient_mock.get(
        f"{URL}/api/v1/recipes/{SALAD_ID}",
        json={**SALAD, "ingredients": [], "instructions": [], "notes": []},
    )
    aioclient_mock.get(
        f"{URL}/api/v1/recipes/slug/chicken-tikka-masala", json=CURRY_FULL
    )
    for recipe_id in (CURRY_ID, SALAD_ID):
        for size in ("small", "medium"):
            aioclient_mock.get(
                f"{URL}/api/v1/recipes/{recipe_id}/images/{size}.webp?v=abc123",
                content=f"{size} image of {recipe_id}".encode(),
                headers={"Content-Type": "image/webp"},
            )
    yield aioclient_mock


def _json_response(mocker: AiohttpClientMocker, data: Any) -> Any:
    from pytest_homeassistant_custom_component.test_util.aiohttp import (
        AiohttpClientMockResponse,
    )

    return AiohttpClientMockResponse("GET", URL, json=data)


@pytest.fixture
def config_entry(hass: HomeAssistant) -> MockConfigEntry:
    """Return a config entry of the household. It is not set up."""
    entry = MockConfigEntry(
        domain=DOMAIN,
        title="Family",
        unique_id=HOUSEHOLD_ID,
        data={CONF_URL: URL, CONF_API_TOKEN: TOKEN, CONF_VERIFY_SSL: True},
    )
    entry.add_to_hass(hass)
    return entry


@pytest.fixture
async def loaded_entry(
    hass: HomeAssistant,
    config_entry: MockConfigEntry,
    server: AiohttpClientMocker,
    freezer: Any,
) -> MockConfigEntry:
    """Return the config entry after its setup, on the afternoon of TODAY."""
    freezer.move_to(NOW)
    await hass.config.async_set_time_zone("UTC")
    assert await hass.config_entries.async_setup(config_entry.entry_id)
    await hass.async_block_till_done()
    return config_entry
