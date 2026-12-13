from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime, timezone

from sqlalchemy.orm import Session

from . import timeutil
from .errors import Conflict, NotFound, Refused
from .limits import MAX_ITEM, MAX_ITEMS, MAX_TITLE
from .models import Answer, AnswerValue, Item, Round, RoundItem, RoundParticipant, Submission, Survey, User



@dataclass
class ItemText:
    # None: a new entry; otherwise the entry of this survey whose wording this is
    item_id: int | None
    text: str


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


def _open_round(survey: Survey) -> Round:
    rnd = current_round(survey)
    if rnd.closed_at is not None:
        raise Conflict("round_closed")
    return rnd


def create_survey(db: Session, author: User, title: str, items: list[str], participant_ids: list[int]) -> Survey:
    title, items = _clean(title, items)
    if not participant_ids:
        raise Refused("participants_missing")
    people = _people(db, participant_ids)
    now = timeutil.utcnow()
    survey = Survey(author_id=author.id, title=title, created_at=now)
    rnd = Round(number=1, opened_at=now)
    survey.rounds.append(rnd)
    db.add(survey)
    db.flush()
    for position, text in enumerate(items):
        item = Item(survey_id=survey.id)
        db.add(item)
        db.flush()
        rnd.items.append(RoundItem(item_id=item.id, position=position, text=text))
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
) -> Round:
    rnd = _open_round(survey)
    title, texts = _clean(title, None if items is None else [i.text for i in items])
    if title is not None:
        survey.title = title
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


def send_again(db: Session, survey: Survey, title: str, items: list[ItemText], participant_ids: list[int]) -> Round:
    last = current_round(survey)
    if last.closed_at is None:
        raise Conflict("round_open")
    title, texts = _clean(title, [i.text for i in items])
    if not participant_ids:
        raise Refused("participants_missing")
    people = _people(db, participant_ids)
    known = {i.id for i in db.query(Item).filter(Item.survey_id == survey.id)}
    given = [i.item_id for i in items if i.item_id is not None]
    if any(i not in known for i in given):
        raise Refused("unknown_item")
    if len(set(given)) != len(given):
        raise Refused("items_duplicate")
    survey.title = title
    rnd = Round(number=last.number + 1, opened_at=timeutil.utcnow())
    survey.rounds.append(rnd)
    db.flush()
    for position, (text, entry) in enumerate(zip(texts, items)):
        item_id = entry.item_id
        if item_id is None:
            item = Item(survey_id=survey.id)
            db.add(item)
            db.flush()
            item_id = item.id
        rnd.items.append(RoundItem(item_id=item_id, position=position, text=text))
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


def default_participants(survey: Survey) -> list[User]:
    """For the send-again form: who was asked last time, as far as the hub still lists them."""
    return [
        p.user for p in sorted(current_round(survey).participants, key=lambda p: p.user_id) if p.user.is_active
    ]
