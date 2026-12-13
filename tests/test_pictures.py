"""The picture collection: upload, processing, categories, privacy of the bytes. Invented people, generated images."""

import math
from datetime import datetime

import picture_samples as samples
import pytest
from api_setup import World
from PIL import Image
from sqlalchemy import event

from app import database, limits, models, pictures
from app.timeutil import utcnow


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


def upload(w, who="Admin", data=None, name="bild.jpg", label=None):
    form = {} if label is None else {"label": label}
    return w.call(who, "POST", "/api/pictures", files={"file": (name, data or samples.jpeg(), "image/jpeg")}, data=form)


def added(w, who="Admin", **kw) -> dict:
    r = upload(w, who, **kw)
    assert r.status_code == 201, r.text
    return r.json()


def stored(db, picture_id) -> models.Picture:
    db.expire_all()
    return db.get(models.Picture, picture_id)


def patch(w, pid, who="Admin", **body):
    return w.call(who, "PATCH", f"/api/pictures/{pid}", json=body)


def listed(w, who="Admin", **params):
    r = w.call(who, "GET", "/api/pictures", params=params)
    assert r.status_code == 200, r.text
    return r.json()


def in_survey(db, w, picture_id, participants=("Lena",), closed=False) -> models.Round:
    """A picture survey whose open (or closed) round uses the picture, straight in the database: the rules that create
    pairs come later."""
    survey = models.Survey(author_id=w.id["Admin"], title="Bilder", kind=models.SurveyKind.PICTURES, question="?")
    db.add(survey)
    db.flush()
    item = models.Item(survey_id=survey.id)
    rnd = models.Round(survey_id=survey.id, number=1, opened_at=utcnow(), closed_at=utcnow() if closed else None)
    db.add_all([item, rnd])
    db.flush()
    db.add(models.RoundItem(round_id=rnd.id, item_id=item.id, position=1, text="", picture_a_id=picture_id))
    db.add_all([models.RoundParticipant(round_id=rnd.id, user_id=w.id[n]) for n in participants])
    db.commit()
    return rnd


# Processing


def test_upload_stores_webp_shrunk_upright_without_metadata(w, db):
    out = added(w, data=samples.jpeg(size=(3000, 1000), orientation=6, gps=True))
    picture = stored(db, out["id"])
    img = samples.opened(picture.content)
    assert img.format == "WEBP"
    assert max(img.size) <= limits.PICTURE_EDGE
    # Orientation 6: turned a quarter, so the wide photo stands upright
    assert img.height > img.width
    assert (out["width"], out["height"]) == img.size == (picture.width, picture.height)
    assert "exif" not in img.info and "xmp" not in img.info and "icc_profile" not in img.info
    thumb = samples.opened(picture.thumb)
    assert thumb.format == "WEBP" and max(thumb.size) <= limits.THUMB_EDGE and thumb.height > thumb.width


def test_heic_is_accepted(w, db):
    try:
        data = samples.heic()
    except Exception as error:  # noqa: BLE001 - the test environment's libheif may lack an encoder
        pytest.skip(f"pillow_heif can't encode here: {error}")
    out = added(w, data=data, name="IMG_0001.HEIC")
    assert samples.opened(stored(db, out["id"]).content).format == "WEBP"


def test_gif_keeps_first_frame(w, db):
    out = added(w, data=samples.gif_two_frames(), name="anim.gif")
    img = samples.opened(stored(db, out["id"]).content)
    assert getattr(img, "n_frames", 1) == 1
    r, g, b = img.convert("RGB").getpixel((img.width // 2, img.height // 2))
    assert r > 200 and b < 60


def test_same_picture_twice_returns_the_same_record(w, db):
    data = samples.jpeg()
    first = added(w, data=data, name="strand.jpg")
    second = added(w, data=data, name="anderer.jpg")
    assert second["id"] == first["id"]
    assert second["label"] == "strand"
    assert db.query(models.Picture).count() == 1


def test_same_picture_of_two_people_is_two_records(w):
    data = samples.jpeg()
    assert added(w, data=data)["id"] != added(w, "Lena", data=data)["id"]


def test_not_an_image_is_refused(w):
    r = upload(w, data=b"<!doctype html><html><body>no picture</body></html>", name="bild.jpg")
    assert r.status_code == 422 and r.json()["detail"] == "picture_unreadable"


def test_truncated_jpeg_is_refused(w):
    data = samples.jpeg(size=(800, 600))
    r = upload(w, data=data[: len(data) // 2])
    assert r.status_code == 422 and r.json()["detail"] == "picture_unreadable"


def test_decompression_bomb_is_refused(w):
    data = samples.png_bomb()
    assert len(data) < limits.MAX_UPLOAD_BYTES
    r = upload(w, data=data, name="bomb.png")
    assert r.status_code == 422 and r.json()["detail"] == "picture_unreadable"


def test_picture_with_damaged_exif_is_refused(w):
    r = upload(w, data=samples.jpeg_broken_exif())
    assert r.status_code == 422 and r.json()["detail"] == "picture_unreadable"


@pytest.mark.filterwarnings("ignore::PIL.Image.DecompressionBombWarning")
def test_picture_just_over_the_pixel_limit_is_refused(w):
    # Pillow only warns between MAX_IMAGE_PIXELS and twice that, and would decode it whole
    edge = math.isqrt(Image.MAX_IMAGE_PIXELS) + 1
    assert Image.MAX_IMAGE_PIXELS < edge * edge < 2 * Image.MAX_IMAGE_PIXELS
    r = upload(w, data=samples.png_bomb(edge), name="gross.png")
    assert r.status_code == 422 and r.json()["detail"] == "picture_unreadable"


def test_too_big_is_refused(w, db):
    r = upload(w, data=b"\0" * (limits.MAX_UPLOAD_BYTES + 1))
    assert r.status_code == 413
    assert r.json()["detail"] == {"code": "picture_too_big", "max": limits.MAX_UPLOAD_BYTES}
    assert db.query(models.Picture).count() == 0


def test_file_name_becomes_the_label(w):
    assert added(w, name="strand.jpg")["label"] == "strand"
    long_name = "x" * 60 + ".jpg"
    assert added(w, data=samples.png(), name=long_name)["label"] == "x" * limits.MAX_LABEL


def test_given_label_wins_over_the_file_name(w):
    assert added(w, name="IMG_0001.jpg", label=" Berge ")["label"] == "Berge"


def test_empty_label_stays_empty(w):
    """A pasted picture: its file name ("image.png") is no label."""
    assert added(w, name="image.png", label="")["label"] == ""


def test_given_label_too_long(w):
    r = upload(w, label="x" * (limits.MAX_LABEL + 1))
    assert r.status_code == 400 and r.json()["detail"] == {"code": "label_too_long", "max": limits.MAX_LABEL}


# Categories and labels


def test_category_joins_existing_spelling(w):
    a = added(w, data=samples.jpeg(color=(1, 2, 3)))
    b = added(w, data=samples.jpeg(color=(200, 200, 3)))
    assert patch(w, a["id"], category="Ferien").json()["category"] == "Ferien"
    assert patch(w, b["id"], category=" ferien ").json()["category"] == "Ferien"
    # Another person's spelling is theirs
    c = added(w, "Lena")
    assert patch(w, c["id"], "Lena", category="FERIEN").json()["category"] == "FERIEN"


def test_recasing_the_only_picture_of_a_category_takes_the_new_spelling(w):
    a = added(w, data=samples.jpeg(color=(1, 2, 3)))
    patch(w, a["id"], category="ferien")
    assert patch(w, a["id"], category="Ferien").json()["category"] == "Ferien"


def test_recasing_one_of_two_pictures_keeps_the_first_spelling(w):
    a = added(w, data=samples.jpeg(color=(1, 2, 3)))
    b = added(w, data=samples.jpeg(color=(200, 200, 3)))
    patch(w, a["id"], category="ferien")
    patch(w, b["id"], category="ferien")
    assert patch(w, b["id"], category="Ferien").json()["category"] == "ferien"


def test_category_too_long(w):
    pid = added(w)["id"]
    r = patch(w, pid, category="x" * (limits.MAX_CATEGORY + 1))
    assert r.status_code == 400 and r.json()["detail"] == {"code": "category_too_long", "max": limits.MAX_CATEGORY}
    assert patch(w, pid, category="x" * limits.MAX_CATEGORY).status_code == 200


def test_patch_label_and_empty_category(w):
    pid = added(w)["id"]
    patch(w, pid, category="Ferien")
    out = patch(w, pid, label=" Strand ").json()
    assert (out["label"], out["category"]) == ("Strand", "Ferien")
    assert patch(w, pid, category="  ").json()["category"] == ""
    r = patch(w, pid, label="x" * (limits.MAX_LABEL + 1))
    assert r.status_code == 400 and r.json()["detail"]["code"] == "label_too_long"


def test_list_filters_by_category_and_label_search_newest_first(w, now):
    ids = []
    entries = [("Strand", "Ferien"), ("Berge", "Ferien"), ("Strandbar", ""), ("Zoo", "Tiere")]
    for n, (name, category) in enumerate(entries):
        now(datetime(2026, 10, 30, 12, n))
        pid = added(w, data=samples.jpeg(color=(n * 50, 10, 10)), name=f"{name}.jpg")["id"]
        if category:
            patch(w, pid, category=category)
        ids.append(pid)
    assert [p["id"] for p in listed(w)] == ids[::-1]
    assert [p["label"] for p in listed(w, category="Ferien")] == ["Berge", "Strand"]
    assert [p["label"] for p in listed(w, category="")] == ["Strandbar"]
    assert [p["label"] for p in listed(w, q="STRAND")] == ["Strandbar", "Strand"]
    assert [p["label"] for p in listed(w, q="strand", category="Ferien")] == ["Strand"]
    first = listed(w)[-1]
    assert set(first) == {"id", "label", "category", "width", "height", "uses"} and first["uses"] == 0


def test_categories_with_counts(w):
    for n, category in enumerate(["Ferien", "tiere", "Ferien", "", ""]):
        pid = added(w, data=samples.jpeg(color=(n * 40, 0, 0)))["id"]
        if category:
            patch(w, pid, category=category)
    r = w.call("Admin", "GET", "/api/pictures/categories")
    assert r.status_code == 200
    assert r.json() == {
        "categories": [{"name": "Ferien", "count": 2}, {"name": "tiere", "count": 1}],
        "uncategorised": 2,
    }
    assert w.call("Lena", "GET", "/api/pictures/categories").json() == {"categories": [], "uncategorised": 0}


def test_usage_counts_bytes(w, db):
    assert w.call("Admin", "GET", "/api/pictures/usage").json() == {"count": 0, "bytes": 0}
    ids = [added(w, data=samples.jpeg(color=(n * 90, 0, 0)))["id"] for n in range(2)]
    added(w, "Lena")
    expected = sum(len(stored(db, i).content) + len(stored(db, i).thumb) for i in ids)
    assert w.call("Admin", "GET", "/api/pictures/usage").json() == {"count": 2, "bytes": expected}


# Who sees what


def test_collection_is_private(w):
    pid = added(w)["id"]
    assert listed(w, "Lena") == []
    assert w.call("Lena", "GET", f"/api/pictures/{pid}").status_code == 404
    assert w.call("Lena", "GET", f"/api/pictures/{pid}", params={"size": "thumb"}).status_code == 404
    assert patch(w, pid, "Lena", label="meins").status_code == 404
    assert w.call("Lena", "DELETE", f"/api/pictures/{pid}").status_code == 404
    assert listed(w)[0]["label"] == "bild"


@pytest.mark.parametrize("bad", ["nope", "00000000-0000-0000-0000-000000000000", "{%s}"])
def test_odd_ids_are_not_found(w, bad):
    pid = added(w)["id"]
    path = bad % pid if "%s" in bad else bad
    assert w.call("Admin", "GET", f"/api/pictures/{path}").status_code == 404
    assert w.call("Admin", "GET", f"/api/pictures/{pid.upper()}").status_code == 200


def test_participant_of_the_open_round_sees_its_pictures(w, db):
    pid = added(w)["id"]
    rnd = in_survey(db, w, pid)
    assert w.call("Lena", "GET", f"/api/pictures/{pid}").status_code == 200
    assert w.call("Lena", "GET", f"/api/pictures/{pid}", params={"size": "thumb"}).status_code == 200
    # Never asked
    assert w.call("Tim", "GET", f"/api/pictures/{pid}").status_code == 404
    # Seeing it is not owning it
    assert patch(w, pid, "Lena", label="x").status_code == 404
    assert pid not in [p["id"] for p in listed(w, "Lena")]
    # Closed: gone for the participant, still there for the owner
    db.get(models.Round, rnd.id).closed_at = utcnow()
    db.commit()
    assert w.call("Lena", "GET", f"/api/pictures/{pid}").status_code == 404
    assert w.call("Admin", "GET", f"/api/pictures/{pid}").status_code == 200


def test_participant_of_a_closed_round_does_not_see_it(w, db):
    pid = added(w)["id"]
    in_survey(db, w, pid, closed=True)
    assert w.call("Lena", "GET", f"/api/pictures/{pid}").status_code == 404


def test_delete_unused_picture(w, db):
    pid = added(w)["id"]
    assert w.call("Admin", "DELETE", f"/api/pictures/{pid}").status_code == 204
    assert stored(db, pid) is None
    assert w.call("Admin", "GET", f"/api/pictures/{pid}").status_code == 404


def test_used_picture_counts_its_surveys_and_cannot_be_deleted(w, db):
    pid = added(w)["id"]
    in_survey(db, w, pid)
    in_survey(db, w, pid, closed=True)
    assert listed(w)[0]["uses"] == 2
    r = w.call("Admin", "DELETE", f"/api/pictures/{pid}")
    assert r.status_code == 409 and r.json()["detail"] == "picture_in_use"
    assert stored(db, pid) is not None


def test_picture_bytes_owner_gets_them_with_headers(w, db):
    pid = added(w)["id"]
    r = w.call("Admin", "GET", f"/api/pictures/{pid}")
    assert r.status_code == 200
    assert r.headers["content-type"] == "image/webp"
    assert r.headers["cache-control"] == "private, max-age=86400"
    assert r.content == stored(db, pid).content


def test_thumb_size(w, db):
    pid = added(w, data=samples.jpeg(size=(2000, 1500)))["id"]
    r = w.call("Admin", "GET", f"/api/pictures/{pid}", params={"size": "thumb"})
    assert r.status_code == 200 and r.headers["content-type"] == "image/webp"
    assert r.headers["cache-control"] == "private, max-age=86400"
    assert r.content == stored(db, pid).thumb
    assert samples.opened(r.content).size == (limits.THUMB_EDGE, 300)
    assert w.call("Admin", "GET", f"/api/pictures/{pid}", params={"size": "huge"}).status_code == 422


def test_config_has_picture_limits_from_limits_py(client):
    assert client.get("/api/config").json()["picture_limits"] == {
        "max_question": limits.MAX_QUESTION,
        "max_label": limits.MAX_LABEL,
        "max_category": limits.MAX_CATEGORY,
        "max_pairs": limits.MAX_PAIRS,
        "max_upload_bytes": limits.MAX_UPLOAD_BYTES,
    }


def test_same_picture_added_at_the_same_time_returns_the_one_stored_first(w, db, monkeypatch):
    # Two uploads of the same picture at once: both look, find nothing, and the second insert meets the first one's
    data = samples.jpeg()
    first = added(w, data=data, name="strand.jpg")
    monkeypatch.setattr(pictures, "_existing", lambda *args: None)
    second = upload(w, data=data, name="anderer.jpg")
    assert second.status_code == 201, second.text
    assert second.json()["id"] == first["id"]
    assert db.query(models.Picture).count() == 1


def test_listing_asks_the_database_the_same_number_of_times_for_many_pictures(w, db):
    def statements_for_listing() -> int:
        count = [0]

        def counter(*args):
            count[0] += 1

        event.listen(database.engine, "before_cursor_execute", counter)
        try:
            assert len(listed(w)) > 0
        finally:
            event.remove(database.engine, "before_cursor_execute", counter)
        return count[0]

    for pid in w.pictures(2):
        in_survey(db, w, pid)
    few = statements_for_listing()
    for pid in w.pictures(8)[2:]:
        in_survey(db, w, pid)
    assert statements_for_listing() == few
