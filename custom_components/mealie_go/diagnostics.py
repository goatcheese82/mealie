"""Diagnostics of the Mealie (Go) integration."""

from __future__ import annotations

from typing import Any

from homeassistant.components.diagnostics import async_redact_data
from homeassistant.const import CONF_API_TOKEN
from homeassistant.core import HomeAssistant

from .coordinator import MealieGoConfigEntry

TO_REDACT = {CONF_API_TOKEN}


async def async_get_config_entry_diagnostics(
    hass: HomeAssistant, entry: MealieGoConfigEntry
) -> dict[str, Any]:
    """Return the settings and the size of the data, without the token."""
    data = entry.runtime_data.coordinator.data
    return {
        "data": async_redact_data(dict(entry.data), TO_REDACT),
        "options": dict(entry.options),
        "server_version": entry.runtime_data.version,
        "today": data.today.isoformat(),
        "entries": len(data.entries),
        "recipes_of_today": len(data.recipes),
        "shopping_lists": [
            len(one.items) for one in entry.runtime_data.shopping.data.values()
        ],
        "links": [
            {
                "other_list": link.entity_id,
                "ready": link.is_ready(),
                "pairs": len(link.pairs),
            }
            for link in entry.runtime_data.links.links.values()
        ],
    }
