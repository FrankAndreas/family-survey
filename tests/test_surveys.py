from datetime import datetime, timedelta

import pytest

import helpers
from app import surveys
from app.errors import Conflict, NotFound, Refused
from app.models import Answer, AnswerValue, Item, RoundItem, Submission, User
from app.surveys import ItemText

YES, NO = AnswerValue.YES, AnswerValue.NO


@pytest.fixture
def people(client, db, family_hub):
    for name, role in (("Lena", "CHILD"), ("Tim", "CHILD"), ("Mia", "CHILD")):
        family_hub.add(name, role)
    for name in ("Admin", "Lena", "Tim", "Mia"):
        helpers.login(client, name)
    return {n: db.query(User).filter_by(name=n).one() for n in ("Admin", "Lena", "Tim", "Mia")}


def make(db, people, items=("Zoo", "Kino"), who=("Lena", "Tim")):
    s = surveys.create_survey(db, people["Admin"], "Ausflug", list(items), [people[n].id for n in who])
    db.commit()
    return s


def item_id(survey, text):
    return next(ri.item_id for ri in surveys.current_round(survey).items if ri.text == text)


def answers_for(survey, value=YES):
    return {ri.item_id: value for ri in surveys.current_round(survey).items}


def test_create_opens_round_one(db, people):
    s = surveys.create_survey(
        db, people["Admin"], "Ausflug", ["Zoo", "Kino"], [people["Admin"].id, people["Lena"].id]
    )
    r = surveys.current_round(s)
    assert r.number == 1 and r.closed_at is None
    assert [ri.text for ri in r.items] == ["Zoo", "Kino"]
    assert {p.user_id for p in r.participants} == {people["Admin"].id, people["Lena"].id}


@pytest.mark.parametrize(
    "title, items, who, code",
    [
        ("  ", ["Zoo"], ["Lena"], "title_empty"),
        ("x" * 121, ["Zoo"], ["Lena"], "title_too_long"),
        ("T", [], ["Lena"], "items_missing"),
        ("T", ["Zoo", " "], ["Lena"], "item_empty"),
        ("T", ["x" * 201], ["Lena"], "item_too_long"),
        ("T", [f"i{n}" for n in range(31)], ["Lena"], "too_many_items"),
        ("T", ["Zoo", " zoo "], ["Lena"], "items_duplicate"),
        ("T", ["Zoo"], [], "participants_missing"),
        ("T", ["Zoo"], [9999], "unknown_person"),
        ("T", ["Zoo"], ["Mia-gone"], "unknown_person"),
    ],
)
def test_texts_are_trimmed_and_checked(db, people, title, items, who, code):
    people["Mia"].is_active = False
    ids = [people[w].id if isinstance(w, str) and w in people else people["Mia"].id if w == "Mia-gone" else w for w in who]
    with pytest.raises(Refused) as e:
        surveys.create_survey(db, people["Admin"], title, items, ids)
    assert e.value.code == code and e.value.status == 400


def test_limits_pass_and_trim(db, people):
    s = surveys.create_survey(db, people["Admin"], "ä" * 120, ["  Zoo  "], [people["Lena"].id])
    assert s.title == "ä" * 120 and surveys.current_round(s).items[0].text == "Zoo"


def test_submit_needs_every_item(db, people):
    s = make(db, people)
    zoo = item_id(s, "Zoo")
    for bad in ({zoo: YES}, {**answers_for(s), 99999: YES}):
        with pytest.raises(Conflict) as e:
            surveys.submit(db, s, people["Lena"], bad)
        assert e.value.code == "answers_incomplete" and e.value.status == 409


def test_submit_replaces_earlier_answers(db, people, now):
    s = make(db, people, items=["Zoo"])
    zoo = item_id(s, "Zoo")
    surveys.submit(db, s, people["Lena"], {zoo: YES})
    now(datetime(2026, 10, 30, 13, 0))
    surveys.submit(db, s, people["Lena"], {zoo: NO})
    db.commit()
    assert [a.value for a in db.query(Answer).all()] == [NO]
    sub = db.query(Submission).one()
    assert sub.submitted_at == datetime(2026, 10, 30, 13, 0)


def test_double_submit_is_harmless(db, people):
    s = make(db, people)
    for _ in range(2):
        surveys.submit(db, s, people["Lena"], answers_for(s))
        db.commit()
    assert db.query(Submission).count() == 1 and db.query(Answer).count() == 2


def test_only_participants_submit(db, people):
    s = make(db, people)
    with pytest.raises(NotFound) as e:
        surveys.submit(db, s, people["Mia"], answers_for(s))
    assert e.value.code == "not_found"


def test_closed_round_refuses_everything(db, people):
    s = make(db, people)
    surveys.close_round(db, s)
    for call in (
        lambda: surveys.submit(db, s, people["Lena"], answers_for(s)),
        lambda: surveys.edit_open_round(db, s, title="Neu"),
        lambda: surveys.close_round(db, s),
    ):
        with pytest.raises(Conflict) as e:
            call()
        assert e.value.code == "round_closed" and e.value.status == 409


def test_send_again_needs_a_closed_round(db, people):
    s = make(db, people)
    with pytest.raises(Conflict) as e:
        surveys.send_again(db, s, "T", [ItemText(None, "A")], [people["Lena"].id])
    assert e.value.code == "round_open" and e.value.status == 409


def test_send_again_carries_items(db, people):
    s = make(db, people)
    zoo = item_id(s, "Zoo")
    first = surveys.current_round(s)
    surveys.close_round(db, s)
    r2 = surveys.send_again(db, s, "Nochmal", [ItemText(zoo, "Zoo"), ItemText(None, "Kino")], [people["Tim"].id])
    db.commit()
    assert r2.number == 2 and surveys.current_round(s) is r2
    assert r2.items[0].item_id == zoo and r2.items[1].item_id != item_id_of(first, "Kino")
    assert db.query(Item).count() == 3
    assert [ri.text for ri in first.items] == ["Zoo", "Kino"]


def item_id_of(rnd, text):
    return next(ri.item_id for ri in rnd.items if ri.text == text)


def test_send_again_rewording_keeps_round_one_text(db, people):
    s = make(db, people)
    zoo = item_id(s, "Zoo")
    surveys.close_round(db, s)
    surveys.send_again(db, s, "T", [ItemText(zoo, "Tierpark")], [people["Lena"].id])
    db.commit()
    texts = {(ri.round_id, ri.text) for ri in db.query(RoundItem).all()}
    assert (s.rounds[0].id, "Zoo") in texts and (s.rounds[1].id, "Tierpark") in texts


def test_send_again_unknown_item_id(db, people):
    s = make(db, people)
    other = make(db, people, items=["Park"])
    surveys.close_round(db, s)
    with pytest.raises(Refused) as e:
        surveys.send_again(db, s, "T", [ItemText(item_id(other, "Park"), "Park")], [people["Lena"].id])
    assert e.value.code == "unknown_item" and e.value.status == 400


def test_default_participants_skip_inactive(db, people):
    s = make(db, people)
    people["Tim"].is_active = False
    db.commit()
    assert [u.name for u in surveys.default_participants(s)] == ["Lena"]


def test_edit_open_round_cannot_change_which_items(db, people):
    s = make(db, people)
    zoo, kino = item_id(s, "Zoo"), item_id(s, "Kino")
    for items in ([ItemText(zoo, "Zoo")], [ItemText(zoo, "Zoo"), ItemText(None, "Neu")], [ItemText(zoo, "Zoo"), ItemText(999, "X")]):
        with pytest.raises(Conflict) as e:
            surveys.edit_open_round(db, s, items=items)
        assert e.value.code == "items_fixed_while_open" and e.value.status == 409
    surveys.edit_open_round(db, s, items=[ItemText(kino, "Kino"), ItemText(zoo, "Zoo")])
    assert [ri.text for ri in surveys.current_round(s).items] == ["Zoo", "Kino"]


def test_remove_participant_who_submitted(db, people):
    s = make(db, people)
    surveys.submit(db, s, people["Lena"], answers_for(s))
    with pytest.raises(Conflict) as e:
        surveys.edit_open_round(db, s, remove_ids=[people["Lena"].id])
    assert e.value.code == "participant_has_submitted" and e.value.status == 409
    r = surveys.edit_open_round(db, s, remove_ids=[people["Tim"].id])
    assert [p.user_id for p in r.participants] == [people["Lena"].id]


def test_add_participant_while_open(db, people):
    s = make(db, people)
    r = surveys.edit_open_round(db, s, add_ids=[people["Mia"].id])
    assert people["Mia"].id in {p.user_id for p in r.participants}
