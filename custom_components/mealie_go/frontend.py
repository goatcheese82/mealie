"""Gives the dashboard cards to the frontend of Home Assistant."""

from __future__ import annotations

from pathlib import Path

from homeassistant.components.frontend import add_extra_js_url
from homeassistant.components.http import StaticPathConfig
from homeassistant.core import HomeAssistant
from homeassistant.loader import async_get_integration

from .const import CARDS_URL, DOMAIN

CARDS_FILE = Path(__file__).parent / "frontend" / "mealie-go-cards.js"


async def async_register_cards(hass: HomeAssistant) -> None:
    """Serve the file of the cards, and load it in each dashboard.

    The version is in the address, so a browser reads a new file after an
    update of the integration. Without the frontend of Home Assistant, there
    are no dashboards, and nothing is done.
    """
    if "frontend" not in hass.config.components:
        return
    integration = await async_get_integration(hass, DOMAIN)
    await hass.http.async_register_static_paths(
        [StaticPathConfig(CARDS_URL, str(CARDS_FILE), cache_headers=False)]
    )
    add_extra_js_url(hass, f"{CARDS_URL}?v={integration.version}")
