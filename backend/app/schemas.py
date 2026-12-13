from datetime import datetime
from typing import Annotated, Literal

from pydantic import BaseModel, ConfigDict, Field

from .limits import MAX_ITEM, MAX_ITEMS, MAX_TITLE, MIN_ITEMS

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


class PictureLimits(BaseModel):
    """The picture surveys' limits from limits.py: the page checks with these, never its own copy."""

    max_question: int
    max_label: int
    max_category: int
    max_pairs: int
    max_upload_bytes: int


class ConfigOut(BaseModel):
    hub_public_url: str
    logout_url: str
    default_language: Language
    picture_limits: PictureLimits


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


class SurveyImport(BaseModel):
    """A new survey as an AI writes it after a chat (served as JSON Schema at /api/survey-schema). The descriptions
    are for that AI reader, so they are English; the survey's own texts stay in the family's language. Every field of
    SurveyIn is here too (tests/test_survey_schema.py), participants as names instead of the app's ids."""

    model_config = ConfigDict(
        extra="forbid",
        json_schema_extra={
            "description": (
                "One family survey. Answer with exactly one JSON object matching this schema and nothing else. "
                "Each item is one option or question that every participant answers with yes, maybe or no. "
                "Write the texts in the language of the conversation. Items must differ from each other "
                "(ignoring upper and lower case) and must not be blank."
            )
        },
    )

    title: str = Field(min_length=1, max_length=MAX_TITLE, description="Short title of the survey.")
    items: list[Annotated[str, Field(min_length=1, max_length=MAX_ITEM)]] = Field(
        min_length=MIN_ITEMS,
        max_length=MAX_ITEMS,
        description="The options or questions, one per entry, each answered yes / maybe / no.",
    )
    participants: list[str] = Field(
        default=[],
        description="First names of the family members who should answer. Optional; leave empty if unknown.",
    )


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


# Pictures


class PictureOut(BaseModel):
    id: str
    label: str
    # "": no category
    category: str
    width: int
    height: int
    # How many of the owner's surveys use it (in any round): one in use can't be deleted
    uses: int


class PictureEditIn(BaseModel):
    # None: unchanged
    label: str | None = None
    # None: unchanged; "": no category
    category: str | None = None


class PictureFromLinkIn(BaseModel):
    url: str = Field(max_length=2048)


class CategoryOut(BaseModel):
    name: str
    count: int


class CategoriesOut(BaseModel):
    # Alphabetical, regardless of case
    categories: list[CategoryOut]
    # Pictures without a category
    uncategorised: int


class PictureUsageOut(BaseModel):
    count: int
    # Stored pictures and thumbnails together
    bytes: int
