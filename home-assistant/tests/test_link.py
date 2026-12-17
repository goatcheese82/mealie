"""The link between a shopping list and another to-do list."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from datetime import timedelta
from typing import Any

import pytest
from pytest_homeassistant_custom_component.common import (
    MockConfigEntry,
    async_fire_time_changed,
)
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from homeassistant.core import HomeAssistant
from homeassistant.data_entry_flow import FlowResultType
from homeassistant.helpers import entity_registry as er, issue_registry as ir

from .shopping import LIST_ID, OtherList, ShoppingServer, add_other_list
from custom_components.mealie_go.const import DOMAIN

OTHER = "todo.groceries"

type Later = Callable[..., Awaitable[None]]


@pytest.fixture
def shopping() -> ShoppingServer:
    """Return a server with one list."""
    server = ShoppingServer()
    server.add_list(LIST_ID, "Groceries")
    return server


@pytest.fixture
def other(request: pytest.FixtureRequest) -> OtherList:
    """Return the other list. It hides the items that are ticked off."""
    return OtherList(shows_completed=getattr(request, "param", False))


@pytest.fixture
def later(hass: HomeAssistant, freezer: Any) -> Later:
    """Return a function that lets time pass, with a look each 31 seconds."""

    async def _later(looks: int = 1) -> None:
        for _ in range(looks):
            freezer.tick(timedelta(seconds=31))
            async_fire_time_changed(hass)
            await hass.async_block_till_done()

    return _later


async def _flow(
    hass: HomeAssistant, entry: MockConfigEntry, todo_list: str = OTHER
) -> Any:
    result = await hass.config_entries.subentries.async_init(
        (entry.entry_id, "link"), context={"source": "user"}
    )
    if result["type"] is not FlowResultType.FORM:
        return result
    result = await hass.config_entries.subentries.async_configure(
        result["flow_id"], {"shopping_list": LIST_ID, "todo_list": todo_list}
    )
    await hass.async_block_till_done()
    return result


@pytest.fixture
async def other_entry(hass: HomeAssistant, other: OtherList) -> MockConfigEntry:
    """Put the other list in Home Assistant."""
    return await add_other_list(hass, other)


@pytest.fixture
async def linked(
    hass: HomeAssistant, other_entry: MockConfigEntry, loaded_entry: MockConfigEntry
) -> MockConfigEntry:
    """Link the two lists."""
    result = await _flow(hass, loaded_entry)
    assert result["type"] is FlowResultType.CREATE_ENTRY
    return loaded_entry


def _quiet(shopping: ShoppingServer, other: OtherList) -> None:
    shopping.writes.clear()
    other.writes.clear()


def _assert_quiet(shopping: ShoppingServer, other: OtherList) -> None:
    assert (shopping.writes, other.writes) == ([], [])


async def test_the_first_look_joins_the_two_lists(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    shopping: ShoppingServer,
    other_entry: MockConfigEntry,
    other: OtherList,
    later: Later,
) -> None:
    shopping.add("2 cups milk")
    shopping.add("3 onions")
    shopping.add("foil", checked=True)
    other.person_adds("bread")
    other.person_adds("3  Onions")
    other.person_adds("2 cup milk")
    await later()
    result = await _flow(hass, loaded_entry)
    assert result["title"] == "Groceries ↔ Groceries"

    # The onions and the milk are on the two lists, so nothing doubles.
    assert shopping.names() == ["2 milk", "3 onion", "x 0 foil", "0 bread"]
    assert other.names() == ["bread", "3  Onions", "2 cup milk"]

    _quiet(shopping, other)
    await later(5)
    _assert_quiet(shopping, other)


async def test_new_items_go_to_the_other_side(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 cups milk")
    await later()
    assert other.names() == ["2 cups milk"]

    other.person_adds("6 onions")
    await later()
    assert shopping.names() == ["2 milk", "6 onion"]
    assert shopping.find("onion")["food"]["name"] == "onion"

    _quiet(shopping, other)
    await later(5)
    _assert_quiet(shopping, other)


async def test_an_amount_that_grows_in_mealie(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    """A recipe adds onions to the onions that the list has."""
    shopping.add("2 onions")
    await later()
    shopping.add("3 onions")
    await later()
    assert other.names() == ["5 onions"]


async def test_an_item_that_the_list_has_already(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    await later()
    other.person_adds("3 onions")
    await later()
    assert shopping.names() == ["5 onion"]
    assert other.names() == ["5 onions"]
    await later(5)
    assert shopping.names() == ["5 onion"]


async def test_an_error_after_a_merge_does_not_add_again(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    await later()
    other.refuse = RuntimeError("no network")
    other.person_adds("3 onions")
    await later(4)
    assert shopping.names() == ["5 onion"]
    other.refuse = None
    await later()
    assert shopping.names() == ["5 onion"]
    assert other.names() == ["5 onions"]


async def test_tick_off_in_the_other_list(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    """The item is hidden there, and is checked in Mealie after a second look."""
    shopping.add("2 onions")
    shopping.add("2 cups milk")
    await later()
    other.person_changes("2 onions", done=True)
    await later()
    assert shopping.names() == ["2 onion", "2 milk"]
    await later(2)
    assert sorted(shopping.names()) == ["2 milk", "x 2 onion"]

    # The person ticked the wrong item, and opens it again.
    other.person_changes("2 onions", done=False)
    await later()
    assert sorted(shopping.names()) == ["2 milk", "2 onion"]
    assert other.names() == ["2 onions", "2 cups milk"]


async def test_a_deleted_item_of_the_other_list_stays_in_mealie(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    await later()
    other.person_removes("2 onions")
    await later(3)
    assert shopping.names() == ["x 2 onion"]


@pytest.mark.parametrize("other", [True], indirect=True)
async def test_a_list_that_shows_completed_items(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    await later()
    other.person_changes("2 onions", done=True)
    await later()
    assert shopping.names() == ["x 2 onion"]

    shopping.change(shopping.find("onion"), checked=False)
    await later()
    assert other.names() == ["2 onions"]

    shopping.change(shopping.find("onion"), checked=True)
    await later()
    assert other.names() == ["x 2 onions"]
    shopping.remove(shopping.find("onion"))
    await later(3)
    assert other.names() == ["x 2 onions"]
    assert shopping.names() == []


async def test_check_in_mealie(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    await later()
    shopping.change(shopping.find("onion"), checked=True)
    await later(3)
    assert other.names() == ["x 2 onions"]

    # The other list does not show the old item, so it gets a new one.
    shopping.change(shopping.find("onion"), checked=False)
    await later(3)
    assert other.names() == ["x 2 onions", "2 onions"]
    assert shopping.names() == ["2 onion"]


async def test_remove_in_mealie(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    shopping.add("2 cups milk")
    await later()
    shopping.remove(shopping.find("onion"))
    await later()
    assert other.names() == ["2 cups milk"]
    assert shopping.names() == ["2 milk"]


async def test_a_new_text_goes_to_the_other_side(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    await later()
    other.person_changes("2 onions", text="4 onions, red")
    await later()
    assert shopping.names() == ["4 onion, red"]
    assert other.names() == ["4 onions, red"]

    shopping.change(shopping.find("onion"), quantity=1)
    await later()
    assert other.names() == ["1 onion, red"]
    _quiet(shopping, other)
    await later(3)
    _assert_quiet(shopping, other)


async def test_the_words_of_a_person_stay(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    """Mealie writes "2 cups milk" for "2 cup milk". The other list keeps its text."""
    other.person_adds("2 cup milk")
    await later(3)
    assert shopping.names() == ["2 milk"]
    assert other.names() == ["2 cup milk"]
    assert other.writes == []


async def test_a_slow_list_gets_no_doubles(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    other.slow = 2
    shopping.add("2 onions")
    await later()
    assert other.names() == ["2 onions"]
    other.refresh()
    await later(3)
    other.refresh()
    await later(3)
    assert other.names() == ["2 onions"]
    assert shopping.names() == ["2 onion"]


async def test_two_people_add_at_the_same_time(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.at_the_same_time = "foil"
    other.person_adds("bread")
    await later(2)
    assert sorted(shopping.names()) == ["0 bread", "0 foil"]
    assert sorted(other.names()) == ["bread", "foil"]

    # The list has the onions, and foil comes from another person.
    shopping.add("2 onions")
    await later()
    shopping.at_the_same_time = "soap"
    other.person_adds("3 onions")
    await later(2)
    assert sorted(shopping.names()) == ["0 bread", "0 foil", "0 soap", "5 onion"]
    assert sorted(other.names()) == ["5 onions", "bread", "foil", "soap"]

    other.slow = 1
    other.at_the_same_time = "tape"
    shopping.add("2 cups milk")
    await later()
    other.refresh()
    await later(2)
    names = ["2 cups milk", "5 onions", "bread", "foil", "soap", "tape"]
    assert sorted(other.names()) == names
    assert len(shopping.names()) == len(names)


async def test_lists_that_do_not_answer_change_nothing(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    other_entry: MockConfigEntry,
    other: OtherList,
    later: Later,
) -> None:
    shopping.add("2 onions")
    await later()
    _quiet(shopping, other)

    await hass.config_entries.async_unload(other_entry.entry_id)
    assert hass.states.get(OTHER).state == "unavailable"
    await later(5)
    assert shopping.names() == ["2 onion"]

    shopping.down = True
    await later(5)
    _assert_quiet(shopping, other)
    assert other.names() == ["2 onions"]


async def test_an_error_of_the_other_list_is_tried_again(
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    other: OtherList,
    later: Later,
    caplog: pytest.LogCaptureFixture,
) -> None:
    other.refuse = RuntimeError("no network")
    shopping.add("2 onions")
    await later(3)
    assert other.names() == []
    assert caplog.text.count("The link of a shopping list waits") == 1
    other.refuse = None
    await later()
    assert other.names() == ["2 onions"]


async def test_an_error_of_mealie_is_tried_again(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("2 onions")
    shopping.add("foil")
    await later()
    shopping.read_only = True
    other.person_changes("2 onions", text="4 onions")
    other.person_changes("foil", done=True)
    other.person_adds("bread")
    await later(4)
    assert shopping.names() == ["2 onion", "0 foil"]
    shopping.read_only = False
    await later()
    assert sorted(shopping.names()) == ["0 bread", "4 onion", "x 0 foil"]


async def test_one_refused_item_does_not_stop_the_others(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    other.person_adds("refuse me")
    other.person_adds("bread")
    shopping.add("2 onions")
    await later()
    assert sorted(shopping.names()) == ["0 bread", "2 onion"]
    assert other.names() == ["refuse me", "bread", "2 onions"]


async def test_the_pairs_stay_after_a_restart(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    other: OtherList,
    later: Later,
) -> None:
    shopping.add("2 onions")
    other.person_adds("2 cup milk")
    await later()
    await hass.config_entries.async_unload(linked.entry_id)
    other.person_changes("2 onions", text="5 onions")
    shopping.change(shopping.find("milk"), quantity=3)
    await hass.config_entries.async_setup(linked.entry_id)
    await hass.async_block_till_done()
    await later()
    assert sorted(shopping.names()) == ["3 milk", "5 onion"]
    assert sorted(other.names()) == ["3 cups milk", "5 onions"]


async def test_a_link_that_a_person_deletes(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    other: OtherList,
    later: Later,
) -> None:
    shopping.add("2 onions")
    await later()
    link_id = next(iter(linked.subentries))
    hass.config_entries.async_remove_subentry(linked, link_id)
    await hass.async_block_till_done()
    shopping.add("2 cups milk")
    other.person_adds("bread")
    await later(3)
    assert other.names() == ["2 onions", "bread"]
    assert shopping.names() == ["2 onion", "2 milk"]


async def test_a_list_that_is_gone_makes_a_repair(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    other: OtherList,
    later: Later,
) -> None:
    shopping.add("2 onions")
    await later()
    link_id = next(iter(linked.subentries))
    issues = ir.async_get(hass)
    del shopping.lists[LIST_ID]
    await later(3)
    assert issues.async_get_issue(DOMAIN, f"shopping_list_gone_{link_id}")
    # The items of the other list stay.
    assert other.names() == ["2 onions"]

    er.async_get(hass).async_remove(OTHER)
    await later()
    assert issues.async_get_issue(DOMAIN, f"todo_list_gone_{link_id}")

    hass.config_entries.async_remove_subentry(linked, link_id)
    await hass.async_block_till_done()
    assert not [i for i in issues.issues if i[0] == DOMAIN]


async def test_a_new_name_of_the_other_entity(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    other: OtherList,
    later: Later,
) -> None:
    er.async_get(hass).async_update_entity(OTHER, new_entity_id="todo.food")
    await hass.async_block_till_done()
    shopping.add("2 onions")
    await later(2)
    assert other.names() == ["2 onions"]


async def test_a_long_text(
    linked: MockConfigEntry, shopping: ShoppingServer, other: OtherList, later: Later
) -> None:
    shopping.add("bread " * 60)
    await later()
    assert len(other.names()[0]) == 255
    _quiet(shopping, other)
    await later(3)
    _assert_quiet(shopping, other)


async def test_flow_errors(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    other_entry: MockConfigEntry,
    other: OtherList,
) -> None:
    async def error(entity_id: str) -> Any:
        return (await _flow(hass, loaded_entry, entity_id))["errors"]["todo_list"]

    assert await error("todo.nothing") == "list_not_found"
    features = other.supported_features
    other._attr_supported_features = 0
    other.async_write_ha_state()
    assert await error(OTHER) == "list_read_only"
    other._attr_supported_features = features
    other.async_write_ha_state()

    assert (await _flow(hass, loaded_entry))["type"] is FlowResultType.CREATE_ENTRY
    assert (await _flow(hass, loaded_entry))["reason"] == "all_linked"


async def test_one_link_for_each_list(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    later: Later,
) -> None:
    second = "0199ffff-0000-7000-8000-000000000002"
    shopping.add_list(second, "Hardware")
    await later()
    result = await hass.config_entries.subentries.async_init(
        (linked.entry_id, "link"), context={"source": "user"}
    )
    result = await hass.config_entries.subentries.async_configure(
        result["flow_id"], {"shopping_list": second, "todo_list": OTHER}
    )
    assert result["errors"] == {"todo_list": "list_has_link"}


async def test_flow_without_a_shopping_list(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, shopping: ShoppingServer
) -> None:
    shopping.lists.clear()
    await loaded_entry.runtime_data.shopping.async_refresh()
    assert (await _flow(hass, loaded_entry))["reason"] == "no_lists"


async def test_diagnostics_count_the_pairs(
    hass: HomeAssistant,
    linked: MockConfigEntry,
    shopping: ShoppingServer,
    server: AiohttpClientMocker,
    later: Later,
) -> None:
    from custom_components.mealie_go.diagnostics import (
        async_get_config_entry_diagnostics,
    )

    shopping.add("2 onions")
    await later()
    data = await async_get_config_entry_diagnostics(hass, linked)
    assert data["shopping_lists"] == [1]
    assert data["links"] == [{"other_list": OTHER, "ready": True, "pairs": 1}]
