from datetime import datetime
from typing import Literal

from pydantic import BaseModel

from .models import AnswerValue, UserRole

Language = Literal["de", "en"]


class MeOut(BaseModel):
    id: int
    name: str
    role: UserRole
    # The language the person sees: their own choice in the hub, or the default language
    language: Language
    # The person's look from the family hub (family-hub-theme); the page shows the default for one it doesn't know
    theme: str
    # The person's colour from the hub (#rrggbb), None: none chosen
    color: str | None
    # Through the Cloudflare tunnel (spec); the page can hide things for it
    outside: bool


class PersonOut(BaseModel):
    """What anyone may know of a person: never e-mail, role, theme or language (those are only in MeOut, for oneself)."""

    id: int
    name: str
    # The person's colour from the hub (#rrggbb), None: none chosen
    color: str | None


class ConfigOut(BaseModel):
    hub_public_url: str
    logout_url: str
    default_language: Language


# Surveys


class ToAnswer(BaseModel):
    id: str
    title: str
    author: PersonOut
    round: int
    # new: not answered yet; submitted: answered; check: answered, then an entry was reworded
    status: Literal["new", "submitted", "check"]


class Mine(BaseModel):
    id: str
    title: str
    round: int
    open: bool
    submitted: int
    total: int


class HomeOut(BaseModel):
    to_answer: list[ToAnswer]
    mine: list[Mine]


class RoundItemOut(BaseModel):
    item_id: int
    text: str
    changed_at: datetime | None
    previous_text: str | None
    # Only meaningful for the viewer as participant: the entry was reworded after they answered
    changed_since_my_submit: bool


class RoundView(BaseModel):
    number: int
    opened_at: datetime
    closed_at: datetime | None
    items: list[RoundItemOut]


class ParticipantOut(BaseModel):
    person: PersonOut
    # False: the hub no longer lists them
    active: bool
    submitted: bool
    needs_check: bool


class SurveyView(BaseModel):
    id: str
    title: str
    author: PersonOut
    is_author: bool
    is_participant: bool
    round: RoundView
    my_answers: dict[int, AnswerValue] | None
    my_submitted_at: datetime | None
    # Author only: None for everyone else
    participants: list[ParticipantOut] | None
    default_participants: list[int] | None


class SurveyIn(BaseModel):
    title: str
    items: list[str]
    participants: list[int]


class CreatedOut(BaseModel):
    id: str


class ItemTextIn(BaseModel):
    item_id: int
    text: str


class RoundEditIn(BaseModel):
    title: str | None = None
    items: list[ItemTextIn] | None = None
    add: list[int] = []
    remove: list[int] = []


class AgainItemIn(BaseModel):
    # None: a new entry
    item_id: int | None
    text: str


class AgainIn(BaseModel):
    title: str
    items: list[AgainItemIn]
    participants: list[int]


class AnswerIn(BaseModel):
    item_id: int
    # The enum, so a wrong value is a 422 and never reaches the rules
    value: AnswerValue
    # The entry's changed_at as the page showed it: a reworded entry means the person has not seen the new wording
    changed_at: datetime | None


class AnswersIn(BaseModel):
    # The round the page showed
    round: int
    answers: list[AnswerIn]


class ResultItem(BaseModel):
    item_id: int
    text: str


class ResultAnswer(BaseModel):
    person: PersonOut
    item_id: int
    value: AnswerValue
    # They answered before the entry was reworded
    old_wording: bool


class RoundResult(BaseModel):
    number: int
    opened_at: datetime
    closed_at: datetime | None
    submitted: int
    total: int
    items: list[ResultItem]
    answers: list[ResultAnswer]


class ResultsOut(BaseModel):
    rounds: list[RoundResult]
