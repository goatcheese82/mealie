-- name: GetTodoAccount :one
SELECT * FROM todo_accounts WHERE household_id = @household_id;

-- name: UpsertTodoAccount :one
-- Connects an account to a household. A household that has one already
-- keeps its links only when it is the same account of Microsoft: the
-- caller deletes the old one first when it is another.
INSERT INTO todo_accounts (group_id, household_id, user_id, account_name, subject, refresh_token)
VALUES (@group_id, @household_id, sqlc.narg(user_id), @account_name, @subject, @refresh_token)
ON CONFLICT (household_id) DO UPDATE
SET user_id = EXCLUDED.user_id, account_name = EXCLUDED.account_name, subject = EXCLUDED.subject,
    refresh_token = EXCLUDED.refresh_token, problem = '', updated_at = now()
RETURNING *;

-- name: LockTodoAccounts :exec
-- One change at a time for the account and the links of a household.
SELECT pg_advisory_xact_lock(hashtextextended('todo:' || sqlc.arg(household_id)::uuid::text, 0));

-- name: SetTodoAccountToken :exec
-- Microsoft gives a new refresh token with an access token.
UPDATE todo_accounts SET refresh_token = @refresh_token, problem = '', updated_at = now() WHERE id = @id;

-- name: SetTodoAccountProblem :exec
UPDATE todo_accounts SET problem = @problem, updated_at = now() WHERE id = @id;

-- name: DeleteTodoAccount :one
-- The links of the account go with it.
DELETE FROM todo_accounts WHERE household_id = @household_id RETURNING *;

-- name: ListTodoLinks :many
SELECT sqlc.embed(l), s.name AS list_name
FROM todo_links l
JOIN shopping_lists s ON s.id = l.list_id
WHERE l.household_id = @household_id
ORDER BY lower(s.name), l.id;

-- name: GetTodoLink :one
SELECT sqlc.embed(l), s.name AS list_name
FROM todo_links l
JOIN shopping_lists s ON s.id = l.list_id
WHERE l.id = @id AND l.household_id = @household_id;

-- name: CreateTodoLink :one
-- The shopping list must be of the household. No row: it is not.
INSERT INTO todo_links (group_id, household_id, account_id, list_id, todo_list_id, todo_list_name)
SELECT s.group_id, s.household_id, @account_id, s.id, @todo_list_id, @todo_list_name
FROM shopping_lists s
WHERE s.id = @list_id AND s.household_id = @household_id
RETURNING *;

-- name: DeleteTodoLink :one
DELETE FROM todo_links WHERE id = @id AND household_id = @household_id RETURNING *;

-- name: GetTodoLinkForSync :one
-- A link for the worker, with the account and the state of its shopping list.
SELECT sqlc.embed(l), sqlc.embed(a), s.updated_at AS list_updated_at
FROM todo_links l
JOIN todo_accounts a ON a.id = l.account_id
JOIN shopping_lists s ON s.id = l.list_id
WHERE l.id = @id;

-- name: ListTodoLinksForSync :many
-- All links, for the worker that looks at them from time to time.
SELECT sqlc.embed(l), a.problem AS account_problem, s.updated_at AS list_updated_at
FROM todo_links l
JOIN todo_accounts a ON a.id = l.account_id
JOIN shopping_lists s ON s.id = l.list_id
ORDER BY l.id;

-- name: GetTodoLinkIDByList :one
SELECT id FROM todo_links WHERE list_id = @list_id;

-- name: GetTodoLinkBySubscription :one
-- The link that a message of Microsoft is for.
SELECT id, subscription_secret FROM todo_links WHERE subscription_id = @subscription_id AND subscription_id <> '';

-- name: SetTodoLinkResult :exec
-- Writes down how a look ended. delta_link and list_seen_at stay as they
-- are when the look had a problem, so the next look sees the same changes.
UPDATE todo_links
SET checked_at = now(),
    synced_at = CASE WHEN @problem::text = '' THEN now() ELSE synced_at END,
    delta_link = CASE WHEN sqlc.arg(keep_state)::boolean THEN delta_link ELSE @delta_link END,
    list_seen_at = CASE WHEN sqlc.arg(keep_state)::boolean THEN list_seen_at ELSE sqlc.narg(list_seen_at) END,
    problem = @problem,
    detail = @detail
WHERE id = @id;

-- name: SetTodoLinkSubscription :exec
UPDATE todo_links
SET subscription_id = @subscription_id, subscription_secret = @subscription_secret,
    subscription_expires_at = sqlc.narg(subscription_expires_at), subscription_tried_at = now()
WHERE id = @id;

-- name: ListTodoPairs :many
SELECT * FROM todo_pairs WHERE link_id = @link_id ORDER BY task_id;

-- name: DeleteTodoPairs :exec
DELETE FROM todo_pairs WHERE link_id = @link_id;

-- name: InsertTodoPairs :exec
-- rows is a JSON array of objects with task_id, item_id, item_text,
-- task_text and done.
INSERT INTO todo_pairs (link_id, task_id, item_id, item_text, task_text, done)
SELECT @link_id, r.task_id, r.item_id, r.item_text, r.task_text, r.done
FROM jsonb_to_recordset(@rows::jsonb) AS r(task_id text, item_id uuid, item_text text, task_text text, done boolean);
