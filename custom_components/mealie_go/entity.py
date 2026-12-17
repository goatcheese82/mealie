"""Base of the entities of the Mealie (Go) integration."""

from __future__ import annotations

from homeassistant.helpers.device_registry import DeviceEntryType, DeviceInfo
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import DOMAIN
from .coordinator import MealieGoConfigEntry, MealPlanCoordinator


def household_device(entry: MealieGoConfigEntry) -> DeviceInfo:
    """Return the device that has the entities of the household."""
    return DeviceInfo(
        identifiers={(DOMAIN, entry.unique_id or entry.entry_id)},
        name=f"Mealie {entry.title}",
        manufacturer="Mealie (Go)",
        model="Household",
        sw_version=entry.runtime_data.version or None,
        entry_type=DeviceEntryType.SERVICE,
        configuration_url=entry.runtime_data.client.url,
    )


class MealieGoEntity(CoordinatorEntity[MealPlanCoordinator]):
    """An entity of the meal plan of one household."""

    _attr_has_entity_name = True

    def __init__(self, entry: MealieGoConfigEntry, key: str) -> None:
        """Make the entity with a key that is unique in the config entry."""
        super().__init__(entry.runtime_data.coordinator)
        self._entry = entry
        self._base_url: str = entry.runtime_data.client.url
        self._attr_unique_id = f"{entry.unique_id or entry.entry_id}_{key}"
        self._attr_device_info = household_device(entry)
