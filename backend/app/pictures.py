"""The picture collection: turning an upload into a stored picture, and the rules about labels, categories and who
may see a picture. Like surveys.py, the functions flush but never commit; the route owns the transaction."""

import hashlib
import io
from dataclasses import dataclass

import pillow_heif
from PIL import Image, ImageOps
from sqlalchemy import distinct, func, or_, select, union_all
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from . import ids, timeutil
from .auth import Viewer
from .errors import NotFound, Refused, TooLarge, Unprocessable
from .limits import MAX_CATEGORY, MAX_LABEL, MAX_UPLOAD_BYTES, PICTURE_EDGE, THUMB_EDGE
from .models import Picture, Round, RoundItem, RoundParticipant, User

# HEIC photos from iPhones
pillow_heif.register_heif_opener()

# What an upload may be; anything else (a PDF, an SVG, a web page) is unreadable. Image.MAX_IMAGE_PIXELS stays at
# Pillow's default: its guard against decompression bombs
FORMATS = ("JPEG", "PNG", "WEBP", "GIF", "HEIF")
WEBP_QUALITY = 82


@dataclass(frozen=True)
class Processed:
    content: bytes
    thumb: bytes
    width: int
    height: int
    sha256: str


def _webp(img: Image.Image) -> bytes:
    buf = io.BytesIO()
    # No exif, xmp or icc_profile passed: nothing of the original's metadata (location, camera) is written
    img.save(buf, format="WEBP", quality=WEBP_QUALITY)
    return buf.getvalue()


def process(data: bytes) -> Processed:
    """The picture as stored: upright by its EXIF orientation, at most PICTURE_EDGE on the long side, WebP without
    metadata, with a thumbnail. Animated pictures keep their first frame."""
    if len(data) > MAX_UPLOAD_BYTES:
        raise TooLarge("picture_too_big", max=MAX_UPLOAD_BYTES)
    try:
        with Image.open(io.BytesIO(data), formats=FORMATS) as source:
            # Pillow only warns up to twice MAX_IMAGE_PIXELS and decodes it whole: refuse what it warns about
            if source.width * source.height > Image.MAX_IMAGE_PIXELS:
                raise Image.DecompressionBombError("too many pixels")
            # JPEG: decode at a reduced scale when the photo is much larger than what is kept
            source.draft("RGB", (PICTURE_EDGE, PICTURE_EDGE))
            source.load()
            img = ImageOps.exif_transpose(source)
            has_alpha = img.mode in ("RGBA", "LA", "PA") or (img.mode == "P" and "transparency" in img.info)
            img = img.convert("RGBA" if has_alpha else "RGB")
    except Exception:
        # Not a picture, a truncated one, one far too large in pixels to open safely, or one whose metadata Pillow
        # trips over (damaged EXIF raises TypeError and others): whatever fails here is an unreadable picture
        raise Unprocessable("picture_unreadable") from None
    img.thumbnail((PICTURE_EDGE, PICTURE_EDGE), Image.Resampling.LANCZOS)
    content = _webp(img)
    thumb = img.copy()
    thumb.thumbnail((THUMB_EDGE, THUMB_EDGE), Image.Resampling.LANCZOS)
    return Processed(
        content=content,
        thumb=_webp(thumb),
        width=img.width,
        height=img.height,
        sha256=hashlib.sha256(content).hexdigest(),
    )


def clean_label(raw: str) -> str:
    label = raw.strip()
    if len(label) > MAX_LABEL:
        raise Refused("label_too_long", max=MAX_LABEL)
    return label


def _existing(db: Session, owner: User, sha256: str) -> Picture | None:
    return db.scalars(select(Picture).where(Picture.owner_id == owner.id, Picture.sha256 == sha256)).first()


def add(db: Session, owner: User, data: bytes, label: str = "") -> Picture:
    """The picture into the owner's collection; the same picture added again is the one already there, with its
    label and category."""
    label = clean_label(label)
    processed = process(data)
    existing = _existing(db, owner, processed.sha256)
    if existing is not None:
        return existing
    picture = Picture(
        owner_id=owner.id,
        label=label,
        category="",
        created_at=timeutil.utcnow(),
        sha256=processed.sha256,
        content=processed.content,
        thumb=processed.thumb,
        width=processed.width,
        height=processed.height,
    )
    try:
        # A savepoint: the same picture uploaded twice at once makes the second insert fail on the unique key, and
        # only this insert is undone
        with db.begin_nested():
            db.add(picture)
    except IntegrityError:
        stored = db.scalars(
            select(Picture).where(Picture.owner_id == owner.id, Picture.sha256 == processed.sha256)
        ).one()
        return stored
    return picture


def normalise_category(db: Session, owner: User, raw: str, except_picture_id: str | None = None) -> str:
    """Trimmed; one of the owner's existing categories when it matches regardless of case (the first spelling used
    wins); "" for none. The picture being edited (except_picture_id) is left out of the lookup, so a category only
    it holds takes the new spelling. Compared in Python, as SQLite's lower() knows only ASCII (Ä, ß)."""
    category = raw.strip()
    if len(category) > MAX_CATEGORY:
        raise Refused("category_too_long", max=MAX_CATEGORY)
    if not category:
        return ""
    others = Picture.owner_id == owner.id
    if except_picture_id is not None:
        others = others & (Picture.id != except_picture_id)
    existing = db.scalars(
        select(Picture.category)
        .where(others, Picture.category != "")
        .group_by(Picture.category)
        .order_by(func.min(Picture.created_at))
    )
    key = category.casefold()
    return next((c for c in existing if c.casefold() == key), category)


def _referencing(picture_id: str):
    return or_(RoundItem.picture_a_id == picture_id, RoundItem.picture_b_id == picture_id)


def uses(db: Session, picture: Picture) -> int:
    """How many surveys use the picture, in any round."""
    query = (
        select(func.count(distinct(Round.survey_id)))
        .select_from(RoundItem)
        .join(Round, Round.id == RoundItem.round_id)
        .where(_referencing(picture.id))
    )
    return db.scalar(query)


def uses_of(db: Session, picture_ids: list[str]) -> dict[str, int]:
    """uses() for many pictures in one query; a picture no survey uses is missing from the answer."""
    if not picture_ids:
        return {}
    sides = union_all(
        select(RoundItem.picture_a_id.label("picture_id"), RoundItem.round_id).where(
            RoundItem.picture_a_id.in_(picture_ids)
        ),
        select(RoundItem.picture_b_id.label("picture_id"), RoundItem.round_id).where(
            RoundItem.picture_b_id.in_(picture_ids)
        ),
    ).subquery()
    rows = db.execute(
        select(sides.c.picture_id, func.count(distinct(Round.survey_id)))
        .join(Round, Round.id == sides.c.round_id)
        .group_by(sides.c.picture_id)
    )
    return dict(rows.all())


def own(db: Session, picture_id: str, owner: User) -> Picture:
    """One of the owner's pictures; anyone else's does not exist (404)."""
    picture = db.get(Picture, ids.parse_id(picture_id))
    if picture is None or picture.owner_id != owner.id:
        raise NotFound("not_found")
    return picture


def visible(db: Session, picture_id: str, viewer: Viewer) -> Picture:
    """The picture, for its owner, or for a participant of an open round that uses it (only one round of a survey is
    ever open, and it is the current one). For anyone else it does not exist (404, as a missing one)."""
    picture = db.get(Picture, ids.parse_id(picture_id))
    if picture is None:
        raise NotFound("not_found")
    if picture.owner_id == viewer.id:
        return picture
    asked = db.scalar(
        select(RoundItem.round_id)
        .join(Round, Round.id == RoundItem.round_id)
        .join(RoundParticipant, RoundParticipant.round_id == Round.id)
        .where(_referencing(picture.id), Round.closed_at.is_(None), RoundParticipant.user_id == viewer.id)
        .limit(1)
    )
    if asked is None:
        raise NotFound("not_found")
    return picture
