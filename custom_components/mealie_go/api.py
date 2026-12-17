"""Client for the API of the Mealie (Go) server."""

from __future__ import annotations

from datetime import date
from typing import Any

import aiohttp
from yarl import URL

TIMEOUT = aiohttp.ClientTimeout(total=30)
MAX_IMAGE_BYTES = 20 * 1024 * 1024


class MealieError(Exception):
    """The server gave no good answer."""


class MealieConnectionError(MealieError):
    """The server did not answer."""


class MealieAuthError(MealieError):
    """The server refused the API token."""


class MealieNotFoundError(MealieError):
    """The server does not have the thing."""


class MealieResponseError(MealieError):
    """The answer is not one of the Mealie (Go) server."""


class MealieRequestError(MealieError):
    """The server refused the request. The text is the reason of the server."""


def clean_url(text: str) -> str:
    """Return the address of a server without a path at its end.

    Raises ValueError when the text is not an http or https address.
    """
    url = URL(text.strip())
    if url.scheme not in ("http", "https") or not url.host:
        raise ValueError("not an http or https address")
    return str(url.with_query(None).with_fragment(None)).rstrip("/")


class MealieClient:
    """Reads and writes the data of one household with an API token."""

    def __init__(
        self,
        session: aiohttp.ClientSession,
        url: str,
        token: str,
        *,
        verify_ssl: bool = True,
    ) -> None:
        """Make a client for the server at url."""
        self._session = session
        self.url = url.rstrip("/")
        self._token = token
        self._ssl: bool | None = None if verify_ssl else False

    async def _request(
        self,
        method: str,
        path: str,
        *,
        params: dict[str, str] | None = None,
        json: dict[str, Any] | None = None,
        signed_in: bool = True,
    ) -> aiohttp.ClientResponse:
        """Send a request, and raise for an answer that is not good."""
        headers = {"Accept": "application/json, application/problem+json"}
        if signed_in:
            headers["Authorization"] = f"Bearer {self._token}"
        try:
            response = await self._session.request(
                method,
                self.url + path,
                params=params,
                json=json,
                headers=headers,
                ssl=self._ssl,
                timeout=TIMEOUT,
                allow_redirects=False,
            )
        except (TimeoutError, aiohttp.ClientError) as err:
            raise MealieConnectionError(str(err) or type(err).__name__) from err
        if response.status < 300:
            return response
        try:
            detail = await _problem_detail(response)
        finally:
            response.release()
        if response.status == 401:
            raise MealieAuthError(detail)
        if response.status == 404:
            raise MealieNotFoundError(detail)
        if response.status >= 500 or 300 <= response.status < 400:
            raise MealieConnectionError(f"HTTP {response.status}: {detail}")
        raise MealieRequestError(detail)

    async def _json(self, method: str, path: str, **kwargs: Any) -> Any:
        response = await self._request(method, path, **kwargs)
        try:
            return await response.json(content_type=None)
        except (TimeoutError, aiohttp.ClientError) as err:
            raise MealieConnectionError(str(err) or type(err).__name__) from err
        except ValueError as err:
            raise MealieResponseError("The answer is not JSON") from err
        finally:
            response.release()

    async def health(self) -> dict[str, Any]:
        """Return the status and the version of the server. Needs no token."""
        data = await self._json("GET", "/api/v1/health", signed_in=False)
        if not isinstance(data, dict) or data.get("status") != "ok":
            raise MealieResponseError("The address is not a Mealie (Go) server")
        return data

    async def me(self) -> dict[str, Any]:
        """Return the user of the token, with the group and the household."""
        return await self._json("GET", "/api/v1/me")

    async def household(self) -> dict[str, Any]:
        """Return the household of the user."""
        return await self._json("GET", "/api/v1/households/self")

    async def meal_plan(self, start: date, end: date) -> list[dict[str, Any]]:
        """Return the entries of the meal plan from start to end."""
        data = await self._json(
            "GET",
            "/api/v1/meal-plan/entries",
            params={"from": start.isoformat(), "to": end.isoformat()},
        )
        return list(data.get("items") or [])

    async def recipe(self, id_or_slug: str) -> dict[str, Any]:
        """Return a recipe by its id or by its slug."""
        if _is_uuid(id_or_slug):
            return await self._json("GET", f"/api/v1/recipes/{id_or_slug}")
        slug = URL.build(path=id_or_slug.strip("/")).raw_path
        return await self._json("GET", f"/api/v1/recipes/slug/{slug}")

    async def recipes(self, query: str = "", limit: int = 10) -> list[dict[str, Any]]:
        """Return the recipes that have each word of the query. The best first."""
        params = {"limit": str(limit)}
        if query.strip():
            params["q"] = query.strip()
        data = await self._json("GET", "/api/v1/recipes", params=params)
        return list(data.get("items") or [])

    async def add_entry(self, body: dict[str, Any]) -> dict[str, Any]:
        """Add an entry to the meal plan."""
        return await self._json("POST", "/api/v1/meal-plan/entries", json=body)

    async def entry(self, entry_id: str) -> dict[str, Any]:
        """Return one entry of the meal plan."""
        return await self._json("GET", f"/api/v1/meal-plan/entries/{_id(entry_id)}")

    async def update_entry(self, entry_id: str, body: dict[str, Any]) -> dict[str, Any]:
        """Change an entry of the meal plan. The body is the whole entry."""
        return await self._json(
            "PUT", f"/api/v1/meal-plan/entries/{_id(entry_id)}", json=body
        )

    async def delete_entry(self, entry_id: str) -> None:
        """Remove an entry from the meal plan."""
        response = await self._request(
            "DELETE", f"/api/v1/meal-plan/entries/{_id(entry_id)}"
        )
        response.release()

    async def add_random_entry(self, body: dict[str, Any]) -> dict[str, Any]:
        """Add an entry with a recipe that the server picks."""
        return await self._json("POST", "/api/v1/meal-plan/entries/random", json=body)

    async def shopping_lists(self) -> list[dict[str, Any]]:
        """Return the shopping lists of the household, without their items."""
        data = await self._json("GET", "/api/v1/shopping-lists")
        return list(data.get("items") or [])

    async def shopping_list(self, list_id: str) -> dict[str, Any]:
        """Return a shopping list with its items."""
        return await self._json("GET", f"/api/v1/shopping-lists/{_id(list_id)}")

    async def add_shopping_item(
        self, list_id: str, body: dict[str, Any]
    ) -> dict[str, Any]:
        """Put an item on a shopping list, and return the whole list.

        The item can become one with an item that the list has.
        """
        return await self._json(
            "POST",
            f"/api/v1/shopping-lists/{_id(list_id)}/items",
            json={"items": [body]},
        )

    async def update_shopping_item(
        self, list_id: str, item_id: str, body: dict[str, Any]
    ) -> dict[str, Any]:
        """Change an item, and return the whole list. The body is the whole item."""
        return await self._json(
            "PUT",
            f"/api/v1/shopping-lists/{_id(list_id)}/items/{_id(item_id)}",
            json=body,
        )

    async def delete_shopping_item(self, list_id: str, item_id: str) -> dict[str, Any]:
        """Remove an item, and return the whole list."""
        return await self._json(
            "DELETE", f"/api/v1/shopping-lists/{_id(list_id)}/items/{_id(item_id)}"
        )

    async def check_shopping_item(
        self, list_id: str, item_id: str, checked: bool
    ) -> dict[str, Any]:
        """Check or uncheck an item, and return the whole list."""
        return await self._json(
            "PUT",
            f"/api/v1/shopping-lists/{_id(list_id)}/checked",
            json={"checked": checked, "itemIds": [_id(item_id)]},
        )

    async def read_lines(self, lines: list[str]) -> list[dict[str, Any]]:
        """Read lines such as "2 cups flour" into their parts. Saves nothing."""
        data = await self._json(
            "POST",
            "/api/v1/ingredients/parse",
            json={"lines": lines, "reader": "nlp"},
        )
        return list(data.get("items") or [])

    async def image(self, path: str) -> tuple[bytes, str]:
        """Return the bytes and the content type of an image of a recipe.

        The path is an address from the field image of a recipe.
        """
        if not path.startswith("/api/v1/recipes/"):
            raise MealieNotFoundError("Not an image of a recipe")
        address = URL(path)
        response = await self._request(
            "GET", address.path, params=dict(address.query) or None
        )
        try:
            content_type = response.content_type or "image/webp"
            if not content_type.startswith("image/"):
                raise MealieNotFoundError("The answer is not an image")
            chunks: list[bytes] = []
            size = 0
            async for chunk in response.content.iter_chunked(64 * 1024):
                size += len(chunk)
                if size > MAX_IMAGE_BYTES:
                    raise MealieConnectionError("The image is too large")
                chunks.append(chunk)
        except (TimeoutError, aiohttp.ClientError) as err:
            raise MealieConnectionError(str(err) or type(err).__name__) from err
        finally:
            response.release()
        data = b"".join(chunks)
        return data, content_type


def _id(text: str) -> str:
    """Return an id for a path. Raises for a text that is not an id."""
    if not _is_uuid(text):
        raise MealieNotFoundError("Not an id")
    return text


def _is_uuid(text: str) -> bool:
    parts = text.split("-")
    return [len(p) for p in parts] == [8, 4, 4, 4, 12] and all(
        c in "0123456789abcdefABCDEF" for p in parts for c in p
    )


async def _problem_detail(response: aiohttp.ClientResponse) -> str:
    """Return the reason from an RFC 9457 problem answer."""
    try:
        data = await response.json(content_type=None)
    except (TimeoutError, aiohttp.ClientError, ValueError):
        return f"HTTP {response.status}"
    if isinstance(data, dict):
        errors = data.get("errors")
        if isinstance(errors, list) and errors and isinstance(errors[0], dict):
            message = errors[0].get("message")
            if message:
                return str(message)
        for key in ("detail", "title"):
            if data.get(key):
                return str(data[key])
    return f"HTTP {response.status}"
