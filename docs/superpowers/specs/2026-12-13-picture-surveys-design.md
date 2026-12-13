# Picture surveys: "which one is better?" with two pictures per pair (2026-12-13)

Extends [the family survey](2026-12-13-family-survey-design.md). Everything there still holds unless this document
says otherwise.

## Why

Some family decisions are easier with pictures than with words: beach or mountains, this hotel or that one, which
meal next Sunday. Andreas wants a second kind of survey where each question is a pair of pictures and everyone picks
the one they like better. The pictures are copies from the internet, for private use within the family. The same
pictures come back again and again (the beach picture in every weekend survey), so each person keeps a collection of
their own pictures, sorted by category, to pick from.

## What it is

- When creating a survey, the author picks its **kind**: **"Ja / Vielleicht / Nein"** (today's surveys) or
  **"Bilder vergleichen"**. A survey is one kind, never mixed.
- A picture survey has **one question** for all pairs, set by the author (default "Welches gefällt dir besser?"),
  and a list of **pairs**. Each pair has two pictures, A (left) and B (right), each with an optional short label
  ("Strand", "Berge").
- Participants tap the picture they prefer in each pair and press Submit. Everything else is as for yes/no surveys:
  only the chosen people see it, answers can change until the author closes the round, the author sees who has
  submitted and the results, rounds and "send again" work the same.
- Every picture a person adds goes into **their own collection ("Meine Bilder")**, with a label and a category. They
  can pick from it again when building a pair, and look after it on its own page.

## Goals

- Picture surveys feel like the yes/no ones: same start page, same Submit, same rounds and results.
- Adding a picture from the web is easy on a phone and on a laptop.
- Pictures are stored once, as the app's own copy, and can be reused across one's own surveys.
- Finding a picture again is quick: category chips and a label search.

## Non-goals

- JSON import for picture surveys (an AI in the chat can't hand over pictures you'd trust). The import stays for
  yes/no surveys.
- A shared family picture collection. Each collection is private to its owner.
- More than two pictures per pair, a "both the same" answer, or ranking.
- Editing pictures (cropping, rotating beyond what the file says).
- Mixed surveys with yes/no items and pairs.

## Anti-goals (a failure even if it works)

- Someone sees a picture from a survey they weren't asked in, or from someone else's collection.
- Deleting a survey silently deletes pictures the author wanted to keep, or a picture another survey still uses.
- Family phones load pictures from outside sites (tracking, broken pictures later).
- "Paste a link" lets the app reach into the home network (the DSM admin page, the router).
- An old round's results change because a picture or label was changed later.

## Approaches considered

1. **One survey model with a kind; pictures as their own records in the database (chosen).** `Survey` gets a kind
   and a question; a pair is an item pointing to two pictures; answers store `a` / `b`. Rounds, send again, the
   "please check" rule, visibility and the comparison table stay one piece of code. Pictures live in their own SQLite
   table, so deleting stays one transaction, duplicates are stored once, and the NAS backup stays one file. Cost: the
   database grows (about 100–300 KB per picture).
2. **The same, with picture files in `./data/images/`.** Smaller database, but deleting has to keep files and rows in
   step, a crash in between leaves orphans or missing pictures, and backups must include the folder.
3. **Separate tables for picture surveys.** Each kind clean on its own, but rounds, send again, rewording, closing,
   visibility and the comparison would exist twice.

Andreas asked which option reuses pictures best. The storage choice barely matters for that: what matters is that a
picture is its own record and pairs point to it. Option 1 does this most safely, so it is the choice.

## Decisions by Andreas

- Pictures come from the internet, for private use.
- Pictures can be reused, **only one's own** (not a family collection).
- Pictures have **categories** for lookup (e.g. Instrumente, Essen, Ferien).
- **A swapped picture makes a new pair.** When "send again" replaces a picture in a pair, it becomes a new pair
  (a new row in the comparison); the old pair's row ends with the last round it was in. Changing only labels keeps
  the pair. So each row always compares the same two pictures.
- **Deleting a survey keeps its pictures by default.** The confirmation offers to delete them too; then only pictures
  no other survey uses are deleted.

## Design

### Data

New and changed, on top of the existing tables:

- **survey**: + `kind` (`yes_no` | `pictures`, default `yes_no` for existing rows), + `question` (text, only for
  `pictures`; up to `MAX_QUESTION` characters).
- **picture**: id (random, not guessable), owner (person), label, category, created, `sha256` (of the stored bytes),
  `content` (BLOB, WebP), `width`, `height`, plus a small `thumb` (BLOB, WebP, about 400 px on the long side) for grids.
  Unique per owner on `sha256`: adding the same picture again returns the existing one (its label and category are
  kept).
- **round_item**: + `picture_a`, `picture_b` (references to picture, set for pairs, null for yes/no items), +
  `label_a`, `label_b` (the labels as shown in this round). The existing `text` column holds a summary built from the
  labels ("Strand / Berge"; empty when both labels are empty) so lists and the "please check" mark keep working. An
  empty summary is shown as "Paar N" by position at display time, never stored, so reordering changes nothing
  **(my call)**. `changed` and `previous_text` work as for wording: changing a label while open sets them, with
  `previous_text` holding the old summary.
- **A pair's identity across rounds** (Andreas's decision): an `item` of a picture survey is tied to its two pictures.
  On "send again", a carried-over pair whose pictures are unchanged keeps its item id (labels may change); if either
  picture is replaced, the backend gives it a new item id, so it starts a new row in the comparison. Swapping A and B
  without changing them is a reorder within the pair and keeps the item, with the stored answers' sides flipped for
  display **(my call: simplest is to refuse the swap; the builder may do that instead and show "Bilder tauschen" as
  remove + add)**.
- **answer.value**: + `a`, `b`. A yes/no survey accepts only yes/maybe/no; a picture survey only a/b.
- A picture referenced by any `round_item` cannot be deleted (foreign key, no cascade from picture). Deleting a survey
  cascades to its rounds and round items as today, then optionally deletes pictures (see Rules).

Limits live in `limits.py` with the others and appear in the import schema only where they apply:
`MAX_QUESTION = 120`, `MAX_LABEL = 40`, `MAX_CATEGORY = 30`, `MAX_PAIRS = 20`, `MAX_UPLOAD_BYTES = 15 MB`, stored
picture at most 1600 px on the long side **(all my call)**.

### Adding a picture

Each side of a pair (A, B) is a slot. A slot takes a picture in one of four ways:

1. **Choose a file**: from the phone's photos or the laptop's downloads (`<input type=file accept=image/*>`). JPEG,
   PNG, WebP, GIF (first frame) and HEIC (iPhone; `pillow-heif` is already in the backend's requirements) are accepted.
2. **Paste an image**: Ctrl/Cmd+V while the slot has focus, after "Copy image" in the browser. Where the browser
   doesn't offer pasted images (some phones), the slot just doesn't show that hint **(my call)**.
3. **Paste a link** to an image: the NAS downloads it once (see "Fetching a link").
4. **"Aus meinen Bildern"**: pick from one's collection (see below).

Ways 1–3 upload to the backend, which:
- checks the size (`MAX_UPLOAD_BYTES`, else 413 with a clear message) and that Pillow can open it as one of the formats
  above (else 422 `picture_unreadable`);
- turns it upright by its EXIF orientation, shrinks it to 1600 px on the long side, converts to WebP (quality about
  82), and strips all metadata (location, camera);
- makes the thumbnail;
- stores it in the uploader's collection, or returns the existing picture with the same bytes. The new picture's label
  is the file name without extension for files (cut to `MAX_LABEL`, my call), empty for pasted images and links;
  category empty.

The slot then shows the picture with its label field (prefilled from the picture) and a "Bild ändern" button.

### Fetching a link

The backend downloads the URL itself (browsers can't read pictures from other sites). Rules **(all my call)**:
- `http` and `https` only, ports 80 and 443 only;
- the host must resolve only to **public** addresses: refuse loopback, private (10/8, 172.16/12, 192.168/16),
  link-local, CGNAT (100.64/10), multicast, reserved, and IPv6 equivalents (::1, fc00::/7, fe80::/10). The check is
  done on the address actually connected to (resolve once, connect to that address with the original Host header and
  SNI), so a DNS answer can't change between check and connect;
- at most 3 redirects, each checked again the same way;
- 10 seconds overall, stop reading past `MAX_UPLOAD_BYTES`;
- a generic User-Agent (no names, no addresses);
- the response must then pass the same image checks as an upload.

Errors come back as one code each with plain texts: `link_not_allowed` (scheme, port or address), `link_failed`
(network, timeout, HTTP error), `link_too_big`, `picture_unreadable` (not an image, e.g. a web page link instead of
the image itself; the text suggests "Rechtsklick → Bildadresse kopieren").

### My pictures (the collection)

- **Owner only.** Nobody else ever sees a person's collection.
- **Category**: one per picture, optional. Typed freely, with suggestions from one's existing categories. Compared
  trimmed and case-insensitively, so "ferien" joins "Ferien" (the first spelling used wins) **(my call)**. Without a
  category a picture shows under "Ohne Kategorie".
- **The picker ("Aus meinen Bildern")**: a dialog with a search field (label, case-insensitive, contains), category
  chips with counts (Alle, each category alphabetically, Ohne Kategorie), and a grid of thumbnails with labels, newest
  first. Tapping a picture puts it into the slot and copies its label. The picker can also set the category of the
  picture just added, so sorting happens where pictures come in **(my call: in the slot, a small "Kategorie" field
  next to the label, saved to the picture)**.
- **The "Meine Bilder" page** (link on the start page, next to "Neue Umfrage"): the same grid, search and chips. Each
  picture can be opened to change its label and category, and shows "in N Umfragen" (surveys of the owner whose
  rounds use it). A picture used by no survey can be deleted after a confirmation; a used one shows why it can't.
- **Labels in surveys are copies.** Filling a slot copies the picture's label into the pair. Changing a label in a
  pair changes only that pair (and, while open, asks again as for rewording), with one exception: if the picture has
  no label in the collection yet, it gets the label typed in the slot too, so new pictures don't stay nameless and
  unsearchable **(my call)**. The category field in a slot always saves to the picture. Renaming in the collection
  changes only future uses. Old rounds show what people saw then.
- **No storage cap per person** **(my call)**; "Meine Bilder" shows how much space one's pictures use (e.g. "42 Bilder,
  9 MB").

### Rules (additions)

- **Creating a picture survey** needs a title, a question, at least one pair, and at least one participant. Each pair
  needs two pictures, and they must differ (not the same picture twice). The same pair (same two pictures, either
  order) can't appear twice in a round **(my call)**. The text-duplicate rule of yes/no items doesn't apply to pairs:
  two pairs may carry the same labels if their pictures differ.
- **The author can only use their own pictures** in pairs; the backend checks ownership of every picture id.
- **Submitting** needs a choice (`a` or `b`) for every pair.
- **Editing an open round**: the author may change the title, the question and labels, and add or remove participants
  as today. Pictures in a pair can't be swapped, and pairs can't be added or removed while open (same as items).
  Changing a label is a rewording (asks again); changing the title or the question isn't **(my call: the question
  wording rarely changes what people pick)**.
- **Send again**: as today; pairs carry over with their pictures and labels and can be added, removed, reordered, and
  their pictures and labels changed before sending.
- **Deleting a survey** (Andreas's decision): the confirmation shows, when there are any, an unticked box
  "Auch die Bilder löschen, die nur diese Umfrage verwendet (N)". N counts the survey's pictures used by no other
  survey. Unticked, all pictures stay in the collection. Ticked, those N pictures are deleted in the same transaction
  as the survey; a picture still used elsewhere always stays. The API: `DELETE /api/surveys/{id}?pictures=delete`.
  The count comes with the survey view for the author.

### Who sees what (additions, server-enforced)

| | Author | Participant of the open round | Anyone else |
| --- | --- | --- | --- |
| A picture used in the survey | yes (it's theirs) | yes, while the round is open (current round's pictures only) | 404 |
| The author's collection | yes | never | never |

Pictures are served by `GET /api/pictures/{id}` (and `?size=thumb`) after this check: the viewer owns the picture, or
the picture is in the open round of a survey the viewer participates in. Responses carry
`Cache-Control: private, max-age=86400` and `Content-Type: image/webp`; a picture's bytes never change, only whether
someone may see it **(my call: private cache so a later loss of access doesn't show it from a shared cache; a
participant's own phone may still show a cached copy for a day, which is accepted)**. A participant of a closed round
sees the "closed" page, as today, without pictures. Tests cover every row.

### Pages

- **New survey**: a choice at the top, "Ja / Vielleicht / Nein" or "Bilder vergleichen" (only in new mode; the kind
  can't change later). For pictures: the question field (prefilled with the default), then the pairs: each pair a row
  of two slots, A and B, with labels and category fields under them, and the existing move/remove buttons. "+ Paar
  hinzufügen". The "JSON importieren" button shows only for yes/no.
- **Answer page**: the question at the top, then each pair as two pictures side by side, as large as the screen
  allows (on a phone each about half the width, keeping aspect ratio within a square box), labels under them. Tapping
  one selects it: a thick frame in the theme's accent and a ✓; the other dims slightly. The two pictures are buttons
  in a radio group named after the pair ("Paar 1: Strand oder Berge"), with the label (or "Bild A"/"Bild B") as each
  button's name. Tapping a picture again doesn't unselect (a choice is required). A long press or a small magnifier
  opens the picture full screen **(my call)**. The "geändert, bitte prüfen" highlight shows on a pair whose labels
  changed, with "Geändert, vorher: «Strand / Berge»".
- **Results**: the comparison table keeps items as rows and rounds as columns. A pair's row shows two thumbnails with
  labels; each cell shows "3 : 1" (A : B), the larger side bold, names on tap as today.
- **Meine Bilder**: as described above.
- **Delete confirmation**: as described in Rules.

### API (sketch)

- `POST /api/pictures` (multipart `file`) → picture; `POST /api/pictures/from-link` `{url}` → picture.
- `GET /api/pictures?category=&q=` → own pictures (id, label, category, width, height, uses); `GET /api/pictures/categories`
  → own categories with counts.
- `PATCH /api/pictures/{id}` `{label?, category?}`; `DELETE /api/pictures/{id}` (409 `picture_in_use`).
- `GET /api/pictures/{id}` and `?size=thumb` → image bytes, visibility-checked.
- Survey create/edit/send-again bodies gain `kind`, `question`, and per item either `text` (yes/no) or
  `picture_a`, `picture_b`, `label_a`, `label_b` (pictures). Answer bodies accept `a`/`b` for picture surveys.
- `DELETE /api/surveys/{id}?pictures=delete`.

### Migration

Adding `a`/`b` to the answer values and the pair columns rebuilds `answers` and `round_items` on SQLite (Alembic batch
mode). Existing surveys become `kind = yes_no`. README_DOCKER tells to copy `./data/survey.db` before updating
**(my call)**.

### Participants and pictures

Participants never see results or closed rounds (see the base design), so the only pictures they load are those of
the open round they are in. The author sees all their survey's pictures, because they own them.

### Outbound access

"Paste a link" needs the backend container to reach the internet. Docker on the NAS normally allows it; README_DOCKER
says how to check, and that the other three ways work without it.

### Size limits on the way in

The frontend's nginx gets `client_max_body_size` slightly above `MAX_UPLOAD_BYTES` for `/api/pictures` **(my call)**.
The DSM reverse proxy may have its own limit; README_DOCKER says how to check it.

### Language and texts

German and English as today. New texts include the kind names, the default question in both languages (the stored
question is what the author typed, not translated later), the slot actions, link errors, collection texts and the
delete box.

### Testing

- Backend: image handling (orientation, shrink, WebP, metadata gone, HEIC, a non-image refused, too big refused,
  duplicates return the same picture); link fetching with a fake resolver and server (private addresses refused,
  redirect into a private address refused, timeout, too big, HTML refused); visibility of picture bytes for every
  table row; ownership checks on pairs; delete with and without pictures, with a picture shared by another survey;
  migrations on a database with existing yes/no surveys.
- Frontend: the kind choice, slots (file, paste, link, collection), picker filtering, answering with keyboard and tap,
  results cells, delete box.
- Browser: create a picture survey from two uploaded files and one picture from the collection, answer it as another
  person, see "1 : 0" in the results; phone layout and accessibility checks on the answer page.

## Left to the builder

- Exact component layout and sizes within the theme.
- WebP quality and thumbnail size within the stated bounds.
- How the link fetch is implemented (library choice), as long as the address rules hold for the address actually used.
