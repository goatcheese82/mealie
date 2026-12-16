"""The meal plan as calendars."""

from __future__ import annotations

from datetime import date, datetime, time, timedelta

from homeassistant.components.calendar import CalendarEntity, CalendarEvent
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback
from homeassistant.util import dt as dt_util

from .api import MealieError
from .const import (
    CONF_EVENT_MINUTES,
    CONF_MEAL_TIMES,
    DEFAULT_EVENT_MINUTES,
    DOMAIN,
    MAX_RANGE_DAYS,
    MEALS,
)
from .coordinator import MealieGoConfigEntry
from .entity import MealieGoEntity
from .models import Entry, read_entries, recipe_url

PARALLEL_UPDATES = 0

MEAL_NAMES = {
    "breakfast": "Breakfast",
    "lunch": "Lunch",
    "dinner": "Dinner",
    "side": "Side",
    "snack": "Snack",
    "drink": "Drink",
    "dessert": "Dessert",
}


async def async_setup_entry(
    hass: HomeAssistant,
    entry: MealieGoConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Add one calendar for the whole plan, and one for each meal."""
    async_add_entities(
        [MealPlanCalendar(entry, None), *(MealPlanCalendar(entry, m) for m in MEALS)]
    )


def _meal_times(entry: MealieGoConfigEntry) -> dict[str, time]:
    times: dict[str, time] = {}
    for meal, text in (entry.options.get(CONF_MEAL_TIMES) or {}).items():
        try:
            times[meal] = time.fromisoformat(text)
        except (TypeError, ValueError):
            continue
    return times


class MealPlanCalendar(MealieGoEntity, CalendarEntity):
    """A calendar with the entries of the plan, or of one meal of it."""

    def __init__(self, entry: MealieGoConfigEntry, meal: str | None) -> None:
        """Make the calendar of a meal, or of all meals without a meal."""
        super().__init__(entry, f"calendar_{meal}" if meal else "calendar")
        self._meal = meal
        self._attr_translation_key = meal or "meal_plan"
        # The calendar of the whole plan has all entries, so the calendars of
        # the meals start off. With all of them on, each meal shows two times.
        self._attr_entity_registry_enabled_default = meal is None
        self._times = _meal_times(entry)
        self._length = timedelta(
            minutes=int(entry.options.get(CONF_EVENT_MINUTES, DEFAULT_EVENT_MINUTES))
        )

    def _event(self, entry: Entry) -> CalendarEvent:
        name = entry.name or MEAL_NAMES.get(entry.meal, entry.meal)
        if self._meal is None:
            name = f"{MEAL_NAMES.get(entry.meal, entry.meal)}: {name}"
        lines = [entry.note]
        if entry.recipe:
            lines.append(entry.recipe.description)
            lines.append(recipe_url(self._base_url, entry.recipe))
        description = "\n\n".join(line for line in lines if line) or None

        start: date | datetime
        end: date | datetime
        at = self._times.get(entry.meal)
        if entry.whole_week:
            start, end = entry.day, entry.day + timedelta(days=7)
        elif at is None:
            start, end = entry.day, entry.day + timedelta(days=1)
        else:
            start = datetime.combine(entry.day, at, dt_util.get_default_time_zone())
            end = start + self._length
        return CalendarEvent(
            start=start, end=end, summary=name, description=description, uid=entry.id
        )

    def _events(self, entries: list[Entry]) -> list[CalendarEvent]:
        events = [
            self._event(e)
            for e in entries
            if self._meal is None or e.meal == self._meal
        ]
        return sorted(events, key=lambda ev: (ev.start_datetime_local, ev.all_day))

    @property
    def event(self) -> CalendarEvent | None:
        """Return the event of now, or the next one."""
        now = dt_util.now()
        for event in self._events(self.coordinator.data.entries):
            if event.end_datetime_local > now:
                return event
        return None

    async def async_get_events(
        self, hass: HomeAssistant, start_date: datetime, end_date: datetime
    ) -> list[CalendarEvent]:
        """Return the events between two times."""
        first = dt_util.as_local(start_date).date()
        last = dt_util.as_local(end_date).date()
        last = min(last, first + timedelta(days=MAX_RANGE_DAYS - 1))
        try:
            items = await self.coordinator.client.meal_plan(first, last)
        except MealieError as err:
            raise HomeAssistantError(
                translation_domain=DOMAIN,
                translation_key="update_failed",
                translation_placeholders={"error": str(err)},
            ) from err
        return [
            event
            for event in self._events(read_entries(items))
            if event.end_datetime_local > start_date
            and event.start_datetime_local < end_date
        ]
