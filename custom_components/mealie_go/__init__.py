"""The Mealie (Go) integration: the meal plan, the recipes and the shopping lists."""

from __future__ import annotations

from datetime import datetime

from homeassistant.const import CONF_API_TOKEN, CONF_URL, Platform
from homeassistant.core import HomeAssistant, callback
from homeassistant.exceptions import ConfigEntryAuthFailed, ConfigEntryNotReady
from homeassistant.helpers import config_validation as cv
from homeassistant.helpers.aiohttp_client import async_get_clientsession
from homeassistant.helpers.event import async_track_time_change
from homeassistant.helpers.typing import ConfigType

from .api import MealieAuthError, MealieClient, MealieError
from .const import CONF_VERIFY_SSL, DOMAIN
from .coordinator import (
    MealieGoConfigEntry,
    MealieGoData,
    MealPlanCoordinator,
    ShoppingCoordinator,
)
from .frontend import async_register_cards
from .http import RecipeImageView
from .link import ShoppingLinks, links_store
from .services import async_setup_services

PLATFORMS = [Platform.CALENDAR, Platform.IMAGE, Platform.SENSOR, Platform.TODO]

CONFIG_SCHEMA = cv.config_entry_only_config_schema(DOMAIN)


async def async_setup(hass: HomeAssistant, config: ConfigType) -> bool:
    """Set up the actions, the image address and the dashboard cards."""
    async_setup_services(hass)
    hass.http.register_view(RecipeImageView())
    await async_register_cards(hass)
    return True


async def async_setup_entry(hass: HomeAssistant, entry: MealieGoConfigEntry) -> bool:
    """Set up the meal plan and the shopping lists of one household."""
    client = MealieClient(
        async_get_clientsession(hass),
        entry.data[CONF_URL],
        entry.data[CONF_API_TOKEN],
        verify_ssl=entry.data.get(CONF_VERIFY_SSL, True),
    )
    try:
        health = await client.health()
        household = await client.household()
    except MealieAuthError as err:
        raise ConfigEntryAuthFailed(
            translation_domain=DOMAIN, translation_key="auth_failed"
        ) from err
    except MealieError as err:
        raise ConfigEntryNotReady(
            translation_domain=DOMAIN,
            translation_key="update_failed",
            translation_placeholders={"error": str(err)},
        ) from err

    coordinator = MealPlanCoordinator(hass, entry, client)
    shopping = ShoppingCoordinator(hass, entry, client)
    links = ShoppingLinks(hass, entry, shopping)
    entry.runtime_data = MealieGoData(
        client=client,
        coordinator=coordinator,
        shopping=shopping,
        links=links,
        household_name=str(household.get("name") or entry.title),
        version=str(health.get("version") or ""),
    )
    await coordinator.async_config_entry_first_refresh()
    await shopping.async_config_entry_first_refresh()

    @callback
    def _new_day(_now: datetime) -> None:
        hass.async_create_task(coordinator.async_request_refresh())

    entry.async_on_unload(
        async_track_time_change(hass, _new_day, hour=0, minute=0, second=5)
    )

    await hass.config_entries.async_forward_entry_setups(entry, PLATFORMS)
    await links.async_start()
    return True


async def async_unload_entry(hass: HomeAssistant, entry: MealieGoConfigEntry) -> bool:
    """Unload the meal plan and the shopping lists of one household."""
    return await hass.config_entries.async_unload_platforms(entry, PLATFORMS)


async def async_remove_entry(hass: HomeAssistant, entry: MealieGoConfigEntry) -> None:
    """Remove the file with the pairs of the linked lists."""
    await links_store(hass, entry.entry_id).async_remove()
