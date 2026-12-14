"""Sections: headings between a round's entries or pairs, stored per round. Invented people, generated pictures."""

import pytest
from api_setup import World, pair_body

from app.limits import MAX_SECTION_TITLE, MAX_SECTIONS


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


def refused(r, code, status=400):
    assert r.status_code == status, r.text
    detail = r.json()["detail"]
    assert (detail if isinstance(detail, str) else detail["code"]) == code
    return detail


def sec(*pairs):
    return [{"title": t, "start": s} for t, s in pairs]


def create(w, items=("Hotel", "Camping", "Kochen"), sections=(("Unterkunft", 0), ("Essen", 2)), people=("Lena",)):
    return w.call("Admin", "POST", "/api/surveys", json={
        "title": "Ferien", "items": list(items), "sections": sec(*sections),
        "participants": [w.id[n] for n in people],
    })


def created(w, **kw):
    r = create(w, **kw)
    assert r.status_code == 201, r.text
    return r.json()["id"]


def sections_of(view):
    return [(s["title"], s["start"]) for s in view["round"]["sections"]]


def test_create_with_sections_returns_them(w):
    sid = created(w)
    view = w.view("Admin", sid).json()
    assert view["round"]["sections"] == [
        {"position": 0, "title": "Unterkunft", "start": 0},
        {"position": 1, "title": "Essen", "start": 2},
    ]
    # A participant sees the headings too
    assert sections_of(w.view("Lena", sid).json()) == [("Unterkunft", 0), ("Essen", 2)]


def test_no_sections_is_empty_list(w):
    sid = w.create()
    assert w.view("Admin", sid).json()["round"]["sections"] == []


def test_sections_for_pictures(w):
    a, b, c, d = w.pictures(4)
    r = w.call("Admin", "POST", "/api/surveys", json={
        "title": "Ferien", "kind": "pictures", "question": "Was lieber?",
        "pairs": [pair_body((a, b)), pair_body((c, d))], "sections": sec(("Ort", 0), ("Essen", 1)),
        "participants": [w.id["Lena"]],
    })
    assert r.status_code == 201, r.text
    assert sections_of(w.view("Admin", r.json()["id"]).json()) == [("Ort", 0), ("Essen", 1)]


def test_section_titles_are_trimmed_and_may_repeat(w):
    sid = created(w, sections=(("  Essen ", 0), ("Essen", 1)))
    assert sections_of(w.view("Admin", sid).json()) == [("Essen", 0), ("Essen", 1)]


def test_section_limits(w):
    items = [f"Punkt {i}" for i in range(MAX_SECTIONS + 1)]
    too_many = [(f"S{i}", i) for i in range(MAX_SECTIONS + 1)]
    assert refused(create(w, items=items, sections=too_many), "too_many_sections")["max"] == MAX_SECTIONS
    refused(create(w, sections=(("  ", 0),)), "section_title_missing")
    long = "x" * (MAX_SECTION_TITLE + 1)
    assert refused(create(w, sections=((long, 0),)), "section_title_too_long")["max"] == MAX_SECTION_TITLE
    ok = "x" * MAX_SECTION_TITLE
    assert create(w, sections=((ok, 0),)).status_code == 201
    for bad in ((("A", 2), ("B", 1)), (("A", -1),), (("A", 4),)):
        refused(create(w, sections=bad), "section_bad_start")


def test_create_refuses_empty_section(w):
    assert refused(create(w, sections=(("Leer", 0), ("Voll", 0))), "section_empty")["title"] == "Leer"
    # The last section starting at the end has no entries either
    assert refused(create(w, sections=(("A", 0), ("Ende", 3))), "section_empty")["title"] == "Ende"


def draft(w, **body):
    r = w.call("Admin", "POST", "/api/drafts", json=body)
    assert r.status_code == 201, r.text
    return r.json()["id"]


def test_draft_keeps_empty_section(w):
    sid = draft(w, title="Ferien", items=["Hotel"], sections=sec(("Unterkunft", 0), ("Essen", 1)))
    assert sections_of(w.view("Admin", sid).json()) == [("Unterkunft", 0), ("Essen", 1)]


def test_send_draft_refuses_empty_section(w):
    sid = draft(w, title="Ferien", items=["Hotel"], sections=sec(("Unterkunft", 0), ("Essen", 1)))
    r = w.call("Admin", "POST", f"/api/drafts/{sid}/send", json={"participants": [w.id["Lena"]]})
    assert refused(r, "section_empty")["title"] == "Essen"
    assert w.view("Admin", sid).json()["draft"] is True
    # Filled, it goes
    r = w.call("Admin", "PUT", f"/api/drafts/{sid}", json={
        "title": "Ferien", "items": ["Hotel", "Kochen"], "sections": sec(("Unterkunft", 0), ("Essen", 1))})
    assert r.status_code == 200, r.text
    r = w.call("Admin", "POST", f"/api/drafts/{sid}/send", json={"participants": [w.id["Lena"]]})
    assert r.status_code == 200, r.text
    assert sections_of(r.json()) == [("Unterkunft", 0), ("Essen", 1)]


def test_draft_blank_entries_keep_their_sections(w):
    sid = draft(w, title="Ferien", items=["a", "", "b", "c"], sections=sec(("X", 0), ("Y", 2)))
    view = w.view("Admin", sid).json()
    assert [i["text"] for i in view["round"]["items"]] == ["a", "b", "c"]
    assert sections_of(view) == [("X", 0), ("Y", 1)]


def test_draft_pairs_without_pictures_keep_their_sections(w):
    a, b = w.pictures(2)
    empty = {"picture_a": None, "picture_b": None, "label_a": "", "label_b": ""}
    sid = draft(w, title="Ferien", kind="pictures", pairs=[empty, pair_body((a, b)), empty],
                sections=sec(("X", 0), ("Y", 2)))
    assert sections_of(w.view("Admin", sid).json()) == [("X", 0), ("Y", 1)]


def again(w, sid, items, sections):
    return w.call("Admin", "POST", f"/api/surveys/{sid}/rounds", json={
        "title": "Ferien", "items": [{"item_id": i, "text": t} for i, t in items],
        "sections": sec(*sections), "participants": [w.id["Lena"]],
    })


def test_send_again_with_new_sections(w):
    sid = created(w)
    assert w.call("Admin", "POST", f"/api/surveys/{sid}/round/close").status_code == 200
    ids = [i["item_id"] for i in w.view("Admin", sid).json()["round"]["items"]]
    r = again(w, sid, [(ids[0], "Hotel"), (ids[2], "Kochen"), (None, "Klettern")],
              (("Alles", 0), ("Abenteuer", 2)))
    assert r.status_code == 200, r.text
    assert sections_of(r.json()) == [("Alles", 0), ("Abenteuer", 2)]
    # The first round keeps the headings it was shown with
    rounds = w.call("Admin", "GET", f"/api/surveys/{sid}/results").json()["rounds"]
    assert [(s["title"], s["start"]) for s in rounds[0]["sections"]] == [("Unterkunft", 0), ("Essen", 2)]
    assert [(s["title"], s["start"]) for s in rounds[1]["sections"]] == [("Alles", 0), ("Abenteuer", 2)]


def test_send_again_refuses_empty_section(w):
    sid = created(w)
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    ids = [i["item_id"] for i in w.view("Admin", sid).json()["round"]["items"]]
    r = again(w, sid, [(ids[0], "Hotel")], (("A", 0), ("Leer", 1)))
    assert refused(r, "section_empty")["title"] == "Leer"


def test_rename_section_open_round_does_not_ask_again(w):
    sid = created(w)
    assert w.answer("Lena", sid).status_code == 200
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round",
               json={"sections": [{"position": 1, "title": "Kulinarik"}]})
    assert r.status_code == 200, r.text
    assert sections_of(r.json()) == [("Unterkunft", 0), ("Kulinarik", 2)]
    assert all(i["changed_at"] is None for i in r.json()["round"]["items"])
    assert w.home("Lena")["to_answer"][0]["status"] == "submitted"


def test_open_round_rename_refuses_unknown_or_bad(w):
    sid = created(w)
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"sections": [{"position": 2, "title": "Neu"}]})
    refused(r, "sections_fixed_while_open", 409)
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"sections": [{"position": 0, "title": " "}]})
    refused(r, "section_title_missing")
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round",
               json={"sections": [{"position": 0, "title": "A"}, {"position": 0, "title": "B"}]})
    refused(r, "sections_fixed_while_open", 409)


def test_delete_survey_with_sections(w):
    sid = created(w)
    assert w.call("Admin", "DELETE", f"/api/surveys/{sid}").status_code == 204
