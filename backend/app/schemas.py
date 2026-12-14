from datetime import datetime
from typing import Annotated, Literal

from pydantic import BaseModel, ConfigDict, Field

from .limits import MAX_ITEM, MAX_ITEMS, MAX_SECTION_TITLE, MAX_SECTIONS, MAX_TITLE, MIN_ITEMS

from .models import AnswerValue, SurveyKind, UserRole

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


class DraftRow(BaseModel):
    id: str
    # "" while it has none (the page shows "Untitled")
    title: str
    kind: SurveyKind
    # How many entries or pairs it has so far
    size: int


class HomeOut(BaseModel):
    to_answer: list[ToAnswer]
    mine: list[Mine]
    # The viewer's own drafts, newest first
    drafts: list[DraftRow]


class SectionOut(BaseModel):
    # Known by its place among the round's sections (renames name it so)
    position: int
    title: str
    # The position of its first entry in the round's entries
    start: int


class SectionIn(BaseModel):
    title: str
    # Index into the request's own items (or pairs) of the section's first entry
    start: int


class SectionTitleIn(BaseModel):
    position: int
    title: str


class RoundItemOut(BaseModel):
    item_id: int
    # A pair's text: its labels "A / B", "" when it has none
    text: str
    changed_at: datetime | None
    previous_text: str | None
    # Picture surveys: the pair's pictures (ids) and labels; None for yes/no entries
    picture_a: str | None
    picture_b: str | None
    label_a: str | None
    label_b: str | None
    # Only meaningful for the viewer as participant: the entry was reworded after they answered
    changed_since_my_submit: bool


class RoundView(BaseModel):
    number: int
    # None: a draft, not sent yet
    opened_at: datetime | None
    closed_at: datetime | None
    items: list[RoundItemOut]
    sections: list[SectionOut]


class ParticipantOut(BaseModel):
    person: PersonOut
    # False: the hub no longer lists them
    active: bool
    submitted: bool
    needs_check: bool


class SurveyView(BaseModel):
    id: str
    title: str
    kind: SurveyKind
    # Picture surveys only
    question: str | None
    author: PersonOut
    is_author: bool
    is_participant: bool
    # Not sent yet: only its author ever sees it
    draft: bool
    round: RoundView
    my_answers: dict[int, AnswerValue] | None
    my_submitted_at: datetime | None
    # Author only: None for everyone else
    participants: list[ParticipantOut] | None
    default_participants: list[int] | None
    # Author only (None for everyone else): how many of the survey's pictures no other survey uses
    only_here_pictures: int | None


class PairIn(BaseModel):
    # Ids of pictures in the author's collection
    picture_a: str
    picture_b: str
    label_a: str = ""
    label_b: str = ""


class DraftPairIn(BaseModel):
    # Ids of pictures in the author's collection; a draft's pair may lack one for now
    picture_a: str | None = None
    picture_b: str | None = None
    label_a: str = ""
    label_b: str = ""


class DraftIn(BaseModel):
    """A draft's whole content as the form has it; only the limits are checked until it is sent."""

    title: str = ""
    kind: SurveyKind = SurveyKind.YES_NO
    items: list[str] = []
    question: str | None = None
    pairs: list[DraftPairIn] = []
    sections: list[SectionIn] = []


class SendIn(BaseModel):
    participants: list[int]


class SurveyIn(BaseModel):
    title: str
    kind: SurveyKind = SurveyKind.YES_NO
    # yes_no: the entries
    items: list[str] = []
    # pictures: the question and the pairs
    question: str | None = None
    pairs: list[PairIn] = []
    # Headings between the items (or pairs)
    sections: list[SectionIn] = []
    participants: list[int]


class ImportSection(BaseModel):
    model_config = ConfigDict(extra="forbid")

    title: str = Field(min_length=1, max_length=MAX_SECTION_TITLE, description="The topic's heading.")
    items: list[Annotated[str, Field(min_length=1, max_length=MAX_ITEM)]] = Field(
        min_length=1, max_length=MAX_ITEMS, description="The options or questions under this heading."
    )


class SurveyImport(BaseModel):
    """A new survey as an AI writes it after a chat (served as JSON Schema at /api/survey-schema). The descriptions
    are for that AI reader, so they are English; the survey's own texts stay in the family's language. Every field of
    SurveyIn is here too (tests/test_survey_schema.py), participants as names instead of the app's ids."""

    model_config = ConfigDict(
        extra="forbid",
        json_schema_extra={
            # Entries counted over items and sections together (no JSON Schema keyword says that): for the page
            "x-min-entries": MIN_ITEMS,
            "description": (
                "One family survey. Answer with exactly one JSON object matching this schema and nothing else. "
                "Each item is one option or question that every participant answers with yes, maybe or no. "
                "Write the texts in the language of the conversation. Items must differ from each other "
                "(ignoring upper and lower case) and must not be blank. When the items fall into topics, put them "
                "into sections (a heading each); items without a topic go into the top-level items. There must be "
                "at least one item in all."
            )
        },
    )

    title: str = Field(min_length=1, max_length=MAX_TITLE, description="Short title of the survey.")
    items: list[Annotated[str, Field(min_length=1, max_length=MAX_ITEM)]] = Field(
        default=[],
        max_length=MAX_ITEMS,
        description=(
            "The options or questions without a topic, one per entry, each answered yes / maybe / no. Shown before "
            f"the sections. Together with the sections' items at most {MAX_ITEMS}."
        ),
    )
    sections: list[ImportSection] = Field(
        default=[],
        max_length=MAX_SECTIONS,
        description="Topics, each a heading with its own items, in the order they should be shown. Optional.",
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


class PairLabelsIn(BaseModel):
    item_id: int
    label_a: str
    label_b: str


class RoundEditIn(BaseModel):
    title: str | None = None
    # yes_no: every entry's wording
    items: list[ItemTextIn] | None = None
    # pictures: the question; labels of the pairs to change, each one of the open round's (pictures can't change)
    question: str | None = None
    labels: list[PairLabelsIn] | None = None
    # Renames of the open round's sections (which sections there are changes with the next round only)
    sections: list[SectionTitleIn] | None = None
    add: list[int] = []
    remove: list[int] = []


class AgainItemIn(BaseModel):
    # None: a new entry
    item_id: int | None
    text: str


class AgainPairIn(BaseModel):
    # None: a new pair. A pair whose pictures changed (or swapped sides) becomes a new one anyway
    item_id: int | None
    picture_a: str
    picture_b: str
    label_a: str = ""
    label_b: str = ""


class AgainIn(BaseModel):
    title: str
    # yes_no
    items: list[AgainItemIn] = []
    # pictures
    question: str | None = None
    pairs: list[AgainPairIn] = []
    sections: list[SectionIn] = []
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
    # Picture surveys, as shown in this round; None for yes/no entries
    picture_a: str | None
    picture_b: str | None
    label_a: str | None
    label_b: str | None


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
    sections: list[SectionOut]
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
