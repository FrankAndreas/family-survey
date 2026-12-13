"""Who sees which survey. The one place that decides: the author sees everything, a participant sees the current round
while it is open, and for anyone else the survey does not exist (404, never 403, so a survey's existence stays secret)."""

from dataclasses import dataclass

from sqlalchemy.orm import Session

from . import surveys
from .auth import Viewer
from .errors import Conflict, NotFound
from .ids import parse_id
from .models import Survey


@dataclass
class Access:
    survey: Survey
    is_author: bool
    is_participant: bool


def _find(db: Session, survey_id: str) -> Survey:
    survey = db.get(Survey, parse_id(survey_id))
    if survey is None:
        raise NotFound("not_found")
    return survey


def load_for(db: Session, survey_id: str, viewer: Viewer) -> Access:
    survey = _find(db, survey_id)
    is_author = survey.author_id == viewer.id
    rnd = surveys.current_round(survey)
    is_participant = any(p.user_id == viewer.id for p in rnd.participants)
    if not is_author and is_participant and rnd.closed_at is not None:
        # Their link says the survey is closed rather than pretending it doesn't exist
        raise Conflict("round_closed")
    if not is_author and not is_participant:
        raise NotFound("not_found")
    return Access(survey, is_author, is_participant)


def load_as_author(db: Session, survey_id: str, viewer: Viewer) -> Survey:
    survey = _find(db, survey_id)
    if survey.author_id != viewer.id:
        raise NotFound("not_found")
    return survey
