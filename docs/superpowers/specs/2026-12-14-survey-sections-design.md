# Survey sections — design

## Why

Longer surveys, vacation planning above all, cover several topics: "Unterkunft", "Essen", "Abenteuer", "Relax".
As one flat list they are hard to read and to answer. Sections put headings between the entries, and a shortcut
per section lets someone answer a whole topic at once ("Abenteuer interessiert mich nicht: alle Nein").

## What it is

- A **section** is a heading between entries (yes/no) or pairs (pictures). It is not a question and gets no answer.
- **Optional:** a survey without sections looks and works exactly as today. Entries before the first heading are
  shown without one.
- **Both kinds** have headings. The **shortcut** exists for yes/no surveys only ("Alle: links" means nothing).
- **Limits** (in `limits.py`, like the others): at most 10 sections per round, a section title up to 60 characters,
  not blank. The 30 entries / 20 pairs stay totals across all sections. Two sections may share a title.

## Where it shows

- **Form** (new survey, draft, "send again"): "+ Abschnitt" adds a heading at the end. A heading can be renamed,
  moved up or down, and removed (its entries stay and join the section above). Entries keep their own up/down moves
  and so cross headings by moving past them.
- **Drafts** may hold empty sections. **Starting** a survey (new, draft or "send again") refuses an empty section
  with a message naming it ("Abschnitt «Essen» hat keine Punkte"), so nobody sees a heading over nothing.
- **Editing an open round:** section titles can be renamed (like the wording of entries). Adding, removing or moving
  sections waits for the next round, like adding or removing entries. Renaming a section **never** asks anyone to
  check their answers again: no answer depends on it.
- **Answer page:** the headings sit between the entries. Under each heading of a yes/no survey a small row
  "Alle: Ja · Vielleicht · Nein" sets every entry of that section to that answer, overwriting picks already made
  there. Each entry can still be changed afterwards, nothing is sent until Submit, and the "unsaved changes" guard
  counts it like any other pick. Entries before the first heading have no shortcut.
- **Results:** the comparison table shows the headings between its rows. Each entry sits under the section it had
  in the **latest round it appeared in**, ordered as there; entries no longer in the latest round follow, under the
  heading they had last.
- **"Send again"** starts from the last round's sections with their entries, and everything about them can change.

## JSON import

The import schema gets `sections`, so the family chat can hand over a grouped survey:

```json
{ "title": "Sommerferien 2027",
  "items": ["Egal wo, Hauptsache zusammen"],
  "sections": [ { "title": "Unterkunft", "items": ["Hotel", "Camping"] },
                { "title": "Essen", "items": ["Selber kochen"] } ] }
```

`items` (without heading, first) and `sections` are both optional; all entries together keep the 30 limit. The
schema description tells the AI to use sections for topics. Picture surveys still have no import.

## Approaches

1. **Section name on each entry:** one column, headings drawn where the name changes. Least code, but no empty
   sections and a rename touches many rows.
2. **Section as a row in the entry list:** every place that counts or answers entries would have to skip it.
3. **A table of sections per round (chosen by Andreas):** explicit sections, empty ones possible in drafts, a rename
   is one row.

## How it is stored (option 3)

- New table **`round_sections`**: `round_id` (FK rounds, cascade), `position`, `title`, `start` — the position of the
  first entry of the section in that round's entry order. A section covers its `start` up to the next section's
  `start`; two sections with the same `start` mean the first is empty. Entries (`round_items`) don't change.
- Migration **0005** creates the table. No data conversion: the NAS database already exists at 0004 (it only holds
  no surveys yet), so the table must still come from a migration, not from rewriting 0001–0004.
- **API:** every input that carries entries or pairs (`SurveyIn`, `DraftIn`, `AgainIn`) gets
  `sections: [{title, start}]`, `start` counting into its own `items` / `pairs` list, starts in ascending order and
  each between 0 and the list's length. `RoundView` and `RoundResult` return `sections: [{position, title, start}]`.
  `RoundEditIn` gets `sections: [{position, title}]` for renames (a section is known by its position in the round). Drafts drop blank entries on save, as today, and
  the section starts move with them.
- Sections belong to a round, like the entries' wording: each round keeps the headings it was shown with.

## Not in this version

- Collapsing sections on the answer page.
- Per-section results summaries or charts.
- A shortcut for picture surveys.
- Sections inside sections.

## Left to the builder

- Exact layout and wording of the heading and the shortcut row, within the family theme, German and English.
- How the form shows the section controls on a phone, as long as every action above is reachable without dragging.
