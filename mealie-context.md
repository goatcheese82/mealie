# Mealie (Go + Svelte) — Deployment Context

## Purpose

How the Go and Svelte rewrite of Mealie is built, shipped and run on the homelab. It follows `homelab-devops-context.md`. This file records only what is specific to Mealie and where it differs from the Tapbox defaults.

## Service summary

| Item | Value |
| --- | --- |
| Service | `mealie` (one image: Go API plus the embedded Svelte UI) |
| Image | `10.0.2.166:5000/goatcheese/mealie` (`:latest` and `:vX.Y.Z`) |
| Host | Voltron, one Dockhand stack from the root `docker-compose.yml` |
| Port | `9090` on Voltron and in the container (9000 is taken on Voltron) |
| Database | pg18 on Unraid, database `mealie-go`, role `mealie_go`. The old Mealie has its own database, often named `mealie`, on the same server: never drop that one |
| Files | `/mnt/tower/appdata/mealie-go/data` mounted at `/mnt/data` (`/mnt/user/appdata/mealie-go/data` on Unraid). The old Mealie keeps its files in `appdata/mealie`: never delete that folder |
| Health | `GET /health` (also `GET /api/v1/health`) |
| Browser access | Cloudflare Tunnel, for example `mealie.euphoriatech.xyz` → `http://10.0.2.166:9090` |
| Source | `server/` (Go), `web/` (SvelteKit) |

## Environment variables (set in Dockhand)

| Variable | Required | Example |
| --- | --- | --- |
| `DATABASE_URL` | Yes | `postgresql://mealie_go:PW@10.0.2.8:5432/mealie-go?sslmode=disable` |
| `BASE_URL` | Yes | `https://mealie.euphoriatech.xyz` |
| `PORT` | No, set in compose | `9090` |
| `DATA_DIR` | No, set in compose | `/mnt/data` |
| `LOG_LEVEL` | No | `info` |
| `LOG_FORMAT` | No, set in compose | `json` |
| `TZ` | No | `America/New_York`. A day of the meal plan ends at midnight here, and the webhook times are in this zone. Default `UTC` |
| `ALLOW_SIGNUP` | No | `false`. When `true`, anyone can create an account and a new group without an invite |
| `SESSION_DAYS` | No | `30`. A browser session ends this many days after its last use |
| `MAX_LOGIN_ATTEMPTS` | No | `5`. Failed logins in a row that lock an account |
| `LOCKOUT_HOURS` | No | `24`. How long a locked account stays locked. An admin can unlock it sooner |
| `SMTP_HOST` | No | Empty turns email off. Then invite and reset links show on screen for you to pass on |
| `SMTP_PORT` | No | `587` |
| `SMTP_USER` | No | |
| `SMTP_PASSWORD` | No | Secret: Dockhand env editor only |
| `SMTP_FROM` | No | `mealie@euphoriatech.xyz` |
| `SMTP_SECURITY` | No | `starttls`, `tls` (port 465) or `none` |
| `HTTP_ALLOW_HOSTS` | No | Empty. Host names, addresses or ranges on the LAN that a recipe import can read, with commas: `recipes.lan,10.0.2.50` |
| `HTTP_DENY_HOSTS` | No | Empty. Hosts that the server must never read or send to. Wins over the allow list |
| `NOTIFIER_SERVICES` | No | Empty allows all. Shoutrrr services that notifiers can use, with commas: `ntfy,discord` |
| `AI_MODEL` | No | Empty turns the AI imports off. The model that makes a recipe from text, for example the name of a chat model of your provider |
| `AI_BASE_URL` | No | `https://api.openai.com/v1`. An API that works as the OpenAI chat completions API does. A server on the LAN works too, for example `http://10.0.2.50:11434/v1` |
| `AI_API_KEY` | No | Secret: Dockhand env editor only |
| `AI_IMAGE_MODEL` | No | Empty turns the import of photos off. A model that reads pictures |
| `AI_AUDIO_MODEL` | No | Empty. A model that writes down speech, for videos without subtitles |
| `AI_IMAGE_BASE_URL`, `AI_IMAGE_API_KEY` | No | Empty. Only when the image model is at another provider than the text model. The key is a secret |
| `AI_AUDIO_BASE_URL`, `AI_AUDIO_API_KEY` | No | Empty. Only when the audio model is at another provider. The key is a secret |
| `AI_TIMEOUT_SECONDS` | No | `300`. The longest time for one request to a model |
| `YTDLP_COOKIES_FILE` | No | Empty. A cookie file under `/mnt/data` for video sites that want a sign-in |

The compose file uses `${VAR:?...}` for the required ones, so the stack refuses to start without them. It passes every other variable through, so a variable set in Dockhand reaches the container. An empty value means the default.

### Microsoft To Do (optional)

A household can keep a shopping list and a list of Microsoft To Do the same. The server needs an app registration of Microsoft for it. `server/README.md` ("Microsoft To Do") has the steps. The redirect URI there is `https://mealie.euphoriatech.xyz/api/v1/microsoft-todo/callback`.

| Variable | Default | Use |
| --- | --- | --- |
| `MSTODO_CLIENT_ID` | Empty: the link is off | The client id of the app registration |
| `MSTODO_CLIENT_SECRET` | Empty | The value of its client secret. It goes in Dockhand's env editor only |
| `MSTODO_TENANT` | `common` | `common` takes personal and work accounts |

### Sign-in with LDAP, OpenID Connect or a reverse proxy (optional)

All three are off by default, and passwords always work. A person without an account gets one on the first sign-in, in the household of `DEFAULT_GROUP` and `DEFAULT_HOUSEHOLD`. An existing account is found by its username or email, so imported people can use these too. `server/README.md` ("LDAP, OpenID Connect and a reverse proxy") has the details.

| Variable | Default | Use |
| --- | --- | --- |
| `DEFAULT_GROUP`, `DEFAULT_HOUSEHOLD` | Empty: the oldest group and its oldest household | Where new people from these sign-ins go |
| `OIDC_AUTH_ENABLED` | `false` | Sign in with an OpenID Connect provider, such as Authentik, Authelia or Keycloak |
| `OIDC_CONFIGURATION_URL` | Empty | The issuer, for example `https://auth.example.com/application/o/mealie/` (Authentik) |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | Empty | The client at the provider. The secret goes in Dockhand's env editor only |
| `OIDC_PROVIDER_NAME` | `OAuth` | The name on the sign-in button |
| `OIDC_SIGNUP_ENABLED` | `true` | Make accounts for new people |
| `OIDC_REQUIRES_EMAIL_VERIFICATION` | `true` | Refuse an email that the provider did not verify |
| `OIDC_USER_GROUP`, `OIDC_ADMIN_GROUP` | Empty | Provider groups that may sign in, and that are admins |
| `OIDC_USER_CLAIM`, `OIDC_NAME_CLAIM`, `OIDC_GROUPS_CLAIM` | `email`, `name`, `groups` | The claims that find the account, give the name and list the groups |
| `OIDC_SCOPES_OVERRIDE` | `openid profile email [groups]` | Other scopes, with spaces |
| `OIDC_AUTO_REDIRECT` | `false` | Go straight to the provider. `/login?direct=1` still shows the password form |
| `OIDC_TLS_CACERTFILE` | Empty | A PEM file of a private CA, under `/mnt/data` |
| `LDAP_AUTH_ENABLED` | `false` | Check passwords with an LDAP directory |
| `LDAP_SERVER_URL` | Empty | `ldap://host:389` or `ldaps://host:636` |
| `LDAP_ENABLE_STARTTLS` | `false` | Upgrade an `ldap://` connection to TLS |
| `LDAP_TLS_CACERTFILE`, `LDAP_TLS_INSECURE` | Empty, `false` | A PEM file of a private CA under `/mnt/data`; or no certificate check |
| `LDAP_BASE_DN` | Empty | Where the people are: `ou=people,dc=example,dc=org` |
| `LDAP_QUERY_BIND`, `LDAP_QUERY_PASSWORD` | Empty | The search account. Empty: an anonymous search. The password is a secret |
| `LDAP_USER_FILTER`, `LDAP_ADMIN_FILTER` | Empty | Who may sign in, and who is an admin |
| `LDAP_ID_ATTRIBUTE`, `LDAP_MAIL_ATTRIBUTE`, `LDAP_NAME_ATTRIBUTE` | `uid`, `mail`, `name` | The username, email and full name. OpenLDAP has `cn` for the name |
| `REVERSE_PROXY_AUTH_ENABLED` | `false` | Trust a proxy that names the person in a header |
| `REVERSE_PROXY_AUTH_HEADER` | `X-Forwarded-User` | The header with the username or email |
| `REVERSE_PROXY_AUTH_SECRET` | Empty | Required when on, 16 characters or more. The proxy sends it with each request. A secret |
| `REVERSE_PROXY_AUTH_SECRET_HEADER` | `X-Mealie-Reverse-Proxy-Secret` | The header of the secret |
| `REVERSE_PROXY_AUTH_SIGNUP_ENABLED` | `false` | Make accounts for new people |

For OpenID Connect, set the redirect URI at the provider to `BASE_URL/api/v1/auth/oidc/callback`, for example `https://mealie.euphoriatech.xyz/api/v1/auth/oidc/callback`. The server refuses to start when a sign-in method is on and a setting that it needs is missing, and the log says which one. Admin, Server lists the methods that are on.

## Pipeline

- Push to any branch: Woodpecker runs `go vet`, `go build` and `go test -short` in `server/`, and `npm ci`, lint, `svelte-check` and the unit tests in `web/`.
- Tag `vX.Y.Z`: Woodpecker builds `server/Dockerfile` (context is the repository root) with `plugins/docker` and pushes to the registry.
- The image build runs `svelte-check`, `go vet` and `go test -short`, so a failing check stops the image.
- `go test -short` skips the database tests, because they start PostgreSQL with testcontainers and Woodpecker has no Docker socket. Run `make test` on the dev machine to include them.
- Migrations run on container start. Look for `applied migration` in the logs.

## First sign-in

On a new database every page sends you to `/setup`. The form there makes the first group, household and admin account. After that, `/setup` refuses, and new people join with an invite link from the Household page. An admin can unlock an account or make a reset link on the Admin, People page.

## Bring-up checklist

1. **[dev]** Put the repository in Gitea (push a mirror of `mealie-next`), then activate it in Woodpecker and mark it **Trusted**.
2. **[Unraid]** Create the database and role in pg18:

    ```sql
    CREATE DATABASE "mealie-go";
    CREATE USER mealie_go WITH PASSWORD '...';
    GRANT ALL PRIVILEGES ON DATABASE "mealie-go" TO mealie_go;
    \c mealie-go
    GRANT ALL ON SCHEMA public TO mealie_go;
    ```

    The first migration creates the `pg_trgm` and `unaccent` extensions. Both are trusted extensions, so the `mealie_go` role can create them with the grants above.
3. **[Unraid]** Create the data directory:

    ```bash
    mkdir -p /mnt/user/appdata/mealie-go/data
    chown -R 99:100 /mnt/user/appdata/mealie-go/data
    chmod -R 775 /mnt/user/appdata/mealie-go/data
    ```

4. **[Voltron]** Check that port 9090 is free: `docker ps --format 'table {{.Names}}\t{{.Ports}}'`. If it is not, change both sides of the port mapping and `PORT` in `docker-compose.yml`.
5. **[dev]** Push to Gitea and confirm the Woodpecker checks are green.
6. **[dev]** Tag and push: `git tag v0.1.0; git push origin v0.1.0`. Confirm the image: `curl -s http://10.0.2.166:5000/v2/goatcheese/mealie/tags/list`.
7. **Dockhand:** create the `mealie` stack from `docker-compose.yml`, set `DATABASE_URL` and `BASE_URL`, and deploy.
8. **Cloudflare:** add the tunnel route to `http://10.0.2.166:9090`.
9. **[Voltron]** Post-deploy ritual:

    ```bash
    docker logs -f mealie            # 30 seconds or more; expect "applied migration" and "starting mealie"
    curl -s http://10.0.2.166:9090/health
    docker exec mealie id            # expect uid=1000
    docker exec mealie sh -c 'touch /mnt/data/test && rm /mnt/data/test && echo OK || echo FAIL'
    ```

## Import the data of the old Mealie

The image has `/mealie-import`. It copies a backup of Mealie 3.33 into the new database and data folder: users, foods, units, labels, tags and recipes with their images and files. `server/README.md` has the full list and the rules. Do this before anyone makes an account on `/setup`, because the import needs an empty database.

1. **Old Mealie, in the browser:** update it to 3.33, then make a backup under Settings, Backups, and download the zip file.
2. **[dev]** Copy the zip file to Voltron, for example `scp mealie_backup.zip voltron:/tmp/mealie_backup.zip`.
3. **[Voltron]** Put it in the container and try the import. A dry run keeps nothing:

    ```bash
    docker cp /tmp/mealie_backup.zip mealie:/tmp/backup.zip
    docker exec mealie /mealie-import -dry-run /tmp/backup.zip
    ```

4. **[Voltron]** Read the warnings. Then run it:

    ```bash
    docker exec mealie /mealie-import /tmp/backup.zip
    ```

5. **[Voltron]** Delete the copies. A backup holds the secret keys of the old instance and the password hashes:

    ```bash
    docker exec mealie rm /tmp/backup.zip
    rm /tmp/mealie_backup.zip
    ```

6. Sign in with an email address and password from the old Mealie, and open some recipes.

If the import says that the database is not empty, the database has an account already. To start again, stop the stack in Dockhand. On **[Unraid]**, drop the new database with `DROP DATABASE "mealie-go";`, create it again with step 2 of the bring-up checklist, and delete `/mnt/user/appdata/mealie-go/data/recipes`. Then deploy the stack again. Drop only `mealie-go`, never the database of the old Mealie. This deletes all data of the new Mealie, so do it only when that data is of no use.

## Where Mealie differs from the Tapbox defaults

| Tapbox default | Mealie | Why |
| --- | --- | --- |
| No router library | Stdlib `http.ServeMux`, with Huma on top for the API | Huma generates the OpenAPI spec that types the Svelte client. It uses the stdlib mux through its `humago` adapter |
| SvelteKit `adapter-node` as its own service | `adapter-static` SPA embedded in the Go binary | One image and one stack, the same as upstream Mealie. No SvelteKit server, so no `PROTOCOL_HEADER` or `BODY_SIZE_LIMIT` settings |
| Custom components, no UI kit | shadcn-svelte (components copied into the repo) | Chosen for this project |
| `MIGRATIONS_DIR` with `.sql` files on disk | goose with the `.sql` files embedded from `server/db/migrations` | The embed is in `server/db`, so it does not need a parent folder. Migrations still run on start and are tracked |
| Two-stage Alpine Dockerfile | Three stages: Node (UI), Go, Alpine runtime | The Go binary embeds the UI build |
| Runtime image has only the binary | Runtime has `vips-tools`, `vips-heif`, `poppler-utils` and `yt-dlp` | Recipe images, PDF import and video recipes |

## Cut over from the old Mealie

The import copies the old data one time. A change in the old Mealie after the import does not come across. So the old Mealie stays the place of record until the switch.

1. **Trial.** Deploy the new server next to the old Mealie, on its own port and tunnel host name, for example `mealie-next.euphoriatech.xyz`. Import a backup as in "Import the data of the old Mealie". Keep the old Mealie running as it is.
2. **Use it for a while.** Each person signs in with their old email and password. Check these, and write down what is wrong or missing:
    - Recipes open with their images, files, notes and nutrition. Search and the filters find what you expect.
    - Meal plans and their rules, the shopping lists with their labels, and the cookbooks are there.
    - An import from a web page works, and "Read the ingredients" in the editor fills in the units and foods.
    - The calendar feed, the share links, the webhooks and the notifiers work. Notifiers come across switched off, with their Apprise addresses: give each a Shoutrrr address on the Notifiers page, then switch it on.
    - Admin, Backups makes a backup, and the backup downloads.
3. **Switch.**
    1. Tell the household to stop using the old Mealie.
    2. **Old Mealie, in the browser:** make a last backup and download it.
    3. Start the new database again and import the last backup. The last paragraph of "Import the data of the old Mealie" has the steps.
    4. **Cloudflare:** point the main host name at `http://10.0.2.166:9090`. Remove the trial host name.
    5. **Dockhand:** stop the old Mealie stack. Do not delete its data folder or its database yet.
    6. **[dev]** Merge the pull request that removes the Python app from the repository.
4. **Clean up, a month later.** When nobody misses anything, delete the stack, the data folder and the database of the old Mealie. Check the names twice: the new server uses the database `mealie-go` and `/mnt/user/appdata/mealie-go/data`. Keep the last backup zip somewhere safe and private: it has the password hashes and the secret keys of the old instance.

If the trial goes wrong, nothing changes for the old Mealie. Stop the new stack, and keep using the old Mealie.

## Open items

- Choose the tunnel host names for the trial and after the switch.
- The registry image has not been built yet. The first tag build is the first full test of `server/Dockerfile`.
