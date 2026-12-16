"""The pictures of the recipes of today."""

from __future__ import annotations

from datetime import datetime

from homeassistant.components.image import ImageEntity
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback
from homeassistant.util import dt as dt_util

from .api import MealieError
from .const import LOGGER, MAIN_MEALS, MEALS
from .coordinator import MealieGoConfigEntry
from .entity import MealieGoEntity
from .models import Recipe

PARALLEL_UPDATES = 0

IMAGE_SIZE = "medium"


async def async_setup_entry(
    hass: HomeAssistant,
    entry: MealieGoConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Add one picture for each meal."""
    async_add_entities(MealImage(hass, entry, meal) for meal in MEALS)


class MealImage(MealieGoEntity, ImageEntity):
    """The picture of the first recipe of a meal of today that has one."""

    def __init__(
        self, hass: HomeAssistant, entry: MealieGoConfigEntry, meal: str
    ) -> None:
        """Make the picture of a meal."""
        MealieGoEntity.__init__(self, entry, f"{meal}_image")
        ImageEntity.__init__(self, hass)
        self._meal = meal
        self._attr_translation_key = meal
        self._attr_entity_registry_enabled_default = meal in MAIN_MEALS
        self._path: str | None = None
        self._bytes: bytes | None = None
        self._use(self._recipe())

    def _recipe(self) -> Recipe | None:
        data = self.coordinator.data
        for entry in data.on_day(data.today, self._meal):
            if entry.recipe and IMAGE_SIZE in entry.recipe.images:
                return entry.recipe
        return None

    def _use(self, recipe: Recipe | None) -> bool:
        """Take the picture of the recipe. Returns True when it changed."""
        path = recipe.images[IMAGE_SIZE] if recipe else None
        if path == self._path:
            return False
        self._path = path
        self._bytes = None
        self._attr_image_last_updated: datetime | None = (
            dt_util.utcnow() if path else None
        )
        return True

    @callback
    def _handle_coordinator_update(self) -> None:
        self._use(self._recipe())
        super()._handle_coordinator_update()

    async def async_image(self) -> bytes | None:
        """Return the bytes of the picture."""
        path = self._path
        if path is None:
            return None
        if self._bytes is None:
            try:
                data, content_type = await self.coordinator.client.image(path)
            except MealieError as err:
                LOGGER.debug("No picture for %s: %s", self.entity_id, err)
                return None
            if path == self._path:
                self._bytes = data
                self._attr_content_type = content_type
            return data
        return self._bytes
