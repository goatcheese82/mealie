"""A server with shopping lists, and a to-do list of another integration."""

from __future__ import annotations

from datetime import UTC, datetime, timedelta
import re
from typing import Any

from pytest_homeassistant_custom_component.common import (
    MockConfigEntry,
    MockModule,
    MockPlatform,
    mock_config_flow,
    mock_integration,
    mock_platform,
)
from pytest_homeassistant_custom_component.test_util.aiohttp import (
    AiohttpClientMocker,
    AiohttpClientMockResponse,
)

from homeassistant.components.todo import (
    TodoItem,
    TodoItemStatus,
    TodoListEntity,
    TodoListEntityFeature,
)
from homeassistant.config_entries import ConfigEntry, ConfigFlow
from homeassistant.core import HomeAssistant

from .conftest import CUP, URL

LIST_ID = "0199ffff-0000-7000-8000-000000000001"
SECOND_LIST_ID = "0199ffff-0000-7000-8000-000000000002"
MILK = {"id": "0199f00d-0000-7000-8000-000000000001", "name": "milk", "pluralName": ""}
ONION = {
    "id": "0199f00d-0000-7000-8000-000000000002",
    "name": "onion",
    "pluralName": "onions",
}
FOODS = {"milk": MILK, "onion": ONION, "onions": ONION}


class ShoppingServer:
    """Answers as the API for shopping lists does, with its rule for items."""

    def __init__(self) -> None:
        """Start without a list."""
        self.lists: dict[str, dict[str, Any]] = {}
        self.writes: list[str] = []
        self.down = False
        self.read_only = False
        # A text that another person adds just before the next item.
        self.at_the_same_time = ""
        self._number = 0
        self._time = datetime(2026, 12, 16, 12, tzinfo=UTC)

    def _now(self) -> str:
        self._time += timedelta(milliseconds=1)
        return self._time.isoformat().replace("+00:00", "Z")

    def add_list(self, list_id: str, name: str, *texts: str) -> None:
        self.lists[list_id] = {
            "id": list_id,
            "name": name,
            "items": [],
            "recipes": [],
            "labels": [],
            "updatedAt": self._now(),
        }
        for text in texts:
            self.add(text, list_id)

    def add(self, text: str, list_id: str = LIST_ID, **more: Any) -> dict[str, Any]:
        """Put an item on a list as a person does in the web app."""
        item = {**self._item(self.body(text)), **more}
        return self._put(self.lists[list_id], item)

    def find(self, text: str, list_id: str = LIST_ID) -> dict[str, Any]:
        return next(
            i for i in self.lists[list_id]["items"] if text in _name(i).casefold()
        )

    def names(self, list_id: str = LIST_ID) -> list[str]:
        """Return the items as texts. A checked item has an x."""
        return [
            f"{'x ' if i['checked'] else ''}{i['quantity']:g} {_name(i)}"
            for i in self.lists[list_id]["items"]
        ]

    def change(self, item: dict[str, Any], **changes: Any) -> None:
        """Change an item as a person does in the web app."""
        one = next(one for one in self.lists.values() if item in one["items"])
        item.update(changes, updatedAt=self._now())
        one["updatedAt"] = self._now()

    def remove(self, item: dict[str, Any]) -> None:
        one = next(one for one in self.lists.values() if item in one["items"])
        one["items"].remove(item)
        one["updatedAt"] = self._now()

    @staticmethod
    def line(text: str) -> dict[str, Any]:
        """Read a text as the reader of the server does, with fewer words."""
        match = re.match(r"^(\d+(?:\.\d+)?)?\s*(cups?\b)?\s*(.*)$", text.strip())
        assert match
        quantity, unit, rest = match.groups()
        name, _, note = rest.partition(", ")
        line: dict[str, Any] = {
            "input": text,
            "unitText": unit or "",
            "foodText": name,
            "note": note,
        }
        if quantity:
            line["quantity"] = float(quantity)
        if unit:
            line["unit"] = CUP
        if food := FOODS.get(name.casefold()):
            line["food"] = food
        return line

    def body(self, text: str) -> dict[str, Any]:
        line = self.line(text)
        food = line.get("food")
        return {
            "quantity": line.get("quantity", 0),
            "unitId": (line.get("unit") or {}).get("id"),
            "foodId": food["id"] if food else None,
            "note": line["note"] if food else line["foodText"],
        }

    def _item(self, body: dict[str, Any]) -> dict[str, Any]:
        self._number += 1
        foods = {food["id"]: food for food in FOODS.values()}
        assert body.get("foodId") or body.get("note")
        item = {
            "id": f"0199aaaa-1111-7000-8000-{self._number:012d}",
            "position": self._number,
            "checked": body.get("checked", False),
            "quantity": body.get("quantity", 0),
            "note": body.get("note", ""),
            "recipes": [],
            "updatedAt": self._now(),
        }
        if body.get("unitId"):
            item["unit"] = CUP
        if body.get("foodId"):
            item["food"] = foods[body["foodId"]]
        if body.get("labelId"):
            item["ownLabelId"] = body["labelId"]
        return item

    def _put(self, one: dict[str, Any], item: dict[str, Any]) -> dict[str, Any]:
        """Add an item. It becomes one with an open item for the same thing."""
        one["updatedAt"] = self._now()
        for have in one["items"]:
            if (
                not have["checked"]
                and not item["checked"]
                and have.get("food") == item.get("food")
                and have.get("unit") == item.get("unit")
                and (
                    item.get("food")
                    or have["note"].casefold() == item["note"].casefold()
                )
            ):
                have["quantity"] += item["quantity"]
                have["updatedAt"] = self._now()
                return have
        one["items"].append(item)
        return item

    def _settle(self, one: dict[str, Any], item: dict[str, Any]) -> None:
        one["items"].remove(item)
        self._put(one, item)

    async def answer(
        self, method: str, url: Any, data: dict[str, Any] | None
    ) -> AiohttpClientMockResponse:
        """Answer a request."""
        method = method.lower()
        if self.down or (self.read_only and method != "get"):
            return self._response(method, {"detail": "down"}, 503)
        path = url.path.removeprefix("/api/v1/")
        if path == "ingredients/parse":
            return self._response(
                method, {"items": [self.line(text) for text in data["lines"]]}
            )
        parts = path.split("/")
        if method != "get":
            self.writes.append(f"{method} {'/'.join(parts[2:3])}")
        if len(parts) == 1:
            return self._response(
                method,
                {
                    "items": [
                        {k: one[k] for k in ("id", "name", "updatedAt")}
                        for one in self.lists.values()
                    ]
                },
            )
        one = self.lists.get(parts[1])
        if one is None or not self._change(one, method, parts[2:], data):
            return self._response(method, {"detail": "Not found."}, 404)
        return self._response(method, one)

    def _change(
        self, one: dict[str, Any], method: str, parts: list[str], data: Any
    ) -> bool:
        """Change a list. False when it does not have the item."""
        if parts:
            one["updatedAt"] = self._now()
        match (method, parts):
            case ("post", ["items"]):
                if self.at_the_same_time:
                    self._put(one, self._item(self.body(self.at_the_same_time)))
                    self.at_the_same_time = ""
                for body in data["items"]:
                    if "refuse" in body["note"]:
                        return False
                    self._put(one, self._item(body))
            case ("put", ["checked"]):
                for item in list(one["items"]):
                    if item["id"] in data["itemIds"]:
                        item.update(checked=data["checked"], updatedAt=self._now())
                        self._settle(one, item)
            case ("put", ["items", item_id]):
                for item in list(one["items"]):
                    if item["id"] == item_id:
                        new = {**self._item(data), "id": item_id}
                        new["position"] = item["position"]
                        one["items"].remove(item)
                        self._put(one, new)
            case ("delete", ["items", item_id]):
                left = [i for i in one["items"] if i["id"] != item_id]
                found = len(left) < len(one["items"])
                one["items"] = left
                return found
        return True

    @staticmethod
    def _response(
        method: str, data: Any, status: int = 200
    ) -> AiohttpClientMockResponse:
        return AiohttpClientMockResponse(method, URL, json=data, status=status)

    def mock(self, mocker: AiohttpClientMocker) -> None:
        """Answer the requests of the test."""
        address = re.compile(
            r"https?://[^/]+/api/v1/(shopping-lists|ingredients/parse).*"
        )
        for method in ("get", "post", "put", "delete"):
            mocker.request(method, address, side_effect=self.answer)


def _name(item: dict[str, Any]) -> str:
    food = item.get("food")
    words = [food["name"] if food else "", item["note"]]
    return ", ".join(w for w in words if w)


class OtherList(TodoListEntity):
    """A list that hides the items that a person ticks off, as Microsoft To Do does."""

    _attr_has_entity_name = True
    _attr_name = "Groceries"
    _attr_unique_id = "other-groceries"
    _attr_should_poll = False
    _attr_supported_features = (
        TodoListEntityFeature.CREATE_TODO_ITEM
        | TodoListEntityFeature.UPDATE_TODO_ITEM
        | TodoListEntityFeature.DELETE_TODO_ITEM
    )

    def __init__(self, *, shows_completed: bool = False) -> None:
        """Start with an empty list."""
        self.tasks: dict[str, dict[str, Any]] = {}
        self.shows_completed = shows_completed
        self.writes: list[str] = []
        self.refuse: Exception | None = None
        # How many reads a new item is absent for.
        self.slow = 0
        # A text that a person adds on a phone just before the next item.
        self.at_the_same_time = ""
        self._number = 0
        self._attr_todo_items = []

    def names(self) -> list[str]:
        """Return the items as texts. An item that is ticked off has an x."""
        return [f"{'x ' if t['done'] else ''}{t['text']}" for t in self.tasks.values()]

    def refresh(self) -> None:
        """Show the items that the service of the list has now."""
        items = []
        for uid, task in self.tasks.items():
            if task["hidden"] > 0:
                task["hidden"] -= 1
            elif self.shows_completed or not task["done"]:
                status = (
                    TodoItemStatus.COMPLETED
                    if task["done"]
                    else TodoItemStatus.NEEDS_ACTION
                )
                items.append(TodoItem(uid=uid, summary=task["text"], status=status))
        self._attr_todo_items = items
        self.async_write_ha_state()

    def person_adds(self, text: str) -> str:
        self._number += 1
        uid = f"task-{self._number}"
        self.tasks[uid] = {"text": text, "done": False, "hidden": 0}
        self.refresh()
        return uid

    def person_changes(self, old: str, **changes: Any) -> None:
        task = next(t for t in self.tasks.values() if t["text"] == old)
        task.update(changes)
        self.refresh()

    def person_removes(self, text: str) -> None:
        uid = next(u for u, t in self.tasks.items() if t["text"] == text)
        del self.tasks[uid]
        self.refresh()

    def _write(self, what: str) -> None:
        if self.refuse:
            raise self.refuse
        self.writes.append(what)

    async def async_create_todo_item(self, item: TodoItem) -> None:
        self._write("add")
        if self.at_the_same_time:
            text, self.at_the_same_time = self.at_the_same_time, ""
            self.person_adds(text)
        self._number += 1
        self.tasks[f"task-{self._number}"] = {
            "text": item.summary,
            "done": False,
            "hidden": self.slow,
        }
        self.refresh()

    async def async_update_todo_item(self, item: TodoItem) -> None:
        self._write("update")
        self.tasks[item.uid].update(
            text=item.summary, done=item.status == TodoItemStatus.COMPLETED
        )
        self.refresh()

    async def async_delete_todo_items(self, uids: list[str]) -> None:
        self._write("remove")
        for uid in uids:
            del self.tasks[uid]
        self.refresh()


async def add_other_list(hass: HomeAssistant, entity: OtherList) -> MockConfigEntry:
    """Put the list in Home Assistant, as an integration with the name "other"."""

    async def setup_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
        await hass.config_entries.async_forward_entry_setups(entry, ["todo"])
        return True

    async def unload_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
        return await hass.config_entries.async_unload_platforms(entry, ["todo"])

    async def setup_platform(hass: HomeAssistant, entry: Any, add: Any) -> None:
        add([entity])

    class OtherFlow(ConfigFlow, domain="other"):
        """The config flow of the integration. No test uses it."""

    mock_integration(
        hass,
        MockModule(
            "other", async_setup_entry=setup_entry, async_unload_entry=unload_entry
        ),
    )
    mock_platform(hass, "other.config_flow", None)
    mock_platform(hass, "other.todo", MockPlatform(async_setup_entry=setup_platform))
    entry = MockConfigEntry(domain="other")
    entry.add_to_hass(hass)
    with mock_config_flow("other", OtherFlow):
        assert await hass.config_entries.async_setup(entry.entry_id)
        await hass.async_block_till_done()
    return entry
