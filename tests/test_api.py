"""The survey API: home, answering, results. Invented people."""

from datetime import datetime

import fake_hub
import pytest
from api_setup import World
from helpers import CSRF, outside, remove_from_hub


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


def status_of(w, who, sid):
    return {s["id"]: s["status"] for s in w.home(who)["to_answer"]}[sid]


def reword(w, sid, **texts):
    items = w.view("Admin", sid).json()["round"]["items"]
    body = [{"item_id": i["item_id"], "text": texts.get(i["text"], i["text"])} for i in items]
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"items": body})
    assert r.status_code == 200, r.text


def test_home_statuses(w, now):
    sid = w.create()
    assert status_of(w, "Lena", sid) == "new"
    assert w.answer("Lena", sid).status_code == 200
    assert status_of(w, "Lena", sid) == "submitted"
    now(datetime(2026, 10, 30, 12, 5))
    reword(w, sid, Zoo="Tierpark")
    assert status_of(w, "Lena", sid) == "check"
    entry = w.home("Lena")["to_answer"][0]
    assert entry["author"]["name"] == "Admin" and entry["round"] == 1


def test_mine_counts(w):
    sid = w.create(participants=("Lena", "Tim"))
    w.answer("Lena", sid)
    assert w.home("Admin")["mine"][0] == {"id": sid, "title": "Ausflug", "round": 1, "open": True, "submitted": 1, "total": 2}
    remove_from_hub("Tim")
    mine = w.home("Admin")["mine"][0]
    assert (mine["submitted"], mine["total"]) == (1, 1)
    # One who answered and then lost access still counts
    remove_from_hub("Lena")
    mine = w.home("Admin")["mine"][0]
    assert (mine["submitted"], mine["total"]) == (1, 1)


def test_mine_orders_open_first(w, now):
    old = w.create(title="Alt")
    w.call("Admin", "POST", f"/api/surveys/{old}/round/close")
    now(datetime(2026, 10, 31, 12, 0))
    a = w.create(title="A")
    now(datetime(2026, 11, 1, 12, 0))
    b = w.create(title="B")
    assert [s["id"] for s in w.home("Admin")["mine"]] == [b, a, old]


def test_participant_lost_access_after_submitting(w):
    sid = w.create(participants=("Lena", "Mia"))
    w.answer("Lena", sid, "maybe")
    remove_from_hub("Lena")
    results = w.call("Admin", "GET", f"/api/surveys/{sid}/results").json()
    answers = results["rounds"][0]["answers"]
    assert {a["person"]["name"] for a in answers} == {"Lena"} and {a["value"] for a in answers} == {"maybe"}
    people = {p["person"]["name"]: p for p in w.view("Admin", sid).json()["participants"]}
    assert (people["Lena"]["active"], people["Lena"]["submitted"]) == (False, True)
    assert (people["Mia"]["active"], people["Mia"]["submitted"]) == (True, False)


def test_submit_after_close_is_409(w):
    sid = w.create()
    body = w.answers_body("Lena", sid)
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    r = w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=body)
    assert (r.status_code, r.json()["detail"]) == (409, "round_closed")
    assert w.call("Admin", "GET", f"/api/surveys/{sid}/results").json()["rounds"][0]["answers"] == []


def test_author_participant_submit_after_close_is_409(w):
    sid = w.create(participants=("Admin",))
    body = w.answers_body("Admin", sid)
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    r = w.call("Admin", "PUT", f"/api/surveys/{sid}/answers", json=body)
    assert (r.status_code, r.json()["detail"]) == (409, "round_closed")


def test_submit_after_delete_or_removal_is_404(w):
    sid = w.create(participants=("Lena", "Mia"))
    body = w.answers_body("Lena", sid)
    w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"remove": [w.id["Lena"]]})
    assert w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=body).status_code == 404
    assert w.call("Admin", "DELETE", f"/api/surveys/{sid}").status_code == 204
    assert w.call("Mia", "PUT", f"/api/surveys/{sid}/answers", json=body).status_code == 404
    assert w.view("Admin", sid).status_code == 404


def test_bad_answer_value_is_422_and_incomplete_is_409(w):
    sid = w.create()
    bad = w.answers_body("Lena", sid, "vielleicht")
    assert w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=bad).status_code == 422
    short = w.answers_body("Lena", sid, "no", items=w.view("Lena", sid).json()["round"]["items"][:1])
    r = w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=short)
    assert (r.status_code, r.json()["detail"]) == (409, "answers_incomplete")


def test_my_answers_and_old_wording_in_view(w, now):
    sid = w.create()
    w.answer("Lena", sid, "no")
    view = w.view("Lena", sid).json()
    assert set(view["my_answers"].values()) == {"no"} and view["my_submitted_at"] is not None
    now(datetime(2026, 10, 30, 12, 5))
    reword(w, sid, Zoo="Tierpark")
    items = {i["text"]: i for i in w.view("Lena", sid).json()["round"]["items"]}
    assert items["Tierpark"]["previous_text"] == "Zoo" and items["Tierpark"]["changed_since_my_submit"] is True
    assert items["Strand"]["changed_since_my_submit"] is False
    answers = w.call("Admin", "GET", f"/api/surveys/{sid}/results").json()["rounds"][0]["answers"]
    assert {a["old_wording"] for a in answers} == {True, False}
    admin = w.view("Admin", sid).json()
    assert admin["participants"][0]["needs_check"] is True


def test_default_participants_for_the_author(w):
    sid = w.create(participants=("Lena", "Mia"))
    remove_from_hub("Mia")
    view = w.view("Admin", sid).json()
    assert view["default_participants"] == [w.id["Lena"]]
    assert [p["person"]["name"] for p in view["participants"]] == ["Lena", "Mia"]


def test_changes_need_the_csrf_header_with_cookie(w, client):
    client.cookies.set("hub_session", fake_hub.token("Admin"))
    body = {"title": "X", "items": ["a"], "participants": [w.id["Lena"]]}
    refused = client.post("/api/surveys", json=body)
    assert refused.status_code == 403 and refused.json()["detail"] == "csrf"
    assert client.post("/api/surveys", json=body, headers=CSRF).status_code == 201


def test_outside_login_works(w, client):
    assert client.get("/api/home", headers=outside()).status_code == 200


def test_create_validation(w):
    r = w.call("Admin", "POST", "/api/surveys", json={"title": " ", "items": ["a"], "participants": [w.id["Lena"]]})
    assert (r.status_code, r.json()["detail"]) == (400, "title_empty")


def test_results_compare_rounds(w):
    sid = w.create(participants=("Lena",))
    w.answer("Lena", sid)
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    cur = w.view("Admin", sid).json()["round"]["items"]
    zoo = next(i["item_id"] for i in cur if i["text"] == "Zoo")
    strand = next(i["item_id"] for i in cur if i["text"] == "Strand")
    r = w.call("Admin", "POST", f"/api/surveys/{sid}/rounds", json={
        "title": "Ausflug",
        "items": [{"item_id": strand, "text": "Strand"}, {"item_id": zoo, "text": "Tierpark"}, {"item_id": None, "text": "Kino"}],
        "participants": [w.id["Lena"]],
    })
    assert r.status_code == 200, r.text
    rounds = w.call("Admin", "GET", f"/api/surveys/{sid}/results").json()["rounds"]
    assert [x["number"] for x in rounds] == [1, 2]
    first = {i["text"]: i["item_id"] for i in rounds[0]["items"]}
    second = {i["text"]: i["item_id"] for i in rounds[1]["items"]}
    assert "Zoo" in first and "Tierpark" in second and first["Zoo"] == second["Tierpark"]
    assert "Kino" in second and "Kino" not in first
    assert (rounds[0]["submitted"], rounds[0]["total"]) == (1, 1)
    assert (rounds[1]["submitted"], rounds[1]["total"]) == (0, 1)


def test_stale_submit_after_reword_is_409_and_stores_nothing(w, now):
    sid = w.create()
    w.answer("Lena", sid, "no")
    stale = w.answers_body("Lena", sid, "yes")
    now(datetime(2026, 10, 30, 12, 5))
    reword(w, sid, Zoo="Tierpark")
    before = w.view("Lena", sid).json()
    r = w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=stale)
    assert (r.status_code, r.json()["detail"]) == (409, "survey_changed")
    after = w.view("Lena", sid).json()
    assert after["my_answers"] == before["my_answers"] and set(after["my_answers"].values()) == {"no"}
    assert after["my_submitted_at"] == before["my_submitted_at"]
    admin = {p["person"]["name"]: p for p in w.view("Admin", sid).json()["participants"]}
    assert admin["Lena"]["needs_check"] is True
    # The page reloaded and sends what it now shows
    assert w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=w.answers_body("Lena", sid, "yes")).status_code == 200


def test_submit_from_an_old_round_is_409(w):
    sid = w.create()
    old = w.answers_body("Lena", sid)
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    items = [{"item_id": i["item_id"], "text": i["text"]} for i in w.view("Admin", sid).json()["round"]["items"]]
    r = w.call("Admin", "POST", f"/api/surveys/{sid}/rounds",
               json={"title": "Ausflug", "items": items, "participants": [w.id["Lena"]]})
    assert r.status_code == 200, r.text
    r = w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=old)
    assert (r.status_code, r.json()["detail"]) == (409, "survey_changed")
    assert w.view("Lena", sid).json()["my_answers"] is None


def test_current_submit_is_200(w):
    sid = w.create()
    r = w.call("Lena", "PUT", f"/api/surveys/{sid}/answers", json=w.answers_body("Lena", sid, "maybe"))
    assert r.status_code == 200 and set(r.json()["my_answers"].values()) == {"maybe"}
