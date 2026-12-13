"""Drafts: a survey saved unfinished, seen only by its author, sent later. Invented people, generated pictures."""

import pytest
from api_setup import World

from app import models, surveys
from app.errors import Conflict


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


def refused(r, code, status=400):
    detail = r.json()["detail"]
    assert r.status_code == status, r.text
    assert (detail if isinstance(detail, str) else detail["code"]) == code


def draft(w, who="Admin", **body):
    r = w.call(who, "POST", "/api/drafts", json=body)
    assert r.status_code == 201, r.text
    return r.json()["id"]


def save(w, sid, who="Admin", **body):
    return w.call(who, "PUT", f"/api/drafts/{sid}", json=body)


def send(w, sid, people=("Lena",), who="Admin"):
    return w.call(who, "POST", f"/api/drafts/{sid}/send", json={"participants": [w.id[n] for n in people]})


def texts(view) -> list[str]:
    return [i["text"] for i in view["round"]["items"]]


def pair(a, b=None, label_a="", label_b=""):
    return {"picture_a": a, "picture_b": b, "label_a": label_a, "label_b": label_b}


def test_save_unfinished_draft(w):
    sid = draft(w, title="", items=["Zoo", ""])
    view = w.view("Admin", sid).json()
    assert view["draft"] is True
    assert view["title"] == ""
    assert view["participants"] == []
    assert view["round"]["opened_at"] is None
    # A blank entry is the form's empty row: not stored
    assert texts(view) == ["Zoo"]


def test_save_replaces_the_content(w):
    sid = draft(w, title="Ferien", items=["Zoo"])
    r = save(w, sid, title="Sommerferien", items=["Strand", "Berge"])
    assert r.status_code == 200, r.text
    assert r.json()["title"] == "Sommerferien"
    assert texts(r.json()) == ["Strand", "Berge"]


def test_draft_limits_still_apply(w):
    refused(w.call("Admin", "POST", "/api/drafts", json={"items": [f"P{i}" for i in range(31)]}), "too_many_items")
    refused(w.call("Admin", "POST", "/api/drafts", json={"items": ["Zoo", "zoo"]}), "items_duplicate")
    refused(w.call("Admin", "POST", "/api/drafts", json={"title": "x" * 121}), "title_too_long")
    others = w.picture("Lena")
    refused(
        w.call("Admin", "POST", "/api/drafts", json={"kind": "pictures", "pairs": [pair(others)]}), "unknown_picture"
    )


def test_draft_pair_with_one_picture(w):
    a = w.picture()
    sid = draft(w, kind="pictures", question="", pairs=[pair(a, None, "Strand")])
    item = w.view("Admin", sid).json()["round"]["items"][0]
    assert (item["picture_a"], item["picture_b"], item["label_a"]) == (a, None, "Strand")


def test_draft_invisible_to_others(w):
    a = w.picture()
    sid = draft(w, title="Geheim", kind="pictures", question="Welches?", pairs=[pair(a)])
    for who in ("Lena", "Tim"):
        assert w.view(who, sid).status_code == 404
        assert save(w, sid, who, title="x").status_code == 404
        assert send(w, sid, who=who).status_code == 404
        assert w.call(who, "GET", f"/api/surveys/{sid}/results").status_code == 404
        assert w.call(who, "PUT", f"/api/surveys/{sid}/answers", json={"round": 1, "answers": []}).status_code == 404
        assert w.call(who, "DELETE", f"/api/surveys/{sid}").status_code == 404
        assert w.call(who, "GET", f"/api/pictures/{a}").status_code == 404


def test_draft_not_on_anyones_start_page(w):
    sid = draft(w, title="", items=["Zoo", "Kino"])
    sent = w.create()
    home = w.home("Admin")
    assert home["drafts"] == [{"id": sid, "title": "", "kind": "yes_no", "size": 2}]
    assert [m["id"] for m in home["mine"]] == [sent]
    for who in ("Lena", "Tim"):
        assert w.home(who)["drafts"] == []
        assert sid not in [s["id"] for s in w.home(who)["to_answer"]]


def test_drafts_newest_first(w):
    first = draft(w, title="Eins")
    second = draft(w, title="Zwei")
    assert [d["id"] for d in w.home("Admin")["drafts"]] == [second, first]


def test_send_checks_everything_and_keeps_draft(w):
    a = w.picture()
    yes_no = draft(w, title="", items=["Zoo"])
    before = w.view("Admin", yes_no).json()
    refused(send(w, yes_no), "title_empty")
    refused(send(w, draft(w, title="Ferien")), "items_missing")
    save(w, yes_no, title="Ausflug", items=["Zoo"])
    refused(send(w, yes_no, people=()), "participants_missing")
    pictures = draft(w, title="Ferien", kind="pictures", question="Welches?", pairs=[pair(a)])
    refused(send(w, pictures), "pair_incomplete")
    assert w.view("Admin", pictures).json()["draft"] is True
    after = w.view("Admin", yes_no).json()
    assert after["draft"] is True and after["participants"] == []
    assert texts(after) == texts(before)


def test_send_opens_round_one(w):
    sid = draft(w, title="Ausflug", items=["Zoo", "Kino"])
    r = send(w, sid)
    assert r.status_code == 200, r.text
    view = r.json()
    assert view["draft"] is False
    assert view["round"]["opened_at"] is not None
    assert [p["person"]["name"] for p in view["participants"]] == ["Lena"]
    assert [s["id"] for s in w.home("Lena")["to_answer"]] == [sid]
    assert w.answer("Lena", sid).status_code == 200


def test_send_a_picture_draft(w):
    a, b = w.pictures(2)
    sid = draft(w, title="Ferien", kind="pictures", question=" Welches? ", pairs=[pair(a, b, "Strand", "Berge")])
    r = send(w, sid)
    assert r.status_code == 200, r.text
    assert r.json()["question"] == "Welches?"
    assert texts(r.json()) == ["Strand / Berge"]


def test_open_round_actions_refuse_draft(w):
    sid = draft(w, title="Ausflug", items=["Zoo"])
    refused(w.call("Admin", "POST", f"/api/surveys/{sid}/round/close"), "not_sent_yet", 409)
    refused(w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"title": "Neu"}), "not_sent_yet", 409)
    again = {"title": "Ausflug", "items": [{"item_id": None, "text": "Zoo"}], "participants": [w.id["Lena"]]}
    refused(w.call("Admin", "POST", f"/api/surveys/{sid}/rounds", json=again), "not_sent_yet", 409)
    refused(w.call("Admin", "PUT", f"/api/surveys/{sid}/answers", json={"round": 1, "answers": []}), "not_sent_yet",
            409)
    refused(w.call("Admin", "GET", f"/api/surveys/{sid}/results"), "not_sent_yet", 409)


def test_draft_routes_refuse_sent_survey(w):
    sid = w.create()
    refused(save(w, sid, title="Neu"), "already_sent", 409)
    refused(send(w, sid), "already_sent", 409)


def test_saving_after_sending_from_another_tab(w):
    sid = draft(w, title="Ausflug", items=["Zoo"])
    assert send(w, sid).status_code == 200
    refused(save(w, sid, title="Anders", items=["Kino"]), "already_sent", 409)
    view = w.view("Admin", sid).json()
    assert view["title"] == "Ausflug" and texts(view) == ["Zoo"]


def test_switch_kind_in_draft(w, db):
    a = w.picture()
    sid = draft(w, title="Ferien", items=["Zoo", "Kino"])
    r = save(w, sid, title="Ferien", kind="pictures", question="Welches?", pairs=[pair(a)])
    assert r.status_code == 200, r.text
    assert r.json()["kind"] == "pictures"
    db.expire_all()
    assert db.query(models.Item).filter(models.Item.survey_id == sid).count() == 1


def test_picture_in_draft_counts_as_used(w):
    a = w.picture()
    sid = draft(w, kind="pictures", pairs=[pair(a)])
    listed = {p["id"]: p for p in w.call("Admin", "GET", "/api/pictures").json()}
    assert listed[a]["uses"] == 1
    assert w.call("Admin", "DELETE", f"/api/pictures/{a}").status_code == 409
    assert w.call("Admin", "DELETE", f"/api/surveys/{sid}?pictures=delete").status_code == 204
    assert w.call("Admin", "GET", f"/api/pictures/{a}").status_code == 404


def stale(db, sid):
    """The survey as a request that read it before another tab sent it: its round still looks unsent."""
    survey = db.get(models.Survey, sid)
    assert surveys.is_draft(survey)
    return survey


def test_save_racing_a_send_is_refused(w, db):
    sid = draft(w, title="Ausflug", items=["Zoo"])
    survey = stale(db, sid)
    assert send(w, sid).status_code == 200
    with pytest.raises(Conflict) as refusal:
        surveys.save_draft(db, survey.author, survey, kind="yes_no", title="Anders", items=["Kino"], question=None,
                           pairs=[])
    assert refusal.value.code == "already_sent"
    db.rollback()
    assert texts(w.view("Admin", sid).json()) == ["Zoo"]


def test_two_sends_racing_refuse_the_second(w, db):
    sid = draft(w, title="Ausflug", items=["Zoo"])
    survey = stale(db, sid)
    assert send(w, sid).status_code == 200
    with pytest.raises(Conflict) as refusal:
        surveys.send_draft(db, survey, [w.id["Tim"]])
    assert refusal.value.code == "already_sent"
