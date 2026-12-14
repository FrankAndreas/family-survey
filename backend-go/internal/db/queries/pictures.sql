-- The picture collection (backend/app/pictures.py, pictures_api.py).

-- Without the bytes, like PictureByID.
-- name: PictureByOwnerHash :one
SELECT id, owner_id, label, category, created_at, sha256, width, height FROM pictures WHERE owner_id = ? AND sha256 = ? LIMIT 1;

-- The same picture stored by another request since this one looked: the unique key keeps the first, nothing is
-- inserted (0 rows).
-- name: InsertPicture :execrows
INSERT INTO pictures (id, owner_id, label, category, created_at, sha256, content, thumb, width, height)
VALUES (?, ?, ?, '', ?, ?, ?, ?, ?, ?)
ON CONFLICT (owner_id, sha256) DO NOTHING;

-- The owner's pictures without their bytes, newest first; a category (narg) only that one.
-- name: PicturesOf :many
SELECT id, label, category, width, height FROM pictures
WHERE owner_id = sqlc.arg(owner_id) AND (sqlc.narg(category) IS NULL OR category = sqlc.narg(category))
ORDER BY created_at DESC;

-- How many surveys use each of the owner's pictures, in any round (pictures.py uses_of); unused ones are missing.
-- name: PictureUsesOf :many
SELECT sides.picture_id, count(DISTINCT r.survey_id) AS uses
FROM (
    SELECT picture_a_id AS picture_id, round_id FROM round_items
    WHERE picture_a_id IN (SELECT p.id FROM pictures p WHERE p.owner_id = sqlc.arg(owner_id))
    UNION ALL
    SELECT picture_b_id AS picture_id, round_id FROM round_items
    WHERE picture_b_id IN (SELECT p.id FROM pictures p WHERE p.owner_id = sqlc.arg(owner_id))
) AS sides
JOIN rounds r ON r.id = sides.round_id
GROUP BY sides.picture_id;

-- The categories the owner's other pictures have, the first used first (normalise_category).
-- name: OtherCategories :many
SELECT category FROM pictures WHERE owner_id = ? AND id != ? AND category != ''
GROUP BY category ORDER BY min(created_at);

-- name: SetPicture :exec
UPDATE pictures SET label = ?, category = ? WHERE id = ?;

-- name: CategoryCounts :many
SELECT category, count(*) AS count FROM pictures WHERE owner_id = ? GROUP BY category;

-- name: PictureUsage :one
SELECT count(*) AS count, CAST(coalesce(sum(length(content) + length(thumb)), 0) AS INTEGER) AS bytes
FROM pictures WHERE owner_id = ?;
