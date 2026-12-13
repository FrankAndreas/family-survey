from datetime import datetime

import pytest

import helpers
from app import surveys
from app.models import AnswerValue, User
from app.surveys import ItemText

NOON = datetime(2026, 10, 30, 12, 0)


@pytest.fixture
def setup(client, db, family_hub, now):
    family_hub.add("Lena", "CHILD")
    family_hub.add("Tim", "CHILD")
    for n in ("Admin", "Lena", "Tim"):
        helpers.login(client, n)
    p = {n: db.query(User).filter_by(name=n).one() for n in ("Admin", "Lena", "Tim")}
    s = surveys.create_survey(db, p["Admin"], "Ausflug", ["Strand", "Zoo"], [p["Lena"].id, p["Tim"].id])
    r = surveys.current_round(s)
    ids = {ri.text: ri.item_id for ri in r.items}
    return s, r, p, ids


def reword(db, s, ids, **texts):
    items = [ItemText(i, texts.get(t, t)) for t, i in ids.items()]
    surveys.edit_open_round(db, s, items=items)


def answers(r):
    return {ri.item_id: AnswerValue.YES for ri in r.items}


def test_rewording_after_submit_asks_again(db, setup, now):
    s, r, p, ids = setup
    surveys.submit(db, s, p["Lena"], answers(r))
    now(datetime(2026, 10, 30, 12, 5))
    reword(db, s, ids, Strand="Berge")
    ri = r.items[0]
    assert ri.text == "Berge" and ri.previous_text == "Strand" and ri.changed_at == datetime(2026, 10, 30, 12, 5)
    assert surveys.needs_check(r, p["Lena"].id) is True
    assert surveys.old_wording(r, p["Lena"].id, ids["Strand"]) is True
    assert surveys.old_wording(r, p["Lena"].id, ids["Zoo"]) is False
    assert len(r.answers) == 2


def test_resubmit_clears_the_mark(db, setup, now):
    s, r, p, ids = setup
    surveys.submit(db, s, p["Lena"], answers(r))
    now(datetime(2026, 10, 30, 12, 5))
    reword(db, s, ids, Strand="Berge")
    now(datetime(2026, 10, 30, 12, 10))
    surveys.submit(db, s, p["Lena"], answers(r))
    assert surveys.needs_check(r, p["Lena"].id) is False


def test_rewording_before_any_submit_marks_nobody(db, setup, now):
    s, r, p, ids = setup
    now(datetime(2026, 10, 30, 12, 5))
    reword(db, s, ids, Strand="Berge")
    assert surveys.needs_check(r, p["Tim"].id) is False


def test_same_text_is_no_rewording(db, setup, now):
    s, r, p, ids = setup
    surveys.submit(db, s, p["Lena"], answers(r))
    now(datetime(2026, 10, 30, 12, 5))
    reword(db, s, ids, Strand="Strand ")
    assert r.items[0].changed_at is None and surveys.needs_check(r, p["Lena"].id) is False


def test_title_change_asks_nobody(db, setup, now):
    s, r, p, ids = setup
    surveys.submit(db, s, p["Lena"], answers(r))
    now(datetime(2026, 10, 30, 12, 5))
    surveys.edit_open_round(db, s, title="Neuer Titel")
    assert s.title == "Neuer Titel"
    assert all(ri.changed_at is None for ri in r.items) and surveys.needs_check(r, p["Lena"].id) is False


def test_two_rewordings_keep_the_latest_previous_text(db, setup, now):
    s, r, p, ids = setup
    reword(db, s, ids, Strand="Meer")
    reword(db, s, {"Meer": ids["Strand"], "Zoo": ids["Zoo"]}, Meer="Berge")
    assert r.items[0].text == "Berge" and r.items[0].previous_text == "Meer"
