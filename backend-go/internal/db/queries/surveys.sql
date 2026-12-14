-- Surveys, their rounds and answers (backend/app/surveys.py). No ORDER BY where SQLAlchemy sends none: SQLite then
-- answers in the order Python sees, which the stable sorts of home rely on for ties.

-- name: SurveyByID :one
SELECT * FROM surveys WHERE id = ?;

-- name: AllSurveys :many
SELECT * FROM surveys;

-- name: RoundsOf :many
SELECT * FROM rounds WHERE survey_id = ? ORDER BY number;

-- name: RoundItemsOf :many
SELECT * FROM round_items WHERE round_id = ? ORDER BY position;

-- name: ParticipantsOf :many
SELECT * FROM round_participants WHERE round_id = ? ORDER BY user_id;

-- name: SubmissionsOf :many
SELECT * FROM submissions WHERE round_id = ? ORDER BY user_id;

-- name: AnswersOf :many
SELECT * FROM answers WHERE round_id = ?;

-- name: SectionsOf :many
SELECT * FROM round_sections WHERE round_id = ? ORDER BY position;

-- name: ItemIDsOf :many
SELECT id FROM items WHERE survey_id = ?;

-- name: InsertSurvey :exec
INSERT INTO surveys (id, author_id, title, kind, question, created_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: InsertRound :one
INSERT INTO rounds (survey_id, number, opened_at) VALUES (?, ?, ?) RETURNING id;

-- name: InsertItem :one
INSERT INTO items (survey_id) VALUES (?) RETURNING id;

-- name: InsertRoundItem :exec
INSERT INTO round_items (round_id, item_id, position, text, picture_a_id, picture_b_id, label_a, label_b)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertParticipant :exec
INSERT INTO round_participants (round_id, user_id) VALUES (?, ?);

-- name: DeleteParticipant :exec
DELETE FROM round_participants WHERE round_id = ? AND user_id = ?;

-- name: SetSurveyTitle :exec
UPDATE surveys SET title = ? WHERE id = ?;

-- name: RewordRoundItem :exec
UPDATE round_items SET text = ?, previous_text = ?, changed_at = ? WHERE round_id = ? AND item_id = ?;

-- The round, only while it is open, in the database: another request may have closed it since this one read it.
-- Writing holds SQLite's lock until commit, so the rest of the change can't interleave. 0 rows: not open.
-- name: HoldOpenRound :execrows
UPDATE rounds SET number = number WHERE id = ? AND opened_at IS NOT NULL AND closed_at IS NULL;

-- name: CloseOpenRound :execrows
UPDATE rounds SET closed_at = ? WHERE id = ? AND opened_at IS NOT NULL AND closed_at IS NULL;

-- A draft's round, only while it is unsent, in the database: another tab may have sent it since this request read it.
-- Writing holds SQLite's lock until commit, so the rest of the change can't interleave. 0 rows: already sent.
-- name: HoldDraftRound :execrows
UPDATE rounds SET number = number WHERE id = ? AND opened_at IS NULL;

-- name: OpenDraftRound :execrows
UPDATE rounds SET opened_at = ? WHERE id = ? AND opened_at IS NULL;

-- name: SetSurveyDraft :exec
UPDATE surveys SET title = ?, kind = ?, question = ? WHERE id = ?;

-- name: SetSurveySent :exec
UPDATE surveys SET title = ?, question = ?, created_at = ? WHERE id = ?;

-- name: DeleteRoundItemsOf :exec
DELETE FROM round_items WHERE round_id = ?;

-- name: DeleteItemsOf :exec
DELETE FROM items WHERE survey_id = ?;

-- name: SetRoundItemText :exec
UPDATE round_items SET text = ? WHERE round_id = ? AND item_id = ?;

-- name: InsertSection :exec
INSERT INTO round_sections (round_id, position, title, start) VALUES (?, ?, ?, ?);

-- name: DeleteSectionsOf :exec
DELETE FROM round_sections WHERE round_id = ?;

-- name: RenameSection :exec
UPDATE round_sections SET title = ? WHERE round_id = ? AND position = ?;

-- name: DeleteAnswersOf :exec
DELETE FROM answers WHERE round_id = ? AND user_id = ?;

-- name: InsertAnswer :exec
INSERT INTO answers (round_id, item_id, user_id, value) VALUES (?, ?, ?, ?);

-- name: SetSubmission :exec
INSERT INTO submissions (round_id, user_id, submitted_at) VALUES (?, ?, ?)
ON CONFLICT (round_id, user_id) DO UPDATE SET submitted_at = excluded.submitted_at;

-- name: DeleteSurvey :exec
DELETE FROM surveys WHERE id = ?;

-- The pictures the survey's pairs use, in any round (one row per side; NULLs for yes/no entries).
-- name: PicturesOfSurvey :many
SELECT ri.picture_a_id, ri.picture_b_id FROM round_items ri JOIN rounds r ON r.id = ri.round_id
WHERE r.survey_id = ?;

-- name: PicturesOfOtherSurveys :many
SELECT ri.picture_a_id, ri.picture_b_id FROM round_items ri JOIN rounds r ON r.id = ri.round_id
WHERE r.survey_id != ? AND (ri.picture_a_id IS NOT NULL OR ri.picture_b_id IS NOT NULL);

-- name: PictureUses :one
SELECT count(DISTINCT r.survey_id) FROM round_items ri JOIN rounds r ON r.id = ri.round_id
WHERE ri.picture_a_id = sqlc.arg(picture_id) OR ri.picture_b_id = sqlc.arg(picture_id);

-- A picture without its bytes (two WebP blobs a request would hold in memory for nothing); the bytes have their own
-- queries below.
-- name: PictureByID :one
SELECT id, owner_id, label, category, created_at, sha256, width, height FROM pictures WHERE id = ?;

-- name: PictureThumb :one
SELECT thumb FROM pictures WHERE id = ?;

-- name: PictureContent :one
SELECT content FROM pictures WHERE id = ?;

-- name: DeletePicture :exec
DELETE FROM pictures WHERE id = ?;

-- A round open now that uses the picture and asks the person (pictures.py visible).
-- name: PictureAskedOf :many
SELECT ri.round_id FROM round_items ri
JOIN rounds r ON r.id = ri.round_id
JOIN round_participants rp ON rp.round_id = r.id
WHERE (ri.picture_a_id = sqlc.arg(picture_id) OR ri.picture_b_id = sqlc.arg(picture_id))
  AND r.closed_at IS NULL AND rp.user_id = sqlc.arg(user_id)
LIMIT 1;

-- name: PictureOwner :one
SELECT owner_id FROM pictures WHERE id = ?;

-- name: SetSurveyQuestion :exec
UPDATE surveys SET question = ? WHERE id = ?;

-- name: RelabelRoundItem :exec
UPDATE round_items SET text = ?, previous_text = ?, changed_at = ?, label_a = ?, label_b = ?
WHERE round_id = ? AND item_id = ?;
