# Security policy

Only the latest version gets security fixes.

## Report a vulnerability

Use [private vulnerability reporting](../../security/advisories/new) on the Security tab of this repository. Do not open a public issue for a security report.

## Behavior by design

`server/README.md` tells about each of these and the settings that control them.

### The server sends requests to addresses that people choose

Recipe imports from an address, image downloads, webhooks, recipe actions and notifiers make the server send a request. `internal/safehttp` checks every request, also for notifier services that do not use HTTP, such as `smtp` and `mqtt`. It refuses loopback, private, link-local, carrier NAT, multicast and reserved addresses, unless the admin adds the host to `HTTP_ALLOW_HOSTS`. Hosts in `HTTP_DENY_HOSTS` are always refused.

Only a person who can manage the household can read and change webhooks and notifiers. Only a person who can organize can make, change and delete recipe actions.

The API has no rate limit. Use a reverse proxy to limit requests if you need to.

### Public recipes and calendar feeds need no sign-in

The image and the files of a public recipe load without a sign-in, so that public and shared pages work. For a recipe that is not public, these addresses answer 401 without a sign-in.

The calendar feed of a meal plan has a secret token in its address, because a calendar app cannot sign in. Anyone with the address can read the plan. A person who can manage the household can make a new address, which stops the old one.

## In scope

A report that shows a way around these controls is in scope. For example: a request to a refused address without an admin allowing it, or a change to webhooks or notifiers without the permission.
