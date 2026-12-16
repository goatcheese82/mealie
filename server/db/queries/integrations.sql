-- name: LockIntegrations :exec
-- One change at a time for the actions and webhooks of a household, so two
-- requests cannot both pass the count.
SELECT pg_advisory_xact_lock(hashtextextended('integrations:' || sqlc.arg(household_id)::uuid::text, 0));

-- name: ListRecipeActions :many
SELECT * FROM recipe_actions WHERE household_id = @household_id ORDER BY lower(title), id;

-- name: GetRecipeAction :one
SELECT * FROM recipe_actions WHERE id = @id AND household_id = @household_id;

-- name: CountRecipeActions :one
SELECT count(*) FROM recipe_actions WHERE household_id = @household_id;

-- name: CreateRecipeAction :one
INSERT INTO recipe_actions (group_id, household_id, kind, title, url)
VALUES (@group_id, @household_id, @kind, @title, @url)
RETURNING *;

-- name: UpdateRecipeAction :one
UPDATE recipe_actions SET kind = @kind, title = @title, url = @url, updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: DeleteRecipeAction :execrows
DELETE FROM recipe_actions WHERE id = @id AND household_id = @household_id;

-- name: ListWebhooks :many
SELECT * FROM webhooks WHERE household_id = @household_id ORDER BY run_minute, lower(name), id;

-- name: GetWebhook :one
SELECT * FROM webhooks WHERE id = @id AND household_id = @household_id;

-- name: GetWebhookForJob :one
-- The webhook for the worker that sends. A webhook that is off, or gone,
-- gets nothing.
SELECT * FROM webhooks WHERE id = @id AND enabled;

-- name: CountWebhooks :one
SELECT count(*) FROM webhooks WHERE household_id = @household_id;

-- name: CreateWebhook :one
INSERT INTO webhooks (group_id, household_id, name, url, enabled, run_minute, last_run_on)
VALUES (@group_id, @household_id, @name, @url, @enabled, @run_minute, sqlc.narg(last_run_on))
RETURNING *;

-- name: UpdateWebhook :one
UPDATE webhooks
SET name = @name, url = @url, enabled = @enabled, run_minute = @run_minute, last_run_on = sqlc.narg(last_run_on),
    updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: DeleteWebhook :execrows
DELETE FROM webhooks WHERE id = @id AND household_id = @household_id;

-- name: ClaimDueWebhooks :many
-- The webhooks whose time of day has come and that the server did not
-- look at for this day. The server marks them, so each webhook is here one
-- time a day.
UPDATE webhooks w
SET last_run_on = @today::date
FROM households h
WHERE h.id = w.household_id
  AND w.enabled AND w.run_minute <= @minute::int
  AND (w.last_run_on IS NULL OR w.last_run_on < @today::date)
RETURNING sqlc.embed(w), h.name AS household_name;

-- name: SetWebhookResult :exec
-- How a send to the webhook ended.
UPDATE webhooks SET last_sent_at = @sent_at, last_problem = @problem, last_status = @status WHERE id = @id;

-- name: ListNotifiers :many
SELECT * FROM notifiers WHERE household_id = @household_id ORDER BY lower(name), id;

-- name: GetNotifier :one
SELECT * FROM notifiers WHERE id = @id AND household_id = @household_id;

-- name: GetNotifierForJob :one
-- The notifier for the worker that sends. A notifier that is off, or
-- gone, gets nothing.
SELECT * FROM notifiers WHERE id = @id AND enabled;

-- name: CountNotifiers :one
SELECT count(*) FROM notifiers WHERE household_id = @household_id;

-- name: CreateNotifier :one
INSERT INTO notifiers (group_id, household_id, name, url, enabled, events)
VALUES (@group_id, @household_id, @name, @url, @enabled, @events)
RETURNING *;

-- name: UpdateNotifier :one
-- An empty @url keeps the address.
UPDATE notifiers
SET name = @name, url = CASE WHEN @url::text = '' THEN url ELSE @url::text END, enabled = @enabled, events = @events,
    updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: DeleteNotifier :execrows
DELETE FROM notifiers WHERE id = @id AND household_id = @household_id;

-- name: ListNotifierIDsForEvent :many
-- The notifiers of a household that are on and want a kind of event.
SELECT id FROM notifiers
WHERE household_id = @household_id AND enabled AND @event::text = ANY (events)
ORDER BY id;

-- name: SetNotifierResult :exec
-- How a message to the notifier ended.
UPDATE notifiers SET last_sent_at = @sent_at, last_problem = @problem, last_detail = @detail WHERE id = @id;

-- name: GetUserFullName :one
-- The name of a person in messages: the full name, or the user name when
-- the account has none.
SELECT COALESCE(NULLIF(btrim(full_name), ''), username)::text FROM users WHERE id = @id;
