# Mealie (Go) for Home Assistant

A Home Assistant integration for this server. It shows the meal plan of a household, and the recipes of the day with their pictures, ingredients and steps. You can also change the plan from a dashboard. The shopping lists are to-do lists in Home Assistant, and a shopping list can have a link with a list of another app, such as Microsoft To Do.

The integration of Home Assistant with the name "Mealie" is for the original Mealie, and does not work with this server. This one has the domain `mealie_go`, so the two can be in one Home Assistant.

The code is in [`custom_components/mealie_go`](../custom_components/mealie_go). The server needs no setting for it: the integration uses the API with an API token.

## What you get

- **Two dashboard cards.** "Recipe of the day" shows the recipe of a meal of today. "Meal plan" shows the next days with their pictures. A tap on a meal shows its recipe, and **Edit** lets you add, change, move and remove meals.
- **Calendars.** One calendar with the whole plan, and one calendar for each meal.
- **Sensors.** One sensor for each meal of today, with the recipe in its attributes, and one sensor with the plan of the next 7 days.
- **Pictures.** One image entity for each meal of today.
- **Shopping lists.** One to-do list for each shopping list, for dashboards, voice and automations.
- **Links.** A shopping list and a to-do list of another integration stay the same.
- **Actions.** Get the plan, get a recipe, find recipes, and add, change or remove a meal.

Home Assistant asks the server for the plan each 5 minutes, and at midnight. It asks for the shopping lists each 30 seconds. "Today" is the day in the time zone of Home Assistant.

## Install

You need Home Assistant 2026.10 or later.

Home Assistant 2026.11 and later have the [Marketplace](https://www.home-assistant.io/integrations/marketplace/), which replaced HACS:

1. Open **Settings > Marketplace**. The first time, Home Assistant shows a warning that you must accept.
2. Select **Add from link** in the upper-right corner.
3. Under **GitHub link**, give `https://github.com/goatcheese82/mealie` and select **Add**. Home Assistant asks you to connect a GitHub account, if you did not do that before. If it asks for a type, choose **Integration**.
4. Open **Mealie (Go)** in the Marketplace and install it.
5. Restart Home Assistant. A repair reminds you.

The Marketplace looks for a new version each 48 hours. A new version shows in **Settings > Updates**. Restart Home Assistant after an update.

This repository has no published release, so the Marketplace installs the newest commit of the branch `mealie-next`. When the repository gets a published release, the Marketplace installs the newest release.

Home Assistant 2026.10 does not have the Marketplace. Use [HACS](https://hacs.xyz) there: open the menu with the three dots, choose **Custom repositories**, add the same address with the type **Integration**, download **Mealie (Go)**, and restart Home Assistant.

Without the two: copy the folder `custom_components/mealie_go` into the folder `custom_components` of your Home Assistant configuration, and restart Home Assistant.

The file `hacs.json` at the root of this repository is for the Marketplace and for HACS. The Marketplace reads the file with that name too.

## Connect

1. In Mealie, open your profile and choose **API tokens**. Make a token with a name such as "Home Assistant". Mealie shows the token one time.
2. In Home Assistant, open **Settings > Devices & services > Add integration** and choose **Mealie (Go)**.
3. Give the address of Mealie and the token. Use an address that Home Assistant can reach, such as `http://192.168.1.20:9090`.

The meal plan is the one of the household of the user of the token. To see the plan of a second household, add the integration again with a token of a user of that household.

The links to recipes start with the address that you give here. Give the address that your browser uses too, when there is one that works for the two.

When the server refuses the token later, Home Assistant asks for a new one. **Reconfigure** on the integration changes the address.

## Cards

The integration loads its cards by itself. No dashboard resource is necessary. Find them in the card picker as **Mealie: recipe of the day** and **Mealie: meal plan**. The two cards have a visual editor.

### Recipe of the day

```yaml
type: custom:mealie-go-recipe-card
entity: sensor.mealie_family_dinner_today
```

| Option              | Use                                                     |
| ------------------- | ------------------------------------------------------- |
| `entity`            | The sensor of a meal, such as "Dinner today". Necessary |
| `title`             | A title above the card                                  |
| `hide_image`        | `true` leaves out the picture                           |
| `hide_description`  | `true` leaves out the description                       |
| `hide_ingredients`  | `true` leaves out the ingredients                       |
| `hide_instructions` | `true` leaves out the steps                             |
| `hide_notes`        | `true` leaves out the notes of the recipe               |

The card shows each entry of that meal. The first recipe is open, and a tap opens the next ones. The quantities follow the number of batches of the entry. A tap on an ingredient ticks it off until the page loads again.

To show the side dish below the dinner, enable the sensor "Side today" and add a second card for it.

### Meal plan

```yaml
type: custom:mealie-go-meal-plan-card
entity: sensor.mealie_family_meals_today
days: 7
meals:
  - dinner
```

| Option            | Use                                              |
| ----------------- | ------------------------------------------------ |
| `entity`          | The sensor "Meals today". Necessary              |
| `title`           | A title above the card                           |
| `days`            | How many days, from today. 1 to 7. 7 when absent |
| `meals`           | Only these meals. All meals when absent          |
| `hide_images`     | `true` leaves out the pictures                   |
| `hide_empty_days` | `true` leaves out the days without a plan        |
| `read_only`       | `true` leaves out the button **Edit**            |

A tap on a meal opens it: the card shows the note, the times and the description of the recipe, and the link **Open in Mealie** opens the page of the recipe.

**Edit** at the top of the card starts the editing. Then:

- **Add** below a day opens a form for a new meal on that day. Type in the field **Recipe** to search the recipes of Mealie, and choose one. A meal can also have only a title, such as "Leftovers". **Pick for me** lets Mealie choose a recipe that fits the rules of the household.
- The pencil beside a meal opens the same form for that meal. Change the day to move the meal. **Remove** takes the meal off the plan, after a question.
- **Done** stops the editing.

The card shows the days without a plan while you edit, also with `hide_empty_days`. The changes go to Mealie immediately, and the card, the sensors and the calendars show them at once.

A person who can see the dashboard can change the plan. Set `read_only` on a card for a screen where that is not wanted, such as a tablet for guests.

To change a recipe itself, use **Open in Mealie**.

The cards read the pictures through Home Assistant, so a tablet on the wall needs no sign-in to Mealie.

## Shopping lists

Each shopping list of the household is a to-do list in Home Assistant, with the name of the list. A new list in Mealie shows here after 30 seconds, and a list that you delete in Mealie goes away.

You can add, change, check and remove items on the page **To-do lists**, with a to-do card, with the actions of `todo`, and by voice when you expose the list to your assistant.

Mealie reads a new item as it does in its own app: "2 cups milk" becomes a quantity, a unit and a food, so the item goes below the right label and adds to the milk that the list has. When Mealie would lose a word, as in "2 dozen eggs", the item stays the text that you gave.

### Link a shopping list to Microsoft To Do

A link keeps a shopping list and a to-do list of another integration the same. The recipes of the week go to the list on your phone, and what you tick off in the store is checked in Mealie.

Mealie can also link a shopping list to Microsoft To Do by itself, on its page **Household > Microsoft To Do**. That link needs no Home Assistant, and it does not wait for the next look of Home Assistant. Use one of the two for a list: with both, each change is written two times.

The other list can be of any integration that lets Home Assistant add, change and remove items. For Microsoft To Do, use the integration [MS365 To Do](https://github.com/RogerSelwyn/MS365-ToDo) and turn on **Enable update services** in its setup.

1. Open **Settings > Devices & services > Mealie (Go)**.
2. Select **Link a shopping list**.
3. Choose the shopping list and the other list.

The first look puts the items of each list on the other one too. The same item on the two lists stays one item. After that:

| You do this                              | This happens                                                      |
| ---------------------------------------- | ----------------------------------------------------------------- |
| Add an item on one side                  | The other side gets it                                            |
| Add an item that the list has already    | Mealie adds the amounts, and the other list has the item one time |
| Change the text or the amount            | The other side gets the new text                                  |
| Check an item on one side                | The other side ticks it off, and the other way for an open item   |
| Remove an item in Mealie                 | The other list loses it, when it is not ticked off                |
| Remove or move an item in the other list | Mealie checks the item. A link never deletes an item in Mealie    |

- **Time.** A change in Mealie needs up to 30 seconds. Microsoft To Do is read each 30 seconds too. Its integration hides an item that is ticked off, so the link waits for a second look before it checks the item in Mealie. That takes 1 to 2 minutes.
- **Two changes of the same text.** When the text changes on the two sides at the same time, the one of Mealie stays.
- **No answer.** When one of the two does not answer, the link waits and changes nothing.
- **End a link.** Delete it on the page of the integration. The two lists keep their items.
- **A list that is gone.** A repair tells you, and the link does nothing. The items of the other list stay.

A shopping list can have one link, and so can the other list.

## Entities

The names below are for a household with the name "Family".

| Entity                                        | State                                          |
| --------------------------------------------- | ---------------------------------------------- |
| `calendar.mealie_family_meal_plan`            | The whole plan. An event is "Dinner: Tacos"    |
| `calendar.mealie_family_dinner` and so on     | One meal. Off at the start                     |
| `sensor.mealie_family_meals_today`            | The number of entries for today                |
| `sensor.mealie_family_dinner_today` and so on | The names of the entries, or `unknown`         |
| `image.mealie_family_dinner_today` and so on  | The picture of the first recipe with a picture |
| `todo.mealie_family_groceries` and so on      | The number of open items of the shopping list  |

Breakfast, lunch and dinner are on at the start. The entities of side, snack, drink and dessert are off: enable them on the page of the device.

An entry for a whole week is an event of 7 days in the calendars. The sensors and the pictures of a meal have it on each of its days.

### Times of the meals

A meal is an event for the whole day. **Configure** on the integration gives each meal a time, and the length of an event. With a time for dinner, an automation with a calendar trigger can start 30 minutes before dinner.

### Attributes of a meal sensor

| Attribute                                                         | Content                                                               |
| ----------------------------------------------------------------- | --------------------------------------------------------------------- |
| `recipe`                                                          | The name of the first recipe                                          |
| `recipe_url`                                                      | The address of its page in Mealie                                     |
| `description`, `prep_time`, `cook_time`, `total_time`, `servings` | From the first recipe                                                 |
| `ingredients`                                                     | The ingredient lines as texts, for the batches of the entry           |
| `instructions`                                                    | The steps as texts                                                    |
| `note`                                                            | The note of the entry                                                 |
| `image`                                                           | The address of the picture on Home Assistant. It needs a sign-in      |
| `entries`                                                         | Each entry of the meal, with its recipe, ingredients, steps and notes |

The sensor "Meals today" has `entries` (today), `days` (the next 7 days with their entries) and `week_entries`. The recorder does not keep the long attributes.

A Markdown card can use them:

```yaml
type: markdown
content: >-
  {% set dinner = 'sensor.mealie_family_dinner_today' %}
  ## {{ states(dinner) }}

  {% for line in state_attr(dinner, 'ingredients') or [] %}

  - {{ line }}

  {% endfor %}
```

## Actions

Each action takes `config_entry_id`. It is necessary only with more than one household.

| Action                      | What it does                                                                                                                                 |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `mealie_go.get_meal_plan`   | Answers with the entries from `start_date` to `end_date`. Without dates: today and the next 6 days                                           |
| `mealie_go.get_recipe`      | Answers with a recipe. `recipe` is an id or a slug. `scale` changes the quantities                                                           |
| `mealie_go.add_meal`        | Adds `recipe`, `title`, or the two, to a `day` and a `meal`. Also `note`, `scale` and `whole_week`                                           |
| `mealie_go.add_random_meal` | Lets Mealie pick a recipe that fits the rules of the household                                                                               |
| `mealie_go.update_meal`     | Changes the entry `meal_id`. The fields are those of `add_meal`, and an absent field keeps its value. An empty `recipe` takes the recipe off |
| `mealie_go.remove_meal`     | Removes the entry `meal_id` from the plan                                                                                                    |
| `mealie_go.find_recipes`    | Answers with the recipes that match `query`, at most `limit` (10 when absent, 50 at most)                                                    |

`meal_id` is the `id` of an entry. The answer of `get_meal_plan` has it, and so has each entry in the attribute `entries` of a sensor.

An automation that tells the phone what dinner is:

```yaml
triggers:
  - trigger: time
    at: "16:00:00"
conditions:
  - condition: template
    value_template: "{{ has_value('sensor.mealie_family_dinner_today') }}"
actions:
  - action: notify.mobile_app_phone
    data:
      title: Dinner tonight
      message: "{{ states('sensor.mealie_family_dinner_today') }}"
```

## Develop

The tests use `pytest-homeassistant-custom-component` and a mock of the API. They need Python 3.14.

```sh
pip install -r home-assistant/requirements-test.txt ruff
cd home-assistant
pytest
ruff --config ruff.toml check ../custom_components .
ruff --config ruff.toml format --check ../custom_components .
```

| Path                                         | Contents                                                                |
| -------------------------------------------- | ----------------------------------------------------------------------- |
| `custom_components/mealie_go/api.py`         | The client of the API                                                   |
| `custom_components/mealie_go/models.py`      | Entries, recipes and shopping lists, and the text of an ingredient line |
| `custom_components/mealie_go/coordinator.py` | Reads the plan, the recipes of today and the shopping lists             |
| `custom_components/mealie_go/todo.py`        | The shopping lists as to-do lists                                       |
| `custom_components/mealie_go/link.py`        | The link between a shopping list and another list                       |
| `custom_components/mealie_go/services.py`    | The actions                                                             |
| `custom_components/mealie_go/frontend/`      | The two cards, in one file without a build step                         |
| `custom_components/mealie_go/http.py`        | Gives the pictures of recipes to the cards                              |
| `home-assistant/tests/`                      | The tests                                                               |

`models.py` writes an ingredient line with the rules of `web/src/lib/recipes/ingredient-text.ts`, and a shopping item with the rules of `web/src/lib/shopping/items.ts`. The server has the rules of the shopping item too, in `server/internal/shopping/text.go` and `server/internal/mstodo/text.go`. Change them together.

The integration uses these operations of the API: `GET /api/v1/health`, `GET /api/v1/me`, `GET /api/v1/households/self`, `GET` and `POST /api/v1/meal-plan/entries`, `GET`, `PUT` and `DELETE /api/v1/meal-plan/entries/{id}`, `POST /api/v1/meal-plan/entries/random`, `GET /api/v1/recipes`, `GET /api/v1/recipes/{id}`, `GET /api/v1/recipes/slug/{slug}`, `GET /api/v1/recipes/{id}/images/{file}`, `GET /api/v1/shopping-lists`, `GET /api/v1/shopping-lists/{id}`, `POST /api/v1/shopping-lists/{id}/items`, `PUT` and `DELETE /api/v1/shopping-lists/{id}/items/{itemId}`, `PUT /api/v1/shopping-lists/{id}/checked` and `POST /api/v1/ingredients/parse`.
