"""Reads the meal plan from the server from time to time."""

from __future__ import annotations

from dataclasses import dataclass
from datetime import date, timedelta

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ConfigEntryAuthFailed
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator, UpdateFailed
from homeassistant.util import dt as dt_util

from .api import (
    MealieAuthError,
    MealieClient,
    MealieConnectionError,
    MealieError,
    MealieNotFoundError,
)
from .const import DAYS_AFTER, DAYS_BEFORE, DOMAIN, LOGGER, UPDATE_INTERVAL
from .models import PlanData, Recipe, read_entries


@dataclass(slots=True)
class MealieGoData:
    """What a config entry keeps while it is loaded."""

    client: MealieClient
    coordinator: MealPlanCoordinator
    household_name: str
    version: str


type MealieGoConfigEntry = ConfigEntry[MealieGoData]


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
        except MealieAuthError as err:
            raise ConfigEntryAuthFailed(
                translation_domain=DOMAIN, translation_key="auth_failed"
            ) from err
        except MealieError as err:
            raise UpdateFailed(
                translation_domain=DOMAIN,
                translation_key="update_failed",
                translation_placeholders={"error": str(err)},
            ) from err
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
