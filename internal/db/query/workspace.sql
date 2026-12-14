-- name: RegisterAccount :execrows
INSERT INTO accounts (email, password_hash)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: AccountPassword :one
SELECT password_hash
FROM accounts
WHERE email = $1;

-- name: ListWorkspace :many
SELECT owner, kind, id, payload, updated_at
FROM workspace
WHERE (sqlc.arg(owner)::text = '' OR owner = sqlc.arg(owner))
  AND (sqlc.arg(kind)::text = '' OR kind = sqlc.arg(kind))
ORDER BY updated_at DESC, id;

-- name: SaveWorkspace :exec
INSERT INTO workspace (owner, kind, id, payload)
VALUES ($1, $2, $3, $4)
ON CONFLICT (owner, kind, id) DO UPDATE
SET payload = excluded.payload, updated_at = now();

-- name: DeleteWorkspace :exec
DELETE FROM workspace
WHERE owner = $1 AND kind = $2 AND id = $3;
