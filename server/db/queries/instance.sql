-- name: EnsureInstance :one
INSERT INTO instance (singleton) VALUES (true)
ON CONFLICT (singleton) DO UPDATE SET singleton = excluded.singleton
RETURNING id, created_at;
