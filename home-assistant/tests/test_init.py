"""Setup and unload of a config entry."""

from __future__ import annotations

from datetime import timedelta
from typing import Any

from pytest_homeassistant_custom_component.common import (
    MockConfigEntry,
    async_fire_time_changed,
)
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from homeassistant.config_entries import SOURCE_REAUTH, ConfigEntryState
from homeassistant.core import HomeAssistant
from homeassistant.helpers import device_registry as dr
from homeassistant.util import dt as dt_util

from .conftest import HOUSEHOLD_ID, TODAY, TOKEN, URL, plan_entry
from custom_components.mealie_go.const import DOMAIN


async def test_setup_and_unload(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    assert loaded_entry.state is ConfigEntryState.LOADED
    devices = dr.async_entries_for_config_entry(
        dr.async_get(hass), loaded_entry.entry_id
    )
    assert [device.identifiers for device in devices] == [{(DOMAIN, HOUSEHOLD_ID)}]
    device = devices[0]
    assert device.name == "Mealie Family"
    assert device.sw_version == "1.2.3"
    assert device.configuration_url == URL

    signed_in = [call for call in server.mock_calls if "/health" not in str(call[1])]
    assert signed_in
    assert all(call[3]["Authorization"] == f"Bearer {TOKEN}" for call in signed_in)
    health = [call for call in server.mock_calls if "/health" in str(call[1])]
    assert all("Authorization" not in call[3] for call in health)

    assert await hass.config_entries.async_unload(loaded_entry.entry_id)
    assert loaded_entry.state is ConfigEntryState.NOT_LOADED


async def test_a_refused_token_starts_reauth(
    hass: HomeAssistant,
    config_entry: MockConfigEntry,
    aioclient_mock: AiohttpClientMocker,
) -> None:
    aioclient_mock.get(f"{URL}/api/v1/health", json={"status": "ok", "version": "1"})
    aioclient_mock.get(
        f"{URL}/api/v1/households/self", status=401, json={"detail": "Sign in first."}
    )
    assert not await hass.config_entries.async_setup(config_entry.entry_id)
    await hass.async_block_till_done()
    assert config_entry.state is ConfigEntryState.SETUP_ERROR
    flows = hass.config_entries.flow.async_progress_by_handler(DOMAIN)
    assert [flow["context"]["source"] for flow in flows] == [SOURCE_REAUTH]


async def test_a_server_that_is_down_is_tried_again(
    hass: HomeAssistant,
    config_entry: MockConfigEntry,
    aioclient_mock: AiohttpClientMocker,
) -> None:
    aioclient_mock.get(f"{URL}/api/v1/health", status=503, json={"detail": "down"})
    assert not await hass.config_entries.async_setup(config_entry.entry_id)
    assert config_entry.state is ConfigEntryState.SETUP_RETRY


async def test_the_sensors_follow_a_new_day_and_a_new_plan(
    hass: HomeAssistant,
    loaded_entry: MockConfigEntry,
    plan: list[dict[str, Any]],
    freezer: Any,
) -> None:
    assert hass.states.get("sensor.mealie_family_dinner_today").state == (
        "Chicken Tikka Masala, Greek Salad"
    )

    plan.append(plan_entry(20, TODAY, "dinner", title="Bread", position=9))
    freezer.tick(timedelta(minutes=5, seconds=1))
    async_fire_time_changed(hass)
    await hass.async_block_till_done()
    assert hass.states.get("sensor.mealie_family_dinner_today").state == (
        "Chicken Tikka Masala, Greek Salad, Bread"
    )

    freezer.move_to("2026-12-17 00:00:06+00:00")
    async_fire_time_changed(hass, dt_util.utcnow())
    await hass.async_block_till_done()
    state = hass.states.get("sensor.mealie_family_dinner_today")
    assert state.state == "Greek Salad"
    assert state.attributes["day"] == "2026-12-17"
