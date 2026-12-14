-- name: LockMealPlan :exec
-- One change at a time for the plan of a household, so two requests
-- cannot give the same position.
SELECT pg_advisory_xact_lock(hashtextextended('meal_plan:' || sqlc.arg(household_id)::uuid::text, 0));

-- name: ListMealPlanEntries :many
-- The entries that are on a day of the range, or in a week that has a day
-- of the range.
SELECT * FROM meal_plan_entries
WHERE household_id = @household_id
  AND day <= sqlc.arg(to_day)::date
  AND coalesce(end_day, day) >= sqlc.arg(from_day)::date
ORDER BY day, (end_day IS NULL), position, id
LIMIT sqlc.arg(max_rows);

-- name: GetMealPlanEntry :one
SELECT * FROM meal_plan_entries WHERE id = @id AND household_id = @household_id;

-- name: ListMealPlanBucket :many
-- The entries of one list: a day, or the week that starts on a day.
SELECT id, entry_type, position FROM meal_plan_entries
WHERE household_id = @household_id AND day = @day AND (end_day IS NOT NULL) = sqlc.arg(week)::bool
ORDER BY position, id;

-- name: CreateMealPlanEntry :one
INSERT INTO meal_plan_entries (
    group_id, household_id, user_id, day, end_day, entry_type, position, title, note, recipe_id, recipe_scale
) VALUES (
    @group_id, @household_id, @user_id, @day, @end_day, @entry_type, @position, @title, @note, @recipe_id, @recipe_scale
)
RETURNING *;

-- name: UpdateMealPlanEntry :one
UPDATE meal_plan_entries
SET day = @day, end_day = @end_day, entry_type = @entry_type, position = @position, title = @title,
    note = @note, recipe_id = @recipe_id, recipe_scale = @recipe_scale, updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: DeleteMealPlanEntry :one
DELETE FROM meal_plan_entries WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: SetMealPlanPositions :exec
-- Gives each entry the place that it has in the list of ids.
UPDATE meal_plan_entries e
SET position = (o.ord - 1)::int
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS o(id, ord)
WHERE e.id = o.id AND e.household_id = @household_id AND e.position <> (o.ord - 1)::int;

-- name: ListMealPlanBuckets :many
-- All entries of the lists that a new order names.
SELECT e.id FROM meal_plan_entries e
JOIN jsonb_to_recordset(@lists::jsonb) AS b(day date, week bool)
  ON e.day = b.day AND (e.end_day IS NOT NULL) = b.week
WHERE e.household_id = @household_id;

-- name: PlaceMealPlanEntries :exec
-- Moves each entry to its list and its place.
UPDATE meal_plan_entries e
SET day = o.day,
    end_day = CASE WHEN o.week THEN o.day + 6 END,
    position = o.position
FROM jsonb_to_recordset(@rows::jsonb) AS o(id uuid, day date, week bool, position int)
WHERE e.id = o.id AND e.household_id = @household_id;

-- name: ListMealPlanRules :many
SELECT * FROM meal_plan_rules WHERE household_id = @household_id ORDER BY created_at, id;

-- name: ListMealPlanRulesFor :many
-- The rules for a meal on a weekday. Without a weekday, only the rules
-- for every day.
SELECT * FROM meal_plan_rules
WHERE household_id = @household_id
  AND (weekday IS NULL OR weekday = sqlc.narg(weekday)::text)
  AND (entry_type IS NULL OR entry_type = @entry_type)
ORDER BY created_at, id;

-- name: GetMealPlanRule :one
SELECT * FROM meal_plan_rules WHERE id = @id AND household_id = @household_id;

-- name: CountMealPlanRules :one
SELECT count(*) FROM meal_plan_rules WHERE household_id = @household_id;

-- name: CreateMealPlanRule :one
INSERT INTO meal_plan_rules (group_id, household_id, weekday, entry_type, filter)
VALUES (@group_id, @household_id, @weekday, @entry_type, @filter)
RETURNING *;

-- name: UpdateMealPlanRule :one
UPDATE meal_plan_rules
SET weekday = @weekday, entry_type = @entry_type, filter = @filter, updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: DeleteMealPlanRule :execrows
DELETE FROM meal_plan_rules WHERE id = @id AND household_id = @household_id;

-- name: GetMealPlanFeed :one
SELECT * FROM meal_plan_feeds WHERE household_id = @household_id;

-- name: SetMealPlanFeed :one
-- Makes the feed, or gives it a new token. The old address stops working.
INSERT INTO meal_plan_feeds (household_id, group_id, token, user_id)
VALUES (@household_id, @group_id, @token, @user_id)
ON CONFLICT (household_id) DO UPDATE
SET token = EXCLUDED.token, user_id = EXCLUDED.user_id, created_at = now()
RETURNING *;

-- name: DeleteMealPlanFeed :execrows
DELETE FROM meal_plan_feeds WHERE household_id = @household_id;

-- name: GetMealPlanFeedByToken :one
SELECT f.household_id, f.group_id, h.name AS household_name
FROM meal_plan_feeds f
JOIN households h ON h.id = f.household_id
WHERE f.token = @token;
