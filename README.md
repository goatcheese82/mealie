# Mealie (Go + Svelte)

A self-hosted recipe manager, meal planner and shopping list. This is a hard fork of [Mealie](https://github.com/mealie-recipes/mealie) 3.33.0, rewritten with a Go server on PostgreSQL and a SvelteKit UI. One binary serves the API and the UI.

## Features

- **Recipes:** write them by hand, or import them from a web page, pasted HTML or JSON, many addresses at once, a recipe file, a photo, a document or a video. With a language model you can also import pages that have no recipe data.
- **Imports from other apps:** Mealie, Paprika, Tandoor, Nextcloud Cookbook, Chowdown, Copy Me That, Plan to Eat, Recipe Keeper, My Recipe Box and Cook'n.
- **Ingredient reader:** a trained model reads quantity, unit, food and note from a line. It is a Go port of the model that Mealie uses, and it gives the same results.
- **Meal planner:** with rules for random recipes and a calendar feed.
- **Shopping lists:** items merge, and recipes add their ingredients.
- **Cookbooks, tags, categories, tools, favorites, ratings, comments and a timeline.**
- **Sharing:** share links and public pages for a group.
- **Integrations:** webhooks, recipe actions and notifiers (Shoutrrr).
- **Home Assistant:** an integration with calendars, sensors and dashboard cards for the meal plan and the recipes of the day.
- **Sign-in:** passwords, API tokens, LDAP, OpenID Connect and a reverse proxy.
- **Admin:** people, groups and households, backups and restore, and maintenance.

## Repository

| Path                 | Contents                                                    |
| -------------------- | ----------------------------------------------------------- |
| `server/`            | The Go server: API, database, imports, jobs. See its README |
| `web/`               | The SvelteKit UI. The Go binary embeds its build            |
| `custom_components/` | The Home Assistant integration `mealie_go`                  |
| `home-assistant/`    | The guide and the tests of the Home Assistant integration   |
| `docker-compose.yml` | The Dockhand stack                                          |
| `.woodpecker.yml`    | Checks on every push, and the image build on a `vX.Y.Z` tag |
| `mealie-context.md`  | How to deploy, and how to move from Mealie to this server   |

## Develop

You need Go 1.27, Node 22, Docker and the libvips command-line tools.

```sh
cd server
make db-up       # PostgreSQL 18 on localhost:5432
make run         # the server on :9000
```

In a second terminal:

```sh
cd web
npm install
npm run dev      # the UI with hot reload; /api goes to the Go server
```

`server/README.md` tells about the configuration, the API, the tests and the build. `web/README.md` tells about the UI.

## Move from Mealie

Make a backup in Mealie 3.33, then copy it into an empty database with `mealie-import`. `mealie-context.md` has the steps.

The API is new and is not compatible with the Mealie API. Apps that use the Mealie API, such as the mobile apps, the browser extensions and the Mealie integration of Home Assistant, do not work with this server.

## Home Assistant

This repository has its own Home Assistant integration, Mealie (Go). It shows the meal plan as calendars and sensors, and it has two dashboard cards: the recipe of the day, and the plan of the next days. Add this repository to the Marketplace of Home Assistant with **Add from link**. [`home-assistant/README.md`](home-assistant/README.md) has the steps, the entities, the cards and the actions.

## License

AGPL-3.0, the same as Mealie. See `LICENSE`. This project starts from the work of the Mealie authors and contributors. The ingredient reader is a port of [ingredient-parser-nlp](https://github.com/strangetom/ingredient-parser) (MIT); `server/internal/ingredient/nlp/NOTICE.md` has the details.
