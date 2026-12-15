-- An item that still waits six hours after its batch was made will not be
-- imported: the server stopped while it worked on it too many times. The
-- queries below show such an item as failed with the code "interrupted".

-- name: CreateImportBatch :one
INSERT INTO recipe_import_batches (group_id, household_id, user_id, import_tags, import_categories, use_ai, source)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: CreateImportItems :many
INSERT INTO recipe_import_items (batch_id, position, url, kind, status, error_code, finished_at)
SELECT @batch_id, i.position, i.url, @kind, i.status, i.error_code, CASE WHEN i.status = 'failed' THEN now() END
FROM jsonb_to_recordset(@rows::jsonb) AS i(position int, url text, status text, error_code text)
ORDER BY i.position
RETURNING id, status;

-- name: CreateImportFileItem :exec
-- The only item of a batch of uploaded files. The caller makes the id,
-- because the files are in a folder with that name before the row exists.
INSERT INTO recipe_import_items (id, batch_id, position, url, kind, files)
VALUES ($1, $2, 0, '', $3, $4);

-- name: CreateImportAppItems :exec
-- The recipes of the export file of an app. The caller makes the ids,
-- because the files of an item are in a folder with that name before the
-- row exists. A recipe that the server cannot read has no files and failed.
INSERT INTO recipe_import_items (id, batch_id, position, url, kind, files, status, error_code, finished_at)
SELECT i.id, @batch_id, i.position, i.url, 'app', i.files, i.status, i.error_code,
       CASE WHEN i.status = 'failed' THEN now() END
FROM jsonb_to_recordset(@rows::jsonb) AS i(id uuid, position int, url text, files text[], status text, error_code text)
ORDER BY i.position;

-- name: ListImportFileItems :many
-- The items of a batch that have files in the data folder.
SELECT i.id
FROM recipe_import_items i
JOIN recipe_import_batches b ON b.id = i.batch_id
WHERE b.id = $1 AND b.household_id = $2 AND b.group_id = $3 AND i.kind IN ('images', 'document', 'app');

-- name: ListWaitingImportFileItems :many
-- The items with files that a worker can still take.
SELECT i.id
FROM recipe_import_items i
JOIN recipe_import_batches b ON b.id = i.batch_id
WHERE i.kind IN ('images', 'document', 'app') AND i.status IN ('pending', 'running')
  AND b.created_at >= now() - interval '6 hours';

-- name: GetImportBatch :one
SELECT * FROM recipe_import_batches WHERE id = $1 AND household_id = $2 AND group_id = $3;

-- name: ListImportItems :many
SELECT i.id, i.url, i.kind, i.files,
       (CASE WHEN i.status IN ('pending', 'running') AND b.created_at < now() - interval '6 hours'
             THEN 'failed' ELSE i.status END)::text AS status,
       (CASE WHEN i.status IN ('pending', 'running') AND b.created_at < now() - interval '6 hours'
             THEN 'interrupted' ELSE i.error_code END)::text AS error_code,
       i.error_status, i.warnings, i.recipe_id, r.name AS recipe_name, r.slug AS recipe_slug
FROM recipe_import_items i
JOIN recipe_import_batches b ON b.id = i.batch_id
LEFT JOIN recipes r ON r.id = i.recipe_id
WHERE i.batch_id = $1
ORDER BY i.position;

-- name: ListImportBatches :many
SELECT b.id, b.created_at, b.import_tags, b.import_categories, b.use_ai, b.source,
       count(i.id)::int AS total,
       (count(i.id) FILTER (WHERE i.status = 'done'))::int AS done,
       (count(i.id) FILTER (WHERE i.status = 'failed'
            OR (i.status IN ('pending', 'running') AND b.created_at < now() - interval '6 hours')))::int AS failed
FROM recipe_import_batches b
LEFT JOIN recipe_import_items i ON i.batch_id = b.id
WHERE b.household_id = $1 AND b.group_id = $2
GROUP BY b.id
ORDER BY b.created_at DESC, b.id DESC
LIMIT @lim;

-- name: DeleteImportBatch :execrows
DELETE FROM recipe_import_batches WHERE id = $1 AND household_id = $2 AND group_id = $3;

-- name: DeleteOldImportBatches :exec
DELETE FROM recipe_import_batches WHERE household_id = $1 AND created_at < now() - interval '30 days';

-- name: CountWaitingImportItems :one
-- The recipes of the files of apps wait apart from the other items: one
-- file can have many recipes, and it does not stop the import of a page.
SELECT count(*)
FROM recipe_import_items i
JOIN recipe_import_batches b ON b.id = i.batch_id
WHERE b.household_id = $1 AND i.status IN ('pending', 'running') AND b.created_at >= now() - interval '6 hours'
  AND (i.kind = 'app') = @apps::boolean;

-- name: ClaimImportItem :one
-- A worker takes an item. An item that another run left as "running" is taken again.
UPDATE recipe_import_items i
SET status = 'running', started_at = now()
FROM recipe_import_batches b
WHERE i.id = $1 AND b.id = i.batch_id AND i.status IN ('pending', 'running')
RETURNING i.id, i.url, i.kind, i.files, i.batch_id, b.group_id, b.household_id, b.user_id, b.import_tags, b.import_categories, b.use_ai;

-- name: FinishImportItem :exec
UPDATE recipe_import_items
SET status = $2, recipe_id = $3, warnings = $4, error_code = $5, error_status = $6, finished_at = now()
WHERE id = $1 AND status = 'running';

-- name: ReleaseImportItem :exec
-- The worker stopped before the import ended. The item waits again.
UPDATE recipe_import_items SET status = 'pending', started_at = NULL WHERE id = $1 AND status = 'running';
