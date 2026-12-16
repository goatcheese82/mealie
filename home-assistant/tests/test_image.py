"""The pictures of the recipes, as entities and for the cards."""

from __future__ import annotations

from http import HTTPStatus
from typing import Any

from pytest_homeassistant_custom_component.common import MockConfigEntry
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from homeassistant.core import HomeAssistant

from .conftest import CURRY_ID, OATS_ID


async def test_the_picture_of_dinner(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, hass_client: Any
) -> None:
    state = hass.states.get("image.mealie_family_dinner_today")
    assert state.state not in ("unknown", "unavailable")
    client = await hass_client()
    response = await client.get(state.attributes["entity_picture"])
    assert response.status == HTTPStatus.OK
    assert response.content_type == "image/webp"
    assert await response.read() == f"medium image of {CURRY_ID}".encode()


async def test_a_meal_without_a_picture(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    assert hass.states.get("image.mealie_family_breakfast_today").state == "unknown"


async def test_the_cards_read_an_image_through_home_assistant(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    server: AiohttpClientMocker,
    hass_client: Any,
    hass_client_no_auth: Any,
) -> None:
    path = f"/api/mealie_go/{loaded_entry.entry_id}/recipes/{CURRY_ID}/image/small"

    client = await hass_client()
    response = await client.get(f"{path}?v=abc123")
    assert response.status == HTTPStatus.OK
    assert await response.read() == f"small image of {CURRY_ID}".encode()
    assert "immutable" in response.headers["Cache-Control"]
    assert response.headers["X-Content-Type-Options"] == "nosniff"

    assert (await client.get(f"{path.replace('small', 'huge')}")).status == 404
    assert (await client.get(path.replace(CURRY_ID, "../../me"))).status == 404
    assert (await client.get(path.replace(loaded_entry.entry_id, "x"))).status == 404

    server.get(
        f"http://mealie.test:9000/api/v1/recipes/{OATS_ID}/images/small.webp",
        status=404,
        json={"detail": "No image."},
    )
    assert (await client.get(path.replace(CURRY_ID, OATS_ID))).status == 404

    anonymous = await hass_client_no_auth()
    assert (await anonymous.get(f"{path}?v=abc123")).status == HTTPStatus.UNAUTHORIZED
