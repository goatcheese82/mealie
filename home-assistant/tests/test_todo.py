"""The shopping lists as to-do lists."""

from __future__ import annotations

from datetime import timedelta
from typing import Any

import pytest
from pytest_homeassistant_custom_component.common import (
    MockConfigEntry,
    async_fire_time_changed,
)

from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError, ServiceValidationError

from .shopping import LIST_ID, SECOND_LIST_ID, ShoppingServer

ENTITY = "todo.mealie_family_groceries"


@pytest.fixture
def shopping() -> ShoppingServer:
    """Return a server with one list."""
    server = ShoppingServer()
    server.add_list(LIST_ID, "Groceries", "2 cups milk, whole", "3 onions", "foil")
    server.find("foil")["checked"] = True
    return server


async def _items(hass: HomeAssistant) -> list[dict[str, Any]]:
    answer = await hass.services.async_call(
        "todo",
        "get_items",
        target={"entity_id": ENTITY},
        blocking=True,
        return_response=True,
    )
    return answer[ENTITY]["items"]


async def _texts(hass: HomeAssistant) -> list[str]:
    return [
        f"{'x ' if i['status'] == 'completed' else ''}{i['summary']}"
        for i in await _items(hass)
    ]


async def _call(hass: HomeAssistant, action: str, data: dict[str, Any]) -> None:
    await hass.services.async_call(
        "todo", action, data, target={"entity_id": ENTITY}, blocking=True
    )


async def _later(hass: HomeAssistant, freezer: Any, seconds: int = 31) -> None:
    freezer.tick(timedelta(seconds=seconds))
    async_fire_time_changed(hass)
    await hass.async_block_till_done()


async def test_a_list_has_its_items(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    assert hass.states.get(ENTITY).state == "2"
    assert await _texts(hass) == ["2 cups milk, whole", "3 onions", "x foil"]


async def test_items_change_in_mealie(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, shopping: ShoppingServer
) -> None:
    await _call(hass, "add_item", {"item": "2 onions"})
    await _call(hass, "add_item", {"item": "2 paper towels"})
    # The server knows the onions, so the list has them one time.
    assert shopping.names() == [
        "2 milk, whole",
        "5 onion",
        "x 0 foil",
        "2 paper towels",
    ]
    assert await _texts(hass) == [
        "2 cups milk, whole",
        "5 onions",
        "x foil",
        "2 paper towels",
    ]

    await _call(
        hass, "update_item", {"item": "2 paper towels", "rename": "4 paper towels"}
    )
    await _call(hass, "update_item", {"item": "5 onions", "status": "completed"})
    await _call(hass, "update_item", {"item": "foil", "status": "needs_action"})
    await _call(hass, "remove_item", {"item": ["2 cups milk, whole"]})
    assert sorted(shopping.names()) == ["0 foil", "4 paper towels", "x 5 onion"]
    assert hass.states.get(ENTITY).state == "2"


async def test_a_new_text_keeps_the_label(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, shopping: ShoppingServer
) -> None:
    shopping.change(shopping.find("onion"), ownLabelId="0199-label")
    entry = hass.config_entries.async_entries("mealie_go")[0]
    await entry.runtime_data.shopping.async_refresh()
    await _call(hass, "update_item", {"item": "3 onions", "rename": "4 onions"})
    assert shopping.find("onion")["ownLabelId"] == "0199-label"
    assert shopping.find("onion")["quantity"] == 4


async def test_lists_come_and_go(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    shopping: ShoppingServer,
    freezer: Any,
) -> None:
    shopping.add_list(SECOND_LIST_ID, "Hardware", "2 hooks")
    await _later(hass, freezer)
    assert hass.states.get("todo.mealie_family_hardware").state == "1"

    del shopping.lists[SECOND_LIST_ID]
    await _later(hass, freezer)
    assert hass.states.get("todo.mealie_family_hardware") is None
    assert hass.states.get(ENTITY).state == "2"


async def test_a_server_that_is_down(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    shopping: ShoppingServer,
    freezer: Any,
) -> None:
    shopping.down = True
    with pytest.raises(HomeAssistantError):
        await _call(hass, "add_item", {"item": "bread"})
    await _later(hass, freezer)
    assert hass.states.get(ENTITY).state == "unavailable"
    shopping.down = False
    await _later(hass, freezer)
    assert hass.states.get(ENTITY).state == "2"


async def test_an_item_that_another_person_removed(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, shopping: ShoppingServer
) -> None:
    shopping.remove(shopping.find("onion"))
    with pytest.raises(ServiceValidationError):
        await _call(hass, "remove_item", {"item": ["3 onions"]})
