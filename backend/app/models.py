import enum
import uuid

from sqlalchemy import (
    Boolean,
    Column,
    DateTime,
    Enum,
    ForeignKey,
    Index,
    Integer,
    LargeBinary,
    String,
    UniqueConstraint,
    text,
)
from sqlalchemy.orm import relationship

from .database import Base
from .limits import MAX_CATEGORY, MAX_ITEM, MAX_LABEL, MAX_QUESTION, MAX_SECTION_TITLE, MAX_TITLE
from .timeutil import utcnow


class UserRole(str, enum.Enum):
    PARENT = "PARENT"
    CHILD = "CHILD"


class User(Base):
    __tablename__ = "users"
    # Never reuse ids: surveys name their creator by id, so a deleted person's id must not go to a new one
    __table_args__ = {"sqlite_autoincrement": True}

    id = Column(Integer, primary_key=True)
    # The person in the family hub: login, name, role and language come from there
    hub_id = Column(Integer, unique=True, nullable=False)
    name = Column(String(50), nullable=False)
    # name.casefold(): names are unique regardless of case ("lena" is "Lena")
    name_key = Column(String(50), unique=True, nullable=False)
    role = Column(Enum(UserRole), default=UserRole.CHILD, nullable=False)
    # The person's language in the family hub (None: the default language, DEFAULT_LANGUAGE)
    language = Column(String(2))
    # The person's look in the family hub (family-hub-theme), as the hub sends it; None: the default (Aurora)
    theme = Column(String(20))
    # The person's colour in the family hub (#rrggbb), as the hub sends it; None: no colour chosen
    color = Column(String(7))
    # False: the hub no longer lists the person for the surveys; hidden, with what they own
    is_active = Column(Boolean, default=True, nullable=False)
    created_at = Column(DateTime, default=utcnow, nullable=False)

    @property
    def is_parent(self) -> bool:
        return self.role == UserRole.PARENT


class AnswerValue(str, enum.Enum):
    YES = "yes"
    MAYBE = "maybe"
    NO = "no"
    # Picture surveys: the first or the second picture of a pair
    A = "a"
    B = "b"


class SurveyKind(str, enum.Enum):
    YES_NO = "yes_no"
    PICTURES = "pictures"


def _values(e):
    return [m.value for m in e]


def _new_id() -> str:
    return str(uuid.uuid4())


class Survey(Base):
    __tablename__ = "surveys"

    # A uuid, not a counter: a survey's URL doesn't tell how many there are or let anyone count through them
    id = Column(String(36), primary_key=True, default=_new_id)
    author_id = Column(Integer, ForeignKey("users.id"), nullable=False, index=True)
    title = Column(String(MAX_TITLE), nullable=False)
    kind = Column(Enum(SurveyKind, values_callable=_values), nullable=False, server_default=SurveyKind.YES_NO.value)
    # Picture surveys only: what is asked of every pair
    question = Column(String(MAX_QUESTION))
    created_at = Column(DateTime, default=utcnow, nullable=False)

    author = relationship("User")
    items = relationship("Item", cascade="all, delete-orphan", passive_deletes=True)
    rounds = relationship("Round", order_by="Round.number", cascade="all, delete-orphan", passive_deletes=True)


class Item(Base):
    """An entry's identity across rounds; its wording lives in RoundItem, so each round keeps its own."""

    __tablename__ = "items"

    id = Column(Integer, primary_key=True)
    survey_id = Column(String(36), ForeignKey("surveys.id", ondelete="CASCADE"), nullable=False, index=True)


class Round(Base):
    __tablename__ = "rounds"
    __table_args__ = (
        UniqueConstraint("survey_id", "number", name="uq_rounds_survey_id_number"),
        # The database, not the code, guarantees one open round per survey (two requests may race)
        Index("ix_one_open_round", "survey_id", unique=True, sqlite_where=text("closed_at IS NULL")),
    )

    id = Column(Integer, primary_key=True)
    survey_id = Column(String(36), ForeignKey("surveys.id", ondelete="CASCADE"), nullable=False)
    number = Column(Integer, nullable=False)
    # None: a draft (round 1 of a survey not sent yet; it has no participants, so only its author sees it)
    opened_at = Column(DateTime)
    # None: the round is open (or a draft)
    closed_at = Column(DateTime)

    items = relationship("RoundItem", order_by="RoundItem.position", cascade="all, delete-orphan", passive_deletes=True)
    participants = relationship("RoundParticipant", cascade="all, delete-orphan", passive_deletes=True)
    submissions = relationship("Submission", cascade="all, delete-orphan", passive_deletes=True)
    answers = relationship("Answer", cascade="all, delete-orphan", passive_deletes=True)
    sections = relationship(
        "RoundSection", order_by="RoundSection.position", cascade="all, delete-orphan", passive_deletes=True
    )


class RoundSection(Base):
    """A heading between a round's entries: it covers the entries from position `start` up to the next section's
    start (two sections with the same start: the first is empty, which only a draft may have). Each round keeps the
    headings it was shown with."""

    __tablename__ = "round_sections"

    round_id = Column(Integer, ForeignKey("rounds.id", ondelete="CASCADE"), primary_key=True)
    position = Column(Integer, primary_key=True)
    title = Column(String(MAX_SECTION_TITLE), nullable=False)
    start = Column(Integer, nullable=False)


class RoundItem(Base):
    __tablename__ = "round_items"

    round_id = Column(Integer, ForeignKey("rounds.id", ondelete="CASCADE"), primary_key=True)
    item_id = Column(Integer, ForeignKey("items.id", ondelete="CASCADE"), primary_key=True)
    position = Column(Integer, nullable=False)
    text = Column(String(MAX_ITEM), nullable=False)
    # Set when the wording was changed in this round, with the wording before
    changed_at = Column(DateTime)
    previous_text = Column(String(MAX_ITEM))
    # Picture surveys: the pair's two pictures and their labels as shown in this round (None for yes/no entries). A
    # picture in use can't be deleted (RESTRICT)
    picture_a_id = Column(String(36), ForeignKey("pictures.id", ondelete="RESTRICT"))
    picture_b_id = Column(String(36), ForeignKey("pictures.id", ondelete="RESTRICT"))
    label_a = Column(String(MAX_LABEL))
    label_b = Column(String(MAX_LABEL))

    # Looked up by picture: who may see it, how many surveys use it
    __table_args__ = (
        Index("ix_round_items_picture_a_id", "picture_a_id"),
        Index("ix_round_items_picture_b_id", "picture_b_id"),
    )


class RoundParticipant(Base):
    __tablename__ = "round_participants"

    round_id = Column(Integer, ForeignKey("rounds.id", ondelete="CASCADE"), primary_key=True)
    user_id = Column(Integer, ForeignKey("users.id"), primary_key=True)

    user = relationship("User")


class Submission(Base):
    __tablename__ = "submissions"

    round_id = Column(Integer, ForeignKey("rounds.id", ondelete="CASCADE"), primary_key=True)
    user_id = Column(Integer, ForeignKey("users.id"), primary_key=True)
    submitted_at = Column(DateTime, default=utcnow, nullable=False)


class Answer(Base):
    __tablename__ = "answers"

    round_id = Column(Integer, ForeignKey("rounds.id", ondelete="CASCADE"), primary_key=True)
    item_id = Column(Integer, ForeignKey("items.id", ondelete="CASCADE"), primary_key=True)
    user_id = Column(Integer, ForeignKey("users.id"), primary_key=True)
    value = Column(Enum(AnswerValue, values_callable=_values), nullable=False)


class Picture(Base):
    """A picture in its owner's collection, stored processed (WebP, upright, shrunk, no metadata) with a thumbnail."""

    __tablename__ = "pictures"
    # The same picture added again is the one already there
    __table_args__ = (UniqueConstraint("owner_id", "sha256", name="uq_pictures_owner_id"),)

    # A uuid like the surveys': its URL serves the bytes, so it must not be guessable
    id = Column(String(36), primary_key=True, default=_new_id)
    owner_id = Column(Integer, ForeignKey("users.id"), nullable=False)
    label = Column(String(MAX_LABEL), nullable=False, default="", server_default="")
    # "": no category
    category = Column(String(MAX_CATEGORY), nullable=False, default="", server_default="")
    created_at = Column(DateTime, default=utcnow, nullable=False)
    # Of the stored (processed) bytes
    sha256 = Column(String(64), nullable=False)
    content = Column(LargeBinary, nullable=False)
    thumb = Column(LargeBinary, nullable=False)
    width = Column(Integer, nullable=False)
    height = Column(Integer, nullable=False)
