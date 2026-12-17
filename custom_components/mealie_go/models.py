"""The meal plan, the recipes and the shopping lists as the entities use them."""

from __future__ import annotations

from dataclasses import dataclass, field
from datetime import date, datetime, timedelta
import math
import re
from typing import Any

from .const import LOGGER, MEALS

# Fractions that have one character.
_GLYPHS = {
    (1, 2): "½",
    (1, 3): "⅓",
    (2, 3): "⅔",
    (1, 4): "¼",
    (3, 4): "¾",
    (1, 5): "⅕",
    (2, 5): "⅖",
    (3, 5): "⅗",
    (4, 5): "⅘",
    (1, 6): "⅙",
    (5, 6): "⅚",
    (1, 8): "⅛",
    (3, 8): "⅜",
    (5, 8): "⅝",
    (7, 8): "⅞",
}
_MAX_DENOMINATOR = 10
_PRECISION = 3


def _round_half_up(x: float) -> int:
    return math.floor(x + 0.5)


def _plain_number(x: float) -> str:
    """Write a number with 3 significant digits and no zeros at its end."""
    if x == 0:
        return "0"
    digits = _PRECISION - 1 - math.floor(math.log10(abs(x)))
    rounded = round(x, digits)
    if rounded == int(rounded):
        return str(int(rounded))
    return f"{rounded:.{max(digits, 0)}f}".rstrip("0").rstrip(".")


def format_quantity(quantity: float, fraction: bool = True) -> str:
    """Write a quantity as the web app does: "1 ½" or "1.5". Zero is ""."""
    if not quantity > 0:
        return ""
    if not fraction:
        low = 10**-_PRECISION
        return _plain_number(quantity) if quantity >= low else f"< {low}"
    if quantity < 1 / _MAX_DENOMINATOR:
        return f"< 1/{_MAX_DENOMINATOR}"
    whole = math.floor(quantity)
    rest = quantity - whole
    best = (0, 1)
    best_error = rest
    for d in range(1, _MAX_DENOMINATOR + 1):
        n = _round_half_up(rest * d)
        error = abs(rest - n / d)
        if error < best_error - 1e-9:
            best = (n, d)
            best_error = error
    n, d = best
    if n == d:
        whole, n, d = whole + 1, 0, 1
    part = (_GLYPHS.get((n, d)) or f"{n}/{d}") if n > 0 else ""
    return " ".join(p for p in (str(whole) if whole > 0 else "", part) if p)


def ingredient_text(line: dict[str, Any], scale: float = 1) -> str:
    """Write an ingredient line as one text: "1 ½ cups flour, sifted".

    The unit is plural for amounts above one. The food is plural for amounts
    above one that have no unit: "3 onions", but "2 cups onion".
    """
    amount = float(line.get("quantity") or 0) * scale
    has_amount = amount > 0
    unit = line.get("unit") or None
    food = line.get("food") or None
    recipe = line.get("recipe") or None
    quantity = format_quantity(amount, bool(unit.get("fraction")) if unit else True)

    unit_name = ""
    if unit and has_amount:
        plural = amount > 1
        if unit.get("useAbbreviation"):
            unit_name = (
                (unit.get("pluralAbbreviation") or unit.get("abbreviation") or "")
                if plural
                else (unit.get("abbreviation") or "")
            )
        if not unit_name:
            unit_name = (
                (unit.get("pluralName") or unit.get("name") or "")
                if plural
                else (unit.get("name") or "")
            )

    name = ""
    if recipe:
        name = recipe.get("name") or ""
    elif food:
        plural_food = not (has_amount and amount <= 1) and not (has_amount and unit)
        name = (
            (food.get("pluralName") or food.get("name") or "")
            if plural_food
            else (food.get("name") or "")
        )

    note = (line.get("note") or "").strip()
    main = " ".join(p for p in (quantity, unit_name, name) if p)
    if main and note:
        return f"{main}, {note}"
    return main or note or (line.get("originalText") or "").strip()


@dataclass(frozen=True, slots=True)
class Recipe:
    """A recipe. The lists are empty when it comes from the meal plan."""

    id: str
    name: str
    slug: str
    description: str = ""
    prep_time: str = ""
    cook_time: str = ""
    total_time: str = ""
    servings: float = 0
    yield_quantity: float = 0
    yield_text: str = ""
    source_url: str = ""
    images: dict[str, str] = field(default_factory=dict)
    updated_at: str = ""
    ingredients: tuple[dict[str, Any], ...] = ()
    instructions: tuple[dict[str, Any], ...] = ()
    notes: tuple[dict[str, Any], ...] = ()
    detailed: bool = False

    @classmethod
    def from_api(cls, data: dict[str, Any], *, detailed: bool = False) -> Recipe:
        """Read a recipe from the JSON of the server."""
        image = data.get("image") or {}
        return cls(
            id=str(data["id"]),
            name=str(data.get("name") or ""),
            slug=str(data.get("slug") or ""),
            description=str(data.get("description") or ""),
            prep_time=str(data.get("prepTime") or ""),
            cook_time=str(data.get("performTime") or ""),
            total_time=str(data.get("totalTime") or ""),
            servings=float(data.get("servings") or 0),
            yield_quantity=float(data.get("yieldQuantity") or 0),
            yield_text=str(data.get("yieldText") or ""),
            source_url=str(data.get("sourceUrl") or ""),
            images={k: str(v) for k, v in image.items() if isinstance(v, str) and v},
            updated_at=str(data.get("updatedAt") or ""),
            ingredients=tuple(data.get("ingredients") or ()),
            instructions=tuple(data.get("instructions") or ()),
            notes=tuple(data.get("notes") or ()),
            detailed=detailed,
        )

    @property
    def image_version(self) -> str:
        """Return a text that changes when the image changes. "" without one."""
        path = self.images.get("small") or next(iter(self.images.values()), "")
        return path.rpartition("?v=")[2] if "?v=" in path else path


@dataclass(frozen=True, slots=True)
class Entry:
    """One entry of the meal plan."""

    id: str
    day: date
    whole_week: bool
    meal: str
    position: int
    title: str
    note: str
    scale: float
    recipe: Recipe | None

    @classmethod
    def from_api(cls, data: dict[str, Any]) -> Entry:
        """Read an entry from the JSON of the server."""
        recipe = data.get("recipe")
        return cls(
            id=str(data["id"]),
            day=date.fromisoformat(data["day"]),
            whole_week=bool(data.get("wholeWeek")),
            meal=str(data.get("entryType") or ""),
            position=int(data.get("position") or 0),
            title=str(data.get("title") or ""),
            note=str(data.get("note") or ""),
            scale=float(data.get("recipeScale") or 1) or 1,
            recipe=Recipe.from_api(recipe) if recipe else None,
        )

    @property
    def name(self) -> str:
        """Return the title, or the name of the recipe without a title."""
        return self.title or (self.recipe.name if self.recipe else "")

    @property
    def last_day(self) -> date:
        """Return the last day that the entry is for."""
        return self.day + timedelta(days=6) if self.whole_week else self.day

    def covers(self, day: date) -> bool:
        """Return True when the entry is for the day."""
        return self.day <= day <= self.last_day


def read_entries(items: list[dict[str, Any]]) -> list[Entry]:
    """Read the entries of the server. An entry that cannot be read is left out."""
    entries: list[Entry] = []
    for item in items:
        try:
            entries.append(Entry.from_api(item))
        except (KeyError, TypeError, ValueError) as err:
            LOGGER.warning("Left out a meal plan entry that cannot be read: %r", err)
    return sort_entries(entries)


def _meal_rank(meal: str) -> int:
    return MEALS.index(meal) if meal in MEALS else len(MEALS)


def sort_entries(entries: list[Entry]) -> list[Entry]:
    """Sort by day, entries for a week first, then in the order of the plan."""
    return sorted(
        entries,
        key=lambda e: (e.day, not e.whole_week, e.position, _meal_rank(e.meal), e.id),
    )


@dataclass(slots=True)
class PlanData:
    """What the coordinator gives to the entities."""

    today: date
    entries: list[Entry]
    # The recipes of the entries of today, with ingredients and steps.
    recipes: dict[str, Recipe]

    def on_day(self, day: date, meal: str | None = None) -> list[Entry]:
        """Return the entries for a day: first the day, then its week."""
        found = [
            e
            for e in self.entries
            if e.covers(day) and (meal is None or e.meal == meal)
        ]
        return sorted(found, key=lambda e: (e.whole_week, e.position, e.id))

    def detailed(self, recipe: Recipe) -> Recipe:
        """Return the recipe with its ingredients and steps when they are known."""
        return self.recipes.get(recipe.id, recipe)


def recipe_url(base_url: str, recipe: Recipe) -> str:
    """Return the address of the page of a recipe in the web app."""
    return f"{base_url}/recipe/{recipe.slug}"


def image_proxy_path(entry_id: str, recipe: Recipe, size: str = "small") -> str | None:
    """Return the address of an image of a recipe on Home Assistant.

    The address needs the sign-in of Home Assistant.
    """
    if size not in recipe.images:
        return None
    return f"/api/mealie_go/{entry_id}/recipes/{recipe.id}/image/{size}?v={recipe.image_version}"


def _number(x: float) -> float | int | None:
    """Return a number for an attribute: None for zero, an int when whole."""
    if not x > 0:
        return None
    rounded = round(x, 2)
    return int(rounded) if rounded == int(rounded) else rounded


def recipe_dict(
    recipe: Recipe, *, base_url: str, entry_id: str, scale: float = 1
) -> dict[str, Any]:
    """Return a recipe for an attribute or for the answer of an action."""
    out: dict[str, Any] = {
        "id": recipe.id,
        "name": recipe.name,
        "slug": recipe.slug,
        "url": recipe_url(base_url, recipe),
        "description": recipe.description,
        "prep_time": recipe.prep_time,
        "cook_time": recipe.cook_time,
        "total_time": recipe.total_time,
        "servings": _number(recipe.servings * scale),
        "yield": " ".join(
            p
            for p in (
                format_quantity(recipe.yield_quantity * scale, fraction=False),
                recipe.yield_text,
            )
            if p
        ),
        "source_url": recipe.source_url,
        "image": image_proxy_path(entry_id, recipe, "small"),
        "image_large": image_proxy_path(entry_id, recipe, "medium"),
    }
    if recipe.detailed:
        out["ingredients"] = [
            {
                "title": str(line.get("title") or ""),
                "text": ingredient_text(line, scale),
            }
            for line in recipe.ingredients
        ]
        out["instructions"] = [
            {
                "title": str(step.get("title") or ""),
                "summary": str(step.get("summary") or ""),
                "text": str(step.get("text") or ""),
            }
            for step in recipe.instructions
        ]
        out["notes"] = [
            {"title": str(n.get("title") or ""), "text": str(n.get("text") or "")}
            for n in recipe.notes
        ]
    return out


def entry_dict(
    entry: Entry, *, base_url: str, entry_id: str, recipe: Recipe | None = None
) -> dict[str, Any]:
    """Return an entry for an attribute or for the answer of an action.

    Give the recipe with its ingredients and steps to get them in the answer.
    """
    recipe = recipe or entry.recipe
    return {
        "id": entry.id,
        "day": entry.day.isoformat(),
        "whole_week": entry.whole_week,
        "meal": entry.meal,
        "name": entry.name,
        "title": entry.title,
        "note": entry.note,
        "scale": entry.scale,
        "recipe": recipe_dict(
            recipe, base_url=base_url, entry_id=entry_id, scale=entry.scale
        )
        if recipe
        else None,
    }


def shopping_item_text(item: dict[str, Any]) -> str:
    """Write a shopping item as the web app does: "2 cups milk, whole"."""
    if item.get("food"):
        return ingredient_text(item)
    # Without a food, the note is the name: "2 paper towels".
    amount = ingredient_text(
        {"quantity": item.get("quantity"), "unit": item.get("unit")}
    )
    return " ".join(p for p in (amount, (item.get("note") or "").strip()) if p)


# Words without a meaning for a shopping list, and words that are a quantity.
_SMALL_WORDS = {"a", "an", "of", "the"}
_NUMBER_WORDS = {
    *("one", "two", "three", "four", "five", "six"),
    *("seven", "eight", "nine", "ten", "eleven", "twelve"),
    *("half", "quarter", "third"),
}


def _is_form_of(a: str, b: str) -> bool:
    """Return True for the same word, also for a plural: "lb" and "lbs"."""
    short, long = sorted((a, b), key=len)
    return long in (short, f"{short}s") or (len(short) > 3 and long.startswith(short))


def _has_all_words(line: dict[str, Any], text: str) -> bool:
    """Return True when the parts of the line have each word of the text.

    The reader of the server can lose a word: it reads "2 dozen eggs" as 2 eggs.
    """
    unit = line.get("unit") or {}
    parts = [line.get(key) or "" for key in ("unitText", "foodText", "note")]
    parts += [
        unit.get(key) or ""
        for key in ("name", "pluralName", "abbreviation", "pluralAbbreviation")
    ]
    kept = " ".join(parts).casefold()
    if not line.get("quantity") and set(re.findall(r"\d+", text)) - set(
        re.findall(r"\d+", kept)
    ):
        return False
    words = set(re.findall(r"[^\W\d_]+", text.casefold())) - _SMALL_WORDS
    if line.get("quantity"):
        words -= _NUMBER_WORDS
    known = re.findall(r"[^\W\d_]+", kept)
    return all(any(_is_form_of(word, k) for k in known) for word in words)


def shopping_item_body(line: dict[str, Any], text: str) -> dict[str, Any]:
    """Return the item for a text that the server read into its parts.

    The text stays as it is when the server found nothing in it, and when the
    parts do not have all of its words. A unit that the group does not have, or
    a food that it does not have, goes to the note.
    """
    unit = line.get("unit") or None
    food = line.get("food") or None
    quantity = float(line.get("quantity") or 0)
    if not (quantity or unit or food) or not _has_all_words(line, text):
        return {"quantity": 0.0, "note": text.strip()}
    lead = " ".join(
        p
        for p in (
            "" if unit else line.get("unitText") or "",
            "" if food else line.get("foodText") or "",
        )
        if p
    )
    note = ", ".join(p for p in (lead, line.get("note") or "") if p)
    body: dict[str, Any] = {
        "quantity": quantity,
        "note": note if food else note or text.strip(),
    }
    if unit:
        body["unitId"] = unit["id"]
    if food:
        body["foodId"] = food["id"]
    return body


@dataclass(frozen=True, slots=True)
class ShoppingItem:
    """One item of a shopping list."""

    id: str
    position: int
    checked: bool
    text: str
    quantity: float
    unit_id: str | None
    food_id: str | None
    note: str
    # The label that a person gave to the item. None for the label of the food.
    label_id: str | None
    updated_at: datetime

    @classmethod
    def from_api(cls, data: dict[str, Any]) -> ShoppingItem:
        """Read an item from the JSON of the server."""
        return cls(
            id=str(data["id"]),
            position=int(data.get("position") or 0),
            checked=bool(data.get("checked")),
            text=shopping_item_text(data),
            quantity=float(data.get("quantity") or 0),
            unit_id=(data.get("unit") or {}).get("id"),
            food_id=(data.get("food") or {}).get("id"),
            note=str(data.get("note") or ""),
            label_id=data.get("ownLabelId"),
            updated_at=datetime.fromisoformat(data["updatedAt"]),
        )

    def is_same_as(self, body: dict[str, Any]) -> bool:
        """Return True when the body is for the same thing and the same amount."""
        return (
            self.food_id == body.get("foodId")
            and self.unit_id == body.get("unitId")
            and math.isclose(self.quantity, body["quantity"], abs_tol=1e-3)
            and self.note.strip().casefold() == body["note"].strip().casefold()
        )


@dataclass(frozen=True, slots=True)
class ShoppingList:
    """A shopping list with its items, in their order."""

    id: str
    name: str
    updated_at: datetime
    items: tuple[ShoppingItem, ...]

    @classmethod
    def from_api(cls, data: dict[str, Any]) -> ShoppingList:
        """Read a list from the JSON of the server."""
        items = [ShoppingItem.from_api(item) for item in data.get("items") or ()]
        return cls(
            id=str(data["id"]),
            name=str(data.get("name") or ""),
            updated_at=datetime.fromisoformat(data["updatedAt"]),
            items=tuple(sorted(items, key=lambda i: (i.position, i.id))),
        )

    def item(self, item_id: str) -> ShoppingItem | None:
        """Return the item with the id, or None."""
        return next((i for i in self.items if i.id == item_id), None)
