# Mealie server (Go)

This folder holds the Go rewrite of the Mealie backend. It serves the API under `/api` and the Svelte UI from `../web` for every other path, from one binary.

## Requirements

- Go 1.27
- Docker, for PostgreSQL and the database tests
- Node 22 and npm, to build the UI
- The libvips command-line tools (`vipsthumbnail`, `vipsheader`), for recipe images. Debian and Ubuntu: `libvips-tools`. Alpine: `vips-tools`, and `vips-heif` for HEIC and AVIF. Arch: `libvips`. Without them the server starts with a warning and an image upload gives 503

## Develop

```sh
make db-up      # start PostgreSQL 18 on localhost:5432 (compose.dev.yaml)
make run        # start the server on :9000
```

In a second terminal, start the UI with hot reload. Vite sends `/api` requests to the Go server.

```sh
cd ../web
npm install
npm run dev
```

## Configuration

| Variable                                | Default                                                            | Use                                                                                                                                                       |
| --------------------------------------- | ------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PORT`                                  | `9000`                                                             | Port the HTTP server listens on                                                                                                                           |
| `BASE_URL`                              | `http://localhost:9000`                                            | Public URL of the instance                                                                                                                                |
| `DATABASE_URL`                          | `postgresql://mealie:mealie@localhost:5432/mealie?sslmode=disable` | PostgreSQL connection string                                                                                                                              |
| `DATA_DIR`                              | `./data` (`/mnt/data` in the image)                                | Folder for images, assets and backups                                                                                                                     |
| `LOG_LEVEL`                             | `info`                                                             | `debug`, `info`, `warn` or `error`                                                                                                                        |
| `LOG_FORMAT`                            | `text`                                                             | `text` or `json`                                                                                                                                          |
| `TZ`                                    | `UTC`                                                              | Time zone of the people, such as `America/New_York`. A day of the meal plan ends at midnight in this zone, and the times of day of the webhooks are in it |
| `ALLOW_SIGNUP`                          | `false`                                                            | Let people sign up without an invite. Each one gets a new group                                                                                           |
| `SESSION_DAYS`                          | `30`                                                               | Days a browser session lasts after its last use                                                                                                           |
| `MAX_LOGIN_ATTEMPTS`                    | `5`                                                                | Failed logins that lock an account                                                                                                                        |
| `LOCKOUT_HOURS`                         | `24`                                                               | Hours an account stays locked                                                                                                                             |
| `SMTP_HOST`                             | empty                                                              | SMTP server. Empty turns email off                                                                                                                        |
| `SMTP_PORT`                             | `587`                                                              | SMTP port                                                                                                                                                 |
| `SMTP_USER`, `SMTP_PASSWORD`            | empty                                                              | SMTP login                                                                                                                                                |
| `SMTP_FROM`                             | `mealie@localhost`                                                 | Sender address                                                                                                                                            |
| `SMTP_SECURITY`                         | `starttls`                                                         | `starttls`, `tls` or `none`                                                                                                                               |
| `HTTP_ALLOW_HOSTS`                      | empty                                                              | Private hosts that a recipe import can read, and that a webhook, a recipe action or a notifier can send to. See below                                     |
| `HTTP_DENY_HOSTS`                       | empty                                                              | Hosts that the server must never read or send to                                                                                                          |
| `NOTIFIER_SERVICES`                     | empty                                                              | Shoutrrr services that notifiers can use, with commas, such as `ntfy,discord`. Empty allows all                                                           |
| `MSTODO_CLIENT_ID`                      | empty                                                              | The client id of an app registration of Microsoft. Empty turns the link with Microsoft To Do off. See “Microsoft To Do”                                   |
| `MSTODO_CLIENT_SECRET`                  | empty                                                              | The client secret of that app registration. Dockhand's env editor only                                                                                    |
| `MSTODO_TENANT`                         | `common`                                                           | The tenant of the sign-in: `common` for personal and work accounts, `consumers` for personal ones only, or the id of a directory                          |
| `AI_MODEL`                              | empty                                                              | Model that makes a recipe from text. Empty turns the AI imports off. See “Import with an AI model”                                                        |
| `AI_BASE_URL`                           | `https://api.openai.com/v1`                                        | Address of an API that works as the OpenAI chat completions API does                                                                                      |
| `AI_API_KEY`                            | empty                                                              | Key for that API. A secret                                                                                                                                |
| `AI_IMAGE_MODEL`                        | empty                                                              | Model that reads photos. Empty turns the import of photos off                                                                                             |
| `AI_AUDIO_MODEL`                        | empty                                                              | Model that writes down speech, for a video without subtitles                                                                                              |
| `AI_IMAGE_BASE_URL`, `AI_IMAGE_API_KEY` | as the text model                                                  | Use them when the image model is at another provider                                                                                                      |
| `AI_AUDIO_BASE_URL`, `AI_AUDIO_API_KEY` | as the text model                                                  | Use them when the audio model is at another provider                                                                                                      |
| `AI_TIMEOUT_SECONDS`                    | `300`                                                              | Longest time for one request to a model                                                                                                                   |
| `YTDLP_COOKIES_FILE`                    | empty                                                              | Cookie file for `yt-dlp`, for video sites that want a sign-in                                                                                             |

## Auth

- Browsers sign in with `POST /api/v1/auth/login`, which sets an HttpOnly `mealie_session` cookie. The server stores only a SHA-256 hash of each session and API token.
- Scripts send `Authorization: Bearer <token>` with a token from `POST /api/v1/me/tokens`.
- Cross-site POST, PUT and DELETE requests get 403 (`http.CrossOriginProtection`), so the cookie cannot be used for CSRF.
- Every user belongs to one household in one group. Queries take the group and household from the signed-in user, never from the request. A composite foreign key keeps a user's household inside their group.

### LDAP, OpenID Connect and a reverse proxy

Besides passwords, the server can sign people in with an LDAP directory, an OpenID Connect provider (Authentik, Authelia, Keycloak, Google and others) or a reverse proxy that signs them in first. The settings are env vars in Dockhand; the secrets among them (`LDAP_QUERY_PASSWORD`, `OIDC_CLIENT_SECRET`, `REVERSE_PROXY_AUTH_SECRET`) never go in the repo. The admin page Server lists the methods that are on.

A person without an account gets one on the first sign-in, in the household of `DEFAULT_GROUP` and `DEFAULT_HOUSEHOLD` (empty: the oldest group and its oldest household), with no permissions, or with all of them when the other system makes them an admin. An existing account is found by its username or email, so a person with a password account can also sign in through the other system.

| Variable                                   | Default                         | Use                                                                                                    |
| ------------------------------------------ | ------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `DEFAULT_GROUP`, `DEFAULT_HOUSEHOLD`       | empty                           | The household of new people from LDAP, OpenID Connect or the proxy                                     |
| `LDAP_AUTH_ENABLED`                        | `false`                         | Check passwords with an LDAP directory                                                                 |
| `LDAP_SERVER_URL`                          | empty                           | `ldap://host:389` or `ldaps://host:636`                                                                |
| `LDAP_ENABLE_STARTTLS`                     | `false`                         | Upgrade an `ldap://` connection to TLS                                                                 |
| `LDAP_TLS_CACERTFILE`, `LDAP_TLS_INSECURE` | empty, `false`                  | A PEM file of a private CA; or no check of the certificate at all                                      |
| `LDAP_BASE_DN`                             | empty                           | Where the people are, such as `ou=people,dc=example,dc=org`                                            |
| `LDAP_QUERY_BIND`, `LDAP_QUERY_PASSWORD`   | empty                           | The account that searches. Empty: an anonymous search                                                  |
| `LDAP_USER_FILTER`                         | empty                           | Who may sign in, such as `(memberOf=cn=mealie,ou=groups,dc=example,dc=org)`                            |
| `LDAP_ADMIN_FILTER`                        | empty                           | Who is an admin. Empty leaves it to the admin pages                                                    |
| `LDAP_ID_ATTRIBUTE`, `LDAP_MAIL_ATTRIBUTE` | `uid`, `mail`                   | The username and the email                                                                             |
| `LDAP_NAME_ATTRIBUTE`                      | `name`                          | The full name. OpenLDAP has `cn`                                                                       |
| `OIDC_AUTH_ENABLED`                        | `false`                         | Sign in with an OpenID Connect provider                                                                |
| `OIDC_CONFIGURATION_URL`                   | empty                           | The issuer, with or without `/.well-known/openid-configuration`                                        |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`     | empty                           | The client at the provider. The redirect URI there is `BASE_URL/api/v1/auth/oidc/callback`             |
| `OIDC_PROVIDER_NAME`                       | `OAuth`                         | The name on the button                                                                                 |
| `OIDC_SIGNUP_ENABLED`                      | `true`                          | Make accounts for new people                                                                           |
| `OIDC_REQUIRES_EMAIL_VERIFICATION`         | `true`                          | Refuse an email that the provider did not verify, so nobody takes over an account with a made-up email |
| `OIDC_USER_GROUP`, `OIDC_ADMIN_GROUP`      | empty                           | The groups of the provider who may sign in and who are admins                                          |
| `OIDC_USER_CLAIM`, `OIDC_NAME_CLAIM`       | `email`, `name`                 | The claim that finds the account, and the full name                                                    |
| `OIDC_GROUPS_CLAIM`                        | `groups`                        | The claim with the groups                                                                              |
| `OIDC_SCOPES_OVERRIDE`                     | `openid profile email [groups]` | Other scopes, separated by spaces                                                                      |
| `OIDC_AUTO_REDIRECT`                       | `false`                         | Send the sign-in page to the provider at once. `/login?direct=1` still shows the password form         |
| `OIDC_TLS_CACERTFILE`                      | empty                           | A PEM file of a private CA                                                                             |
| `REVERSE_PROXY_AUTH_ENABLED`               | `false`                         | Trust a proxy that names the person in a header                                                        |
| `REVERSE_PROXY_AUTH_HEADER`                | `X-Forwarded-User`              | The header with the username or email                                                                  |
| `REVERSE_PROXY_AUTH_SECRET`                | empty                           | Required, 16 characters or more. The proxy sends it with every request                                 |
| `REVERSE_PROXY_AUTH_SECRET_HEADER`         | `X-Mealie-Reverse-Proxy-Secret` | The header of the secret                                                                               |
| `REVERSE_PROXY_AUTH_SIGNUP_ENABLED`        | `false`                         | Make accounts for new people                                                                           |

- **LDAP**: the sign-in form stays the same. The directory checks the password of a person without an account and of an account that came from LDAP; a password account keeps its password. Wrong passwords count toward the lock as for passwords. An empty password is refused, because an LDAP server takes it as an anonymous bind. The login is matched with the id attribute or the mail attribute.
- **OpenID Connect**: the sign-in page gets a button. The server uses the code flow with PKCE, a nonce and a state that the browser keeps in a cookie and the database keeps for 10 minutes. A failed sign-in comes back to `/login?error=` with a reason that the page explains. Signing out of the app does not sign out of the provider.
- **Reverse proxy**: the proxy must set the header itself, removing one that the browser sent, and add the secret. Without the right secret, the server ignores the header and logs a warning, so a request that goes around the proxy names nobody. A bearer token or a session cookie still works beside the proxy. A request through the proxy has no session, so signing out of the app does nothing; sign out at the proxy.

The code is in `internal/auth` (`ldap.go`, `oidc.go`, `proxy.go`, `external.go`) and `internal/api/oidc.go`.

### Pictures of users

A user can have one picture. The web UI shows it in the top bar, and the first letter of the name where a user has none.

- `PUT /api/v1/me/image` takes a multipart form with one `file`, 20 MB at most, in the formats of a recipe image. The server keeps one square WebP copy of 256 pixels, cut from the middle of the image, without metadata. The answer is the user.
- `DELETE /api/v1/me/image` removes the picture.
- A user gives the address in `image`, and has no `image` without a picture. The address is `GET /api/v1/users/{id}/image.webp?v=<version>`, and the version changes with each upload. With the current version in the address, the answer can be cached for a year. Without it, the browser asks again each time.
- Every signed-in member of the group of the user can read the picture, and nobody else. A user can change only their own picture.
- The picture is a row of the table `user_images`, not a file in `DATA_DIR`. So a backup has it, and it goes away with the user.
- `mealie-import` does not copy the pictures of the users of Mealie 3.

The conversion is the one of the recipe images, with the same limits. The code is in `internal/avatar`, `internal/media/avatar.go` and `internal/api/user_images.go`.

## Lists

Every list endpoint takes `q` (search), `limit` (1 to 200, default 50) and `cursor`, and returns `{"items": [...], "nextCursor": "..."}`. Send `nextCursor` back as `cursor` for the next page. The last page has no `nextCursor`. Search ignores case and accents; exact matches come first, then names that start with the text, then other matches.

## Substitutions and merges

A food has a list of substitutions that hold in every recipe. An ingredient line has its own list that holds in its recipe only. Each substitution names another food, a note or both. A recipe gives both lists: `ingredients[].substitutions` for the line and `ingredients[].food.substitutions` for the food. Change the food's list with `PUT /api/v1/foods/{id}`.

`POST /api/v1/foods/{id}/merge` and `POST /api/v1/units/{id}/merge` take `{"intoId": "..."}`. A merge moves every use of the item in the path to the item in the body: recipe lines, and for foods also on-hand marks and substitutions. The names of the merged item become aliases of the item that stays, so that search and the ingredient parser still find them. Then the merged item is deleted. A merge cannot be undone.

Tags, categories and tools give `recipeCount`, the number of recipes in the group that use them.

## Recipes

Every member of a group can read all of the group's recipes. The owner and admins can always edit and delete a recipe. Other members can edit a recipe that is not locked, unless they are in another household and the recipe's household has "Only members of this household can edit our recipes" on (the default).

`PUT /api/v1/recipes/{id}` replaces the whole recipe: a list that the body leaves out is empty on the saved recipe. Ingredients and steps keep their ids when the body sends them. A step names its ingredients by id. For a new ingredient, send any new UUID as its id and use the same UUID in the step: the server keeps the link and gives the ingredient its own id.

The times are free text ("1 hour 30 minutes", "overnight"). The server also stores each time in seconds when it can read the text, or when the body sends the seconds.

`GET /api/v1/recipes` also takes:

- `q`: every word must be in the name, the description or an ingredient (its note, its original text or its food).
- `sort`: `relevance`, `name`, `createdAt`, `updatedAt`, `rating`, `lastMade` or `random`, with `order` `asc` or `desc`. A `seed` makes a random order repeatable. For `rating`, a recipe without a rating counts as 0. For `lastMade`, a recipe that your household never made comes before all others.
- `filter`: an expression in the filter language below.
- `cookbook`: the id or the slug of a cookbook. Only the recipes of the cookbook are in the list. With `filter` too, a recipe must pass the two.

### Images and files

A recipe can have one image and up to 50 attached files. Both are files below `DATA_DIR/recipes/<recipe id>/`. They are deleted with the recipe.

- `PUT /api/v1/recipes/{id}/image` takes a multipart form with one `file`, 20 MB at most. The server accepts JPEG, PNG, GIF, WebP, TIFF, HEIC, HEIF and AVIF, and it looks at the first bytes of the file, not at its name. It stores three WebP copies: `original` (2048 pixels on the long side at most), `medium` (1024) and `small` (640). A smaller image is not made larger. The copies have no metadata, so the place and the camera of a photo are not kept.
- `DELETE /api/v1/recipes/{id}/image` removes the image.
- A recipe gives the three addresses in `image`, or `null` when it has no image. Each address ends in `?v=<version>`, and the version changes with each upload. With the current version in the address, the answer can be cached for a year. Without it, the browser asks again each time.
- `POST /api/v1/recipes/{id}/assets` takes a multipart form with one `file`, 50 MB at most, and an optional `name`. `DELETE /api/v1/recipes/{id}/assets/{assetId}` removes the file.
- `GET /api/v1/recipes/{id}/assets/{assetId}` sends the file as a download. Only bitmap images open in the browser. HTML and SVG files are always sent as `application/octet-stream`, so a file cannot run a script on the Mealie address.

Images and files need the same sign-in as the recipe: a member of the group can read them, and nobody else. The edit rules of the recipe apply to uploads and deletes.

The conversion runs `vipsthumbnail` as a separate process with `VIPS_BLOCK_UNTRUSTED=1`, two at a time, with a limit of one minute each. An image with more than 268 million pixels is refused before the conversion.

### Recipe finder

`GET /api/v1/recipes/suggestions` finds the recipes that fit the foods and the tools that you have. It gives each recipe with the foods that are missing, the foods that a substitute covers, and the tools that are missing.

- `foodIds`: the foods that you have. Repeat the parameter for each food. With `includeFoodsOnHand` (the default), the foods that your household has on hand count too.
- A recipe is in the answer when it uses one or more of the foods in `foodIds`, itself or as a substitute, and needs at most `maxMissingFoods` (default 5) foods that you do not have. A request without `foodIds` and without `toolIds` uses the foods on hand as `foodIds`.
- With `includeSubstitutions` (the default), a food that you do not have is not missing when you have one of its substitutes. A substitution on the ingredient line of the recipe comes before a substitution of the food.
- `toolIds`: the tools that you have. A recipe can then need at most `maxMissingTools` (default 5) other tools. With `includeToolsOnHand` (the default), the tools of your household count too. A request without `toolIds` does not look at tools.
- `filter` takes the filter language below, and `limit` is 20 by default and 100 at most. The answer has no pages.

The order is: fewest missing tools, fewest missing foods, most foods of `foodIds` used, most foods used through a substitute, name. An ingredient line without a food is not counted, so a recipe that has only text lines is never found through foods.

### Change many recipes at once

On the recipe list, "Select recipes" puts a box on each card. The bar at the bottom adds tags or categories to the selected recipes, changes their settings, exports them or deletes them. The selection stays while the filters change.

| Endpoint                           | What it does                                                                  |
| ---------------------------------- | ----------------------------------------------------------------------------- |
| `POST /api/v1/recipes/bulk/update` | Adds `tagIds` and `categoryIds`, and sets each setting that `settings` names  |
| `POST /api/v1/recipes/bulk/delete` | Deletes the recipes                                                           |
| `GET /api/v1/recipes/bulk/export`  | A zip with the recipe file `{slug}.zip` of each recipe in `ids` (100 at most) |

- A change names up to 500 recipes in `recipeIds`. It is all or nothing: when you cannot change one of them, nothing changes and the 403 names those recipes. The rules are the same as for one recipe: edit for update, owner or admin for delete, and owner or admin to lock or unlock.
- The recipes keep the tags and categories that they have. A setting that the body does not name stays as it is.
- Each changed or deleted recipe goes to the notifiers, the same as a change of one recipe.

### Import from the web

Two operations make a recipe from a page of a recipe site. Both answer 201 with the new recipe and a list of warnings.

- `POST /api/v1/recipes/import/url` takes `url`. The server gets the page and reads it.
- `POST /api/v1/recipes/import/html` takes `data`, the HTML of a page or the schema.org JSON of a recipe, and optionally `url`, the address that it came from. The server gets no page. Use it for a page that the server cannot get, such as a page behind a login. The body can be 10 MiB.

`importTags` and `importCategories` (both `false` by default) add the keywords of the page as tags and its categories as categories. Only a person who can organize recipes makes new tags and categories; for other people the import uses the ones that exist. Tools of the page are always added in the same way.

The page reader is [patonus-labs/recipe](https://github.com/patonus-labs/recipe) (MIT), a Go port of recipe-scrapers. It reads schema.org data (JSON-LD and microdata) and has rules for some hundreds of sites. `internal/scrape` changes its result into a recipe:

- Each ingredient line stays text. The name of a group of ingredients is the title of the first line of the group.
- The name of a section of steps is the title of its first step. A tip in the steps becomes a note.
- Times become seconds. A yield such as "4 servings" becomes servings; other yields become a quantity and a text.
- The image of the page is downloaded and stored as the image of the recipe.
- The source address of the recipe is the address that you gave.

Warnings: `no_recipe_data` means that the page had a title but no recipe, so the recipe has only a name, a description and an image. `image_failed` means that the recipe was made without its image.

Errors: 422 for an address that is not a web address, an address that the guard refuses, a page that is too large, and a page that has no recipe and no title. 502 when the site does not answer or answers with an error.

**Address guard.** `internal/safehttp` gets every page and image. It resolves the host name, refuses the request when one of the addresses is not public (loopback, private, link-local, carrier NAT, multicast, reserved and the same ranges in IPv6), and then connects to the address that it examined. It examines each redirect (5 at most) in the same way. It does not use a proxy. A request has a limit of 20 seconds, a page of 10 MiB and an image of 20 MiB.

- `HTTP_ALLOW_HOSTS` is a list, with commas, of host names, addresses and ranges (`recipes.lan,10.0.2.0/24`) that the guard lets through although they are not public.
- `HTTP_DENY_HOSTS` is a list of the same form that the guard always refuses. It wins over the allow list.

The server gets a page with Go's HTTP client. A site that examines the TLS handshake to keep programs out can refuse it. For such a site, save the page in the browser and use `import/html`.

### Import from several addresses

`POST /api/v1/recipes/import/batches` takes `urls`, a list of 1 to 200 lines, and the same `importTags` and `importCategories`. With `useAI` or `source: "videos"` a language model helps: see “Import with an AI model”. It answers 202 with a batch. The server then imports the addresses in the background, two at a time, with the rights of the person who started the batch. A line without a web address becomes an item that failed, so one bad line does not stop the others. The same address two times in a list is imported one time.

- `GET /api/v1/recipes/import/batches` lists the last 20 batches of your household.
- `GET /api/v1/recipes/import/batches/{id}` gives a batch with its items. Each item has a `status` (`pending`, `running`, `done`, `failed`), and then the recipe and the warnings, or an `error` code and, when the site answered with an error, its `httpStatus`.
- `DELETE /api/v1/recipes/import/batches/{id}` removes a batch. The addresses that wait are not imported. The recipes that it made stay.
- `GET /api/v1/recipes/import/batches/{id}/events` is a stream of server-sent events. A `progress` event has the batch as JSON. It comes when the stream opens and each time an item changes. A `gone` event tells that the batch was deleted. The stream ends when no item waits. A comment line every 20 seconds keeps a proxy from closing the stream.

Every person of the household sees the batches of the household. A household can have 1000 addresses that wait; more gets 409. A batch is deleted 30 days after its start.

The work is a job queue ([River](https://riverqueue.com), in the same database), so a restart of the server does not lose the addresses that wait. An address that was in work when the server stopped is imported again after the start, 3 times at most. An item that still waits 6 hours after the start of its batch shows as failed with `interrupted`.

### Import from other apps

`POST /api/v1/recipes/import/apps?app=<app>` takes the export file of another recipe app as the body of the request (`application/octet-stream`), with the query flags `importTags` and `importCategories`. It answers 202 with a batch that has an item of kind `app` for each recipe of the file, and the workers import them as they do the addresses of a batch. The batch has `source`, the app. `internal/appimport` reads the files; it does no network or database work.

| `app` | The file | What is special |
| --- | --- | --- |
| `chowdown` | zip of the site: `_recipes/*.md` and `images/` | The text after the front matter is the description. |
| `cookn` | zip of a cookbook (`.dsv` tables and pictures named by id), or a zip of those | Text in Windows-1252 is read as such. The category is "Cookbook - Chapter". |
| `copymethat` | zip with the HTML file and `images/` | The rating is kept. |
| `myrecipebox` | the CSV file | The picture comes from `originalPicture`. A video is the source, or a note. |
| `nextcloud` | zip with a folder for each recipe: `recipe.json` (schema.org) and `full.jpg` | The JSON is read like the data of a web page. |
| `paprika` | the `.paprikarecipes` file, or a zip of `.paprikarecipe` files | Paprika has categories and no tags: they become both. |
| `plantoeat` | the CSV file, or a zip with it | An ingredient line that starts with a comma is a heading. |
| `recipekeeper` | zip with `recipes.html` and `images/` | Courses become tags. |
| `tandoor` | zip of the zip file of each recipe | The ingredients of each step are joined into lines. |

The ingredients are lines of text, as from a web page; the ingredient parser reads them into quantities, units and foods. A rating in the file becomes the rating of the person who imports. A picture in the file is stored with the recipe; a picture that the file only links to is downloaded, with the same checks as the import of a page.

The server writes the upload to `DATA_DIR/imports` as it arrives and reads it in the request. Each recipe waits there as `recipe.json` and its picture until its item is done. Limits: a file of 4 GB (413) with 10,000 recipes; in a zip file, 100,000 entries of 100 MB each and 5 GB in all, nested zip files included (422). A file that is not an export of the app, or has no recipe, gets 422. A recipe that cannot be read is an item that failed with `bad_file`, and the others go on. The recipes of apps that wait have their own limit of 10,000 in a household, so a large file does not stop the import of pages.

Mealie also read the export of Mealie before version 1 ("Mealie alpha"). This server does not: see “Import from Mealie” for a Mealie 3 backup.

### Recipe files

A recipe goes out of Mealie as a file and comes back in from a file. Use it to give a recipe to a person on another server, or to keep a copy.

- `GET /api/v1/recipes/{id}/export/recipe.zip` gives an archive with `recipe.json`, the picture of the recipe as `image.webp`, and the attached files in `assets/`. `GET /api/v1/recipes/{id}/export/recipe.json` gives only the document. Every person who can see the recipe can export it.
- `POST /api/v1/recipes/import/file` takes a multipart form with one field, `file`. The file is an archive or a `recipe.json` alone. It answers 201 with the new recipe and a list of warnings. `POST /api/v1/recipes/import/html` also accepts the text of a `recipe.json` in `data`.

The document has `"format": "mealie-recipe"` and `"version": 1`. It has no ids of the server that made it. It names units, foods, tags, categories, tools and linked recipes, so a different group can read it. `internal/recipezip` has the format.

The import connects each name to the unit, food, tag, category or tool of the group that has that name, with the same rules as the ingredient parser. For a name that the group does not have:

- A person who can organize recipes gets a new unit, food, tag, category or tool.
- For other people, an ingredient line with an unknown unit or food is saved as text, and the answer has the warning `ingredients_as_text`. An unknown tag, category or tool is left out.

A line that links to another recipe keeps the link only when the group has a recipe with the same slug and the same name. If not, the line is saved as text. A substitute food that is not known goes into the note of the substitution.

The import also reads the zip file that Mealie 3 gives for one recipe (`<slug>.json` and the picture). Ratings, comments and the timeline of a Mealie 3 recipe are not in that file.

Warnings: `image_failed` and `asset_failed` mean that the recipe was made without its picture or without one or more of its attached files.

Errors: 413 for an archive over 256 MiB, a document over 4 MiB, a picture over 20 MiB, an attached file over 50 MiB, or more than 200 entries. 422 for a file that is not a recipe file, and for a document with a `version` that this server does not know.

`internal/zipsafe` opens every zip file that comes from a person. It examines the number of entries before it reads them, and it stops an entry that gives more data than its limit.

### Import with an AI model

A language model can make a recipe from a source that has no recipe data: photos of a cookbook page, a document, a video, or a web page with only prose. This is off until `AI_MODEL` is set. The server speaks the OpenAI chat completions API, so each provider or local server that has this API works. `GET /api/v1/recipes/import/options` tells which of these imports the server can do: the import page shows only those.

| Import                         | Needs                                          | Request                                                       |
| ------------------------------ | ---------------------------------------------- | ------------------------------------------------------------- |
| A page without recipe data     | `AI_MODEL`                                     | `POST /api/v1/recipes/import/batches` with `useAI: true`      |
| A document                     | `AI_MODEL`                                     | `POST /api/v1/recipes/import/uploads`, one file               |
| Photos of one recipe           | `AI_MODEL` and `AI_IMAGE_MODEL`, libvips tools | `POST /api/v1/recipes/import/uploads`, 1 to 10 pictures       |
| A video                        | `AI_MODEL`, `yt-dlp`                           | `POST /api/v1/recipes/import/batches` with `source: "videos"` |
| A video without subtitles      | also `AI_AUDIO_MODEL`                          | the same                                                      |
| Ingredient lines in the editor | `AI_MODEL`                                     | `POST /api/v1/ingredients/parse` with `reader: "ai"`          |

Each import runs in the background as an item of a batch, so the operations and the events of “Import from several addresses” apply. An item has a `kind` (`url`, `video`, `images`, `document`) and, for uploads, the names of its `files`. The answer of a model can take a minute or more, and one item gets 25 minutes at most.

- **Pages.** With `useAI`, a page that has recipe data is imported as before, and the model is not asked. For a page without recipe data, the model reads the text of the page. The recipe keeps the name, the description and the picture that the page gives.
- **Documents.** `internal/doctext` gives the text, and the model makes the recipe from the first 60 000 characters. For a PDF that has only pictures of pages, the image model reads the first 5 pages. A document can be 50 MiB.
- **Photos.** The server makes each photo smaller (2048 pixels on the longer side), turns it upright and removes its metadata, which can contain a location. The image model writes down the text of all photos, and the text model makes the recipe. A photo can be 20 MiB. The photos do not become the picture of the recipe.
- **Videos.** `yt-dlp` gets the title, the description and the subtitles (also the automatic ones). When there are no subtitles and an audio model is set, the server gets the sound of the video and the audio model writes down the speech. The image has no ffmpeg, so the sound file is as the site gives it, and it can be 25 MiB. A video can be 2 hours long. The picture of the video becomes the picture of the recipe.

The uploaded files wait in `DATA_DIR/imports` and are deleted when the item ends, also when it fails or the batch is deleted.

A recipe that a model made has the warning `made_by_ai`. A model can change a quantity or leave out a step, so compare the recipe with the source.

Error codes of an item, in addition to the codes of an import from the web:

| Code              | Meaning                                                                                  |
| ----------------- | ---------------------------------------------------------------------------------------- |
| `ai_off`          | The server has no model for this import                                                  |
| `ai_failed`       | The provider did not answer, or answered with an error (`httpStatus` has the status)     |
| `ai_rate_limited` | The provider answered 429. The server tries 3 times with a pause before this code        |
| `ai_bad_answer`   | The answer was cut off, refused, or not the JSON that the server asked for               |
| `bad_file`        | The file is not a document or a picture that the server can read                         |
| `tool_missing`    | `yt-dlp`, the libvips tools or the poppler tools are not installed                       |
| `video_failed`    | `yt-dlp` could not get the video                                                         |
| `video_too_long`  | The video is longer than 2 hours, or it is a live stream                                 |
| `video_no_text`   | The video has no subtitles, no speech that the server could get, and no long description |

What goes to the provider: the text of the page or the document, the photos, the sound of a video, or the ingredient lines. Nothing else of the recipe collection goes there. The answer of the provider to a failed request is in the log of the server, not in the API.

The server asks for a JSON schema answer (`response_format` with `json_schema`). When a provider refuses that with status 400 or 422, the server puts the schema into the prompt and asks again. The prompts are in `internal/ai/prompts`.

The address of a video is examined with the rules of `internal/safehttp` before `yt-dlp` gets it. This check does not see a redirect of the video site, so keep the server on a network where that is acceptable, or leave `yt-dlp` out to turn videos off.

### Text from documents

`internal/doctext` gives the text of a document: PDF, DOCX, ODT, RTF, HTML, Markdown and plain text. The import of a document with an AI model uses it.

- PDF needs the `pdftotext` program (`poppler-utils`, which the runtime image has). The reader gives the first 200 pages and stops after 60 seconds. A PDF that has only pictures of pages has no text, and the reader says so. `pdftoppm` from the same package then makes pictures of the pages for the image model.
- DOCX, ODT and RTF are read in Go. Tables become lines, and footnotes, comments and deleted text are left out.
- A file can be 50 MiB. The text that comes back is 1 MiB at most.

### Filter language

```
tags.slug IN ["dinner", "quick"] AND (totalSeconds <= 1800 OR NOT locked = true)
```

- Conditions join with `AND`, `OR` and `NOT`, and group with parentheses.
- Operators: `=`, `!=`, `<`, `<=`, `>`, `>=`, `LIKE`, `NOT LIKE`, `IN`, `NOT IN`, `CONTAINS ALL`, `IS NULL`, `IS NOT NULL`.
- Values: quoted text, numbers, `true`, `false`, bare words such as a UUID or a date (`2026-01-31`), and `$NOW` with an optional offset (`$NOW-30d`; units `s`, `m`, `h`, `d`, `w`, `M`, `y`).
- `LIKE` ignores case and accents. `%` matches any text and `_` one character.
- On a field with many values, such as `tags.id`, a comparison is true when one value passes. `!=`, `NOT IN` and `NOT LIKE` are true when no value matches. `CONTAINS ALL` needs every value in the list.

The recipe fields are in the description of the `filter` parameter in the API docs (`/api/docs`). Some fields are different for each person: `favorite` and `myRating` are of the person who asks, and `lastMade` and `timesMade` are of the household of that person. `favoritedBy.id` has the people who marked the recipe as a favorite, so `favoritedBy.id IN [...]` gives the favorites of another person, and `foods.labelId` has the labels of the foods of the recipe. So a cookbook with the filter `favorite = true` shows each reader their own favorites, and a rule of the planner with `lastMade IS NULL OR lastMade < $NOW-30d` picks recipes that the household did not make in the last 30 days. The language is in `internal/filter`; a list gives it a table of fields and gets a SQL condition with arguments back, so text from a filter never becomes SQL.

## Meal plan

Each household has one meal plan. The plan has entries, and each entry is a recipe, a title, or the two together. With the two together, the planner shows the title, and the recipe is a link.

| Operation                                     | What it does                                                 |
| --------------------------------------------- | ------------------------------------------------------------ |
| `GET /api/v1/meal-plan/entries?from=&to=`     | The entries of a range of days. The range can be 371 days    |
| `POST /api/v1/meal-plan/entries`              | Adds an entry                                                |
| `POST /api/v1/meal-plan/entries/random`       | Adds an entry with a recipe that the server picks at random  |
| `GET`, `PUT`, `DELETE` `…/entries/{id}`       | Reads, changes or removes one entry                          |
| `PUT /api/v1/meal-plan/order`                 | Sets the order of the entries of one list or more            |
| `GET`, `POST /api/v1/meal-plan/rules`         | The rules for random recipes. A household can have 100 rules |
| `GET`, `PUT`, `DELETE` `…/rules/{id}`         | Reads, changes or removes one rule                           |
| `GET`, `PUT`, `DELETE` `…/meal-plan/feed`     | The calendar feed: its address, a new address, and off       |
| `GET …/meal-plan/feeds/{token}/meal-plan.ics` | The plan as a calendar file. No sign-in                      |

- **Days.** A day is text such as `2026-12-14`. A day has no time and no time zone, so the client decides which day is today.
- **Meals.** `entryType` is one of `breakfast`, `lunch`, `dinner`, `side`, `snack`, `drink` and `dessert`.
- **Lists.** The entries of one day are a list with an order. A new entry goes after the last entry of the same meal. When the day has no entry of that meal, the entry goes before the first later meal. After that, the list keeps the order that a person gives it with `PUT /api/v1/meal-plan/order`. That operation gets all ids of each list that it changes. When another person changed a list in the meantime, the answer is 409 and nothing moves.
- **Entries for a week.** An entry with `wholeWeek: true` is for 7 days and not for one day. Its `day` is the first of the 7 days, and the planner sends the first day of the week of the household. The entries of one week are a list of their own. A range gets a week entry when the range has one of its 7 days. When a household changes its first day of the week, old week entries keep their days, and the planner shows each of them in the two weeks that it touches.
- **Batches.** `recipeScale` says how many batches of the recipe the meal needs.
- **A deleted recipe.** The entry stays. When it had no title, the name of the recipe becomes its title.
- **Who sees the plan.** All members of the household read and change the plan. Other households of the group do not see it.

### Random recipes and rules

`POST /api/v1/meal-plan/entries/random` gets a day and a meal. The server picks one recipe at random from the recipes that the person can read, and adds it to the plan.

A rule limits that pick. A rule has a filter in the [filter language](#filter-language), and it can have a weekday and a meal. A rule without a weekday is for every day, and a rule without a meal is for every meal. The server uses all rules that fit the day and the meal, and the recipe must pass the filter of each one. For an entry for a week, only the rules without a weekday apply. When no recipe passes, the answer is 409 and the plan does not change.

The page **Rules for random meals** makes a filter from tags, categories and tools: the recipe must have one of the tags, and one of the categories, and one of the tools. The page can also take a filter as text. The server refuses a filter that it cannot read, with the position of the problem.

### Calendar feed

A calendar app can show the meal plan. The page **Calendar feed** of the planner gives an address, and the calendar app reads that address again from time to time (most apps one time each hour or less). Each entry of the plan is an event.

A calendar app cannot sign in, so the address has a secret token and needs no sign-in. Each person who has the address can read the plan, and nothing else.

- **Who can do what.** All members of the household read the address. A member who can manage the household turns the feed on, makes a new address, and turns the feed off. A new address stops the old one.
- **Where the token is.** The token is in the table `meal_plan_feeds` as it is, not as a hash, because the members must be able to read the address again. The request log of the server has `(token)` in place of the token. A reverse proxy in front of the server writes its own log, and that log can have the address.
- **What the file has.** The entries from 90 days before today, and all later entries. The file is the same as long as the plan does not change, so the server answers 304 to an app that sends the `ETag` of the file that it has.
- **`BASE_URL`.** The address, and the links to recipes in the events, start with `BASE_URL`. Set it to the address that the calendar app can reach.

The options are part of the address. The page makes the address from a form, and the server does not keep the options.

| Option                         | What it does                                                                        |
| ------------------------------ | ----------------------------------------------------------------------------------- |
| `types=dinner,lunch`           | Only these meals                                                                    |
| `recipesOnly=true`             | Leaves out the entries that have only a title                                       |
| `dinner=18:30`, `lunch=12:00`… | The time of a meal. Without a time, the meal is an event for the whole day          |
| `tz=Europe/Berlin`             | The time zone of the times. UTC when absent                                         |
| `length=45`                    | The length of an event with a time, in minutes. 60 when absent                      |
| `summary=`, `description=`     | The texts of an event, with fields such as `${title}`. The API docs list the fields |

An entry for a week is always an event for the 7 whole days. The names of the meals in the events are English.

The code is in `internal/planner`. `ical.go` writes the calendar file without the database.

## Shopping lists

A household has shopping lists, and all its members read and change them. A household can have 100 lists, and a list can have 1000 items.

| Operation                                          | What it does                                             |
| -------------------------------------------------- | -------------------------------------------------------- |
| `GET`, `POST /api/v1/shopping-lists`               | The lists of the household, and a new list               |
| `GET`, `PUT`, `DELETE /api/v1/shopping-lists/{id}` | A list with its items, a new name, and the end of a list |
| `POST …/{id}/items`                                | Puts up to 200 items on the list                         |
| `PUT`, `DELETE …/{id}/items/{itemId}`              | Changes or removes one item                              |
| `PUT …/{id}/checked`                               | Checks or unchecks some items, or all items              |
| `DELETE …/{id}/checked-items`                      | Removes the checked items                                |
| `PUT …/{id}/order`                                 | Puts items in a new order                                |
| `PUT …/{id}/label-order`                           | Sets the order of the labels on this list                |
| `GET /api/v1/shopping-lists/recipe-lines`          | The lines of recipes, for a person who chooses lines     |
| `POST …/{id}/recipes`                              | Puts the lines of recipes on the list                    |
| `DELETE …/{id}/recipes/{recipeId}`                 | Takes a recipe, or some batches of it, off the list      |

Each operation that changes the items answers with the whole list. The page of a list asks for the list again each 5 seconds, so two people can shop with the same list. `updatedAt` of a list changes with each change of its items, and of two answers the one with the later `updatedAt` is the newer list.

- **Items.** An item is a food, or only a note such as "paper towels". It can have a quantity and a unit. A quantity of 0 means that the item has no amount.
- **Labels.** An item shows below the label of its food, or below a label that a person gave to the item. Each list has its own order of labels, for example the order of the aisles of one shop. Labels that the list has no place for come last, by name.
- **A deleted food.** The item stays. When it has no note, the name of the food becomes its note. A merge of two foods or two units moves the items to the one that stays.

### Items that merge

Two items that are not checked become one item when they are the same thing:

- They are the same food, or they have no food and the same note. Capital letters make no difference.
- They have the same unit or no unit, or their two units have a standard measure of the same kind: two volumes or two weights. An ounce next to a volume is a fluid ounce.

The quantities add. With two units, the result is in the larger unit, or in the smaller unit when it is less than 1 of the larger unit: 1 cup and 100 ml are 1.42 cups, and a quarter cup and 2 tablespoons are 6 tablespoons. The notes of the two are joined with `|`, each one time.

This happens when an item goes on the list, when an item changes, and when a checked item is not checked any more. Checked items do not merge.

### Recipes on a list

`POST …/{id}/recipes` gets recipes and a number of batches for each one. Each line of a recipe becomes an item, and the items merge with the items of the list.

- A line that is another recipe gives the lines of that recipe, to a depth of 5.
- A line for a food that the household has on hand is left out. With `ingredientIds`, only the named lines go on the list, and a named line goes on the list also when its food is on hand.
- A line without a food and without a note uses its original text. A line that has nothing is left out.

`GET /api/v1/shopping-lists/recipe-lines?recipeIds=` gives the lines of up to 50 recipes before they go on a list, each with `onHand`. A client shows them with a checkbox each, and sends the ids of the chosen lines as `ingredientIds`.

The web app has one form for this, in two places:

- **The planner** has the button **Add the week to a shopping list**. The form has each recipe of the shown week one time, with the batches of all its meals together. A meal that has only a title has no ingredients and does not go on the list.
- **The page of a recipe** has the button **Add to a shopping list**. The batches start with the servings that the page shows.

In the form, a person chooses a list or makes a new one, changes the batches, and takes recipes or lines out. The lines for foods on hand start without a check.

Each item knows the recipes that it comes from: for each recipe, the quantity for one batch and the number of batches. The recipes of a list are the recipes of its items that are not checked. When a recipe goes off the list, each of those items loses what the recipe gave to it, and an item with nothing left goes off the list. Checked items stay as they are, because a person has them already. When a recipe is deleted, its items stay and lose only this record.

The code is in `internal/shopping`. `merge.go` has the rules without the database.

## Cookbooks

A cookbook is a name for a group of recipes, such as "Quick dinners". It has no list of recipes of its own: it has a filter, and its recipes are all recipes of the group that pass the filter. So a new recipe with the right tag is in the cookbook without more work. A cookbook with an empty filter has all recipes.

A cookbook belongs to a household. All members of the group read it, and each member of its household can change it. A household can have 100 cookbooks.

| Operation                                     | What it does                                            |
| --------------------------------------------- | ------------------------------------------------------- |
| `GET`, `POST /api/v1/cookbooks`               | The cookbooks of the group, and a new cookbook          |
| `GET`, `PUT`, `DELETE /api/v1/cookbooks/{id}` | One cookbook, a change to it, and the end of it         |
| `GET /api/v1/cookbooks/slug/{slug}`           | One cookbook by its slug                                |
| `PUT /api/v1/cookbooks/order`                 | Puts the cookbooks of the household in a new order      |
| `GET /api/v1/recipes?cookbook=`               | The recipes of a cookbook, with all options of the list |

- **The filter** is an expression in the filter language of the recipe list. The server checks it when the cookbook is saved, and an expression that is not valid gives a 422. The web app writes it from the chosen tags, categories and tools, and a person can also write it as text.
- **The slug** comes from the name and is unique in the group. A second "Desserts" gets `desserts-1`. A new name gives a new slug, so an old address of the cookbook stops.
- **The order** is for each household. The list has the cookbooks of your household first, in their order, and then the cookbooks of the other households by name. `PUT …/order` gets ids: the named cookbooks come first, and the others keep their order after them.
- **A deleted tag, category or tool** stays in the filter as text, and no recipe has it any more. The cookbook then has fewer recipes, or none. The web app says so next to the cookbook.
- **`public`** puts the cookbook on the public pages of the group, when its household is not private. It is off for a new cookbook. See "Share links and public pages".

The code is in `internal/cookbooks`.

## Favorites, ratings, comments and the timeline

Every person of a group can use these for all recipes of the group. Each recipe in the list and each single recipe has `marks`: the average rating and how many people gave one, your own rating, your favorite, and when and how many times your household made the recipe.

| Operation                                     | What it does                                             |
| --------------------------------------------- | -------------------------------------------------------- |
| `PUT`, `DELETE /api/v1/recipes/{id}/rating`   | Gives your rating, or takes it away                      |
| `PUT`, `DELETE /api/v1/recipes/{id}/favorite` | Makes the recipe one of your favorites, or not one       |
| `GET /api/v1/comments?recipeId=`              | The comments of a recipe, oldest first                   |
| `POST /api/v1/recipes/{id}/comments`          | Writes a comment                                         |
| `PUT`, `DELETE /api/v1/comments/{id}`         | Changes or deletes a comment                             |
| `GET /api/v1/timeline`                        | The timeline of the group, newest first                  |
| `POST /api/v1/recipes/{id}/timeline`          | Says that your household made the recipe, or adds a note |
| `PUT`, `DELETE /api/v1/timeline/{id}`         | Changes or deletes a timeline entry                      |

- **Ratings** are from 0.5 to 5 in steps of a half. Each person has one rating for a recipe. The rating of a recipe is the average of the group. The web app gives whole stars.
- **Favorites** are of one person. `GET /api/v1/recipes?filter=favorite = true` gives your favorites.
- **Comments** are text with Markdown. The writer changes a comment, and the writer and an admin delete it. A recipe with the setting "disable comments" takes no new comments and keeps the ones it has. A recipe can have 1000 comments.
- **The timeline** has three kinds of entries. `made` says that a household made a recipe, with a day, a meal and a note. `note` is free text. `created` says that a recipe was added: it comes from the recipe and is not in the table, so nobody can change it, and its id is the id of the recipe. The people of a household and an admin change and delete the entries of that household. `GET /api/v1/timeline` takes `recipeId`, `householdId`, `kinds`, `limit` and `cursor`.
- **From the meal plan.** When a day is over, the server writes a `made` entry for each recipe that the meal plan of a household has on that day. The entry has the meal of the plan and the person who planned it, and people can change and delete it as any other entry. The rules:
  - A day ends at midnight in the time zone of `TZ`. The server looks every 15 minutes, and after a start. It goes back 7 days, so a server that was off writes the days it missed.
  - A recipe gets one entry for a day, also when the plan has it two times. It gets none when the household already said on that day that it made the recipe.
  - The server looks at each entry of the plan one time. A timeline entry that a person deletes does not come back. A recipe that goes on the plan for a day of the last 7 days gets its entry at the next look.
  - An entry for a whole week, and an entry with only a title, gives no timeline entry.
- **Last made** of a recipe is the latest `made` entry of your household, and is not a column of its own. When the latest entry goes, "last made" goes back to the entry before it.
- **A deleted account** takes its ratings and favorites with it. Its comments and timeline entries stay, without a name. A deleted recipe takes all of these with it.

The code is in `internal/social`.

## Share links and public pages

A person who is not signed in can read recipes in two ways: with a share link for one recipe, and on the public pages of a group.

| Endpoint                                           | What it does                                     |
| -------------------------------------------------- | ------------------------------------------------ |
| `GET /api/v1/share-links?recipeId=`                | The share links of a recipe that have not ended  |
| `POST /api/v1/share-links`                         | Makes a link for a recipe, for 1 to 365 days     |
| `DELETE /api/v1/share-links/{id}`                  | Deletes a link. Its address stops at once        |
| `GET /api/v1/shared/{token}`                       | The recipe of a link. No sign-in                 |
| `GET /api/v1/shared/{token}/images/{file}`         | The image of that recipe                         |
| `GET /api/v1/shared/{token}/assets/{assetId}`      | A file of that recipe                            |
| `GET /api/v1/shared/{token}/export/{file}`         | That recipe as a recipe file                     |
| `GET /api/v1/public/groups/{group}`                | The public households, cookbooks, tags and so on |
| `GET /api/v1/public/groups/{group}/recipes`        | The public recipes, with the options of the list |
| `GET /api/v1/public/groups/{group}/recipes/{slug}` | One public recipe                                |

**Share links**

- A link is for one recipe and works also when the recipe is not public. Its address is `BASE_URL/shared/{token}`. The token is the secret: each person who has the address can read the recipe, its picture and its files, and can download it as a recipe file.
- Every person of the group can make, read and delete the links of the recipes of the group. A link works for 30 days when the request names no number of days. A recipe can have 20 links at a time.
- The token is stored as it is, so the web app can show the address again. A person who can read the database can read the recipes of the links.
- A link that has ended answers 404, the same as a token that no link has. The server deletes ended links each hour.
- The answers of a link have `Cache-Control: private, no-store`, `Referrer-Policy: no-referrer` and `X-Robots-Tag: noindex`, so the address stays out of caches, out of the logs of other sites and out of search engines.
- The page of a link shows no marks, comments or timeline. A line that uses another recipe as its ingredient shows the name of that recipe without a link to it.

**Public pages**

- A recipe is public when its setting `public` is on (it is on for a new recipe) and its household is not private. A household is private until a person who can manage it turns that off on the household page. So no recipe is public on a new server.
- A group has public pages when one of its households is not private. The address is `BASE_URL/g/{group slug}`, and the household page shows it. For a group without public pages every address answers 404, the same as for a group that does not exist.
- The list has the search, the sort orders and the filter language of the recipe list, without the order by last made. The fields of one reader (`favorite`, `myRating`, `lastMade`, `timesMade`, `favoritedBy.id`) and the fields `ownerId`, `public` and `locked` are not in the filter, and a filter that names one gives a 422.
- A cookbook with `public` on, of a household that is not private, is on the public list as a link. It shows the public recipes that match its filter. A cookbook is not public until a person turns that on.
- The public pages have the recipe finder at `BASE_URL/g/{group slug}/finder`. It works as the finder of a signed-in person, with the public recipes only. A visitor has no household, so nothing counts as on hand. The foods to choose from are the foods of the public recipes (`GET /api/v1/public/groups/{group}/foods`), and the search is `GET /api/v1/public/groups/{group}/suggestions`.
- The image and the files of a public recipe need no sign-in at their usual addresses. For a recipe that is not public these addresses answer 401 without a sign-in.
- The public pages show no marks, comments or timeline, no meal plan and no shopping lists.

The code is in `internal/sharing`. The rule for what a person without a sign-in can read is in `internal/recipes` (`Visitor`).

## Recipe actions and webhooks

Two ways to send data of a household to another program, such as a home automation.

| Endpoint                                    | What it does                                      |
| ------------------------------------------- | ------------------------------------------------- |
| `GET /api/v1/recipe-actions`                | The recipe actions of your household              |
| `POST /api/v1/recipe-actions`               | Makes an action                                   |
| `PUT`, `DELETE /api/v1/recipe-actions/{id}` | Changes or deletes an action                      |
| `POST /api/v1/recipe-actions/{id}/run`      | Sends a recipe to the address of a "post" action  |
| `GET /api/v1/webhooks`                      | The webhooks of your household, and the time zone |
| `POST /api/v1/webhooks`                     | Makes a webhook                                   |
| `PUT`, `DELETE /api/v1/webhooks/{id}`       | Changes or deletes a webhook                      |
| `POST /api/v1/webhooks/{id}/test`           | Sends the meal plan of today to a webhook now     |

**Recipe actions**

- A recipe action is a button on the recipe page that a household makes for itself. Every person of the household can use the actions. A person who can organize makes, changes and deletes them. A household can have 50.
- A **link** action opens its address in a new tab. The web app puts parts of the recipe in the address: `${url}` (the address of the recipe page), `${id}`, `${slug}`, `${servings}`, `${yieldQuantity}` and `${yieldText}`. The numbers follow the scale that the recipe page shows. Each value is encoded for an address. `${share-link-expires-seconds-N}` becomes the address of a new share link. A share link works for whole days, so N seconds go up to the next day.
- A **post** action lets the server send the recipe to its address, as a POST with JSON: `event` (`recipe.action`), `sentAt`, `action` (id and title), `scale`, `recipeUrl` and `recipe`, which is the recipe as `GET /api/v1/recipes/{id}` gives it. The server waits up to 15 seconds, and the answer of `…/run` says how it ended: `ok`, or a `problem` (`blocked`, `status` with the HTTP status, or `unreachable`).
- The address of an action must start with `http://` or `https://`.

**Webhooks**

- A webhook gets the meal plan of the day of its household, each day at its time of day. The server sends a POST with JSON: `event` (`mealPlan.today`), `test`, `sentAt`, `day`, `webhook` and `household` (id and name), and `entries`. An entry has `id`, `entryType`, `title`, `note`, `recipeScale` and `recipe` (id, name, slug, description and the address of its page, or null for an entry with only a title). An entry for a whole week is not in it.
- On a day without an entry on the plan the server sends nothing.
- The time of day is in the time zone of `TZ`. The server looks two times a minute. It looks at a webhook one time a day: a meal that goes on the plan after the time of day is not sent that day.
- A webhook whose time passed while the server was off is sent at the start, when that is on the same day. A new webhook whose time of day has passed, and a changed one, waits for tomorrow. A webhook whose new time has not come is sent today at that time.
- The server tries a send 4 times, after 1, 16 and 81 seconds, when no answer comes or the other program answers with a 5xx, 408 or 429 status. Another status, and an address that the server must not call, gets no second try. The webhook page shows how the last send ended.
- "Send a test" sends the plan of today at once, with `test` true, also when the plan is empty or the webhook is off.
- Only a person who can manage the household can read and change the webhooks, because an address can have a secret in it. A household can have 20.

**The address guard** of the recipe imports (`internal/safehttp`) is also on every send: the server sends only to public addresses, and an address on the home network must be in `HTTP_ALLOW_HOSTS`. The server follows no redirect with a POST. The answer with the redirect counts as a status that is not good.

The code is in `internal/integrations`. The sends to the webhooks are River jobs in the queue `integrations`.

## Home Assistant

The repository has a Home Assistant integration in `custom_components/mealie_go`. It is a client of this API, and the server has no code and no setting for it. A person makes an API token on the page **API tokens** of the profile, and gives it to Home Assistant with the address of the server. `home-assistant/README.md` has the guide.

The integration reads the meal plan of the household of the token each 5 minutes, and the recipes of the entries of today. Its card for the meal plan can add, change and remove entries, and it searches the recipes for that. It reads the shopping lists each 30 seconds, and changes their items. It uses these operations:

- `GET /api/v1/health`, `GET /api/v1/me` and `GET /api/v1/households/self`
- `GET` and `POST /api/v1/meal-plan/entries`, `GET`, `PUT` and `DELETE /api/v1/meal-plan/entries/{id}`, and `POST /api/v1/meal-plan/entries/random`
- `GET /api/v1/recipes` with `q` and `limit`, `GET /api/v1/recipes/{id}`, `GET /api/v1/recipes/slug/{slug}` and `GET /api/v1/recipes/{id}/images/{file}`
- `GET /api/v1/shopping-lists`, `GET /api/v1/shopping-lists/{id}`, `POST …/{id}/items`, `PUT` and `DELETE …/{id}/items/{itemId}`, `PUT …/{id}/checked`, and `POST /api/v1/ingredients/parse`

The integration reads a list again only when `updatedAt` of the list changes, so each change of an item must change it.

A change to the answer of one of them needs the same change in `custom_components/mealie_go/models.py`, and the tests in `home-assistant/tests` must pass.

## Microsoft To Do

A link keeps a shopping list and a list of Microsoft To Do the same, in both directions. The server talks to Microsoft Graph itself, so the link needs no Home Assistant and no other program. It is off until the server has an app registration of Microsoft.

| Operation                                     | What it does                                                                                 |
| --------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `GET /api/v1/microsoft-todo`                  | If the link is on, the redirect URI, the account of your household and its links             |
| `GET /api/v1/microsoft-todo/connect`          | Sends the browser to the sign-in of Microsoft. For a browser, not for a program              |
| `GET /api/v1/microsoft-todo/callback`         | Microsoft sends the browser back here. The server keeps the account and opens the page again |
| `DELETE /api/v1/microsoft-todo/account`       | Takes the account away and ends all links. The lists keep their items                        |
| `GET /api/v1/microsoft-todo/lists`            | The lists of Microsoft To Do of the account                                                  |
| `POST /api/v1/microsoft-todo/links`           | Links a shopping list to a list of Microsoft To Do, or to a new list there                   |
| `DELETE /api/v1/microsoft-todo/links/{id}`    | Ends a link. The two lists keep their items                                                  |
| `POST /api/v1/microsoft-todo/links/{id}/sync` | Looks at the two lists now, and answers with the link after the look                         |
| `POST /api/v1/microsoft-todo/notifications`   | Microsoft calls it when a task changes. It needs no sign-in, and it is not for people        |

**Set it up.** The person who runs the server does this one time:

1. Open the [Microsoft Entra admin center](https://entra.microsoft.com), then **App registrations > New registration**. A personal Microsoft account has no directory of its own for this: it gets one with a free Azure account.
2. For the account types, choose the accounts of any directory **and** personal Microsoft accounts. Do not choose “Personal Microsoft accounts only”.
3. Add the redirect URI of the platform **Web**: `BASE_URL/api/v1/microsoft-todo/callback`. The page **Household > Microsoft To Do** shows it. Microsoft takes only an `https` address, or `http://localhost`.
4. On **API permissions**, add the delegated permission `Tasks.ReadWrite` of Microsoft Graph. The server also asks for `offline_access`, so that it can work when nobody is signed in.
5. On **Certificates & secrets**, make a client secret. Put the client id in `MSTODO_CLIENT_ID` and the value of the secret in `MSTODO_CLIENT_SECRET`, in Dockhand's env editor, and start the container again. A secret of Microsoft ends after 2 years at most. After that, each sign-in fails until the server has a new one.

Then a person who can manage a household opens **Household > Microsoft To Do**, connects a Microsoft account, and links a shopping list to a list there. A household has one account, and all its links use it.

**What a link does.** The first look puts the items of each list on the other one too. The same item on the two lists stays one item. After that:

| You do this                           | This happens                                                       |
| ------------------------------------- | ------------------------------------------------------------------ |
| Add an item on one side               | The other side gets it                                             |
| Add a task that the shopping list has | Mealie adds the amounts, and Microsoft To Do has the item one time |
| Change the text or the amount         | The other side gets the new text                                   |
| Check an item on one side             | The other side ticks it off, and the other way for an open item    |
| Remove an item in Mealie              | Microsoft To Do loses the task, when it is not ticked off          |
| Delete a task in Microsoft To Do      | Mealie checks the item. A link never deletes an item in Mealie     |

- The text of a task is the item as the app shows it, such as "2 cups milk". The server reads a new task as the app reads a new item (`POST /api/v1/ingredients/parse`), so "2 cups milk" becomes a quantity, a unit and a food. When that would lose a word, the item stays the text of the task. `internal/shopping/text.go` and `internal/mstodo/text.go` have these rules. They are the rules of `web/src/lib/shopping/items.ts` and of `custom_components/mealie_go/models.py`, so change them together.
- A task that the server makes has a link to the shopping list in Mealie.
- When the text changes on the two sides between two looks, the text of Mealie stays.
- A title in Microsoft To Do has 255 characters at most. The server cuts a longer item there, and does not take the short text back as a change.

**When the server looks.**

- After a change of the shopping list, within about 2 seconds.
- When Microsoft says that a task changed. For that, the server makes a subscription for each linked list and gives it more time before it ends. Microsoft must reach the server, so `BASE_URL` must be a public `https` address. Each message has a secret of the link, and a message without it does nothing.
- Without a subscription, each 30 seconds. With one, each 10 minutes too, for a message that did not come. The link shows which of the two it has in `push`.
- `POST …/links/{id}/sync` looks now.

**Problems.**

- `sign_in` on the account: Microsoft takes the sign-in no more, for example after a new password. The links wait until a person connects the same account again. A sign-in with another account ends the links, because they are of the lists of the old account.
- `list_gone` on a link: the list is no longer in Microsoft To Do. The link does nothing more, so end it.
- `failed` on a link: Microsoft or the server had an error. `detail` says more. The link tries again, and the next look sees the same changes.
- An error with one item does not stop the others. After three errors in one look, the look ends and the next one goes on.

**Rules.**

- Only a person who can manage the household can read and change the account and the links. Another household never sees them.
- The server keeps the refresh token of the account in the database, and the API never gives it back. A backup of the database has it too. `DELETE …/account` removes it, and ends the subscriptions at Microsoft.
- A shopping list has one link, and a list of Microsoft To Do has one link. A shopping list that is deleted takes its link with it.
- A list needs one link only. The Home Assistant integration can also link a shopping list to Microsoft To Do (`home-assistant/README.md`). With both links on the same two lists, each change is written two times, so end one of them.

## Notifiers

A notifier sends a short message to a chat or push service when something happens in a household. The server sends through [Shoutrrr](https://shoutrrr.nickfedor.com/latest/services/overview/) (the maintained fork, `github.com/nicholas-fedor/shoutrrr`), so it needs no other program.

| Endpoint                               | What it does                                                           |
| -------------------------------------- | ---------------------------------------------------------------------- |
| `GET /api/v1/notifiers`                | The notifiers of your household, the kinds of events, and the services |
| `POST /api/v1/notifiers`               | Makes a notifier                                                       |
| `PUT`, `DELETE /api/v1/notifiers/{id}` | Changes or deletes a notifier                                          |
| `POST /api/v1/notifiers/{id}/test`     | Sends a test message now, also when the notifier is off                |

- The address is a Shoutrrr address, such as `ntfy://ntfy.sh/kitchen`, `discord://token@channel` or `gotify://gotify.lan/token`. Mealie's Apprise addresses (`ntfys://`, `json://`, `mailto://`) do not work: write the Shoutrrr address of the same service. The server checks the address when a person saves it.
- The address has the secret of the service in it, so the API never gives it back. The list shows the service, such as `ntfy`. To change the address, write a new one; a change without `url` keeps the old one. An error of a service is kept without the parts of the address.
- `NOTIFIER_SERVICES` limits the services, such as `ntfy,discord`. The service `logger` is never one, and `generic` posts to any web address that the guard allows, so leave it out to stop that. The server does not start with a name that is not a Shoutrrr service.
- The address guard is on every send, also for services that connect without HTTP, such as `smtp` and `mqtt`: the server sends only to public addresses, and an address on the home network must be in `HTTP_ALLOW_HOSTS`.
- Only a person who can manage the household can read and change the notifiers. A household can have 20.

**Events.** Each notifier gets the kinds of events that a person chose for it. The message has a title, a sentence with the name of the person, and the address of the page when the thing has one.

| Kind                                                       | When                                                                                                                                    |
| ---------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `recipe.created`, `recipe.updated`, `recipe.deleted`       | A person makes, saves or deletes a recipe. An import from the web or from files makes recipes too; the import from Mealie sends nothing |
| `mealPlan.created`, `mealPlan.updated`, `mealPlan.deleted` | An entry of the meal plan is made (also a random one), changed or deleted                                                               |
| `shoppingList.created`, `shoppingList.deleted`             | A list is made or deleted                                                                                                               |
| `shoppingList.updated`                                     | A list gets a new name, new items, or the ingredients of a recipe. Checking and changing an item send nothing                           |
| `cookbook.*`, `tag.*`, `category.*`, `label.*`             | Made, changed or deleted                                                                                                                |
| `user.signup`                                              | A person joins the household with an invite                                                                                             |

- An event reaches the notifiers of the household where it happened. Tags, categories and labels are of the group, and their events go to the household of the person who changed them.
- The server gives each message to a River job in the queue `integrations` and does not wait for it. When the service does not take a message, the server tries again after 1, 16 and 81 seconds. The notifier page shows how the last message ended: `blocked`, or `failed` with the error of the service.
- Mealie also had events for data imports and exports. They come with the backups and the importers.

The code is in `internal/integrations/notifiers.go`.

## Admin pages

An instance admin (the person of the first setup, and anybody an admin gives the permission) has the pages under Admin in the web app. Every endpoint under `/api/v1/admin` answers 403 to anybody else.

| Endpoint                                             | What it does                                                                        |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------- |
| `GET /api/v1/admin/about`                            | Version, database, settings of the environment, the AI models, and counts of things |
| `POST /api/v1/admin/email-test`                      | Sends a test email through the SMTP settings                                        |
| `GET`, `POST /api/v1/admin/users`                    | Every person of every group; makes an account with a password                       |
| `GET`, `PUT`, `DELETE /api/v1/admin/users/{id}`      | A person: account, group, household and permissions                                 |
| `POST /api/v1/admin/users/{id}/unlock`               | Clears the lock after failed sign-ins                                               |
| `POST /api/v1/admin/users/{id}/reset-link`           | A one-time link to choose a new password, for a server without email                |
| `GET`, `POST /api/v1/admin/groups`                   | Every group with its counts; makes a group with its first household                 |
| `GET`, `PUT`, `DELETE /api/v1/admin/groups/{id}`     | Renames or deletes a group                                                          |
| `GET`, `POST /api/v1/admin/households`               | Every household of every group; makes a household in a group                        |
| `GET`, `PUT`, `DELETE /api/v1/admin/households/{id}` | Changes the name and settings, or deletes a household                               |
| `GET /api/v1/admin/maintenance`                      | Sizes of the data folder, and what the clean-up would remove                        |
| `POST /api/v1/admin/maintenance/clean`               | The clean-up                                                                        |
| `POST /api/v1/admin/ai/check`                        | Asks the text or image model a short question                                       |

- An admin can move a person to a household of another group. Their recipes, plans and lists stay where they are. An admin cannot take away their own admin permission or delete their own account, so the server always has an admin.
- A deleted account takes its sessions, API tokens, favorites and ratings with it. Its recipes, meal plans, lists and comments stay, without an owner.
- Only a group or household without people can be deleted, and a group keeps at least one household. A delete takes the recipes, plans, lists and cookbooks of the group or household with it, and removes the image and file folders of its recipes.
- A new name of a group keeps its slug, so the addresses of its public pages keep working.
- The clean-up removes folders under `DATA_DIR/recipes` whose recipe is gone, and image and backup uploads that did not finish, when they are older than an hour. It also removes the folder of a restore that stopped, after a day. Other files stay.
- The Checks page also tries the ingredient reader (`POST /api/v1/ingredients/parse`) with the trained model, the rules or the AI model, and shows how sure the trained model is of each part.
- The settings themselves (`BASE_URL`, SMTP, AI, `TZ`) are env vars in Dockhand. The pages show them and do not change them.

The code is in `internal/admin` and `internal/api/admin.go`.

### Backups

A backup is one zip file with every row of the database and the images and files of the recipes. The admin page Backups makes, uploads, downloads, restores and deletes them. The files are in `DATA_DIR/backups`, so the volume of the data folder holds them; copy them off the server too.

| Endpoint                                     | What it does                                                    |
| -------------------------------------------- | --------------------------------------------------------------- |
| `GET`, `POST /api/v1/admin/backups`          | The backups, the newest first; makes a backup now               |
| `POST /api/v1/admin/backups/upload?name=`    | Keeps a backup sent as the body (`application/zip`), up to 8 GB |
| `GET`, `DELETE /api/v1/admin/backups/{name}` | Downloads or deletes a backup                                   |
| `POST /api/v1/admin/backups/{name}/restore`  | Replaces all the data with the backup                           |

- The zip has `mealie-backup.json` (format, version, database version, tables with their columns and row counts), `database/<table>.tsv` in the text format of `COPY`, and `data/recipes/...`. The rows come from one snapshot (a repeatable-read transaction), so they fit together.
- The tables of goose, River and the instance id are not in a backup. Jobs that wait in River stay on the server.
- A backup restores only on a server with the same database version (the last migration). An older backup needs a server of its version: restore it there, then upgrade. The page says which backups fit.
- A restore checks the whole file first: the manifest, the columns of every table, and the names of the files, so nothing lands outside `DATA_DIR/recipes`. Then one transaction empties the tables and copies the rows in the order of their foreign keys, and the recipe folder is swapped. If anything fails, nothing changes.
- The sessions and API tokens come from the backup. A person whose session is not in the backup is signed out, the admin who restores too.
- A backup has password hashes, API token hashes and webhook secrets. Keep the downloads safe.
- There are no automatic backups. For a schedule, call `POST /api/v1/admin/backups` with an API token of an admin, or back up the Postgres database and the data folder with the tools of the host.

The code is in `internal/backup` and `internal/api/backups.go`.

## Ingredient parser

`POST /api/v1/ingredients/parse` reads ingredient lines such as `2 cups flour, sifted` into a quantity, a unit, a food and a note. It takes up to 500 lines and saves nothing. The recipe editor uses it for the button **Read the ingredients**, and a shopping list uses it for a new item.

There are three readers. Each one splits the line; the server then finds the unit and the food of the group in the same way.

- `reader: "nlp"`, the default, is Mealie's "nlp" parser: a trained model labels each word of the line. It is described below.
- `reader: "rules"` works with rules. It is described after that.
- `reader: "ai"`: a language model splits each line. This needs `AI_MODEL`, and the editor then shows the button **Read with AI**. Without a model the answer is 409.

### The nlp reader

`internal/ingredient/nlp` is a Go port of the English parser of [ingredient-parser-nlp](https://github.com/strangetom/ingredient-parser) 2.10.0, the version that Mealie pins: the same conditional random field model, NLTK's part of speech tagger, a Snowball stemmer, and the library's pre- and post-processing. Its output matches the Python library's, word for word, on the 3,316 sentences in `testdata/golden.jsonl.gz` and on all 88,160 sentences of the library's training data. `tools/README.md` says how to make the data and the golden file again. The model is in the binary; the server reads it when it starts, which takes about a third of a second, and a line then takes about half a millisecond.

The answer is built as Mealie builds it:

- The quantity is the smaller number of a range. A second measure of the same ingredient, as the `(42 g)` in `3 tablespoons (42g) butter`, goes to the start of the note in parentheses.
- The unit is the name that the model gives a common unit (`tablespoon` for `Tbsp`, `gram` for `g`), or the unit as the line writes it. The units of the group, with their plural names and abbreviations, count as units too.
- The note is the size, the preparation, the comment and the purpose, in that order.
- An alternative, as the broth in `1 cup stock or broth`, is in `substitutions`. One with only a name that is a food of the group is that food; any other is a note. The recipe editor adds them to the line's substitutions.
- `confidence` says how sure the model is of the quantity, the unit, the food and the note, from 0 to 1, and `average` is the mean of the parts that the line has.

The model reads English. For a line in another language, use the AI reader.

### The rules reader

The rules reader is in `internal/ingredient`. It works with rules, not with a language model:

- **Quantity.** Whole and decimal numbers (`1.5`, `1,5`), fractions (`1/2`, `½`, `1 1/2`, `1½`), the English words for one to twelve, `a`, `an` and `half`. For a range (`2-3`, `2 to 3`) the quantity is the smaller number and the range goes to the note.
- **Unit.** A word is a unit when it is a name, a plural name, an abbreviation or an alias of a unit of the group, or a spelling of a common English unit (`tbsp`, `lbs`, `fl oz`). The units of the group come first. A unit that the group does not have is in `unitText`, with a name for it in `unitName`, and `unit` is absent.
- **Food.** The reader compares the name with the names, plural names and aliases of the foods of the group. It ignores case and accents, tries the singular, and accepts a small spelling error when each word is alike (`zuchini`), so `coconut milk` does not become `coconut oil`. Words that say how the food is (`large`, `fresh`, `chopped`) go to the note, but only when the rest is a food of the group. A food that the group does not have is in `foodText`, and `food` is absent.
- **Note.** Text in parentheses, text after a comma, a second measure (`1 (14 oz) can`, `2 x 400 g tins`, `1 cup plus 2 tablespoons`) and phrases such as `to taste` go to the note.

The words for numbers, the common units and the descriptors are English. For another language, the reader knows the units of the group and the numbers, and the rest of the line is the name of the food.

## Import from Mealie

`mealie-import` copies a backup of Mealie 3.33 (the Python application) into this server. Make the backup in Mealie under Settings, Backups, and download the zip file.

```sh
go run ./cmd/mealie-import -dry-run backup.zip   # checks all, keeps nothing
go run ./cmd/mealie-import backup.zip
```

It reads `DATABASE_URL`, `DATA_DIR` and `TZ`, the same as the server. In the Docker image it is `/mealie-import`.

What it copies:

- groups, households and users. People sign in with their Mealie email address and password
- labels, tags, categories, tools, units and foods, with aliases, on-hand marks and substitutions
- recipes: ingredients, steps with the ingredients they name, notes, nutrition, extras, settings, tags, categories and tools
- the image of each recipe, converted to this server's three sizes, and the attached files
- an image in a step. Mealie stores it as an HTML tag that points at an attached file. It becomes a Markdown image that points at the copied file
- the ratings and the favorites of each person, and the comments
- the timeline: the entries of "I made this" and the entries that Mealie wrote from the meal plan
- cookbooks, with their filters
- the meal plan and its rules
- shopping lists: the items, the recipes of the items, and the order of the labels on each list

The ids of Mealie stay, except for ingredient lines, notes, attached files and meal plan entries, which have numbers in Mealie.

Rules:

- **The database must be empty.** Run the import before the first person makes an account on `/setup`. The import refuses a database that has a group. To start again, make the database empty and delete `DATA_DIR/recipes`.
- All rows are written in one transaction. An error leaves the database empty and names the row. The files are copied after the rows. A file that cannot be copied gives a warning, and the import goes on.
- The backup must be from Mealie 3.33 (database version `a136609cde0f`). Update Mealie first, then make the backup. `-any-version` reads another version, and data can be missing then.
- The image conversion needs the libvips tools. Without them the import stops before it writes, unless you give `-no-images`.
- A backup holds the secret keys of the Mealie instance and the password hashes of its users. Delete the copy that you gave to the import when it is done.

What it changes:

- A username here has only letters, digits, dots, underscores and hyphens. Other characters become a hyphen. The email address signs in as before.
- A recipe is in the household of its owner, as in Mealie. A recipe without an owner goes to the oldest household of its group.
- A quantity of 0 becomes "no quantity", which is what 0 means in Mealie.
- Users of LDAP and OIDC are copied without a password. They cannot sign in until this server has those sign-in methods.
- A rating is a number of whole or half stars from a half to 5. Another rating becomes the nearest one that is.
- All timeline entries are "made" entries. An entry from the meal plan gets its meal. The subject of an entry is left out when it is "Ann made this" in some language, and stays in front of the message when it says something else. Mealie's entry for a new recipe is not copied, because the timeline here shows a new recipe by itself. The picture of an entry is not copied.
- Mealie wrote the timeline entries for the meal plan each day. So the import marks every meal plan entry of a day before today as done, and this server writes no second timeline entry for it. "Today" is the day in the time zone of `TZ`: give the import the same `TZ` as the server.
- The last-made date of a recipe is here the date of the newest "made" entry of the household. When the date in Mealie is newer than the entries, the recipe gets one more entry on that date.
- The filter of a cookbook or of a meal plan rule is written again in the filter language of this server: the fields have other names, and in `$NOW-6m` the `m` is a month in Mealie and a minute here. In Mealie a recipe that nobody made is "not made in the last 30 days". Here such a recipe has no last-made date, so `last_made <= $NOW-30d` becomes `lastMade <= $NOW-30d OR lastMade IS NULL`. In Mealie `rating` is the rating of the reader, or the average when the reader gave none. Here it is always the average, and `myRating` is the rating of the reader.
- A cookbook with a filter that the import cannot read is copied without a filter, so it has all recipes. A rule with such a filter, and a rule without a filter, is left out. The report shows the filter of Mealie for each.
- A meal plan entry and a shopping list are in the household of the person who made them, as in Mealie.
- An item of a shopping list that has the label of its food has no label of its own here, so it follows the food when the label of the food changes.
- When a recipe on a shopping list has another recipe as an ingredient, Mealie says that the items of the inner recipe come from the inner recipe. Here they come from the recipe that the person put on the list, so that recipe is the only one that the list shows. The quantities are the same.
- The address of the calendar feed is new. Make a new one on the planner page.
- Share links that have not ended are copied, and they end when Mealie said. The token of a link is the id that Mealie had in its address, and the web app sends the old address `/g/{group}/shared/r/{id}` on to the new one. So a link that a person gave away works on.
- Mealie had a private switch for the group and one for each household. Here only the household has one. A household is private here when it was private in Mealie, or when its group was. So the import makes nothing public that Mealie kept hidden.

- Recipe actions keep their kind, title and address: the fields such as `${slug}` are the same here. An action with an address that is not http or https is left out.
- A webhook keeps its time of day. Mealie kept it in UTC, and here it is in the time zone of `TZ`, so it runs at the same moment. A webhook whose time of today is over waits for tomorrow.
- Notifiers come in switched off, with their names, their events and their Apprise addresses. Mealie sends with Apprise and this server with Shoutrrr, and the addresses differ: give each notifier a Shoutrrr address on the Notifiers page of the household, and switch it on. The events of Mealie's data pages (migrations, exports, imports) are not sent here.
- A household gets at most 50 recipe actions, 20 webhooks and 20 notifiers, the limits of this server. The report counts the rest.

Not copied in this version: invites, API tokens, AI providers and profile pictures. The report at the end counts the rows of each. The plan is to add each kind with its feature, and to run the import one more time on an empty database at the cutover.

## Layout

| Path                    | Contents                                                               |
| ----------------------- | ---------------------------------------------------------------------- |
| `cmd/mealie`            | Server entry point                                                     |
| `cmd/mealie-import`     | Copies a Mealie 3.33 backup into this server                           |
| `cmd/openapi`           | Writes the OpenAPI spec to stdout                                      |
| `db/migrations`         | goose SQL migrations, applied at startup                               |
| `db/queries`            | SQL queries for sqlc                                                   |
| `internal/api`          | API operations (Huma)                                                  |
| `internal/server`       | Router and middleware (standard library ServeMux)                      |
| `internal/auth`         | Passwords, sessions, API tokens, invites and resets                    |
| `internal/avatar`       | Pictures of users, kept in the database                                |
| `internal/admin`        | Work of the instance admin: people, groups, households, clean-up       |
| `internal/backup`       | Backups of the whole server, and restore                               |
| `internal/mail`         | SMTP sender                                                            |
| `internal/slug`         | URL slugs for group and household names                                |
| `internal/catalog`      | Tags, categories, tools, labels, units and foods                       |
| `internal/ingredient`   | Reads ingredient lines into quantity, unit, food and note              |
| `internal/seed`         | Starter foods, labels and units in 42 languages (Mealie's seed files)  |
| `internal/recipes`      | Recipes: content, permissions, search, sort and paging                 |
| `internal/media`        | Recipe images (libvips tools) and attached files on disk               |
| `internal/scrape`       | Makes a recipe from a web page or from pasted HTML or JSON             |
| `internal/safehttp`     | Gets pages for imports and refuses addresses that are not public       |
| `internal/cookbooks`    | Cookbooks: named filters on the recipes of the group                   |
| `internal/social`       | Favorites, ratings, comments and the timeline of the recipes           |
| `internal/sharing`      | Share links and the public data of a group                             |
| `internal/integrations` | Recipe actions, webhooks that get the meal plan of the day, notifiers  |
| `internal/planner`      | The meal plan of a household and its rules for random recipes          |
| `internal/shopping`     | Shopping lists: items that merge, unit conversion, recipes on a list   |
| `internal/imports`      | Imports addresses and uploaded files in the background (River workers) |
| `internal/recipezip`    | Recipe files: the export format, its reader and the Mealie 3 reader    |
| `internal/zipsafe`      | Opens zip files from people with limits on entries and sizes           |
| `internal/doctext`      | Gives the text of PDF, DOCX, ODT, RTF and HTML documents               |
| `internal/ai`           | Client for an OpenAI-compatible API: recipes, photos, speech           |
| `internal/aiimport`     | Makes a recipe from photos, a document, a video or a page with a model |
| `internal/video`        | Gets the text and the sound of a video with yt-dlp                     |
| `internal/mealieimport` | Reads a Mealie 3.33 backup for `cmd/mealie-import`                     |
| `internal/filter`       | The filter language of list endpoints                                  |
| `internal/store`        | Code that sqlc generates. Do not edit                                  |
| `internal/database`     | Connection pool and migrations, including River's tables               |
| `internal/web`          | Serves the embedded UI build                                           |
| `internal/testdb`       | Starts PostgreSQL in a container for tests                             |

## Generated code

After you change a migration, a query or an API operation, run:

```sh
make generate
```

This updates `internal/store`, `openapi.json` and `../web/src/lib/api/schema.d.ts`. Commit the results.

## Test

```sh
make test         # all tests; the database tests start PostgreSQL with testcontainers
make test-short   # skip the tests that need Docker
make check        # gofmt, vet and all tests
```

## Build and deploy

```sh
make build                                                       # bin/mealie, with the UI embedded
docker build -f server/Dockerfile -t mealie .                     # from the repository root
```

Deploys follow the homelab flow. Woodpecker (`.woodpecker.yml`) runs the checks on every push. A `vX.Y.Z` tag builds the image and pushes it to `10.0.2.166:5000/goatcheese/mealie`. Dockhand runs it from the root `docker-compose.yml`. See `mealie-context.md` in the repository root for the full bring-up checklist.

Endpoints for operations: `GET /health` (Docker health check) and `GET /api/v1/health`.
