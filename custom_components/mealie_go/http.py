"""Gives the images of the recipes to the dashboard cards.

The server wants an API token for an image, and a browser cannot send one
for an image. So Home Assistant reads the image and gives it to the people
who are signed in to Home Assistant.
"""

from __future__ import annotations

from http import HTTPStatus

from aiohttp import web

from homeassistant.components.http import KEY_HASS, HomeAssistantView
from homeassistant.config_entries import ConfigEntryState

from .api import MealieError, MealieNotFoundError
from .const import DOMAIN, IMAGE_SIZES, LOGGER
from .coordinator import MealieGoConfigEntry


class RecipeImageView(HomeAssistantView):
    """Answers with an image of a recipe."""

    url = "/api/mealie_go/{entry_id}/recipes/{recipe_id}/image/{size}"
    name = "api:mealie_go:recipe_image"

    async def get(
        self, request: web.Request, entry_id: str, recipe_id: str, size: str
    ) -> web.Response:
        """Read the image from the server with the token of the config entry."""
        hass = request.app[KEY_HASS]
        entry: MealieGoConfigEntry | None = hass.config_entries.async_get_entry(
            entry_id
        )
        if (
            entry is None
            or entry.domain != DOMAIN
            or entry.state is not ConfigEntryState.LOADED
            or size not in IMAGE_SIZES
            or not _is_id(recipe_id)
        ):
            return web.Response(status=HTTPStatus.NOT_FOUND)
        version = request.query.get("v", "")
        if not (version.isascii() and version.isalnum() and len(version) <= 64):
            version = ""
        path = f"/api/v1/recipes/{recipe_id}/images/{size}.webp"
        if version:
            path += f"?v={version}"
        try:
            data, content_type = await entry.runtime_data.client.image(path)
        except MealieNotFoundError:
            return web.Response(status=HTTPStatus.NOT_FOUND)
        except MealieError as err:
            LOGGER.debug("No image of recipe %s: %s", recipe_id, err)
            return web.Response(status=HTTPStatus.BAD_GATEWAY)
        headers = {"X-Content-Type-Options": "nosniff"}
        # The version changes with the image, so the browser can keep the answer.
        headers["Cache-Control"] = (
            "private, max-age=31536000, immutable" if version else "private, no-cache"
        )
        return web.Response(body=data, content_type=content_type, headers=headers)


def _is_id(text: str) -> bool:
    return len(text) == 36 and all(c in "0123456789abcdefABCDEF-" for c in text)
