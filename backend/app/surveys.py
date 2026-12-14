from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime, timezone

from sqlalchemy import or_, select, update
from sqlalchemy.orm import Session, object_session

from . import ids, pictures, timeutil
from .errors import Conflict, NotFound, Refused, Unprocessable
from .limits import MAX_ITEM, MAX_ITEMS, MAX_PAIRS, MAX_QUESTION, MAX_SECTION_TITLE, MAX_SECTIONS, MAX_TITLE
from .models import (
    Answer,
    AnswerValue,
    Item,
    Picture,
    Round,
    RoundItem,
    RoundParticipant,
    RoundSection,
    Submission,
    Survey,
    SurveyKind,
    User,
)

# The answers each kind of survey takes
VALUES = {
    SurveyKind.YES_NO: {AnswerValue.YES, AnswerValue.MAYBE, AnswerValue.NO},
    SurveyKind.PICTURES: {AnswerValue.A, AnswerValue.B},
}


@dataclass
class ItemText:
    # None: a new entry; otherwise the entry of this survey whose wording this is
    item_id: int | None
    text: str


@dataclass
class Pair:
    """A pair of a picture survey: two of the author's pictures (ids) with the labels shown under them. Only a draft's
    pair may lack a picture (None) for now."""

    # None: a new pair; otherwise the pair of this survey it continues (send again)
    item_id: int | None
    picture_a: str | None
    picture_b: str | None
    label_a: str
    label_b: str


@dataclass
class Section:
    """A heading between entries: it starts at entry `start` (an index into that round's entries) and runs up to the
    next section's start."""

    title: str
    start: int


# The functions flush but never commit: the route owns the transaction, so a refusal leaves nothing behind.


def _clean(title: str | None, texts: list[str] | None) -> tuple[str | None, list[str] | None]:
    """The one place that trims and checks titles and entry texts (create, edit and send again). Limits count code
    points (len), as the frontend does. Either part may be None: not part of this change."""
    if title is not None:
        title = title.strip()
        if not title:
            raise Refused("title_empty")
        if len(title) > MAX_TITLE:
            raise Refused("title_too_long", max=MAX_TITLE)
    if texts is not None:
        texts = [t.strip() for t in texts]
        if not texts:
            raise Refused("items_missing")
        if len(texts) > MAX_ITEMS:
            raise Refused("too_many_items", max=MAX_ITEMS)
        for t in texts:
            if not t:
                raise Refused("item_empty")
            if len(t) > MAX_ITEM:
                raise Refused("item_too_long", max=MAX_ITEM)
        if len({t.casefold() for t in texts}) != len(texts):
            raise Refused("items_duplicate")
    return title, texts


def _clean_sections(sections: Sequence[Section] | None, length: int, *, filled: bool) -> list[Section]:
    """Trimmed and checked headings over `length` entries. filled: every section has an entry (what is sent); a draft
    may hold empty ones."""
    sections = [Section(s.title.strip(), s.start) for s in sections or []]
    if len(sections) > MAX_SECTIONS:
        raise Refused("too_many_sections", max=MAX_SECTIONS)
    for s in sections:
        if not s.title:
            raise Refused("section_title_missing")
        if len(s.title) > MAX_SECTION_TITLE:
            raise Refused("section_title_too_long", max=MAX_SECTION_TITLE)
    starts = [s.start for s in sections]
    if any(not 0 <= s <= length for s in starts) or starts != sorted(starts):
        raise Refused("section_bad_start")
    if filled:
        for s, end in zip(sections, starts[1:] + [length]):
            if s.start == end:
                raise Refused("section_empty", title=s.title)
    return sections


def _kept_starts(sections: Sequence[Section] | None, kept: Sequence[bool]) -> list[Section]:
    """A draft drops the form's empty rows: each heading moves with the entries it had (its start counts the kept
    entries before it). Starts outside the rows are refused first, as for any survey."""
    sections = list(sections or [])
    starts = [s.start for s in sections]
    if any(not 0 <= s <= len(kept) for s in starts) or starts != sorted(starts):
        raise Refused("section_bad_start")
    return [Section(s.title, sum(kept[: s.start])) for s in sections]


def _set_sections(rnd: Round, sections: Sequence[Section]) -> None:
    if rnd.sections:
        # The old rows go first: the new ones reuse their keys (round, position)
        rnd.sections.clear()
        object_session(rnd).flush()
    rnd.sections[:] = [RoundSection(position=i, title=s.title, start=s.start) for i, s in enumerate(sections)]


def _stored_sections(rnd: Round) -> list[Section]:
    return [Section(s.title, s.start) for s in rnd.sections]


def _only_own_kind(kind: SurveyKind, items, question, pairs) -> None:
    """A survey takes the fields of its own kind only: items for yes/no; question and pairs (or labels) for pictures.
    The other kind's, sent along, would be lost without a word."""
    if kind == SurveyKind.PICTURES and items:
        raise Refused("fields_wrong_kind")
    if kind == SurveyKind.YES_NO and (question is not None or pairs):
        raise Refused("fields_wrong_kind")


def _clean_question(question: str) -> str:
    question = question.strip()
    if not question:
        raise Refused("question_empty")
    if len(question) > MAX_QUESTION:
        raise Refused("question_too_long", max=MAX_QUESTION)
    return question


def _own_picture(db: Session, author: User, picture_id: str) -> str:
    """The id of one of the author's pictures; anyone else's, a missing or a malformed id is unknown."""
    try:
        picture = db.get(Picture, ids.parse_id(picture_id))
    except NotFound:
        picture = None
    if picture is None or picture.owner_id != author.id:
        raise Refused("unknown_picture")
    return picture.id


def _clean_pairs(db: Session, author: User, question: str | None, pairs: list[Pair]) -> tuple[str, list[Pair]]:
    """The one place that trims and checks a picture survey's question and pairs (create and send again), beside
    _clean. Labels may repeat across pairs; the same two pictures may not, in either order."""
    question = _clean_question(question or "")
    if not pairs:
        raise Refused("pairs_missing")
    if len(pairs) > MAX_PAIRS:
        raise Refused("too_many_pairs", max=MAX_PAIRS)
    cleaned, seen = [], set()
    for pair in pairs:
        if not (pair.picture_a or "").strip() or not (pair.picture_b or "").strip():
            raise Refused("pair_incomplete")
        label_a, label_b = pictures.clean_label(pair.label_a), pictures.clean_label(pair.label_b)
        a, b = _own_picture(db, author, pair.picture_a), _own_picture(db, author, pair.picture_b)
        if a == b:
            raise Refused("pair_same_picture")
        key = frozenset((a, b))
        if key in seen:
            raise Refused("pairs_duplicate")
        seen.add(key)
        cleaned.append(Pair(pair.item_id, a, b, label_a, label_b))
    return question, cleaned


def summary(label_a: str, label_b: str) -> str:
    """A pair's text for lists and the "please check" mark: "Strand / Berge", "" when it has no labels (the page
    shows those by position)."""
    return f"{label_a} / {label_b}" if label_a or label_b else ""


def _pair_item(item_id: int, position: int, pair: Pair) -> RoundItem:
    return RoundItem(
        item_id=item_id,
        position=position,
        text=summary(pair.label_a, pair.label_b),
        picture_a_id=pair.picture_a,
        picture_b_id=pair.picture_b,
        label_a=pair.label_a,
        label_b=pair.label_b,
    )


def _people(db: Session, ids: Sequence[int]) -> list[User]:
    """Active users for these ids, in the order given, without repeats."""
    users = []
    for user_id in dict.fromkeys(ids):
        user = db.get(User, user_id)
        if user is None or not user.is_active:
            raise Refused("unknown_person")
        users.append(user)
    return users


def current_round(survey: Survey) -> Round:
    return survey.rounds[-1]


def is_draft(survey: Survey) -> bool:
    """Not sent yet: its only round has no opening date (and no participants)."""
    return survey.rounds[0].opened_at is None


def _still_draft(db: Session, rnd: Round, **values) -> None:
    """Changes the draft's round only if it is still unsent, in the database: another tab may have sent it since this
    request read it. The write also holds SQLite's lock until commit, so the rest of the change can't interleave."""
    done = db.execute(
        update(Round).where(Round.id == rnd.id, Round.opened_at.is_(None)).values(**values or {"number": Round.number}),
        execution_options={"synchronize_session": False},
    )
    if done.rowcount != 1:
        raise Conflict("already_sent")


def _open_round(survey: Survey) -> Round:
    rnd = current_round(survey)
    if rnd.opened_at is None:
        raise Conflict("not_sent_yet")
    if rnd.closed_at is not None:
        raise Conflict("round_closed")
    return rnd


def _new_item(db: Session, survey: Survey) -> int:
    item = Item(survey_id=survey.id)
    db.add(item)
    db.flush()
    return item.id


def create_survey(
    db: Session,
    author: User,
    title: str,
    items: list[str],
    participant_ids: list[int],
    *,
    kind: str = "yes_no",
    question: str | None = None,
    pairs: list[Pair] | None = None,
    sections: Sequence[Section] | None = None,
) -> Survey:
    """items for a yes/no survey, question and pairs for a picture survey; the other kind's are refused. sections:
    headings over whichever of them the survey has."""
    kind = SurveyKind(kind)
    title, items, question, pairs = _checked_content(db, author, kind, title, items, question, pairs)
    sections = _clean_sections(sections, len(pairs if kind == SurveyKind.PICTURES else items), filled=True)
    people = _checked_people(db, participant_ids)
    now = timeutil.utcnow()
    survey = Survey(author_id=author.id, title=title, kind=kind, question=question, created_at=now)
    rnd = Round(number=1, opened_at=now)
    survey.rounds.append(rnd)
    db.add(survey)
    db.flush()
    if kind == SurveyKind.PICTURES:
        for position, pair in enumerate(pairs):
            rnd.items.append(_pair_item(_new_item(db, survey), position, pair))
    else:
        for position, text in enumerate(items):
            rnd.items.append(RoundItem(item_id=_new_item(db, survey), position=position, text=text))
    _set_sections(rnd, sections)
    rnd.participants.extend(RoundParticipant(user_id=p.id) for p in people)
    db.flush()
    return survey


def _checked_content(
    db: Session,
    author: User,
    kind: SurveyKind,
    title: str,
    items: list[str] | None,
    question: str | None,
    pairs: list[Pair] | None,
) -> tuple[str, list[str], str | None, list[Pair]]:
    """What a survey must have to be sent (create and sending a draft), cleaned: title, items, question, pairs."""
    _only_own_kind(kind, items, question, pairs)
    if kind == SurveyKind.PICTURES:
        title, _ = _clean(title, None)
        question, pairs = _clean_pairs(db, author, question, pairs or [])
        return title, [], question, pairs
    title, items = _clean(title, items)
    return title, items, None, []


def _checked_people(db: Session, participant_ids: Sequence[int]) -> list[User]:
    if not participant_ids:
        raise Refused("participants_missing")
    return _people(db, participant_ids)


def _draft_content(
    db: Session, author: User, kind: SurveyKind, title: str, items: list[str], question: str | None, pairs: list[Pair]
) -> tuple[str, list[str], str | None, list[Pair]]:
    """A draft's content, cleaned: only the limits apply (and pictures must be the author's own); what is missing is
    checked when sending. Blank entries and pairs without any picture are the form's empty rows: dropped."""
    _only_own_kind(kind, items, question, pairs)
    title = (title or "").strip()
    if len(title) > MAX_TITLE:
        raise Refused("title_too_long", max=MAX_TITLE)
    if kind == SurveyKind.PICTURES:
        question = (question or "").strip()
        if len(question) > MAX_QUESTION:
            raise Refused("question_too_long", max=MAX_QUESTION)
        kept = [p for p in pairs if (p.picture_a or "").strip() or (p.picture_b or "").strip()]
        if len(kept) > MAX_PAIRS:
            raise Refused("too_many_pairs", max=MAX_PAIRS)
        cleaned = []
        for p in kept:
            a = _own_picture(db, author, p.picture_a) if (p.picture_a or "").strip() else None
            b = _own_picture(db, author, p.picture_b) if (p.picture_b or "").strip() else None
            cleaned.append(Pair(None, a, b, pictures.clean_label(p.label_a), pictures.clean_label(p.label_b)))
        return title, [], question, cleaned
    texts = [t.strip() for t in items if t.strip()]
    if len(texts) > MAX_ITEMS:
        raise Refused("too_many_items", max=MAX_ITEMS)
    if any(len(t) > MAX_ITEM for t in texts):
        raise Refused("item_too_long", max=MAX_ITEM)
    if len({t.casefold() for t in texts}) != len(texts):
        raise Refused("items_duplicate")
    return title, texts, None, []


def save_draft(
    db: Session,
    author: User,
    survey: Survey | None,
    *,
    kind: str,
    title: str,
    items: list[str],
    question: str | None,
    pairs: list[Pair],
    sections: Sequence[Section] | None = None,
) -> Survey:
    """A new draft (survey None), or the draft's whole content replaced: its kind may change too. A sent survey is
    refused. sections: headings over the given items (or pairs), empty rows included; they may be empty for now."""
    kind = SurveyKind(kind)
    if survey is not None and not is_draft(survey):
        raise Conflict("already_sent")
    if kind == SurveyKind.PICTURES:
        kept = [bool((p.picture_a or "").strip() or (p.picture_b or "").strip()) for p in pairs]
    else:
        kept = [bool(t.strip()) for t in items]
    sections = _kept_starts(sections, kept)
    title, items, question, pairs = _draft_content(db, author, kind, title, items, question, pairs)
    sections = _clean_sections(sections, len(pairs if kind == SurveyKind.PICTURES else items), filled=False)
    if survey is None:
        survey = Survey(author_id=author.id, title=title, kind=kind, question=question, created_at=timeutil.utcnow())
        survey.rounds.append(Round(number=1, opened_at=None))
        db.add(survey)
        db.flush()
    else:
        _still_draft(db, survey.rounds[0])
        survey.title, survey.kind, survey.question = title, kind, question
        # No answers can hang on a draft's entries: they start afresh
        survey.rounds[0].items.clear()
        db.flush()
        survey.items.clear()
        db.flush()
    rnd = survey.rounds[0]
    if kind == SurveyKind.PICTURES:
        for position, pair in enumerate(pairs):
            rnd.items.append(_pair_item(_new_item(db, survey), position, pair))
    else:
        for position, text in enumerate(items):
            rnd.items.append(RoundItem(item_id=_new_item(db, survey), position=position, text=text))
    _set_sections(rnd, sections)
    db.flush()
    return survey


def send_draft(db: Session, survey: Survey, participant_ids: Sequence[int]) -> Survey:
    """The draft as a survey: checked as create_survey checks, then round 1 opens for the people. A refusal changes
    nothing."""
    if not is_draft(survey):
        raise Conflict("already_sent")
    rnd = survey.rounds[0]
    stored = [Pair(ri.item_id, ri.picture_a_id, ri.picture_b_id, ri.label_a or "", ri.label_b or "") for ri in rnd.items]
    is_pictures = survey.kind == SurveyKind.PICTURES
    title, items, question, _ = _checked_content(
        db,
        survey.author,
        survey.kind,
        survey.title,
        None if is_pictures else [ri.text for ri in rnd.items],
        survey.question if is_pictures else None,
        stored if is_pictures else None,
    )
    _clean_sections(_stored_sections(rnd), len(rnd.items), filled=True)
    people = _checked_people(db, participant_ids)
    now = timeutil.utcnow()
    _still_draft(db, rnd, opened_at=now)
    survey.title, survey.question, survey.created_at = title, question, now
    if not is_pictures:
        for ri, text in zip(rnd.items, items):
            ri.text = text
    rnd.opened_at = now
    rnd.participants.extend(RoundParticipant(user_id=p.id) for p in people)
    db.flush()
    return survey


def edit_open_round(
    db: Session,
    survey: Survey,
    *,
    title: str | None = None,
    items: list[ItemText] | None = None,
    add_ids: Sequence[int] = (),
    remove_ids: Sequence[int] = (),
    question: str | None = None,
    labels: Sequence[tuple[int, str, str]] | None = None,
    section_titles: Sequence[tuple[int, str]] | None = None,
) -> Round:
    """items: a yes/no survey's wording; question and labels ((item id, label A, label B) for the pairs to change):
    a picture survey's. section_titles: (position, title) of the sections to rename. None: unchanged."""
    rnd = _open_round(survey)
    renames = None
    if section_titles is not None:
        positions = [p for p, _ in section_titles]
        # Only renames: which sections there are changes with the next round, as which entries there are
        if len(set(positions)) != len(positions) or not set(positions) <= {s.position for s in rnd.sections}:
            raise Conflict("sections_fixed_while_open")
        cleaned = _clean_sections([Section(t, 0) for _, t in section_titles], 0, filled=False)
        renames = {p: s.title for p, s in zip(positions, cleaned)}
    is_pictures = survey.kind == SurveyKind.PICTURES
    if is_pictures and items is not None:
        # A pair's text is made from its labels; its pictures stay as they are until the next round
        raise Conflict("pictures_fixed_while_open")
    if not is_pictures:
        _only_own_kind(survey.kind, None, question, labels)
    title, texts = _clean(title, None if items is None else [i.text for i in items])
    if is_pictures and question is not None:
        question = _clean_question(question)
    if is_pictures and labels is not None:
        given = labels
        labels = {item_id: (pictures.clean_label(a), pictures.clean_label(b)) for item_id, a, b in given}
        # Only the pairs whose labels changed need be given, but each must be one of the round's pairs, once
        if len(labels) != len(given) or not set(labels) <= {ri.item_id for ri in rnd.items}:
            raise Conflict("pictures_fixed_while_open")
    if title is not None:
        survey.title = title
    if renames:
        # A heading is not asked: renaming it asks nobody to check their answers again
        for s in rnd.sections:
            s.title = renames.get(s.position, s.title)
    if is_pictures and question is not None:
        # Not a rewording: the question's wording rarely changes what people pick
        survey.question = question
    if is_pictures and labels is not None:
        now = timeutil.utcnow()
        for ri in rnd.items:
            if ri.item_id not in labels:
                continue
            new = labels[ri.item_id]
            # The labels, not the summary line: ("a / b", "c") and ("a", "b / c") read alike but are not the same
            if new != (ri.label_a or "", ri.label_b or ""):
                # As for rewording: those who answered are asked to check
                ri.previous_text = ri.text
                ri.changed_at = now
                ri.text = summary(*new)
            ri.label_a, ri.label_b = new
    if items is not None:
        # Answers hang on the entries: which ones are asked can only change with the next round
        by_id = {ri.item_id: ri for ri in rnd.items}
        ids = [i.item_id for i in items]
        if len(ids) != len(by_id) or set(ids) != set(by_id):
            raise Conflict("items_fixed_while_open")
        now = timeutil.utcnow()
        for text, entry in zip(texts, items):
            ri = by_id[entry.item_id]
            if text != ri.text:
                # Remember the wording before and when, so those who answered it can be asked again
                ri.previous_text = ri.text
                ri.changed_at = now
                ri.text = text
    present = {p.user_id for p in rnd.participants}
    for person in _people(db, add_ids):
        if person.id not in present:
            rnd.participants.append(RoundParticipant(user_id=person.id))
            present.add(person.id)
    submitted = {s.user_id for s in rnd.submissions}
    for user_id in remove_ids:
        if user_id in submitted:
            raise Conflict("participant_has_submitted")
        for p in list(rnd.participants):
            if p.user_id == user_id:
                rnd.participants.remove(p)
                present.discard(user_id)
    if not present:
        raise Refused("participants_missing")
    db.flush()
    return rnd


def close_round(db: Session, survey: Survey) -> Round:
    rnd = _open_round(survey)
    rnd.closed_at = timeutil.utcnow()
    db.flush()
    return rnd


def _last_pictures(survey: Survey) -> dict[int, tuple[str, str]]:
    """Each pair's two pictures (A, B) in the last round it was in."""
    out = {}
    for rnd in survey.rounds:
        for ri in rnd.items:
            out[ri.item_id] = (ri.picture_a_id, ri.picture_b_id)
    return out


def send_again(
    db: Session,
    survey: Survey,
    title: str,
    items: list[ItemText],
    participant_ids: list[int],
    *,
    question: str | None = None,
    pairs: list[Pair] | None = None,
    sections: Sequence[Section] | None = None,
) -> Round:
    """items for a yes/no survey, question and pairs for a picture survey, sections: headings over them. A pair keeps its item (its row in the
    comparison) only while its two pictures stay the same, A and B in place; otherwise it starts a new one."""
    last = current_round(survey)
    if is_draft(survey):
        raise Conflict("not_sent_yet")
    if last.closed_at is None:
        raise Conflict("round_open")
    is_pictures = survey.kind == SurveyKind.PICTURES
    _only_own_kind(survey.kind, items, question, pairs)
    if is_pictures:
        title, _ = _clean(title, None)
        question, pairs = _clean_pairs(db, survey.author, question, pairs or [])
        entries = pairs
    else:
        title, texts = _clean(title, [i.text for i in items])
        entries = items
    sections = _clean_sections(sections, len(entries), filled=True)
    if not participant_ids:
        raise Refused("participants_missing")
    people = _people(db, participant_ids)
    known = {i.id for i in db.query(Item).filter(Item.survey_id == survey.id)}
    given = [e.item_id for e in entries if e.item_id is not None]
    if any(i not in known for i in given):
        raise Refused("unknown_item")
    if len(set(given)) != len(given):
        raise Refused("items_duplicate")
    survey.title = title
    if is_pictures:
        survey.question = question
        before = _last_pictures(survey)
    rnd = Round(number=last.number + 1, opened_at=timeutil.utcnow())
    survey.rounds.append(rnd)
    db.flush()
    for position, entry in enumerate(entries):
        item_id = entry.item_id
        if is_pictures and item_id is not None and before.get(item_id) != (entry.picture_a, entry.picture_b):
            # Another picture (or A and B swapped): a new pair, so each row always compares the same two pictures
            item_id = None
        if item_id is None:
            item_id = _new_item(db, survey)
        if is_pictures:
            rnd.items.append(_pair_item(item_id, position, entry))
        else:
            rnd.items.append(RoundItem(item_id=item_id, position=position, text=texts[position]))
    _set_sections(rnd, sections)
    rnd.participants.extend(RoundParticipant(user_id=p.id) for p in people)
    db.flush()
    return rnd


def _naive_utc(at: datetime | None) -> datetime | None:
    """The form the database holds, whether the page sent a zone or not."""
    if at is not None and at.tzinfo is not None:
        return at.astimezone(timezone.utc).replace(tzinfo=None)
    return at


def submit(
    db: Session,
    survey: Survey,
    person: User,
    answers: dict[int, AnswerValue],
    *,
    seen_round: int | None = None,
    seen_changed_at: dict[int, datetime | None] | None = None,
) -> Submission:
    """seen_*: what the person's page showed (the round and each entry's changed_at). A submit from a page that is out
    of date is refused, so an answer is never stored against wording the person did not see. None: not checked."""
    rnd = _open_round(survey)
    # A second guard: who may see the survey is decided by the caller
    if person.id not in {p.user_id for p in rnd.participants}:
        raise NotFound("not_found")
    if seen_round is not None and seen_round != rnd.number:
        raise Conflict("survey_changed")
    if seen_changed_at is not None:
        current = {ri.item_id: ri.changed_at for ri in rnd.items}
        # Entries the page doesn't know are left to the completeness check below
        if any(item_id in current and _naive_utc(at) != current[item_id] for item_id, at in seen_changed_at.items()):
            raise Conflict("survey_changed")
    if any(AnswerValue(v) not in VALUES[survey.kind] for v in answers.values()):
        # a/b on a yes/no survey or yes/maybe/no on a picture survey
        raise Unprocessable("answer_wrong_kind")
    if set(answers) != {ri.item_id for ri in rnd.items}:
        raise Conflict("answers_incomplete")
    db.query(Answer).filter_by(round_id=rnd.id, user_id=person.id).delete()
    for item_id, value in answers.items():
        db.add(Answer(round_id=rnd.id, item_id=item_id, user_id=person.id, value=AnswerValue(value)))
    submission = db.get(Submission, (rnd.id, person.id))
    if submission is None:
        submission = Submission(round_id=rnd.id, user_id=person.id)
        db.add(submission)
    # Set by hand: the column default would not follow a patched clock
    submission.submitted_at = timeutil.utcnow()
    db.flush()
    db.expire(rnd, ["answers", "submissions"])
    return submission


def _submitted_at(rnd: Round, user_id: int):
    return next((s.submitted_at for s in rnd.submissions if s.user_id == user_id), None)


def needs_check(rnd: Round, user_id: int) -> bool:
    """They answered, and an entry was reworded after that."""
    at = _submitted_at(rnd, user_id)
    return at is not None and any(ri.changed_at is not None and ri.changed_at > at for ri in rnd.items)


def old_wording(rnd: Round, user_id: int, item_id: int) -> bool:
    at = _submitted_at(rnd, user_id)
    return at is not None and any(
        ri.item_id == item_id and ri.changed_at is not None and ri.changed_at > at for ri in rnd.items
    )


def _pictures_of(db: Session, survey_id: str) -> set[str]:
    """The pictures the survey's pairs use, in any round."""
    rows = db.execute(
        select(RoundItem.picture_a_id, RoundItem.picture_b_id)
        .join(Round, Round.id == RoundItem.round_id)
        .where(Round.survey_id == survey_id)
    )
    return {pid for row in rows for pid in row if pid is not None}


def only_here_pictures(db: Session, survey: Survey) -> int:
    """How many of the survey's pictures no other survey uses (in any round): those `delete` would remove."""
    mine = _pictures_of(db, survey.id)
    if not mine:
        return 0
    rows = db.execute(
        select(RoundItem.picture_a_id, RoundItem.picture_b_id)
        .join(Round, Round.id == RoundItem.round_id)
        .where(
            Round.survey_id != survey.id,
            or_(RoundItem.picture_a_id.in_(mine), RoundItem.picture_b_id.in_(mine)),
        )
    )
    elsewhere = {pid for row in rows for pid in row}
    return len(mine - elsewhere)


def delete(db: Session, survey: Survey, *, with_pictures: bool = False) -> None:
    """The survey with its rounds; with_pictures: also its pictures that no other survey uses, in the same
    transaction. Without it every picture stays in the collection."""
    former = _pictures_of(db, survey.id) if with_pictures else set()
    db.delete(survey)
    db.flush()
    for pid in former:
        picture = db.get(Picture, pid)
        if picture is not None and pictures.uses(db, picture) == 0:
            db.delete(picture)
    db.flush()


def default_participants(survey: Survey) -> list[User]:
    """For the send-again form: who was asked last time, as far as the hub still lists them."""
    return [
        p.user for p in sorted(current_round(survey).participants, key=lambda p: p.user_id) if p.user.is_active
    ]
