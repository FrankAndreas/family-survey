"""The picture routes: one's own collection, and the bytes for whoever may see a picture. They only translate: the
rules are in pictures.py."""

from collections.abc import Callable
from pathlib import PureWindowsPath
from typing import Literal

from fastapi import APIRouter, Depends, File, Form, Request, Response, UploadFile
from fastapi.concurrency import run_in_threadpool
from sqlalchemy import func, select
from sqlalchemy.orm import Session

from . import auth, linkfetch, pictures, schemas
from .database import get_db
from .errors import Conflict
from .limits import MAX_LABEL, MAX_UPLOAD_BYTES
from .models import Picture

router = APIRouter(tags=["pictures"])

# Private: a later loss of access must not be answered from a shared cache. The bytes behind an id never change
CACHE_CONTROL = "private, max-age=86400"


def picture_out(db: Session, picture: Picture, uses: int | None = None) -> schemas.PictureOut:
    """uses: when the caller already counted them (the list), else counted here."""
    return schemas.PictureOut(
        id=picture.id,
        label=picture.label,
        category=picture.category,
        width=picture.width,
        height=picture.height,
        uses=pictures.uses(db, picture) if uses is None else uses,
    )


def _label_from(file_name: str | None) -> str:
    """The file's name without folder and extension, cut to fit ("IMG_0001.HEIC" → "IMG_0001")."""
    # PureWindowsPath: splits at both / and \
    return PureWindowsPath(file_name or "").stem.strip()[:MAX_LABEL].strip()


def _store(db: Session, viewer: auth.Viewer, data: bytes, label: str) -> schemas.PictureOut:
    picture = pictures.add(db, viewer.user, data, label)
    db.commit()
    return picture_out(db, picture)


@router.post("/pictures", response_model=schemas.PictureOut, status_code=201)
async def upload(
    request: Request,
    file: UploadFile = File(...),
    # Declared for the API's description; read from the form below
    label_field: str | None = Form(None, alias="label", description="Without it, the file's name is the label"),
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    """A picture into one's collection; the same picture again answers the one already there."""
    # From the form itself: FastAPI takes an empty field for a missing one, and a pasted picture is sent with
    # label="" (its file name, "image.png", is no label)
    sent = (await request.form()).get("label")
    # One byte past the limit is enough to know it is too big. By then the whole request is already spooled to a
    # temporary file: what bounds its size is nginx's client_max_body_size (16m, frontend/nginx.conf) in front
    data = await file.read(MAX_UPLOAD_BYTES + 1)
    given = sent if isinstance(sent, str) else _label_from(file.filename)
    # Decoding and encoding the picture takes a while: not on the event loop
    return await run_in_threadpool(_store, db, viewer, data, given)


def get_fetcher() -> Callable[[str], bytes]:
    """What fetches a link's bytes; the tests put a fake one in its place."""
    return linkfetch.fetch


@router.post("/pictures/from-link", response_model=schemas.PictureOut, status_code=201)
async def from_link(
    body: schemas.PictureFromLinkIn,
    fetch: Callable[[str], bytes] = Depends(get_fetcher),
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    """A picture from a link (public addresses only, see linkfetch.py) into one's collection, without a label."""
    # Fetching waits on the network, processing takes a while: neither on the event loop
    data = await run_in_threadpool(fetch, body.url.strip())
    return await run_in_threadpool(_store, db, viewer, data, "")


@router.get("/pictures", response_model=list[schemas.PictureOut])
def list_pictures(
    category: str | None = None,
    q: str | None = None,
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    """One's own pictures, newest first. `category`: only that one ("" for those without); `q`: the label contains
    it, regardless of case (compared in Python: SQLite's lower() knows only ASCII)."""
    query = select(Picture).where(Picture.owner_id == viewer.id).order_by(Picture.created_at.desc())
    if category is not None:
        query = query.where(Picture.category == category.strip())
    found = db.scalars(query).all()
    if q:
        key = q.strip().casefold()
        found = [p for p in found if key in p.label.casefold()]
    counts = pictures.uses_of(db, [p.id for p in found])
    return [picture_out(db, p, counts.get(p.id, 0)) for p in found]


@router.get("/pictures/categories", response_model=schemas.CategoriesOut)
def categories(viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    counts = db.execute(
        select(Picture.category, func.count()).where(Picture.owner_id == viewer.id).group_by(Picture.category)
    ).all()
    named = sorted((c for c in counts if c[0]), key=lambda c: c[0].casefold())
    return schemas.CategoriesOut(
        categories=[schemas.CategoryOut(name=name, count=count) for name, count in named],
        uncategorised=sum(count for name, count in counts if not name),
    )


@router.get("/pictures/usage", response_model=schemas.PictureUsageOut)
def usage(viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    count, size = db.execute(
        select(func.count(), func.coalesce(func.sum(func.length(Picture.content) + func.length(Picture.thumb)), 0))
        .where(Picture.owner_id == viewer.id)
    ).one()
    return schemas.PictureUsageOut(count=count, bytes=size)


@router.patch("/pictures/{picture_id}", response_model=schemas.PictureOut)
def edit(
    picture_id: str,
    body: schemas.PictureEditIn,
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    picture = pictures.own(db, picture_id, viewer.user)
    if body.label is not None:
        picture.label = pictures.clean_label(body.label)
    if body.category is not None:
        picture.category = pictures.normalise_category(db, viewer.user, body.category, picture.id)
    db.commit()
    return picture_out(db, picture)


@router.delete("/pictures/{picture_id}", status_code=204)
def delete(picture_id: str, viewer: auth.Viewer = Depends(auth.get_viewer), db: Session = Depends(get_db)):
    picture = pictures.own(db, picture_id, viewer.user)
    if pictures.uses(db, picture):
        raise Conflict("picture_in_use")
    db.delete(picture)
    db.commit()
    return Response(status_code=204)


@router.get(
    "/pictures/{picture_id}",
    response_class=Response,
    responses={200: {"content": {"image/webp": {}}, "description": "The picture (WebP)"}},
)
def picture_bytes(
    picture_id: str,
    size: Literal["thumb"] | None = None,
    viewer: auth.Viewer = Depends(auth.get_viewer),
    db: Session = Depends(get_db),
):
    """The picture's bytes, or its thumbnail, for whoever may see it (pictures.visible); for anyone else 404."""
    picture = pictures.visible(db, picture_id, viewer)
    content = picture.thumb if size == "thumb" else picture.content
    return Response(content=content, media_type="image/webp", headers={"Cache-Control": CACHE_CONTROL})
