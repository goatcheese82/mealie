"""Config flow of the Mealie (Go) integration."""

from __future__ import annotations

from collections.abc import Mapping
from datetime import time
from typing import Any

from homeassistant.components.todo import (
    DOMAIN as TODO_DOMAIN,
    TodoListEntityFeature,
)
from homeassistant.config_entries import (
    ConfigEntry,
    ConfigEntryState,
    ConfigFlow,
    ConfigFlowResult,
    ConfigSubentryFlow,
    OptionsFlowWithReload,
    SubentryFlowResult,
)
from homeassistant.const import (
    ATTR_FRIENDLY_NAME,
    ATTR_SUPPORTED_FEATURES,
    CONF_API_TOKEN,
    CONF_URL,
)
from homeassistant.core import callback
from homeassistant.helpers import entity_registry as er
from homeassistant.helpers.aiohttp_client import async_get_clientsession
from homeassistant.helpers.selector import (
    EntitySelector,
    EntitySelectorConfig,
    NumberSelector,
    NumberSelectorConfig,
    NumberSelectorMode,
    SelectOptionDict,
    SelectSelector,
    SelectSelectorConfig,
    SelectSelectorMode,
    TextSelector,
    TextSelectorConfig,
    TextSelectorType,
    TimeSelector,
)

from .api import (
    MealieAuthError,
    MealieClient,
    MealieConnectionError,
    MealieError,
    clean_url,
)
from .const import (
    CONF_EVENT_MINUTES,
    CONF_MEAL_TIMES,
    CONF_SHOPPING_LIST,
    CONF_TODO_LIST,
    CONF_VERIFY_SSL,
    DEFAULT_EVENT_MINUTES,
    DOMAIN,
    LOGGER,
    MEALS,
    SUBENTRY_LINK,
)
from .coordinator import MealieGoConfigEntry
from .schema import vol

SERVER_SCHEMA = vol.Schema(
    {
        vol.Required(CONF_URL): TextSelector(
            TextSelectorConfig(type=TextSelectorType.URL)
        ),
        vol.Required(CONF_API_TOKEN): TextSelector(
            TextSelectorConfig(type=TextSelectorType.PASSWORD)
        ),
        vol.Required(CONF_VERIFY_SSL, default=True): bool,
    }
)

TOKEN_SCHEMA = vol.Schema(
    {
        vol.Required(CONF_API_TOKEN): TextSelector(
            TextSelectorConfig(type=TextSelectorType.PASSWORD)
        )
    }
)


class MealieGoConfigFlow(ConfigFlow, domain=DOMAIN):
    """Asks for the address of the server and an API token."""

    VERSION = 1

    @staticmethod
    @callback
    def async_get_options_flow(
        config_entry: MealieGoConfigEntry,
    ) -> MealieGoOptionsFlow:
        """Return the flow for the times of the meals."""
        return MealieGoOptionsFlow()

    @classmethod
    @callback
    def async_get_supported_subentry_types(
        cls, config_entry: ConfigEntry
    ) -> dict[str, type[ConfigSubentryFlow]]:
        """Return the flow that links a shopping list to another to-do list."""
        return {SUBENTRY_LINK: LinkFlow}

    async def _check(
        self, user_input: dict[str, Any]
    ) -> tuple[dict[str, Any], dict[str, Any], dict[str, str]]:
        """Check the server and the token.

        Returns the data of the config entry, the user of the token, and the errors.
        """
        try:
            url = clean_url(user_input[CONF_URL])
        except ValueError:
            return {}, {}, {CONF_URL: "invalid_url"}
        data = {
            CONF_URL: url,
            CONF_API_TOKEN: user_input[CONF_API_TOKEN].strip(),
            CONF_VERIFY_SSL: user_input.get(CONF_VERIFY_SSL, True),
        }
        client = MealieClient(
            async_get_clientsession(self.hass),
            url,
            data[CONF_API_TOKEN],
            verify_ssl=data[CONF_VERIFY_SSL],
        )
        try:
            await client.health()
            user = await client.me()
        except MealieAuthError:
            return data, {}, {CONF_API_TOKEN: "invalid_auth"}
        except MealieConnectionError as err:
            LOGGER.debug("No connection to %s: %s", url, err)
            return data, {}, {"base": "cannot_connect"}
        except MealieError as err:
            LOGGER.debug("No good answer from %s: %s", url, err)
            return data, {}, {"base": "not_mealie_go"}
        household = user.get("household")
        if not isinstance(household, dict) or not household.get("id"):
            return data, {}, {"base": "not_mealie_go"}
        return data, user, {}

    async def async_step_user(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Ask for the server and the token."""
        errors: dict[str, str] = {}
        if user_input is not None:
            data, user, errors = await self._check(user_input)
            if not errors:
                await self.async_set_unique_id(str(user["household"]["id"]))
                self._abort_if_unique_id_configured()
                return self.async_create_entry(
                    title=str(user["household"].get("name") or "Mealie"), data=data
                )
        return self.async_show_form(
            step_id="user",
            data_schema=self.add_suggested_values_to_schema(
                SERVER_SCHEMA, user_input or {}
            ),
            errors=errors,
        )

    async def async_step_reauth(
        self, entry_data: Mapping[str, Any]
    ) -> ConfigFlowResult:
        """Start when the server refuses the token."""
        return await self.async_step_reauth_confirm()

    async def async_step_reauth_confirm(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Ask for a new token."""
        entry = self._get_reauth_entry()
        errors: dict[str, str] = {}
        if user_input is not None:
            data, user, errors = await self._check({**entry.data, **user_input})
            if not errors:
                await self.async_set_unique_id(str(user["household"]["id"]))
                self._abort_if_unique_id_mismatch(reason="wrong_household")
                return self.async_update_reload_and_abort(entry, data=data)
        return self.async_show_form(
            step_id="reauth_confirm",
            data_schema=TOKEN_SCHEMA,
            errors=errors,
            description_placeholders={"url": entry.data[CONF_URL]},
        )

    async def async_step_reconfigure(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Change the address of the server or the token."""
        entry = self._get_reconfigure_entry()
        errors: dict[str, str] = {}
        if user_input is not None:
            data, user, errors = await self._check(user_input)
            if not errors:
                await self.async_set_unique_id(str(user["household"]["id"]))
                self._abort_if_unique_id_mismatch(reason="wrong_household")
                return self.async_update_reload_and_abort(entry, data=data)
        return self.async_show_form(
            step_id="reconfigure",
            data_schema=self.add_suggested_values_to_schema(
                SERVER_SCHEMA,
                user_input
                or {
                    CONF_URL: entry.data[CONF_URL],
                    CONF_VERIFY_SSL: entry.data.get(CONF_VERIFY_SSL, True),
                },
            ),
            errors=errors,
        )


def _time_text(value: Any) -> str | None:
    """Return a time of day as HH:MM, or None for no time."""
    if isinstance(value, time):
        return value.strftime("%H:%M")
    if isinstance(value, str) and value.strip():
        try:
            return time.fromisoformat(value.strip()).strftime("%H:%M")
        except ValueError:
            return None
    return None


class MealieGoOptionsFlow(OptionsFlowWithReload):
    """Sets the times of the meals in the calendar."""

    async def async_step_init(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Ask for the time of each meal and the length of an event."""
        if user_input is not None:
            times = {
                meal: text
                for meal in MEALS
                if (text := _time_text(user_input.get(meal))) is not None
            }
            return self.async_create_entry(
                data={
                    CONF_MEAL_TIMES: times,
                    CONF_EVENT_MINUTES: int(
                        user_input.get(CONF_EVENT_MINUTES, DEFAULT_EVENT_MINUTES)
                    ),
                }
            )
        options = self.config_entry.options
        schema = vol.Schema(
            {
                **{vol.Optional(meal): TimeSelector() for meal in MEALS},
                vol.Required(
                    CONF_EVENT_MINUTES, default=DEFAULT_EVENT_MINUTES
                ): NumberSelector(
                    NumberSelectorConfig(
                        min=5,
                        max=720,
                        step=5,
                        mode=NumberSelectorMode.BOX,
                        unit_of_measurement="min",
                    )
                ),
            }
        )
        suggested = {
            **options.get(CONF_MEAL_TIMES, {}),
            CONF_EVENT_MINUTES: options.get(CONF_EVENT_MINUTES, DEFAULT_EVENT_MINUTES),
        }
        return self.async_show_form(
            step_id="init",
            data_schema=self.add_suggested_values_to_schema(schema, suggested),
        )


# A link adds, changes and removes the items of the other list.
LINK_FEATURES = (
    TodoListEntityFeature.CREATE_TODO_ITEM
    | TodoListEntityFeature.UPDATE_TODO_ITEM
    | TodoListEntityFeature.DELETE_TODO_ITEM
)


class LinkFlow(ConfigSubentryFlow):
    """Links a shopping list to a to-do list of another integration."""

    async def async_step_user(
        self, user_input: dict[str, Any] | None = None
    ) -> SubentryFlowResult:
        """Ask for the two lists."""
        entry: MealieGoConfigEntry = self._get_entry()
        if entry.state is not ConfigEntryState.LOADED:
            return self.async_abort(reason="entry_not_loaded")
        linked = {
            link.data[CONF_SHOPPING_LIST]
            for link in entry.subentries.values()
            if link.subentry_type == SUBENTRY_LINK
        }
        shopping_lists = entry.runtime_data.shopping.data
        names = {i: one.name for i, one in shopping_lists.items() if i not in linked}
        if not names:
            return self.async_abort(reason="all_linked" if linked else "no_lists")

        errors: dict[str, str] = {}
        if user_input is not None:
            entity_id: str = user_input[CONF_TODO_LIST]
            if error := self._problem(entity_id):
                errors[CONF_TODO_LIST] = error
            else:
                registered = er.async_get(self.hass).async_get(entity_id)
                list_id: str = user_input[CONF_SHOPPING_LIST]
                return self.async_create_entry(
                    title=f"{names[list_id]} ↔ {self._name(entity_id)}",
                    data={
                        CONF_SHOPPING_LIST: list_id,
                        # The id stays the same when a person renames the entity.
                        CONF_TODO_LIST: registered.id if registered else entity_id,
                    },
                    unique_id=list_id,
                )

        schema = vol.Schema(
            {
                vol.Required(CONF_SHOPPING_LIST, default=next(iter(names))): (
                    SelectSelector(
                        SelectSelectorConfig(
                            options=[
                                SelectOptionDict(value=i, label=name)
                                for i, name in names.items()
                            ],
                            mode=SelectSelectorMode.DROPDOWN,
                        )
                    )
                ),
                vol.Required(CONF_TODO_LIST): EntitySelector(
                    EntitySelectorConfig(
                        domain=TODO_DOMAIN, exclude_entities=self._own_lists()
                    )
                ),
            }
        )
        return self.async_show_form(
            step_id="user",
            data_schema=self.add_suggested_values_to_schema(schema, user_input or {}),
            errors=errors,
        )

    def _own_lists(self) -> list[str]:
        return [
            entity.entity_id
            for entity in er.async_get(self.hass).entities.values()
            if entity.platform == DOMAIN and entity.domain == TODO_DOMAIN
        ]

    def _name(self, entity_id: str) -> str:
        state = self.hass.states.get(entity_id)
        return state.attributes.get(ATTR_FRIENDLY_NAME, entity_id) if state else ""

    def _problem(self, entity_id: str) -> str | None:
        """Return the error for a list that a link cannot use."""
        if (state := self.hass.states.get(entity_id)) is None:
            return "list_not_found"
        if entity_id in self._own_lists():
            return "list_of_mealie"
        registry = er.async_get(self.hass)
        for entry in self.hass.config_entries.async_entries(DOMAIN):
            for link in entry.subentries.values():
                if link.subentry_type == SUBENTRY_LINK and entity_id == (
                    er.async_resolve_entity_id(registry, link.data[CONF_TODO_LIST])
                ):
                    return "list_has_link"
        features = state.attributes.get(ATTR_SUPPORTED_FEATURES, 0)
        if features & LINK_FEATURES != LINK_FEATURES:
            return "list_read_only"
        return None
