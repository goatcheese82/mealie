"""The config flow and the options."""

from __future__ import annotations

from pytest_homeassistant_custom_component.common import MockConfigEntry
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from homeassistant.config_entries import SOURCE_USER
from homeassistant.const import CONF_API_TOKEN, CONF_URL
from homeassistant.core import HomeAssistant
from homeassistant.data_entry_flow import FlowResultType

from .conftest import HOUSEHOLD_ID, TOKEN, URL
from custom_components.mealie_go.const import (
    CONF_EVENT_MINUTES,
    CONF_MEAL_TIMES,
    CONF_VERIFY_SSL,
    DOMAIN,
)

INPUT = {CONF_URL: f"{URL}/", CONF_API_TOKEN: f" {TOKEN} ", CONF_VERIFY_SSL: True}


async def test_user_flow(hass: HomeAssistant, server: AiohttpClientMocker) -> None:
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": SOURCE_USER}
    )
    assert result["type"] is FlowResultType.FORM

    result = await hass.config_entries.flow.async_configure(result["flow_id"], INPUT)
    await hass.async_block_till_done()
    assert result["type"] is FlowResultType.CREATE_ENTRY
    assert result["title"] == "Family"
    assert result["data"] == {
        CONF_URL: URL,
        CONF_API_TOKEN: TOKEN,
        CONF_VERIFY_SSL: True,
    }
    assert result["result"].unique_id == HOUSEHOLD_ID


async def test_user_flow_errors(
    hass: HomeAssistant, aioclient_mock: AiohttpClientMocker
) -> None:
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": SOURCE_USER}
    )
    flow_id = result["flow_id"]

    result = await hass.config_entries.flow.async_configure(
        flow_id, {**INPUT, CONF_URL: "mealie.test"}
    )
    assert result["errors"] == {CONF_URL: "invalid_url"}

    aioclient_mock.get(f"{URL}/api/v1/health", exc=TimeoutError())
    result = await hass.config_entries.flow.async_configure(flow_id, INPUT)
    assert result["errors"] == {"base": "cannot_connect"}

    # The original Mealie answers 404 for the health address of this server.
    aioclient_mock.clear_requests()
    aioclient_mock.get(f"{URL}/api/v1/health", status=404, text="Not Found")
    result = await hass.config_entries.flow.async_configure(flow_id, INPUT)
    assert result["errors"] == {"base": "not_mealie_go"}

    # Another web server answers with a page.
    aioclient_mock.clear_requests()
    aioclient_mock.get(f"{URL}/api/v1/health", text="<html>Hello</html>")
    result = await hass.config_entries.flow.async_configure(flow_id, INPUT)
    assert result["errors"] == {"base": "not_mealie_go"}

    aioclient_mock.clear_requests()
    aioclient_mock.get(f"{URL}/api/v1/health", json={"status": "ok", "version": "1"})
    aioclient_mock.get(f"{URL}/api/v1/me", status=401, json={"detail": "Sign in."})
    result = await hass.config_entries.flow.async_configure(flow_id, INPUT)
    assert result["errors"] == {CONF_API_TOKEN: "invalid_auth"}


async def test_a_household_is_added_one_time(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    result = await hass.config_entries.flow.async_init(
        DOMAIN, context={"source": SOURCE_USER}
    )
    result = await hass.config_entries.flow.async_configure(result["flow_id"], INPUT)
    assert result["type"] is FlowResultType.ABORT
    assert result["reason"] == "already_configured"


async def test_reauth(hass: HomeAssistant, loaded_entry: MockConfigEntry) -> None:
    result = await loaded_entry.start_reauth_flow(hass)
    assert result["step_id"] == "reauth_confirm"
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {CONF_API_TOKEN: "new-token"}
    )
    await hass.async_block_till_done()
    assert result["type"] is FlowResultType.ABORT
    assert result["reason"] == "reauth_successful"
    assert loaded_entry.data[CONF_API_TOKEN] == "new-token"
    assert loaded_entry.data[CONF_URL] == URL


async def test_reauth_refuses_another_household(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    server.clear_requests()
    server.get(f"{URL}/api/v1/health", json={"status": "ok", "version": "1"})
    server.get(
        f"{URL}/api/v1/me", json={"household": {"id": "another", "name": "Other"}}
    )
    result = await loaded_entry.start_reauth_flow(hass)
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {CONF_API_TOKEN: "new-token"}
    )
    assert result["type"] is FlowResultType.ABORT
    assert result["reason"] == "wrong_household"
    assert loaded_entry.data[CONF_API_TOKEN] == TOKEN


async def test_reconfigure(
    hass: HomeAssistant, loaded_entry: MockConfigEntry, server: AiohttpClientMocker
) -> None:
    new_url = "https://mealie.example"
    server.get(f"{new_url}/api/v1/health", json={"status": "ok", "version": "1"})
    server.get(
        f"{new_url}/api/v1/me",
        json={"household": {"id": HOUSEHOLD_ID, "name": "Family"}},
    )
    server.get(f"{new_url}/api/v1/households/self", json={"name": "Family"})
    server.get(f"{new_url}/api/v1/meal-plan/entries", json={"items": []})

    result = await loaded_entry.start_reconfigure_flow(hass)
    assert result["step_id"] == "reconfigure"
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"],
        {CONF_URL: new_url, CONF_API_TOKEN: TOKEN, CONF_VERIFY_SSL: False},
    )
    await hass.async_block_till_done()
    assert result["reason"] == "reconfigure_successful"
    assert loaded_entry.data[CONF_URL] == new_url
    assert loaded_entry.data[CONF_VERIFY_SSL] is False


async def test_options_set_the_times_of_the_meals(
    hass: HomeAssistant, loaded_entry: MockConfigEntry
) -> None:
    result = await hass.config_entries.options.async_init(loaded_entry.entry_id)
    assert result["step_id"] == "init"
    result = await hass.config_entries.options.async_configure(
        result["flow_id"], {"dinner": "18:30:00", CONF_EVENT_MINUTES: 45}
    )
    await hass.async_block_till_done()
    assert result["type"] is FlowResultType.CREATE_ENTRY
    assert loaded_entry.options == {
        CONF_MEAL_TIMES: {"dinner": "18:30"},
        CONF_EVENT_MINUTES: 45,
    }

    response = await hass.services.async_call(
        "calendar",
        "get_events",
        {
            "entity_id": "calendar.mealie_family_meal_plan",
            "start_date_time": "2026-12-16 16:00:00",
            "end_date_time": "2026-12-17 00:00:00",
        },
        blocking=True,
        return_response=True,
    )
    timed = [
        event
        for event in response["calendar.mealie_family_meal_plan"]["events"]
        if "T" in event["start"]
    ]
    assert [(e["summary"], e["start"], e["end"]) for e in timed] == [
        (
            "Dinner: Chicken Tikka Masala",
            "2026-12-16T18:30:00+00:00",
            "2026-12-16T19:15:00+00:00",
        ),
        (
            "Dinner: Greek Salad",
            "2026-12-16T18:30:00+00:00",
            "2026-12-16T19:15:00+00:00",
        ),
    ]
