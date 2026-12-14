"""The survey routes. They only translate: the rules are in surveys.py, who may see what in visibility.py."""

from typing import Literal

from fastapi import APIRouter, Depends, Response
from sqlalchemy.orm import Session

from . import auth, schemas, surveys, visibility
from .database import get_db
from .errors import Conflict
from .models import Survey, User
from .surveys import ItemText, Pair, Section

router = APIRouter(tags=["surveys"])

SCHEMA_ID = "family-survey/survey-import/v1"


def person(user: User) -> schemas.PersonOut:
    return schemas.PersonOut(id=user.id, name=user.name, color=user.color)


def _total(rnd) -> int:
    """Active participants plus inactive ones who answered: those who lost access before answering can't hold the
    round up, but their answers still count."""
    submitted = {s.user_id for s in rnd.submissions}
    return sum(1 for p in rnd.participants if p.user.is_active or p.user_id in submitted)


def _status(rnd, user_id: int) -> str:
    if not any(s.user_id == user_id for s in rnd.submissions):
        return "new"
    return "check" if surveys.needs_check(rnd, user_id) else "submitted"


@router.get("/home", response_model=schemas.HomeOut)
def home(viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    to_answer = []
    for survey in db.query(Survey):
        rnd = surveys.current_round(survey)
        if rnd.closed_at is None and any(p.user_id == viewer.id for p in rnd.participants):
            to_answer.append((rnd.opened_at, survey, rnd))
    to_answer.sort(key=lambda t: t[0], reverse=True)
    mine, drafts = [], []
    for survey in db.query(Survey).filter(Survey.author_id == viewer.id):
        if surveys.is_draft(survey):
            drafts.append(survey)
        else:
            mine.append((survey, surveys.current_round(survey)))
    drafts.sort(key=lambda s: s.created_at, reverse=True)
    # Open ones first, then by the last time a round was opened
    mine.sort(key=lambda t: (t[1].closed_at is None, t[1].opened_at), reverse=True)
    return schemas.HomeOut(
        to_answer=[
            schemas.ToAnswer(
                id=s.id, title=s.title, author=person(s.author), round=r.number, status=_status(r, viewer.id)
            )
            for _, s, r in to_answer
        ],
        mine=[
            schemas.Mine(
                id=s.id,
                title=s.title,
                round=r.number,
                open=r.closed_at is None,
                submitted=len(r.submissions),
                total=_total(r),
            )
            for s, r in mine
        ],
        drafts=[
            schemas.DraftRow(id=s.id, title=s.title, kind=s.kind, size=len(surveys.current_round(s).items))
            for s in drafts
        ],
    )


def _pair_fields(ri) -> dict:
    return {"picture_a": ri.picture_a_id, "picture_b": ri.picture_b_id, "label_a": ri.label_a, "label_b": ri.label_b}


def _view(db: Session, survey: Survey, viewer: auth.Viewer) -> schemas.SurveyView:
    rnd = surveys.current_round(survey)
    is_author = survey.author_id == viewer.id
    is_participant = any(p.user_id == viewer.id for p in rnd.participants)
    mine = next((s for s in rnd.submissions if s.user_id == viewer.id), None)
    answers = {a.item_id: a.value for a in rnd.answers if a.user_id == viewer.id}
    my_at = mine.submitted_at if mine else None
    participants = default = only_here = None
    if is_author:
        only_here = surveys.only_here_pictures(db, survey)
        participants = [
            schemas.ParticipantOut(
                person=person(p.user),
                active=p.user.is_active,
                submitted=any(s.user_id == p.user_id for s in rnd.submissions),
                needs_check=surveys.needs_check(rnd, p.user_id),
            )
            for p in sorted(rnd.participants, key=lambda p: p.user.name_key)
        ]
        default = [u.id for u in surveys.default_participants(survey)]
    return schemas.SurveyView(
        id=survey.id,
        title=survey.title,
        kind=survey.kind,
        question=survey.question,
        author=person(survey.author),
        is_author=is_author,
        is_participant=is_participant,
        draft=surveys.is_draft(survey),
        round=schemas.RoundView(
            number=rnd.number,
            opened_at=rnd.opened_at,
            closed_at=rnd.closed_at,
            items=[
                schemas.RoundItemOut(
                    item_id=ri.item_id,
                    text=ri.text,
                    changed_at=ri.changed_at,
                    previous_text=ri.previous_text,
                    changed_since_my_submit=my_at is not None and ri.changed_at is not None and ri.changed_at > my_at,
                    **_pair_fields(ri),
                )
                for ri in rnd.items
            ],
            sections=_sections_out(rnd),
        ),
        my_answers=answers if mine else None,
        my_submitted_at=my_at,
        participants=participants,
        default_participants=default,
        only_here_pictures=only_here,
    )


@router.get("/surveys/{survey_id}", response_model=schemas.SurveyView)
def get_survey(survey_id: str, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    access = visibility.load_for(db, survey_id, viewer)
    return _view(db, access.survey, viewer)


@router.post("/surveys", response_model=schemas.CreatedOut, status_code=201)
def create(body: schemas.SurveyIn, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    pairs = [Pair(None, p.picture_a, p.picture_b, p.label_a, p.label_b) for p in body.pairs]
    survey = surveys.create_survey(
        db,
        viewer.user,
        body.title,
        body.items,
        body.participants,
        kind=body.kind,
        question=body.question,
        pairs=pairs,
        sections=_sections(body.sections),
    )
    db.commit()
    return schemas.CreatedOut(id=survey.id)


def _sections(given: list[schemas.SectionIn]) -> list[Section]:
    return [Section(s.title, s.start) for s in given]


def _sections_out(rnd) -> list[schemas.SectionOut]:
    return [schemas.SectionOut(position=s.position, title=s.title, start=s.start) for s in rnd.sections]


def _draft_args(body: schemas.DraftIn) -> dict:
    pairs = [Pair(None, p.picture_a, p.picture_b, p.label_a, p.label_b) for p in body.pairs]
    return {
        "kind": body.kind,
        "title": body.title,
        "items": body.items,
        "question": body.question,
        "pairs": pairs,
        "sections": _sections(body.sections),
    }


@router.post("/drafts", response_model=schemas.CreatedOut, status_code=201)
def new_draft(body: schemas.DraftIn, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    survey = surveys.save_draft(db, viewer.user, None, **_draft_args(body))
    db.commit()
    return schemas.CreatedOut(id=survey.id)


@router.put("/drafts/{survey_id}", response_model=schemas.SurveyView)
def save_draft(
    survey_id: str, body: schemas.DraftIn, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)
):
    survey = visibility.load_as_author(db, survey_id, viewer)
    surveys.save_draft(db, viewer.user, survey, **_draft_args(body))
    db.commit()
    return _view(db, survey, viewer)


@router.post("/drafts/{survey_id}/send", response_model=schemas.SurveyView)
def send_draft(
    survey_id: str, body: schemas.SendIn, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)
):
    survey = visibility.load_as_author(db, survey_id, viewer)
    surveys.send_draft(db, survey, body.participants)
    db.commit()
    return _view(db, survey, viewer)


@router.patch("/surveys/{survey_id}/round", response_model=schemas.SurveyView)
def edit_round(
    survey_id: str,
    body: schemas.RoundEditIn,
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    survey = visibility.load_as_author(db, survey_id, viewer)
    items = None if body.items is None else [ItemText(i.item_id, i.text) for i in body.items]
    labels = None if body.labels is None else [(pl.item_id, pl.label_a, pl.label_b) for pl in body.labels]
    surveys.edit_open_round(
        db,
        survey,
        title=body.title,
        items=items,
        add_ids=body.add,
        remove_ids=body.remove,
        question=body.question,
        labels=labels,
        section_titles=None if body.sections is None else [(s.position, s.title) for s in body.sections],
    )
    db.commit()
    return _view(db, survey, viewer)


@router.post("/surveys/{survey_id}/round/close", response_model=schemas.SurveyView)
def close(survey_id: str, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    survey = visibility.load_as_author(db, survey_id, viewer)
    surveys.close_round(db, survey)
    db.commit()
    return _view(db, survey, viewer)


@router.post("/surveys/{survey_id}/rounds", response_model=schemas.SurveyView)
def again(
    survey_id: str, body: schemas.AgainIn, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)
):
    survey = visibility.load_as_author(db, survey_id, viewer)
    items = [ItemText(i.item_id, i.text) for i in body.items]
    pairs = [Pair(p.item_id, p.picture_a, p.picture_b, p.label_a, p.label_b) for p in body.pairs]
    surveys.send_again(
        db,
        survey,
        body.title,
        items,
        body.participants,
        question=body.question,
        pairs=pairs,
        sections=_sections(body.sections),
    )
    db.commit()
    return _view(db, survey, viewer)


@router.put("/surveys/{survey_id}/answers", response_model=schemas.SurveyView)
def answer(
    survey_id: str, body: schemas.AnswersIn, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)
):
    access = visibility.load_for(db, survey_id, viewer)
    given = {a.item_id: a.value for a in body.answers}
    if len(given) != len(body.answers):
        # The same entry twice: not a complete set of answers
        raise Conflict("answers_incomplete")
    surveys.submit(
        db,
        access.survey,
        viewer.user,
        given,
        seen_round=body.round,
        seen_changed_at={a.item_id: a.changed_at for a in body.answers},
    )
    db.commit()
    return _view(db, access.survey, viewer)


@router.delete("/surveys/{survey_id}", status_code=204)
def delete(
    survey_id: str,
    pictures: Literal["delete"] | None = None,
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    """pictures=delete: also the survey's pictures that no other survey uses; without it they all stay."""
    survey = visibility.load_as_author(db, survey_id, viewer)
    surveys.delete(db, survey, with_pictures=pictures == "delete")
    db.commit()
    return Response(status_code=204)


@router.get("/surveys/{survey_id}/results", response_model=schemas.ResultsOut)
def results(survey_id: str, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    survey = visibility.load_as_author(db, survey_id, viewer)
    if surveys.is_draft(survey):
        raise Conflict("not_sent_yet")
    rounds = []
    for rnd in survey.rounds:
        by_id = {u.user_id: u.user for u in rnd.participants}
        for s in rnd.submissions:
            by_id.setdefault(s.user_id, db.get(User, s.user_id))
        order = {ri.item_id: ri.position for ri in rnd.items}
        answers = sorted(rnd.answers, key=lambda a: (by_id[a.user_id].name_key, order[a.item_id]))
        rounds.append(
            schemas.RoundResult(
                number=rnd.number,
                opened_at=rnd.opened_at,
                closed_at=rnd.closed_at,
                submitted=len(rnd.submissions),
                total=_total(rnd),
                items=[schemas.ResultItem(item_id=ri.item_id, text=ri.text, **_pair_fields(ri)) for ri in rnd.items],
                sections=_sections_out(rnd),
                answers=[
                    schemas.ResultAnswer(
                        person=person(by_id[a.user_id]),
                        item_id=a.item_id,
                        value=a.value,
                        old_wording=surveys.old_wording(rnd, a.user_id, a.item_id),
                    )
                    for a in answers
                ],
            )
        )
    return schemas.ResultsOut(rounds=rounds)


@router.get("/survey-schema")
def survey_schema(response: Response, _viewer: auth.Viewer = Depends(auth.get_viewer)) -> dict:
    """The import format as JSON Schema, generated from schemas.SurveyImport: nobody writes it by hand, so it can't
    disagree with the limits. The page reads its limits from here, and copies it for the family chat's AI."""
    response.headers["Cache-Control"] = "private, max-age=3600"
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": SCHEMA_ID,
        **schemas.SurveyImport.model_json_schema(),
        "title": "Family survey import",
    }
