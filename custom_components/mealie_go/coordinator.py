"""Reads the meal plan and the shopping lists from the server from time to time."""

from __future__ import annotations

from dataclasses import dataclass
from datetime import date, datetime, timedelta
from typing import TYPE_CHECKING, Any

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant, callback
from homeassistant.exceptions import ConfigEntryAuthFailed
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator, UpdateFailed
from homeassistant.util import dt as dt_util

from .api import (
    MealieAuthError,
    MealieClient,
    MealieConnectionError,
    MealieError,
    MealieNotFoundError,
    MealieRequestError,
)
from .const import (
    DAYS_AFTER,
    DAYS_BEFORE,
    DOMAIN,
    LOGGER,
    SHOPPING_INTERVAL,
    UPDATE_INTERVAL,
)
from .models import (
    PlanData,
    Recipe,
    ShoppingItem,
    ShoppingList,
    read_entries,
    shopping_item_body,
)

if TYPE_CHECKING:
    from .link import ShoppingLinks


@dataclass(slots=True)
class MealieGoData:
    """What a config entry keeps while it is loaded."""

    client: MealieClient
    coordinator: MealPlanCoordinator
    shopping: ShoppingCoordinator
    links: ShoppingLinks
    household_name: str
    version: str


type MealieGoConfigEntry = ConfigEntry[MealieGoData]


def _update_error(err: MealieError) -> ConfigEntryAuthFailed | UpdateFailed:
    """Turn an error of the client into an error of a coordinator."""
    if isinstance(err, MealieAuthError):
        return ConfigEntryAuthFailed(
            translation_domain=DOMAIN, translation_key="auth_failed"
        )
    return UpdateFailed(
        translation_domain=DOMAIN,
        translation_key="update_failed",
        translation_placeholders={"error": str(err)},
    )


class MealPlanCoordinator(DataUpdateCoordinator[PlanData]):
    """Keeps the entries of the days around today, and the recipes of today."""

    config_entry: MealieGoConfigEntry

    def __init__(
        self, hass: HomeAssistant, entry: MealieGoConfigEntry, client: MealieClient
    ) -> None:
        """Make the coordinator of a config entry."""
        super().__init__(
            hass,
            LOGGER,
            config_entry=entry,
            name=f"{DOMAIN} meal plan",
            update_interval=UPDATE_INTERVAL,
        )
        self.client = client
        self._recipes: dict[str, Recipe] = {}

    @staticmethod
    def today() -> date:
        """Return the day of today in the time zone of Home Assistant."""
        return dt_util.now().date()

    async def _async_update_data(self) -> PlanData:
        today = self.today()
        try:
            items = await self.client.meal_plan(
                today - timedelta(days=DAYS_BEFORE), today + timedelta(days=DAYS_AFTER)
            )
            entries = read_entries(items)
            recipes = await self._recipes_of(
                [e.recipe for e in entries if e.recipe and e.covers(today)]
            )
        except MealieError as err:
            raise _update_error(err) from err
        return PlanData(today=today, entries=entries, recipes=recipes)

    async def _recipes_of(self, summaries: list[Recipe]) -> dict[str, Recipe]:
        """Read the recipes with their ingredients and steps.

        A recipe is read again only after it changed on the server.
        """
        found: dict[str, Recipe] = {}
        for summary in summaries:
            if summary.id in found:
                continue
            known = self._recipes.get(summary.id)
            if known and known.updated_at == summary.updated_at:
                found[summary.id] = known
                continue
            try:
                found[summary.id] = Recipe.from_api(
                    await self.client.recipe(summary.id), detailed=True
                )
            except MealieNotFoundError:
                continue
            except MealieConnectionError:
                if known is None:
                    raise
                found[summary.id] = known
        self._recipes = found
        return found


class ShoppingCoordinator(DataUpdateCoordinator[dict[str, ShoppingList]]):
    """Keeps the shopping lists of the household, by their ids."""

    config_entry: MealieGoConfigEntry

    def __init__(
        self, hass: HomeAssistant, entry: MealieGoConfigEntry, client: MealieClient
    ) -> None:
        """Make the coordinator of a config entry."""
        super().__init__(
            hass,
            LOGGER,
            config_entry=entry,
            name=f"{DOMAIN} shopping lists",
            update_interval=SHOPPING_INTERVAL,
        )
        self.client = client
        self.data = {}

    async def _async_update_data(self) -> dict[str, ShoppingList]:
        lists: dict[str, ShoppingList] = {}
        try:
            for summary in await self.client.shopping_lists():
                list_id = str(summary["id"])
                known = self.data.get(list_id)
                # The time of a list changes with each change of its items.
                if known and known.updated_at == datetime.fromisoformat(
                    summary["updatedAt"]
                ):
                    lists[list_id] = known
                    continue
                try:
                    lists[list_id] = ShoppingList.from_api(
                        await self.client.shopping_list(list_id)
                    )
                except MealieNotFoundError:
                    continue
        except MealieError as err:
            raise _update_error(err) from err
        except (KeyError, TypeError, ValueError) as err:
            raise UpdateFailed(f"A shopping list cannot be read: {err!r}") from err
        # A change can finish while the server answers. Its list is newer.
        return {
            list_id: self._newest(shopping_list)
            for list_id, shopping_list in lists.items()
        }

    def _newest(self, shopping_list: ShoppingList) -> ShoppingList:
        known = self.data.get(shopping_list.id)
        if known and known.updated_at > shopping_list.updated_at:
            return known
        return shopping_list

    @callback
    def async_take(self, answer: dict[str, Any]) -> ShoppingList:
        """Keep the list that the server gives as the answer to a change."""
        shopping_list = self._newest(ShoppingList.from_api(answer))
        self.data = {**self.data, shopping_list.id: shopping_list}
        self.async_update_listeners()
        return shopping_list

    async def async_read_texts(self, texts: list[str]) -> list[dict[str, Any]]:
        """Return an item for each text. The server finds the unit and the food.

        When the server cannot read the texts, each one is the note of its item.
        """
        try:
            lines = await self.client.read_lines(texts)
        except MealieRequestError:
            lines = []
        if len(lines) != len(texts):
            lines = [{} for _ in texts]
        return [
            shopping_item_body(line, text)
            for line, text in zip(lines, texts, strict=True)
        ]

    async def async_add(self, list_id: str, body: dict[str, Any]) -> ShoppingList:
        """Put an item on a list."""
        return self.async_take(await self.client.add_shopping_item(list_id, body))

    async def async_rename(
        self, list_id: str, item: ShoppingItem, text: str
    ) -> ShoppingList:
        """Give an item a new text. It keeps its label and its recipes."""
        body = (await self.async_read_texts([text]))[0]
        body["checked"] = item.checked
        if item.label_id:
            body["labelId"] = item.label_id
        return self.async_take(
            await self.client.update_shopping_item(list_id, item.id, body)
        )

    async def async_check(
        self, list_id: str, item_id: str, checked: bool
    ) -> ShoppingList:
        """Check or uncheck an item."""
        return self.async_take(
            await self.client.check_shopping_item(list_id, item_id, checked)
        )

    async def async_delete(self, list_id: str, item_id: str) -> ShoppingList:
        """Remove an item from a list."""
        return self.async_take(await self.client.delete_shopping_item(list_id, item_id))
