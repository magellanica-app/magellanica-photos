-- name: UserLibraryUsage :one
-- What a user's library holds, trash included, as the demo's limits count it.
SELECT count(*)::bigint AS files, COALESCE(sum(size), 0)::bigint AS bytes
FROM photos
WHERE owner_id = @owner_id;

-- name: CountNonAdminUsers :one
SELECT count(*)::bigint FROM users WHERE role <> 'admin';
