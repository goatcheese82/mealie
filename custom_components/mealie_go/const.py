"""Constants of the Mealie (Go) integration."""

from datetime import timedelta
import logging

DOMAIN = "mealie_go"
LOGGER = logging.getLogger(__package__)

CONF_VERIFY_SSL = "verify_ssl"

# Options
CONF_MEAL_TIMES = "meal_times"
CONF_EVENT_MINUTES = "event_minutes"
DEFAULT_EVENT_MINUTES = 60

# A link between a shopping list and another to-do list is a subentry.
SUBENTRY_LINK = "link"
CONF_SHOPPING_LIST = "shopping_list"
# The id of the entity in the registry, or its entity id when it has none.
CONF_TODO_LIST = "todo_list"

# A link between a shopping list and another to-do list is a subentry.
SUBENTRY_LINK = "link"
CONF_SHOPPING_LIST = "shopping_list"
# The id of the entity in the registry, or its entity id when it has none.
CONF_TODO_LIST = "todo_list"

MEALS = ("breakfast", "lunch", "dinner", "side", "snack", "drink", "dessert")
MAIN_MEALS = ("breakfast", "lunch", "dinner")

UPDATE_INTERVAL = timedelta(minutes=5)
SHOPPING_INTERVAL = timedelta(seconds=30)
# The coordinator keeps the entries of these days around today.
DAYS_BEFORE = 1
DAYS_AFTER = 14
# The days that the sensor "Meals today" lists in its attribute "days".
DAYS_LISTED = 7
# The server refuses a larger range.
MAX_RANGE_DAYS = 371

IMAGE_SIZES = ("small", "medium", "original")

ATTR_CONFIG_ENTRY_ID = "config_entry_id"
ATTR_START_DATE = "start_date"
ATTR_END_DATE = "end_date"
ATTR_RECIPE = "recipe"
ATTR_SCALE = "scale"
ATTR_DAY = "day"
ATTR_MEAL = "meal"
ATTR_TITLE = "title"
ATTR_NOTE = "note"
ATTR_WHOLE_WEEK = "whole_week"
ATTR_MEAL_ID = "meal_id"
ATTR_QUERY = "query"
ATTR_LIMIT = "limit"

CARDS_URL = "/mealie_go/mealie-go-cards.js"
