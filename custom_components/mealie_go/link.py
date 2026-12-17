"""Keeps a shopping list and another to-do list of Home Assistant the same.

The other list can be of any integration, such as Microsoft To Do. A link
remembers which two items belong together, and the text and the state that the
two had after the last look. So it knows on which side a person made a change.

An item that goes away from the other list is checked in Mealie and never
deleted there: many integrations hide an item when a person ticks it off.
"""

from __future__ import annotations

import asyncio
from collections.abc import Coroutine
from dataclasses import asdict, dataclass
from typing import Any

from homeassistant.components.todo import (
    DOMAIN as TODO_DOMAIN,
    TodoItemStatus,
    TodoServices,
)
from homeassistant.config_entries import SIGNAL_CONFIG_ENTRY_CHANGED, ConfigEntry
from homeassistant.const import ATTR_ENTITY_ID, STATE_UNAVAILABLE, STATE_UNKNOWN
from homeassistant.core import CALLBACK_TYPE, Event, HomeAssistant, callback
from homeassistant.helpers import entity_registry as er, issue_registry as ir
from homeassistant.helpers.dispatcher import async_dispatcher_connect
from homeassistant.helpers.event import async_track_state_change_event
from homeassistant.helpers.storage import Store
from homeassistant.util import dt as dt_util

from .api import MealieError, MealieNotFoundError
from .const import CONF_SHOPPING_LIST, CONF_TODO_LIST, DOMAIN, LOGGER, SUBENTRY_LINK
from .coordinator import MealieGoConfigEntry, ShoppingCoordinator
from .models import ShoppingItem, ShoppingList

STORE_VERSION = 1
# An item that is gone from the other list must stay away for this time. A new
# item can be absent for some seconds, until the service of the list has it.
GONE_SECONDS = 45
# After this time without the item in the other list, the link adds it again.
PENDING_SECONDS = 300
# Microsoft To Do takes 255 characters.
MAX_TEXT = 255
# One item that a list refuses must not stop the others. After more errors than
# this, the list itself has a problem.
MAX_ERRORS = 3
# A change on one side can cause a change on the other, so look again.
MAX_PASSES = 4

ISSUE_LIST_GONE = "shopping_list_gone"
ISSUE_TODO_GONE = "todo_list_gone"


class LinkError(Exception):
    """The other list did not take a change."""


@dataclass(frozen=True, slots=True)
class Todo:
    """An item of the other list."""

    uid: str
    text: str
    done: bool


@dataclass(slots=True)
class Pair:
    """Two items that belong together, as they were after the last look."""

    # None for an item that became one with another item in Mealie. The link
    # must then take the second one off the other list.
    item_id: str | None
    # None until the other list shows the item that the link added.
    uid: str | None
    item_text: str
    todo_text: str
    done: bool = False
    # Since when the item is not in the other list.
    gone_since: float | None = None


def _plain(text: str) -> str:
    return " ".join(text.split())


def _same(a: str, b: str) -> bool:
    """Return True for the same text. Spaces make no difference."""
    return _plain(a) == _plain(b)


def _alike(a: str, b: str) -> bool:
    """Return True for one text that a list wrote in its own way, or cut off."""
    a, b = ("".join(c for c in text.casefold() if c.isalnum()) for text in (a, b))
    return bool(a and b) and (a.startswith(b) or b.startswith(a))


def _short(text: str) -> str:
    text = _plain(text)
    return text if len(text) <= MAX_TEXT else f"{text[: MAX_TEXT - 1]}…"


class ShoppingLink:
    """The link of one shopping list."""

    def __init__(
        self,
        hass: HomeAssistant,
        coordinator: ShoppingCoordinator,
        list_id: str,
        todo_list: str,
        pairs: list[Pair],
    ) -> None:
        """Make the link with the pairs of the last time."""
        self.hass = hass
        self.list_id = list_id
        self.todo_list = todo_list
        self.pairs = pairs
        self._coordinator = coordinator
        self._todos: dict[str, Todo] = {}
        self._entity_id = ""
        self._errors: list[LinkError | MealieError] = []

    @property
    def entity_id(self) -> str | None:
        """Return the entity id of the other list, or None when it is gone."""
        return er.async_resolve_entity_id(er.async_get(self.hass), self.todo_list)

    @property
    def _list(self) -> ShoppingList:
        shopping_list = self._coordinator.data.get(self.list_id)
        if shopping_list is None:
            raise MealieNotFoundError("The shopping list is gone")
        return shopping_list

    def is_ready(self) -> bool:
        """Return True when the two lists have an answer to compare."""
        if self.list_id not in self._coordinator.data:
            return False
        state = self.hass.states.get(self.entity_id or "")
        return state is not None and state.state not in (
            STATE_UNAVAILABLE,
            STATE_UNKNOWN,
        )

    async def async_sync(self) -> None:
        """Bring the changes of each list to the other one."""
        self._entity_id = self.entity_id or ""
        await self._read_todos()
        for _ in range(MAX_PASSES):
            if not await self._pass():
                break

    async def _pass(self) -> bool:
        """Look at each item one time. Return True when something changed."""
        self._errors = []
        changed = False
        for pair in list(self.pairs):
            changed |= await self._try(self._settle(pair))
        await self._match()
        for item in self._new_items():
            changed |= await self._try(self._add_todo(item))
        for todo in self._new_todos():
            changed |= await self._try(self._add_item(todo))
        if self._errors:
            raise self._errors[0]
        return changed

    async def _try(self, change: Coroutine[Any, Any, bool]) -> bool:
        """Make a change. Keep its error, so that the other items can go on."""
        try:
            return await change
        except (LinkError, MealieError) as err:
            self._errors.append(err)
            if len(self._errors) >= MAX_ERRORS:
                raise
            return False

    # The other list

    async def _call(self, action: str, data: dict[str, Any], **kwargs: Any) -> Any:
        try:
            return await self.hass.services.async_call(
                TODO_DOMAIN,
                action,
                data,
                target={ATTR_ENTITY_ID: self._entity_id},
                blocking=True,
                **kwargs,
            )
        except Exception as err:
            # The integration of the other list can raise the errors of its library.
            raise LinkError(f"{self._entity_id}: {err or type(err).__name__}") from err

    async def _read_todos(self) -> None:
        answer = await self._call(TodoServices.GET_ITEMS, {}, return_response=True)
        data = (answer or {}).get(self._entity_id)
        if data is None:
            raise LinkError(f"{self._entity_id} gave no items")
        self._todos = {
            item["uid"]: Todo(
                uid=item["uid"],
                text=item.get("summary") or "",
                done=item.get("status") == TodoItemStatus.COMPLETED,
            )
            for item in data["items"]
            if item.get("uid")
        }

    async def _change_todo(self, action: str, data: dict[str, Any]) -> None:
        await self._call(action, data)
        await self._read_todos()

    def _new_todos(self) -> list[Todo]:
        known = {pair.uid for pair in self.pairs}
        return [
            todo
            for todo in self._todos.values()
            if not todo.done and todo.uid not in known and todo.text.strip()
        ]

    # Mealie

    def _new_items(self) -> list[ShoppingItem]:
        known = {pair.item_id for pair in self.pairs}
        return [i for i in self._list.items if not i.checked and i.id not in known]

    # One pair

    async def _settle(self, pair: Pair) -> bool:
        """Bring a change of one of the two to the other. True after a change."""
        if pair.uid is None:
            return self._find_added(pair)
        todo = self._todos.get(pair.uid)
        item = self._list.item(pair.item_id) if pair.item_id else None
        if todo is not None:
            pair.gone_since = None

        if item is None:
            return await self._settle_without_item(pair, todo)
        if todo is None:
            return await self._settle_without_todo(pair, item)

        changed = False
        if item.checked != todo.done:
            if item.checked != pair.done:
                await self._set_done(todo, item.checked)
            else:
                await self._coordinator.async_check(self.list_id, item.id, todo.done)
            changed = True
        pair.done = item.checked if item.checked != pair.done else todo.done
        if changed or pair.done:
            return changed
        return await self._settle_text(pair, item, todo)

    async def _settle_without_item(self, pair: Pair, todo: Todo | None) -> bool:
        """The item is off the shopping list, or is one with another item now."""
        # A text that a person changed at the same time comes back as a new item.
        if (
            todo is not None
            and not todo.done
            and (pair.item_id is None or _same(todo.text, pair.todo_text))
        ):
            await self._change_todo(TodoServices.REMOVE_ITEM, {"item": [todo.uid]})
        self.pairs.remove(pair)
        return True

    async def _settle_without_todo(self, pair: Pair, item: ShoppingItem) -> bool:
        """The item is ticked off, deleted or moved in the other list."""
        if pair.done:
            if item.checked:
                return False
            # Open again in Mealie: the other list gets it as a new item.
            self.pairs.remove(pair)
            return True
        if item.checked:
            pair.done = True
            return False
        now = dt_util.utcnow().timestamp()
        if pair.gone_since is None:
            pair.gone_since = now
        if now - pair.gone_since < GONE_SECONDS:
            return False
        await self._coordinator.async_check(self.list_id, item.id, True)
        pair.done = True
        return True

    async def _settle_text(self, pair: Pair, item: ShoppingItem, todo: Todo) -> bool:
        """Bring a new text to the other side. A text that changed on both comes from Mealie.

        The pair gets the new texts only after the change. When the change
        fails, the next look tries it again.
        """
        short = _short(item.text)
        if _same(short, todo.text):
            pair.item_text, pair.todo_text = item.text, todo.text
            return False
        if item.text != pair.item_text:
            await self._change_todo(
                TodoServices.UPDATE_ITEM, {"item": todo.uid, "rename": short}
            )
            # The other list can write the text in its own way.
            now = self._todos.get(todo.uid)
            pair.item_text = item.text
            pair.todo_text = now.text if now and now.text != todo.text else short
            return True
        if _same(todo.text, pair.todo_text):
            return False
        changed = await self._coordinator.async_rename(self.list_id, item, todo.text)
        pair.todo_text = todo.text
        if now_item := changed.item(item.id):
            pair.item_text = now_item.text
        return True

    async def _set_done(self, todo: Todo, done: bool) -> None:
        status = TodoItemStatus.COMPLETED if done else TodoItemStatus.NEEDS_ACTION
        await self._change_todo(
            TodoServices.UPDATE_ITEM, {"item": todo.uid, "status": status}
        )

    def _find_added(self, pair: Pair) -> bool:
        """Find the item that the link added and that the other list did not show."""
        for todo in self._new_todos():
            if _same(todo.text, pair.todo_text):
                pair.uid = todo.uid
                pair.gone_since = None
                return True
        now = dt_util.utcnow().timestamp()
        if pair.gone_since is None:
            pair.gone_since = now
        if now - pair.gone_since >= PENDING_SECONDS or not (
            pair.item_id and self._list.item(pair.item_id)
        ):
            self.pairs.remove(pair)
            return True
        return False

    # New items

    async def _match(self) -> None:
        """Make pairs of the new items that the two lists have already."""
        items, todos = self._new_items(), self._new_todos()
        if not items or not todos:
            return
        bodies = await self._coordinator.async_read_texts([t.text for t in todos])
        for todo, body in zip(todos, bodies, strict=True):
            for item in items:
                if _plain(item.text).casefold() == _plain(
                    todo.text
                ).casefold() or item.is_same_as(body):
                    self.pairs.append(Pair(item.id, todo.uid, item.text, todo.text))
                    items.remove(item)
                    break

    async def _add_todo(self, item: ShoppingItem) -> bool:
        """Put an item of Mealie on the other list."""
        before = set(self._todos)
        text = _short(item.text)
        pair = Pair(item.id, None, item.text, text)
        # The pair comes first. Without it, an error after the change would
        # put the item on the other list again and again.
        self.pairs.append(pair)
        try:
            await self._call(TodoServices.ADD_ITEM, {"item": text})
        except LinkError:
            self.pairs.remove(pair)
            raise
        await self._read_todos()
        # Another person can add an item at the same time, so the text must fit.
        added = [todo for uid, todo in self._todos.items() if uid not in before]
        found = [todo for todo in added if _same(todo.text, text)] or [
            todo for todo in added if _alike(todo.text, text)
        ]
        if found:
            pair.uid, pair.todo_text = found[0].uid, found[0].text
        return True

    async def _add_item(self, todo: Todo) -> bool:
        """Put an item of the other list on the shopping list."""
        before = {item.id for item in self._list.items}
        body = (await self._coordinator.async_read_texts([todo.text]))[0]
        after = await self._coordinator.async_add(self.list_id, body)
        # Another person can add an item at the same time, so it must be the same.
        new = next(
            (i for i in after.items if i.id not in before and i.is_same_as(body)), None
        )
        if new is not None:
            self.pairs.append(Pair(new.id, todo.uid, new.text, todo.text))
        else:
            # It became one with an item of the shopping list. The other list has
            # that item already, or gets it as a new one.
            self.pairs.append(Pair(None, todo.uid, "", todo.text))
        return True


class ShoppingLinks:
    """All links of a config entry."""

    def __init__(
        self,
        hass: HomeAssistant,
        entry: MealieGoConfigEntry,
        coordinator: ShoppingCoordinator,
    ) -> None:
        """Make the links. They start with async_start."""
        self.hass = hass
        self._entry = entry
        self._coordinator = coordinator
        self._store = links_store(hass, entry.entry_id)
        self._stored: dict[str, Any] = {}
        self._lock = asyncio.Lock()
        self._failed: set[str] = set()
        self._unsubscribe: CALLBACK_TYPE | None = None
        self.links: dict[str, ShoppingLink] = {}

    async def async_start(self) -> None:
        """Read the pairs of the last time, and follow the lists."""
        self._stored = await self._store.async_load() or {}
        self._follow_settings()
        self._entry.async_on_unload(self._coordinator.async_add_listener(self._run))
        self._entry.async_on_unload(
            async_dispatcher_connect(
                self.hass, SIGNAL_CONFIG_ENTRY_CHANGED, self._entry_changed
            )
        )
        self._entry.async_on_unload(self._stop_tracking)
        self._run()

    @callback
    def _entry_changed(self, _change: Any, entry: ConfigEntry) -> None:
        if entry.entry_id == self._entry.entry_id and self._follow_settings():
            self._run()

    @callback
    def _follow_settings(self) -> bool:
        """Make and drop links as the person sets them. True after a change."""
        wanted = {
            subentry.subentry_id: (
                subentry.data[CONF_SHOPPING_LIST],
                subentry.data[CONF_TODO_LIST],
            )
            for subentry in self._entry.subentries.values()
            if subentry.subentry_type == SUBENTRY_LINK
        }
        changed = False
        for link_id in [i for i in self.links if i not in wanted]:
            del self.links[link_id]
            self._failed.discard(link_id)
            for issue in (ISSUE_LIST_GONE, ISSUE_TODO_GONE):
                ir.async_delete_issue(self.hass, DOMAIN, f"{issue}_{link_id}")
            changed = True
        for link_id, (list_id, todo_list) in wanted.items():
            if link_id in self.links:
                continue
            self.links[link_id] = ShoppingLink(
                self.hass,
                self._coordinator,
                list_id,
                todo_list,
                [Pair(**pair) for pair in self._stored.get(link_id, [])],
            )
            changed = True
        if changed:
            self._track()
        return changed

    @callback
    def _stop_tracking(self) -> None:
        if self._unsubscribe:
            self._unsubscribe()
            self._unsubscribe = None

    @callback
    def _track(self) -> None:
        """Follow the states of the other lists, for a quick answer to a change."""
        self._stop_tracking()
        if entity_ids := [e for link in self.links.values() if (e := link.entity_id)]:
            self._unsubscribe = async_track_state_change_event(
                self.hass, entity_ids, self._todo_changed
            )

    @callback
    def _todo_changed(self, _event: Event[Any]) -> None:
        # The link causes changes too. They need no second look.
        if not self._lock.locked():
            self._entry.async_create_task(
                self.hass, self._coordinator.async_request_refresh()
            )

    @callback
    def _run(self) -> None:
        if (
            self.links
            and self._coordinator.last_update_success
            and not self._lock.locked()
        ):
            self._entry.async_create_task(self.hass, self._async_sync())

    async def _async_sync(self) -> None:
        async with self._lock:
            for link_id, link in list(self.links.items()):
                self._report_gone(link_id, link)
                if not link.is_ready():
                    continue
                try:
                    await link.async_sync()
                except (LinkError, MealieError) as err:
                    if link_id not in self._failed:
                        self._failed.add(link_id)
                        LOGGER.warning(
                            "The link of a shopping list waits. It tries again: %s", err
                        )
                else:
                    if link_id in self._failed:
                        self._failed.discard(link_id)
                        LOGGER.info("The link of a shopping list works again")
                finally:
                    await self._async_save()

    async def _async_save(self) -> None:
        data = {
            link_id: [asdict(pair) for pair in link.pairs]
            for link_id, link in self.links.items()
        }
        if data != self._stored:
            self._stored = data
            await self._store.async_save(data)

    @callback
    def _report_gone(self, link_id: str, link: ShoppingLink) -> None:
        subentry = self._entry.subentries.get(link_id)
        for issue, gone in (
            (ISSUE_LIST_GONE, link.list_id not in self._coordinator.data),
            (ISSUE_TODO_GONE, link.entity_id is None),
        ):
            issue_id = f"{issue}_{link_id}"
            if not gone:
                ir.async_delete_issue(self.hass, DOMAIN, issue_id)
                continue
            ir.async_create_issue(
                self.hass,
                DOMAIN,
                issue_id,
                is_fixable=False,
                severity=ir.IssueSeverity.WARNING,
                translation_key=issue,
                translation_placeholders={"link": subentry.title if subentry else ""},
            )


def links_store(hass: HomeAssistant, entry_id: str) -> Store[dict[str, Any]]:
    """Return the file with the pairs of a config entry."""
    return Store(hass, STORE_VERSION, f"{DOMAIN}.{entry_id}.links", private=True)
