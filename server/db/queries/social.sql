-- name: SetRecipeRating :exec
-- A rating of NULL takes the rating away.
INSERT INTO recipe_marks (user_id, recipe_id, group_id, rating)
VALUES (@user_id, @recipe_id, @group_id, sqlc.narg('rating'))
ON CONFLICT (user_id, recipe_id) DO UPDATE SET rating = EXCLUDED.rating, updated_at = now();

-- name: SetRecipeFavorite :exec
INSERT INTO recipe_marks (user_id, recipe_id, group_id, favorite)
VALUES (@user_id, @recipe_id, @group_id, @favorite)
ON CONFLICT (user_id, recipe_id) DO UPDATE SET favorite = EXCLUDED.favorite, updated_at = now();

-- name: ListRecipeMarks :many
-- The marks of some recipes, for one person and the household of that
-- person. A recipe that the group does not have is not in the answer.
SELECT r.id,
    -- 0 when nobody gave a rating. See rating_count.
    (SELECT coalesce(avg(m.rating), 0) FROM recipe_marks m WHERE m.recipe_id = r.id)::float8 AS rating,
    (SELECT count(m.rating) FROM recipe_marks m WHERE m.recipe_id = r.id)::int AS rating_count,
    me.rating AS my_rating,
    coalesce(me.favorite, false)::bool AS favorite,
    -- The start of 1970 when the household never made it. See times_made.
    (SELECT coalesce(max(e.happened_at), 'epoch') FROM recipe_events e
        WHERE e.recipe_id = r.id AND e.household_id = @household_id AND e.kind = 'made')::timestamptz AS last_made,
    (SELECT count(*) FROM recipe_events e
        WHERE e.recipe_id = r.id AND e.household_id = @household_id AND e.kind = 'made')::int AS times_made
FROM recipes r
LEFT JOIN recipe_marks me ON me.recipe_id = r.id AND me.user_id = @user_id
WHERE r.group_id = @group_id AND r.id = ANY(@ids::uuid[]);

-- name: ListRecipeComments :many
SELECT c.*, coalesce(nullif(u.full_name, ''), u.username, '')::text AS user_name
FROM recipe_comments c
LEFT JOIN users u ON u.id = c.user_id
WHERE c.recipe_id = @recipe_id AND c.group_id = @group_id
ORDER BY c.created_at, c.id;

-- name: GetRecipeComment :one
SELECT c.*, coalesce(nullif(u.full_name, ''), u.username, '')::text AS user_name
FROM recipe_comments c
LEFT JOIN users u ON u.id = c.user_id
WHERE c.id = @id AND c.group_id = @group_id;

-- name: CountRecipeComments :one
SELECT count(*) FROM recipe_comments WHERE recipe_id = $1;

-- name: CreateRecipeComment :one
INSERT INTO recipe_comments (group_id, recipe_id, user_id, body)
VALUES (@group_id, @recipe_id, @user_id, @body)
RETURNING id;

-- name: UpdateRecipeComment :execrows
UPDATE recipe_comments SET body = @body, updated_at = now() WHERE id = @id;

-- name: DeleteRecipeComment :execrows
DELETE FROM recipe_comments WHERE id = @id;

-- name: ListTimeline :many
-- The timeline of a group, newest first: the entries of the recipes, and
-- one 'created' entry for each recipe, with the id of the recipe. The
-- person of a 'created' entry is the owner of the recipe.
SELECT x.id, x.recipe_id, x.household_id, x.user_id, x.kind, x.meal, x.message,
    x.happened_at, x.created_at, x.updated_at,
    coalesce(nullif(u.full_name, ''), u.username, '')::text AS user_name,
    h.name AS household_name
FROM (
    SELECT e.id, e.recipe_id, e.household_id, e.user_id, e.kind, e.meal, e.message,
        e.happened_at, e.created_at, e.updated_at
    FROM recipe_events e
    WHERE e.group_id = @group_id
    UNION ALL
    SELECT r.id, r.id, r.household_id, r.user_id, 'created', NULL, '',
        r.created_at, r.created_at, r.created_at
    FROM recipes r
    WHERE r.group_id = @group_id
) x
JOIN households h ON h.id = x.household_id
LEFT JOIN users u ON u.id = x.user_id
WHERE (sqlc.narg('recipe_id')::uuid IS NULL OR x.recipe_id = sqlc.narg('recipe_id'))
  AND (sqlc.narg('household_id')::uuid IS NULL OR x.household_id = sqlc.narg('household_id'))
  AND (sqlc.narg('kinds')::text[] IS NULL OR x.kind = ANY(sqlc.narg('kinds')::text[]))
  AND (sqlc.narg('before_time')::timestamptz IS NULL
       OR (x.happened_at, x.id) < (sqlc.narg('before_time')::timestamptz, @before_id::uuid))
ORDER BY x.happened_at DESC, x.id DESC
LIMIT @count;

-- name: GetRecipeEvent :one
SELECT e.*, coalesce(nullif(u.full_name, ''), u.username, '')::text AS user_name, h.name AS household_name
FROM recipe_events e
JOIN households h ON h.id = e.household_id
LEFT JOIN users u ON u.id = e.user_id
WHERE e.id = @id AND e.group_id = @group_id;

-- name: CountRecipeEvents :one
SELECT count(*) FROM recipe_events WHERE recipe_id = $1 AND household_id = $2;

-- name: CreateRecipeEvent :one
INSERT INTO recipe_events (group_id, recipe_id, household_id, user_id, kind, meal, message, happened_at)
VALUES (@group_id, @recipe_id, @household_id, @user_id, @kind, @meal, @message, @happened_at)
RETURNING id;

-- name: UpdateRecipeEvent :execrows
UPDATE recipe_events
SET meal = @meal, message = @message, happened_at = @happened_at, updated_at = now()
WHERE id = @id;

-- name: DeleteRecipeEvent :execrows
DELETE FROM recipe_events WHERE id = @id;

-- name: ListPlannedMealsToLog :many
-- The entries of the meal plan whose day is over and that the server did
-- not look at yet. An entry for a whole week has no day, so it is not here.
-- Two servers that ask at the same time get different rows.
SELECT e.id, e.group_id, e.household_id, e.user_id, e.recipe_id, e.day, e.entry_type
FROM meal_plan_entries e
WHERE e.made_logged_at IS NULL
  AND e.end_day IS NULL
  AND e.day >= sqlc.arg(since)::date
  AND e.day < sqlc.arg(today)::date
ORDER BY e.day, e.household_id, e.position, e.id
LIMIT sqlc.arg(max_rows)
FOR UPDATE SKIP LOCKED;

-- name: MarkPlannedMealsLogged :exec
UPDATE meal_plan_entries SET made_logged_at = now() WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: RecipeMadeBetween :one
-- Whether the household has a "made" entry for the recipe in the time span.
SELECT EXISTS (
    SELECT 1 FROM recipe_events
    WHERE recipe_id = @recipe_id AND household_id = @household_id AND kind = 'made'
      AND happened_at >= sqlc.arg(start_time) AND happened_at < sqlc.arg(end_time)
);
