"""The actions of the Mealie (Go) integration."""

from __future__ import annotations

from datetime import date, timedelta
from typing import Any

from homeassistant.core import (
    HomeAssistant,
    ServiceCall,
    ServiceResponse,
    SupportsResponse,
    callback,
)
from homeassistant.exceptions import HomeAssistantError, ServiceValidationError
from homeassistant.helpers import config_validation as cv, service
from homeassistant.util import dt as dt_util

from .api import (
    MealieAuthError,
    MealieError,
    MealieNotFoundError,
    MealieRequestError,
)
from .const import (
    ATTR_CONFIG_ENTRY_ID,
    ATTR_DAY,
    ATTR_END_DATE,
    ATTR_LIMIT,
    ATTR_MEAL,
    ATTR_MEAL_ID,
    ATTR_NOTE,
    ATTR_QUERY,
    ATTR_RECIPE,
    ATTR_SCALE,
    ATTR_START_DATE,
    ATTR_TITLE,
    ATTR_WHOLE_WEEK,
    DOMAIN,
    MAX_RANGE_DAYS,
    MEALS,
)
from .coordinator import MealieGoConfigEntry
from .models import Entry, Recipe, entry_dict, read_entries, recipe_dict
from .schema import vol

SERVICE_GET_MEAL_PLAN = "get_meal_plan"
SERVICE_GET_RECIPE = "get_recipe"
SERVICE_ADD_MEAL = "add_meal"
SERVICE_ADD_RANDOM_MEAL = "add_random_meal"
SERVICE_UPDATE_MEAL = "update_meal"
SERVICE_REMOVE_MEAL = "remove_meal"
SERVICE_FIND_RECIPES = "find_recipes"

_ENTRY = {vol.Optional(ATTR_CONFIG_ENTRY_ID): cv.string}
_SCALE = vol.All(vol.Coerce(float), vol.Range(min=0.01, max=1000))

GET_MEAL_PLAN_SCHEMA = vol.Schema(
    {
        **_ENTRY,
        vol.Optional(ATTR_START_DATE): cv.date,
        vol.Optional(ATTR_END_DATE): cv.date,
    }
)
GET_RECIPE_SCHEMA = vol.Schema(
    {
        **_ENTRY,
        vol.Required(ATTR_RECIPE): vol.All(cv.string, vol.Length(min=1)),
        vol.Optional(ATTR_SCALE, default=1): _SCALE,
    }
)
ADD_MEAL_SCHEMA = vol.Schema(
    {
        **_ENTRY,
        vol.Required(ATTR_DAY): cv.date,
        vol.Required(ATTR_MEAL): vol.In(MEALS),
        vol.Optional(ATTR_RECIPE): vol.All(cv.string, vol.Length(min=1)),
        vol.Optional(ATTR_TITLE): vol.All(cv.string, vol.Length(max=256)),
        vol.Optional(ATTR_NOTE): vol.All(cv.string, vol.Length(max=2000)),
        vol.Optional(ATTR_SCALE, default=1): _SCALE,
        vol.Optional(ATTR_WHOLE_WEEK, default=False): cv.boolean,
    }
)
ADD_RANDOM_MEAL_SCHEMA = vol.Schema(
    {
        **_ENTRY,
        vol.Required(ATTR_DAY): cv.date,
        vol.Required(ATTR_MEAL): vol.In(MEALS),
        vol.Optional(ATTR_WHOLE_WEEK, default=False): cv.boolean,
    }
)


UPDATE_MEAL_SCHEMA = vol.Schema(
    {
        **_ENTRY,
        vol.Required(ATTR_MEAL_ID): cv.string,
        vol.Optional(ATTR_DAY): cv.date,
        vol.Optional(ATTR_MEAL): vol.In(MEALS),
        # An empty text takes the recipe off the entry.
        vol.Optional(ATTR_RECIPE): cv.string,
        vol.Optional(ATTR_TITLE): vol.All(cv.string, vol.Length(max=256)),
        vol.Optional(ATTR_NOTE): vol.All(cv.string, vol.Length(max=2000)),
        vol.Optional(ATTR_SCALE): _SCALE,
        vol.Optional(ATTR_WHOLE_WEEK): cv.boolean,
    }
)
REMOVE_MEAL_SCHEMA = vol.Schema({**_ENTRY, vol.Required(ATTR_MEAL_ID): cv.string})
FIND_RECIPES_SCHEMA = vol.Schema(
    {
        **_ENTRY,
        vol.Optional(ATTR_QUERY, default=""): vol.All(cv.string, vol.Length(max=200)),
        vol.Optional(ATTR_LIMIT, default=10): vol.All(
            vol.Coerce(int), vol.Range(min=1, max=50)
        ),
    }
)


def _entry(call: ServiceCall) -> MealieGoConfigEntry:
    return service.async_get_config_entry(
        call.hass, DOMAIN, call.data.get(ATTR_CONFIG_ENTRY_ID)
    )


def _error(err: MealieError) -> HomeAssistantError:
    """Turn an error of the client into an error for the person."""
    if isinstance(err, MealieNotFoundError):
        return ServiceValidationError(
            translation_domain=DOMAIN, translation_key="not_found"
        )
    if isinstance(err, MealieRequestError):
        return ServiceValidationError(
            translation_domain=DOMAIN,
            translation_key="refused",
            translation_placeholders={"error": str(err)},
        )
    if isinstance(err, MealieAuthError):
        return HomeAssistantError(
            translation_domain=DOMAIN, translation_key="auth_failed"
        )
    return HomeAssistantError(
        translation_domain=DOMAIN,
        translation_key="update_failed",
        translation_placeholders={"error": str(err)},
    )


def _entry_out(entry: MealieGoConfigEntry, item: Entry) -> dict[str, Any]:
    return entry_dict(
        item, base_url=entry.runtime_data.client.url, entry_id=entry.entry_id
    )


async def _get_meal_plan(call: ServiceCall) -> ServiceResponse:
    entry = _entry(call)
    today = dt_util.now().date()
    start: date = call.data.get(ATTR_START_DATE, today)
    end: date = call.data.get(ATTR_END_DATE, max(start, today) + timedelta(days=6))
    if end < start:
        raise ServiceValidationError(
            translation_domain=DOMAIN, translation_key="end_before_start"
        )
    if (end - start).days >= MAX_RANGE_DAYS:
        raise ServiceValidationError(
            translation_domain=DOMAIN,
            translation_key="range_too_long",
            translation_placeholders={"days": str(MAX_RANGE_DAYS)},
        )
    try:
        items = await entry.runtime_data.client.meal_plan(start, end)
    except MealieError as err:
        raise _error(err) from err
    return {
        "start_date": start.isoformat(),
        "end_date": end.isoformat(),
        "entries": [_entry_out(entry, e) for e in read_entries(items)],
    }


async def _get_recipe(call: ServiceCall) -> ServiceResponse:
    entry = _entry(call)
    try:
        data = await entry.runtime_data.client.recipe(call.data[ATTR_RECIPE].strip())
    except MealieError as err:
        raise _error(err) from err
    return {
        "recipe": recipe_dict(
            Recipe.from_api(data, detailed=True),
            base_url=entry.runtime_data.client.url,
            entry_id=entry.entry_id,
            scale=call.data[ATTR_SCALE],
        )
    }


async def _add_meal(call: ServiceCall) -> ServiceResponse:
    entry = _entry(call)
    client = entry.runtime_data.client
    recipe: str | None = call.data.get(ATTR_RECIPE)
    title: str = call.data.get(ATTR_TITLE, "").strip()
    if not recipe and not title:
        raise ServiceValidationError(
            translation_domain=DOMAIN, translation_key="recipe_or_title"
        )
    body: dict[str, Any] = {
        "day": call.data[ATTR_DAY].isoformat(),
        "entryType": call.data[ATTR_MEAL],
        "wholeWeek": call.data[ATTR_WHOLE_WEEK],
        "title": title,
        "note": call.data.get(ATTR_NOTE, ""),
        "recipeScale": call.data[ATTR_SCALE],
    }
    try:
        if recipe:
            body["recipeId"] = (await client.recipe(recipe.strip()))["id"]
        item = await client.add_entry(body)
    except MealieError as err:
        raise _error(err) from err
    await entry.runtime_data.coordinator.async_refresh()
    return {"entry": _entry_out(entry, Entry.from_api(item))}


async def _add_random_meal(call: ServiceCall) -> ServiceResponse:
    entry = _entry(call)
    try:
        item = await entry.runtime_data.client.add_random_entry(
            {
                "day": call.data[ATTR_DAY].isoformat(),
                "entryType": call.data[ATTR_MEAL],
                "wholeWeek": call.data[ATTR_WHOLE_WEEK],
            }
        )
    except MealieError as err:
        raise _error(err) from err
    await entry.runtime_data.coordinator.async_refresh()
    return {"entry": _entry_out(entry, Entry.from_api(item))}


def _no_meal() -> ServiceValidationError:
    return ServiceValidationError(
        translation_domain=DOMAIN, translation_key="meal_not_found"
    )


async def _update_meal(call: ServiceCall) -> ServiceResponse:
    entry = _entry(call)
    client = entry.runtime_data.client
    data = call.data
    try:
        old = await client.entry(data[ATTR_MEAL_ID].strip())
    except MealieNotFoundError as err:
        raise _no_meal() from err
    except MealieError as err:
        raise _error(err) from err

    # The server wants the whole entry, so the fields that the call leaves
    # out keep what the entry has.
    old_recipe = old.get("recipe") or {}
    body: dict[str, Any] = {
        "day": data[ATTR_DAY].isoformat() if ATTR_DAY in data else old["day"],
        "entryType": data.get(ATTR_MEAL, old.get("entryType")),
        "wholeWeek": data.get(ATTR_WHOLE_WEEK, bool(old.get("wholeWeek"))),
        "title": data.get(ATTR_TITLE, old.get("title") or "").strip(),
        "note": data.get(ATTR_NOTE, old.get("note") or ""),
        "recipeScale": data.get(ATTR_SCALE, old.get("recipeScale") or 1),
    }
    recipe: str | None = data.get(ATTR_RECIPE)
    try:
        if recipe is None:
            if old_recipe.get("id"):
                body["recipeId"] = old_recipe["id"]
        elif recipe.strip():
            body["recipeId"] = (await client.recipe(recipe.strip()))["id"]
        if "recipeId" not in body and not body["title"]:
            raise ServiceValidationError(
                translation_domain=DOMAIN, translation_key="recipe_or_title"
            )
        try:
            item = await client.update_entry(old["id"], body)
        except MealieNotFoundError as err:
            raise _no_meal() from err
    except MealieError as err:
        raise _error(err) from err
    await entry.runtime_data.coordinator.async_refresh()
    return {"entry": _entry_out(entry, Entry.from_api(item))}


async def _remove_meal(call: ServiceCall) -> None:
    entry = _entry(call)
    try:
        await entry.runtime_data.client.delete_entry(call.data[ATTR_MEAL_ID].strip())
    except MealieNotFoundError as err:
        raise _no_meal() from err
    except MealieError as err:
        raise _error(err) from err
    await entry.runtime_data.coordinator.async_refresh()


async def _find_recipes(call: ServiceCall) -> ServiceResponse:
    entry = _entry(call)
    try:
        items = await entry.runtime_data.client.recipes(
            call.data[ATTR_QUERY], call.data[ATTR_LIMIT]
        )
    except MealieError as err:
        raise _error(err) from err
    return {
        "recipes": [
            recipe_dict(
                Recipe.from_api(item),
                base_url=entry.runtime_data.client.url,
                entry_id=entry.entry_id,
            )
            for item in items
        ]
    }


@callback
def async_setup_services(hass: HomeAssistant) -> None:
    """Register the actions."""
    hass.services.async_register(
        DOMAIN,
        SERVICE_GET_MEAL_PLAN,
        _get_meal_plan,
        schema=GET_MEAL_PLAN_SCHEMA,
        supports_response=SupportsResponse.ONLY,
    )
    hass.services.async_register(
        DOMAIN,
        SERVICE_GET_RECIPE,
        _get_recipe,
        schema=GET_RECIPE_SCHEMA,
        supports_response=SupportsResponse.ONLY,
    )
    hass.services.async_register(
        DOMAIN,
        SERVICE_ADD_MEAL,
        _add_meal,
        schema=ADD_MEAL_SCHEMA,
        supports_response=SupportsResponse.OPTIONAL,
    )
    hass.services.async_register(
        DOMAIN,
        SERVICE_ADD_RANDOM_MEAL,
        _add_random_meal,
        schema=ADD_RANDOM_MEAL_SCHEMA,
        supports_response=SupportsResponse.OPTIONAL,
    )
    hass.services.async_register(
        DOMAIN,
        SERVICE_UPDATE_MEAL,
        _update_meal,
        schema=UPDATE_MEAL_SCHEMA,
        supports_response=SupportsResponse.OPTIONAL,
    )
    hass.services.async_register(
        DOMAIN, SERVICE_REMOVE_MEAL, _remove_meal, schema=REMOVE_MEAL_SCHEMA
    )
    hass.services.async_register(
        DOMAIN,
        SERVICE_FIND_RECIPES,
        _find_recipes,
        schema=FIND_RECIPES_SCHEMA,
        supports_response=SupportsResponse.ONLY,
    )
