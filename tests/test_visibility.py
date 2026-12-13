"""Who sees what, through HTTP: the author sees everything, a participant only the open round's questions, anyone else
nothing (404, never 403). Invented people."""

import pytest
from api_setup import World


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


def test_outsider_gets_404_everywhere(w):
    sid = w.create()
    item = w.view("Admin", sid).json()["round"]["items"][0]["item_id"]
    base = f"/api/surveys/{sid}"
    routes = [
        ("GET", base, None),
        ("PATCH", f"{base}/round", {"title": "Neu"}),
        ("POST", f"{base}/round/close", None),
        ("POST", f"{base}/rounds", {"title": "x", "items": [{"item_id": item, "text": "a"}], "participants": [1]}),
        ("PUT", f"{base}/answers", {"round": 1, "answers": [{"item_id": item, "value": "yes", "changed_at": None}]}),
        ("DELETE", base, None),
        ("GET", f"{base}/results", None),
    ]
    for method, url, body in routes:
        r = w.call("Tim", method, url, json=body) if body is not None else w.call("Tim", method, url)
        assert (r.status_code, r.json()["detail"]) == (404, "not_found"), (method, url)
    # And nothing happened
    assert w.view("Admin", sid).json()["title"] == "Ausflug"


def test_participant_cannot_see_results_or_participants(w):
    sid = w.create()
    view = w.view("Lena", sid).json()
    assert view["participants"] is None and view["default_participants"] is None
    assert view["is_participant"] is True and view["is_author"] is False
    base = f"/api/surveys/{sid}"
    assert w.call("Lena", "GET", f"{base}/results").status_code == 404
    assert w.call("Lena", "PATCH", f"{base}/round", json={"title": "x"}).status_code == 404
    assert w.call("Lena", "POST", f"{base}/round/close").status_code == 404
    assert w.call("Lena", "POST", f"{base}/rounds", json={"title": "x", "items": [], "participants": []}).status_code == 404
    assert w.call("Lena", "DELETE", base).status_code == 404


def test_participant_loses_sight_when_closed(w):
    sid = w.create()
    assert w.call("Admin", "POST", f"/api/surveys/{sid}/round/close").status_code == 200
    # The link tells them it is closed; they are not left with an unexplained "not found"
    r = w.view("Lena", sid)
    assert (r.status_code, r.json()["detail"]) == (409, "round_closed")
    assert w.home("Lena")["to_answer"] == []
    # Closed-round participants still see nothing of the author-only routes
    assert w.call("Lena", "GET", f"/api/surveys/{sid}/results").status_code == 404
    assert w.call("Tim", "GET", f"/api/surveys/{sid}").status_code == 404


def test_past_participant_not_in_new_round(w):
    sid = w.create(participants=("Lena", "Tim"))
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    items = [{"item_id": i["item_id"], "text": i["text"]} for i in w.view("Admin", sid).json()["round"]["items"]]
    r = w.call("Admin", "POST", f"/api/surveys/{sid}/rounds", json={"title": "Ausflug", "items": items, "participants": [w.id["Tim"]]})
    assert r.status_code == 200 and r.json()["round"]["number"] == 2
    assert w.view("Lena", sid).status_code == 404
    assert w.home("Lena")["to_answer"] == []
    assert w.view("Tim", sid).status_code == 200


def test_author_who_is_participant(w):
    sid = w.create(participants=("Admin", "Lena"))
    home = w.home("Admin")
    assert [s["id"] for s in home["to_answer"]] == [sid] and [s["id"] for s in home["mine"]] == [sid]
    view = w.view("Admin", sid).json()
    assert view["is_author"] is True and view["is_participant"] is True


def test_malformed_id_is_404(w):
    r = w.call("Admin", "GET", "/api/surveys/not-a-uuid")
    assert (r.status_code, r.json()["detail"]) == (404, "not_found")
    assert w.call("Admin", "DELETE", "/api/surveys/not-a-uuid").status_code == 404


def test_only_the_canonical_spelling_of_an_id_is_found(w):
    sid = w.create()
    assert w.view("Admin", sid).status_code == 200
    # Other spellings of the same uuid are not the id we handed out
    for other in (sid.replace("-", ""), "{" + sid + "}", f"urn:uuid:{sid}", f" {sid}"):
        r = w.view("Admin", other)
        assert (r.status_code, r.json()["detail"]) == (404, "not_found"), other


def test_results_never_leak_private_fields(w):
    sid = w.create(participants=("Lena", "Mia"))
    w.answer("Lena", sid)
    results = w.call("Admin", "GET", f"/api/surveys/{sid}/results").json()
    view = w.view("Admin", sid).json()
    home = w.home("Admin")

    def keys(node):
        if isinstance(node, dict):
            for k, v in node.items():
                yield k
                yield from keys(v)
        elif isinstance(node, list):
            for v in node:
                yield from keys(v)

    for doc in (results, view, home):
        assert not {"email", "role", "theme", "language"} & set(keys(doc))
    assert results["rounds"][0]["answers"][0]["person"].keys() == {"id", "name", "color"}


# Picture bytes: the owner always; a participant only while the round that uses the picture is open; anyone else 404


def picture_status(w, who, pid, thumb=False):
    r = w.call(who, "GET", f"/api/pictures/{pid}", params={"size": "thumb"} if thumb else None)
    if r.status_code == 404:
        assert r.json()["detail"] == "not_found"
    return r.status_code


def test_picture_owner_always_sees_it(w):
    pid = w.picture()
    assert picture_status(w, "Admin", pid) == 200
    other = w.picture(color=(1, 99, 7))
    sid = w.create_pictures([(pid, other)])
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    assert picture_status(w, "Admin", pid) == picture_status(w, "Admin", pid, thumb=True) == 200


def test_picture_participant_sees_it_only_while_open(w):
    a, b = w.pictures(2)
    sid = w.create_pictures([(a, b)])
    assert picture_status(w, "Lena", a) == picture_status(w, "Lena", b, thumb=True) == 200
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    assert picture_status(w, "Lena", a) == picture_status(w, "Lena", b, thumb=True) == 404


def test_picture_never_asked_gets_404(w):
    a, b = w.pictures(2)
    w.create_pictures([(a, b)])
    assert picture_status(w, "Tim", a) == picture_status(w, "Tim", a, thumb=True) == 404


def test_picture_only_in_the_authors_collection_is_404_for_a_participant(w):
    a, b, private = w.pictures(3)
    w.create_pictures([(a, b)])
    assert picture_status(w, "Lena", private) == picture_status(w, "Lena", private, thumb=True) == 404


def test_picture_of_an_earlier_round_is_404_in_the_next(w):
    a, b, c = w.pictures(3)
    sid = w.create_pictures([(a, b)], participants=("Lena", "Tim"))
    w.call("Admin", "POST", f"/api/surveys/{sid}/round/close")
    item = w.view("Admin", sid).json()["round"]["items"][0]["item_id"]
    body = {
        "title": "Ferien",
        "question": "Welches?",
        "pairs": [{"item_id": item, "picture_a": a, "picture_b": c, "label_a": "", "label_b": ""}],
        "participants": [w.id["Tim"]],
    }
    assert w.call("Admin", "POST", f"/api/surveys/{sid}/rounds", json=body).status_code == 200
    assert picture_status(w, "Tim", a) == picture_status(w, "Tim", c) == 200
    assert picture_status(w, "Tim", b) == 404
    # Lena is not in round 2: nothing at all
    assert picture_status(w, "Lena", a) == picture_status(w, "Lena", c) == 404
