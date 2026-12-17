"""The shopping lists as to-do lists."""

from __future__ import annotations

from collections.abc import Iterator
from contextlib import contextmanager

from homeassistant.components.todo import (
    TodoItem,
    TodoItemStatus,
    TodoListEntity,
    TodoListEntityFeature,
)
from homeassistant.const import Platform
from homeassistant.core import HomeAssistant, callback
from homeassistant.exceptions import HomeAssistantError, ServiceValidationError
from homeassistant.helpers import entity_registry as er
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .api import (
    MealieAuthError,
    MealieError,
    MealieNotFoundError,
    MealieRequestError,
)
from .const import DOMAIN
from .coordinator import MealieGoConfigEntry, ShoppingCoordinator
from .entity import household_device
from .models import ShoppingItem, ShoppingList

PARALLEL_UPDATES = 0


def _unique_id(entry: MealieGoConfigEntry, list_id: str) -> str:
    return f"{entry.unique_id or entry.entry_id}_shopping_{list_id}"


async def async_setup_entry(
    hass: HomeAssistant,
    entry: MealieGoConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Add a to-do list for each shopping list, also for the ones of later."""
    coordinator = entry.runtime_data.shopping
    known: set[str] = set()

    @callback
    def _follow_lists() -> None:
        if not coordinator.last_update_success:
            return
        lists = coordinator.data
        if new := [list_id for list_id in lists if list_id not in known]:
            known.update(new)
            async_add_entities(ShoppingListEntity(entry, list_id) for list_id in new)
        # A list that is not in Mealie any more takes its entity with it.
        registry = er.async_get(hass)
        prefix = _unique_id(entry, "")
        for entity in er.async_entries_for_config_entry(registry, entry.entry_id):
            if entity.domain == Platform.TODO and entity.unique_id.startswith(prefix):
                list_id = entity.unique_id.removeprefix(prefix)
                if list_id not in lists:
                    known.discard(list_id)
                    registry.async_remove(entity.entity_id)

    _follow_lists()
    entry.async_on_unload(coordinator.async_add_listener(_follow_lists))


@contextmanager
def _errors_for_people() -> Iterator[None]:
    """Turn an error of the client into an error that a dashboard shows."""
    try:
        yield
    except MealieNotFoundError as err:
        raise ServiceValidationError(
            translation_domain=DOMAIN, translation_key="item_not_found"
        ) from err
    except MealieRequestError as err:
        raise ServiceValidationError(
            translation_domain=DOMAIN,
            translation_key="refused",
            translation_placeholders={"error": str(err)},
        ) from err
    except MealieAuthError as err:
        raise HomeAssistantError(
            translation_domain=DOMAIN, translation_key="auth_failed"
        ) from err
    except MealieError as err:
        raise HomeAssistantError(
            translation_domain=DOMAIN,
            translation_key="update_failed",
            translation_placeholders={"error": str(err)},
        ) from err


class ShoppingListEntity(CoordinatorEntity[ShoppingCoordinator], TodoListEntity):
    """A shopping list of the household."""

    _attr_has_entity_name = True
    _attr_translation_key = "shopping_list"
    _attr_supported_features = (
        TodoListEntityFeature.CREATE_TODO_ITEM
        | TodoListEntityFeature.UPDATE_TODO_ITEM
        | TodoListEntityFeature.DELETE_TODO_ITEM
    )

    def __init__(self, entry: MealieGoConfigEntry, list_id: str) -> None:
        """Make the to-do list of a shopping list."""
        super().__init__(entry.runtime_data.shopping)
        self._list_id = list_id
        self._attr_unique_id = _unique_id(entry, list_id)
        self._attr_device_info = household_device(entry)
        self._read()

    @property
    def _list(self) -> ShoppingList | None:
        return self.coordinator.data.get(self._list_id)

    @property
    def available(self) -> bool:
        """Return False when Mealie does not answer or does not have the list."""
        return super().available and self._list is not None

    def _read(self) -> None:
        if (shopping_list := self._list) is None:
            return
        self._attr_name = shopping_list.name
        self._attr_todo_items = [
            TodoItem(
                uid=item.id,
                summary=item.text,
                status=TodoItemStatus.COMPLETED
                if item.checked
                else TodoItemStatus.NEEDS_ACTION,
            )
            for item in shopping_list.items
        ]

    @callback
    def _handle_coordinator_update(self) -> None:
        self._read()
        super()._handle_coordinator_update()

    def _item(self, uid: str | None) -> ShoppingItem:
        item = self._list.item(uid) if self._list and uid else None
        if item is None:
            raise ServiceValidationError(
                translation_domain=DOMAIN, translation_key="item_not_found"
            )
        return item

    async def async_create_todo_item(self, item: TodoItem) -> None:
        """Put an item on the shopping list."""
        with _errors_for_people():
            body = (await self.coordinator.async_read_texts([item.summary or ""]))[0]
            await self.coordinator.async_add(self._list_id, body)

    async def async_update_todo_item(self, item: TodoItem) -> None:
        """Change the text of an item, or check it."""
        old = self._item(item.uid)
        checked = item.status == TodoItemStatus.COMPLETED
        with _errors_for_people():
            if item.summary and item.summary.strip() != old.text:
                await self.coordinator.async_rename(self._list_id, old, item.summary)
            if checked != old.checked:
                await self.coordinator.async_check(self._list_id, old.id, checked)

    async def async_delete_todo_items(self, uids: list[str]) -> None:
        """Remove items from the shopping list."""
        with _errors_for_people():
            for uid in uids:
                await self.coordinator.async_delete(self._list_id, self._item(uid).id)
