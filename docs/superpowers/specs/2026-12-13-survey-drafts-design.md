# Survey drafts ("Entwurf") — design

Worked out with Andreas in chat on 2026-12-13. Points marked **(my call)** were settled by Claude.

## Why

Andreas wants to prepare a survey now and finish it later: start it on the phone, add the rest another time, and send
it when it's ready. Today "Speichern" on "Neue Umfrage" opens round 1 at once for everyone ticked.

## What it does

- **Two buttons on "Neue Umfrage":** "Entwurf speichern" saves what is there, visible to nobody but the author;
  "Senden" (today's "Speichern") opens round 1.
- **A draft may be unfinished:** no title yet, few items, a pair with only one picture. Only the limits apply while
  saving (lengths, at most 30 items / 20 pairs, item texts unique). Everything the form checks today (title, at least one
  item or pair, both pictures of each pair, at least one person) is checked when sending.
- **A draft has no people.** People are ticked when sending, not before. (Andreas's rule: it means nobody but the author
  can ever see a draft, because visibility goes by round participants.) The form for a draft hides the people part until
  "Senden" is pressed; then it shows it and requires at least one person.
- **Everything stays editable** in a draft: kind, title, question, items, pairs, labels, pictures.
- **Start page:** a section **"Entwürfe"** above "Für dich offen", only when the author has drafts, newest first. Each
  row: the title (or "Ohne Titel"), "Entwurf", and either "N Punkte" or "Bilder". Tapping it opens the draft in the form.
- **Deleting a draft:** "Löschen" in the draft form, with the same confirm and "also delete pictures" box as surveys
  (only pictures nothing else uses).
- **Pictures:** pictures in a draft are in "Meine Bilder" straight away and count as used by it, so they can't be deleted
  from under it.
- **Nobody else:** a direct link to a draft gives "not found" to anyone but the author, like any survey they aren't in.
- **Leaving with unsaved changes:** the new-survey and draft form asks first, as the answer page does. No autosave.
- **JSON import** still fills the form; the result can be saved as a draft or sent.

## Approaches

1. **Drafts as their own records** (a `drafts` table plus a picture link table; "Senden" runs the normal create rules).
   Keeps drafts away from rounds and visibility entirely, but "Meine Bilder" and the delete rules get a second place to
   look for picture uses.
2. **A draft is a survey whose round 1 isn't sent yet. — chosen.** With Andreas's rule that a draft has no people,
   visibility (which goes only by participants and author, in `visibility.py`) already hides drafts from everyone else,
   including their pictures. No second store; picture uses and deleting work as they are.
3. **Only in the browser.** Lost between devices; pictures are on the server anyway. Dropped.

## How (chosen approach)

- **Draft state:** `rounds.opened_at` becomes nullable; `NULL` means "not sent yet" **(my call:** one column already
  meaning "when it opened"; no separate status**)**. A draft survey has exactly one round (number 1), no participants,
  `closed_at` NULL, so the existing one-open-round index still holds. Migration 0004; existing rows keep their dates.
- **Title:** stored as an empty string while a draft has none; shown as "Ohne Titel". Sending requires a title.
- **Unfinished pairs:** a round item may have only one picture (the columns are nullable already). Only drafts may.
- **Rules (backend):**
  - `save_draft(db, author, kind, title, question, items | pairs)` creates or replaces a draft's content: items are
    replaced wholesale (no answers can exist), kind may change. Limit checks only.
  - `send_draft(db, author, survey, participant_ids)`: the same checks as `create_survey`, then adds the participants
    and sets `opened_at` — in one transaction. A failed check leaves the draft unchanged.
  - Every place that treats "closed_at is NULL" as open (about five: lists, close, edit open round, send again,
    results) must treat a draft as a draft: close, edit-round, send again, results and answering are refused for a
    draft (`not_sent_yet`, 409 **(my call)**); the draft routes are refused for a sent survey.
- **API (my call, names may change in the plan):** `POST /api/drafts` (new), `PUT /api/drafts/{id}` (save),
  `POST /api/drafts/{id}/send` (`{participant_ids}`), drafts deleted with the existing `DELETE /api/surveys/{id}`;
  `GET /api/home` gains `drafts`.
- **Frontend:** the survey form gets a draft mode (route `/surveys/:id/draft`), the two buttons, the unsaved-changes
  guard; the start page gets the "Entwürfe" section. German and English texts.

## Tests that matter

- A draft is invisible to every non-author: survey, round, answers, results, and its pictures; a direct link gives
  "not found".
- A draft can be saved unfinished; sending checks everything and leaves the draft unchanged when it fails.
- Close / edit round / send again / answer / results refuse a draft; draft routes refuse a sent survey.
- A picture used only by a draft can't be deleted in "Meine Bilder"; deleting the draft with the box ticked removes it.
- Migration 0004 keeps existing surveys open/closed as they were.
- Browser test: save a draft, reopen it, finish it, send it, a participant answers.

## Not in this version

- Drafts for "send again" (the next round is still prepared when sending it).
- Reusable templates; autosave; people in a draft.
