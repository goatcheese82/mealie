"""The texts of quantities and ingredient lines, as the web app writes them."""

from __future__ import annotations

from datetime import date

import pytest

from custom_components.mealie_go.models import (
    Entry,
    PlanData,
    format_quantity,
    ingredient_text,
    read_entries,
    shopping_item_body,
)

CUP = {
    "name": "cup",
    "pluralName": "cups",
    "abbreviation": "c",
    "pluralAbbreviation": "",
    "useAbbreviation": False,
    "fraction": True,
}
GRAM = {
    "name": "gram",
    "pluralName": "grams",
    "abbreviation": "g",
    "pluralAbbreviation": "",
    "useAbbreviation": True,
    "fraction": False,
}
ONION = {"name": "onion", "pluralName": "onions"}


@pytest.mark.parametrize(
    ("quantity", "fraction", "text"),
    [
        (0, True, ""),
        (1.5, True, "1 ½"),
        (0.5, True, "½"),
        (2, True, "2"),
        (0.333, True, "⅓"),
        (0.999, True, "1"),
        (0.7, True, "7/10"),
        (0.05, True, "< 1/10"),
        (1.5, False, "1.5"),
        (250, False, "250"),
        (1234.5, False, "1230"),
        (0.0001, False, "< 0.001"),
    ],
)
def test_format_quantity(quantity: float, fraction: bool, text: str) -> None:
    assert format_quantity(quantity, fraction) == text


@pytest.mark.parametrize(
    ("line", "scale", "text"),
    [
        (
            {
                "quantity": 1.5,
                "unit": CUP,
                "food": {"name": "flour", "pluralName": ""},
                "note": "sifted",
            },
            1,
            "1 ½ cups flour, sifted",
        ),
        ({"quantity": 1, "unit": CUP, "food": ONION}, 1, "1 cup onion"),
        ({"quantity": 0.5, "unit": CUP, "food": ONION}, 1, "½ cup onion"),
        ({"quantity": 1, "food": ONION}, 1, "1 onion"),
        ({"quantity": 3, "food": ONION}, 1, "3 onions"),
        ({"food": ONION}, 1, "onions"),
        ({"quantity": 3, "food": {"name": "garlic", "pluralName": ""}}, 1, "3 garlic"),
        ({"quantity": 250, "unit": GRAM, "food": ONION}, 1, "250 g onion"),
        ({"quantity": 0.5, "unit": GRAM, "food": ONION}, 1, "0.5 g onion"),
        ({"unit": CUP, "food": ONION}, 1, "onions"),
        ({"quantity": 1, "unit": CUP, "food": ONION}, 2, "2 cups onion"),
        ({"quantity": 3, "unit": CUP, "food": ONION}, 0.5, "1 ½ cups onion"),
        ({"note": "a pinch of saffron"}, 1, "a pinch of saffron"),
        ({}, 1, ""),
        ({"quantity": 2, "unit": CUP, "recipe": {"name": "Stock"}}, 1, "2 cups Stock"),
        ({"originalText": "salt to taste"}, 1, "salt to taste"),
    ],
)
def test_ingredient_text(line: dict, scale: float, text: str) -> None:
    assert ingredient_text(line, scale) == text


def _entry(number: int, day: str, **more: object) -> dict:
    return {
        "id": str(number),
        "day": day,
        "entryType": "dinner",
        "position": 0,
        "title": f"Meal {number}",
        **more,
    }


def test_an_entry_for_a_week_covers_7_days() -> None:
    entry = Entry.from_api(_entry(1, "2026-12-14", wholeWeek=True))
    assert not entry.covers(date(2026, 12, 13))
    assert entry.covers(date(2026, 12, 14))
    assert entry.covers(date(2026, 12, 20))
    assert not entry.covers(date(2026, 12, 21))


def test_a_day_lists_its_entries_before_the_entries_of_its_week() -> None:
    entries = read_entries(
        [
            _entry(1, "2026-12-14", wholeWeek=True),
            _entry(2, "2026-12-16", position=1),
            _entry(3, "2026-12-16", position=0, entryType="lunch"),
            _entry(4, "2026-12-17"),
        ]
    )
    data = PlanData(today=date(2026, 12, 16), entries=entries, recipes={})
    assert [e.id for e in data.on_day(date(2026, 12, 16))] == ["3", "2", "1"]
    assert [e.id for e in data.on_day(date(2026, 12, 16), "lunch")] == ["3"]


def test_an_entry_that_cannot_be_read_is_left_out() -> None:
    entries = read_entries([_entry(1, "not a day"), _entry(2, "2026-12-16")])
    assert [e.id for e in entries] == ["2"]


GALLON = {"id": "u2", "name": "gallon", "pluralName": "gallons", "abbreviation": ""}
EGG = {"id": "f3", "name": "egg", "pluralName": "eggs"}
MILK = {"id": "f4", "name": "milk", "pluralName": ""}


@pytest.mark.parametrize(
    ("text", "line", "body"),
    [
        (
            "12 eggs",
            {"quantity": 12, "food": EGG, "foodText": "eggs"},
            {"quantity": 12, "note": "", "foodId": "f3"},
        ),
        (
            "two gallons of milk, whole",
            {
                "quantity": 2,
                "unit": GALLON,
                "unitText": "gallons",
                "food": MILK,
                "foodText": "milk",
                "note": "whole",
            },
            {"quantity": 2, "note": "whole", "unitId": "u2", "foodId": "f4"},
        ),
        # The reader of the server leaves out "dozen" and "half".
        (
            "2 dozen eggs",
            {"quantity": 2, "food": EGG, "foodText": "eggs"},
            {"quantity": 0, "note": "2 dozen eggs"},
        ),
        (
            "half gallon of milk",
            {
                "unit": GALLON,
                "unitText": "gallons",
                "food": MILK,
                "foodText": "milk",
            },
            {"quantity": 0, "note": "half gallon of milk"},
        ),
        # Nothing that the server knows.
        (
            "birthday card for mom",
            {"foodText": "birthday card", "note": "for mom"},
            {"quantity": 0, "note": "birthday card for mom"},
        ),
        (
            "6 paper towels",
            {"quantity": 6, "foodText": "paper towels"},
            {"quantity": 6, "note": "paper towels"},
        ),
        ("bread", {}, {"quantity": 0, "note": "bread"}),
    ],
)
def test_shopping_item_body(text: str, line: dict, body: dict) -> None:
    assert shopping_item_body(line, text) == body
