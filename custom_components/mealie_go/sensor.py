"""The meals of today as sensors."""

from __future__ import annotations

from datetime import timedelta
from typing import Any

from homeassistant.components.sensor import SensorEntity
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback

from .const import DAYS_LISTED, MAIN_MEALS, MEALS
from .coordinator import MealieGoConfigEntry
from .entity import MealieGoEntity
from .models import Entry, entry_dict

PARALLEL_UPDATES = 0

MAX_STATE_LENGTH = 255


async def async_setup_entry(
    hass: HomeAssistant,
    entry: MealieGoConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Add the sensor of the plan, and one sensor for each meal."""
    async_add_entities(
        [MealsTodaySensor(entry), *(MealSensor(entry, meal) for meal in MEALS)]
    )


def _state(names: list[str]) -> str | None:
    text = ", ".join(name for name in names if name)
    if len(text) > MAX_STATE_LENGTH:
        text = text[: MAX_STATE_LENGTH - 1].rstrip() + "…"
    return text or None


class MealSensor(MealieGoEntity, SensorEntity):
    """What the plan has for one meal of today.

    The state is the name of the meal. The attributes have the recipe with
    its ingredients and steps.
    """

    _unrecorded_attributes = frozenset(
        {"entries", "description", "ingredients", "instructions", "image"}
    )

    def __init__(self, entry: MealieGoConfigEntry, meal: str) -> None:
        """Make the sensor of a meal."""
        super().__init__(entry, f"{meal}_today")
        self._meal = meal
        self._attr_translation_key = meal
        self._attr_entity_registry_enabled_default = meal in MAIN_MEALS

    def _entries(self) -> list[Entry]:
        data = self.coordinator.data
        return data.on_day(data.today, self._meal)

    @property
    def native_value(self) -> str | None:
        """Return the names of the entries, or None for a meal without a plan."""
        return _state([e.name for e in self._entries()])

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        """Return the entries, and the first recipe in a form for templates."""
        data = self.coordinator.data
        entries = [
            entry_dict(
                e,
                base_url=self._base_url,
                entry_id=self._entry.entry_id,
                recipe=data.detailed(e.recipe) if e.recipe else None,
            )
            for e in self._entries()
        ]
        attributes: dict[str, Any] = {
            "config_entry_id": self._entry.entry_id,
            "day": data.today.isoformat(),
            "meal": self._meal,
            "entries": entries,
        }
        first = next((e for e in entries if e["recipe"]), None)
        if first:
            recipe = first["recipe"]
            attributes.update(
                {
                    "recipe": recipe["name"],
                    "recipe_url": recipe["url"],
                    "description": recipe["description"],
                    "prep_time": recipe["prep_time"],
                    "cook_time": recipe["cook_time"],
                    "total_time": recipe["total_time"],
                    "servings": recipe["servings"],
                    "image": recipe["image_large"] or recipe["image"],
                    "ingredients": [i["text"] for i in recipe.get("ingredients", [])],
                    "instructions": [s["text"] for s in recipe.get("instructions", [])],
                }
            )
        if entries:
            attributes["note"] = next((e["note"] for e in entries if e["note"]), "")
        return attributes


class MealsTodaySensor(MealieGoEntity, SensorEntity):
    """How many meals the plan has today, and the plan of the next days."""

    _attr_translation_key = "meals_today"
    _unrecorded_attributes = frozenset({"entries", "days", "week_entries"})

    def __init__(self, entry: MealieGoConfigEntry) -> None:
        """Make the sensor of the plan."""
        super().__init__(entry, "meals_today")

    def _dict(self, entry: Entry) -> dict[str, Any]:
        return entry_dict(entry, base_url=self._base_url, entry_id=self._entry.entry_id)

    @property
    def native_value(self) -> int:
        """Return the number of entries for today."""
        data = self.coordinator.data
        return len(data.on_day(data.today))

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        """Return the entries of today and of the next days."""
        data = self.coordinator.data
        listed = [data.today + timedelta(days=n) for n in range(DAYS_LISTED)]
        return {
            "config_entry_id": self._entry.entry_id,
            "day": data.today.isoformat(),
            "entries": [self._dict(e) for e in data.on_day(data.today)],
            "days": [
                {
                    "day": day.isoformat(),
                    "entries": [
                        self._dict(e) for e in data.on_day(day) if not e.whole_week
                    ],
                }
                for day in listed
            ],
            "week_entries": [
                self._dict(e)
                for e in data.entries
                if e.whole_week and any(e.covers(day) for day in listed)
            ],
        }
