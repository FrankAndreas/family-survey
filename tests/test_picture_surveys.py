"""Picture surveys: pairs, a/b answers, a pair's identity across rounds, deleting with pictures. Invented people,
generated pictures."""

from datetime import datetime

import pytest
from api_setup import World, pair_body

from app import limits, models


@pytest.fixture
def w(client, family_hub):
    return World(client, family_hub)


def body(w, pairs, question="Welches?", title="Ferien", participants=("Lena",)):
    return {
        "title": title,
        "kind": "pictures",
        "question": question,
        "pairs": [pair_body(p) for p in pairs],
        "participants": [w.id[n] for n in participants],
    }


def refused(r, code, status=400):
    detail = r.json()["detail"]
    assert r.status_code == status, r.text
    assert (detail if isinstance(detail, str) else detail["code"]) == code


def survey_count(db) -> int:
    db.expire_all()
    return db.query(models.Survey).count()


def items(w, sid, who="Admin"):
    return w.view(who, sid).json()["round"]["items"]


def answer(w, who, sid, values):
    rnd = w.view(who, sid).json()["round"]
    return w.call(
        who,
        "PUT",
        f"/api/surveys/{sid}/answers",
        json={
            "round": rnd["number"],
            "answers": [
                {"item_id": i["item_id"], "value": v, "changed_at": i["changed_at"]}
                for i, v in zip(rnd["items"], values)
            ],
        },
    )


def close(w, sid):
    assert w.call("Admin", "POST", f"/api/surveys/{sid}/round/close").status_code == 200


def again(w, sid, pairs, question="Welches?", participants=("Lena",)):
    """pairs as (item_id | None, picture_a, picture_b, label_a, label_b)."""
    return w.call(
        "Admin",
        "POST",
        f"/api/surveys/{sid}/rounds",
        json={
            "title": "Ferien",
            "question": question,
            "pairs": [
                {"item_id": i, "picture_a": a, "picture_b": b, "label_a": la, "label_b": lb}
                for i, a, b, la, lb in pairs
            ],
            "participants": [w.id[n] for n in participants],
        },
    )


def results(w, sid):
    r = w.call("Admin", "GET", f"/api/surveys/{sid}/results")
    assert r.status_code == 200, r.text
    return r.json()["rounds"]


# Creating


def test_create_picture_survey(w):
    p = w.pictures(4)
    r = w.call("Admin", "POST", "/api/surveys",
               json=body(w, [(p[0], p[1], " Strand ", "Berge"), (p[2], p[3])], question="  Welches gefällt dir?  "))
    assert r.status_code == 201, r.text
    view = w.view("Admin", r.json()["id"]).json()
    assert view["kind"] == "pictures" and view["question"] == "Welches gefällt dir?"
    first, second = view["round"]["items"]
    shown = (first["picture_a"], first["picture_b"], first["label_a"], first["label_b"])
    assert shown == (p[0], p[1], "Strand", "Berge")
    assert first["text"] == "Strand / Berge"
    assert (second["picture_a"], second["picture_b"], second["label_a"], second["label_b"]) == (p[2], p[3], "", "")
    assert second["text"] == ""
    # The participant sees the same pairs
    assert [i["picture_a"] for i in items(w, r.json()["id"], "Lena")] == [p[0], p[2]]


def test_yes_no_survey_has_no_picture_fields(w):
    sid = w.create()
    view = w.view("Admin", sid).json()
    assert view["kind"] == "yes_no" and view["question"] is None and view["only_here_pictures"] == 0
    item = view["round"]["items"][0]
    assert (item["picture_a"], item["picture_b"], item["label_a"], item["label_b"]) == (None, None, None, None)
    result = results(w, sid)[0]["items"][0]
    assert (result["picture_a"], result["picture_b"], result["label_a"], result["label_b"]) == (None, None, None, None)


def test_question_empty(w, db):
    p = w.pictures(2)
    refused(w.call("Admin", "POST", "/api/surveys", json=body(w, [p], question="   ")), "question_empty")
    assert survey_count(db) == 0


def test_question_too_long(w, db):
    p = w.pictures(2)
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, [p], question="x" * (limits.MAX_QUESTION + 1)))
    refused(r, "question_too_long")
    assert r.json()["detail"]["max"] == limits.MAX_QUESTION
    assert survey_count(db) == 0
    # At the limit is fine
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, [p], question="x" * limits.MAX_QUESTION))
    assert r.status_code == 201


def test_pairs_missing(w, db):
    refused(w.call("Admin", "POST", "/api/surveys", json=body(w, [])), "pairs_missing")
    assert survey_count(db) == 0


def test_too_many_pairs(w, db):
    p = w.pictures(limits.MAX_PAIRS + 2)
    pairs = [(p[0], p[i]) for i in range(1, limits.MAX_PAIRS + 2)]
    assert len(pairs) == 21
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, pairs))
    refused(r, "too_many_pairs")
    assert r.json()["detail"]["max"] == limits.MAX_PAIRS
    assert survey_count(db) == 0
    assert w.call("Admin", "POST", "/api/surveys", json=body(w, pairs[: limits.MAX_PAIRS])).status_code == 201


def test_pair_incomplete(w, db):
    p = w.pictures(1)
    refused(w.call("Admin", "POST", "/api/surveys", json=body(w, [(p[0], "")])), "pair_incomplete")
    assert survey_count(db) == 0


def test_pair_same_picture(w, db):
    p = w.pictures(1)
    refused(w.call("Admin", "POST", "/api/surveys", json=body(w, [(p[0], p[0])])), "pair_same_picture")
    assert survey_count(db) == 0


def test_pairs_duplicate(w, db):
    p = w.pictures(2)
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, [(p[0], p[1], "x", "y"), (p[1], p[0], "y", "x")]))
    refused(r, "pairs_duplicate")
    assert survey_count(db) == 0


def test_label_too_long(w, db):
    p = w.pictures(2)
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, [(p[0], p[1], "x" * (limits.MAX_LABEL + 1), "")]))
    refused(r, "label_too_long")
    assert survey_count(db) == 0
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, [(p[0], p[1], "", "x" * limits.MAX_LABEL)]))
    assert r.status_code == 201


@pytest.mark.parametrize("whose", ["someone_else", "random", "malformed"])
def test_unknown_picture(w, db, whose):
    mine = w.picture()
    other = {
        "someone_else": w.picture("Lena", color=(1, 2, 3)),
        "random": "0b6e7f6c-3c1e-4a0e-9a59-5d2b8f0c1a2b",
        "malformed": "not-an-id",
    }[whose]
    refused(w.call("Admin", "POST", "/api/surveys", json=body(w, [(mine, other)])), "unknown_picture")
    assert survey_count(db) == 0
    assert db.query(models.RoundItem).count() == 0


def test_same_labels_on_different_pairs_are_fine(w):
    p = w.pictures(4)
    r = w.call("Admin", "POST", "/api/surveys", json=body(w, [(p[0], p[1], "A", "B"), (p[2], p[3], "A", "B")]))
    assert r.status_code == 201, r.text
    assert [i["text"] for i in items(w, r.json()["id"])] == ["A / B", "A / B"]


# Answering


def test_answers_a_and_b(w):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1]), (p[2], p[3])])
    r = answer(w, "Lena", sid, ["a", "b"])
    assert r.status_code == 200, r.text
    assert sorted(r.json()["my_answers"].values()) == ["a", "b"]


def test_yes_no_answers_refused_on_picture_survey(w):
    p = w.pictures(2)
    sid = w.create_pictures([p])
    refused(answer(w, "Lena", sid, ["yes"]), "answer_wrong_kind", 422)
    assert w.view("Lena", sid).json()["my_answers"] is None


def test_picture_answers_refused_on_yes_no_survey(w):
    sid = w.create()
    for value in ("a", "b"):
        refused(w.answer("Lena", sid, value), "answer_wrong_kind", 422)
    assert w.view("Lena", sid).json()["my_answers"] is None
    assert w.answer("Lena", sid, "maybe").status_code == 200


def test_submit_needs_every_pair(w):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1]), (p[2], p[3])])
    refused(answer(w, "Lena", sid, ["a"]), "answers_incomplete", 409)


# Editing the open round


def labels_body(view_items, **changes):
    """Every pair's labels, with `changes` as {position: (label_a, label_b)}."""
    out = []
    for n, i in enumerate(view_items):
        la, lb = changes.get(f"p{n}", (i["label_a"], i["label_b"]))
        out.append({"item_id": i["item_id"], "label_a": la, "label_b": lb})
    return out


def test_label_change_while_open_asks_again(w, now):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge"), (p[2], p[3], "Pizza", "Pasta")])
    assert answer(w, "Lena", sid, ["a", "b"]).status_code == 200
    now(datetime(2026, 10, 30, 12, 5))
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round",
               json={"labels": labels_body(items(w, sid), p0=("Meer", "Berge"))})
    assert r.status_code == 200, r.text
    first, second = r.json()["round"]["items"]
    assert (first["label_a"], first["text"], first["previous_text"]) == ("Meer", "Meer / Berge", "Strand / Berge")
    assert first["changed_at"] is not None
    assert second["changed_at"] is None and second["previous_text"] is None
    assert r.json()["participants"][0]["needs_check"] is True
    assert w.view("Lena", sid).json()["round"]["items"][0]["changed_since_my_submit"] is True
    assert w.home("Lena")["to_answer"][0]["status"] == "check"


def test_unchanged_labels_do_not_ask_again(w, now):
    p = w.pictures(2)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge")])
    answer(w, "Lena", sid, ["a"])
    now(datetime(2026, 10, 30, 12, 5))
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"labels": labels_body(items(w, sid))})
    assert r.status_code == 200
    assert r.json()["round"]["items"][0]["changed_at"] is None
    assert r.json()["participants"][0]["needs_check"] is False


def test_question_change_does_not_ask_again(w, now):
    p = w.pictures(2)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge")])
    answer(w, "Lena", sid, ["a"])
    now(datetime(2026, 10, 30, 12, 5))
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"question": " Was lieber? "})
    assert r.status_code == 200, r.text
    assert r.json()["question"] == "Was lieber?"
    assert r.json()["round"]["items"][0]["changed_at"] is None
    assert r.json()["participants"][0]["needs_check"] is False
    refused(w.call("Admin", "PATCH", f"/api/surveys/{sid}/round", json={"question": ""}), "question_empty")


def test_pictures_cannot_change_while_open(w):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1]), (p[2], p[3])])
    current = labels_body(items(w, sid))
    url = f"/api/surveys/{sid}/round"
    # A pair that isn't the round's (added) or one given twice: the pairs are fixed while the round is open
    extra = current + [{"item_id": 99999, "label_a": "", "label_b": ""}]
    refused(w.call("Admin", "PATCH", url, json={"labels": extra}), "pictures_fixed_while_open", 409)
    refused(w.call("Admin", "PATCH", url, json={"labels": [current[0], current[0]]}), "pictures_fixed_while_open", 409)
    # The yes/no way of changing entries doesn't touch pairs either
    first = current[0]["item_id"]
    r = w.call("Admin", "PATCH", url, json={"items": [{"item_id": first, "text": "x"}]})
    refused(r, "pictures_fixed_while_open", 409)
    assert [i["picture_a"] for i in items(w, sid)] == [p[0], p[2]]


def test_one_label_changes_while_open_without_the_other_pairs(w, now):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge"), (p[2], p[3], "Pizza", "Pasta")])
    assert answer(w, "Lena", sid, ["a", "b"]).status_code == 200
    now(datetime(2026, 10, 30, 12, 5))
    second_id = items(w, sid)[1]["item_id"]
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round",
               json={"labels": [{"item_id": second_id, "label_a": "Pizza", "label_b": "Risotto"}]})
    assert r.status_code == 200, r.text
    first, second = r.json()["round"]["items"]
    assert (first["text"], first["changed_at"], first["previous_text"]) == ("Strand / Berge", None, None)
    assert (second["text"], second["previous_text"]) == ("Pizza / Risotto", "Pizza / Pasta")
    assert second["changed_at"] is not None
    assert [i["picture_a"] for i in r.json()["round"]["items"]] == [p[0], p[2]]


def test_label_too_long_while_open(w):
    p = w.pictures(2)
    sid = w.create_pictures([p])
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round",
               json={"labels": labels_body(items(w, sid), p0=("x" * (limits.MAX_LABEL + 1), ""))})
    refused(r, "label_too_long")


# Send again: a pair's identity


def test_send_again_keeps_item_when_pictures_unchanged_and_labels_change(w):
    p = w.pictures(2)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge")])
    answer(w, "Lena", sid, ["a"])
    close(w, sid)
    item = items(w, sid)[0]["item_id"]
    r = again(w, sid, [(item, p[0], p[1], "Meer", "Alpen")], question="Neu?")
    assert r.status_code == 200, r.text
    new = r.json()["round"]["items"][0]
    assert (new["item_id"], new["text"], new["changed_at"]) == (item, "Meer / Alpen", None)
    assert r.json()["question"] == "Neu?"
    rounds = results(w, sid)
    assert rounds[0]["items"][0]["label_a"] == "Strand" and rounds[1]["items"][0]["label_a"] == "Meer"
    assert [i["item_id"] for i in rounds[0]["items"]] == [i["item_id"] for i in rounds[1]["items"]] == [item]


def test_send_again_new_item_when_a_picture_changes(w):
    p = w.pictures(3)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge")])
    answer(w, "Lena", sid, ["a"])
    close(w, sid)
    old = items(w, sid)[0]["item_id"]
    r = again(w, sid, [(old, p[0], p[2], "Strand", "See")])
    assert r.status_code == 200, r.text
    new = r.json()["round"]["items"][0]["item_id"]
    assert new != old
    rounds = results(w, sid)
    assert [i["item_id"] for i in rounds[0]["items"]] == [old]
    assert [i["item_id"] for i in rounds[1]["items"]] == [new]
    assert (rounds[1]["items"][0]["picture_a"], rounds[1]["items"][0]["picture_b"]) == (p[0], p[2])
    assert [a["value"] for a in rounds[0]["answers"]] == ["a"]


def test_send_again_swapping_a_and_b_makes_a_new_item(w):
    p = w.pictures(2)
    sid = w.create_pictures([(p[0], p[1], "Strand", "Berge")])
    answer(w, "Lena", sid, ["a"])
    close(w, sid)
    old = items(w, sid)[0]["item_id"]
    r = again(w, sid, [(old, p[1], p[0], "Berge", "Strand")])
    assert r.status_code == 200, r.text
    assert r.json()["round"]["items"][0]["item_id"] != old
    # Round 1's answer stays as given, not flipped
    assert [a["value"] for a in results(w, sid)[0]["answers"]] == ["a"]


def test_send_again_identity_follows_the_last_round_with_the_pair(w):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1]), (p[2], p[3])])
    close(w, sid)
    first, second = (i["item_id"] for i in items(w, sid))
    # Round 2 leaves the second pair out; round 3 brings it back unchanged
    assert again(w, sid, [(first, p[0], p[1], "", "")]).status_code == 200
    close(w, sid)
    r = again(w, sid, [(first, p[0], p[1], "", ""), (second, p[2], p[3], "", "")])
    assert r.status_code == 200, r.text
    assert [i["item_id"] for i in r.json()["round"]["items"]] == [first, second]


def test_send_again_checks_pairs_like_create(w, db):
    p = w.pictures(2)
    sid = w.create_pictures([p])
    close(w, sid)
    item = items(w, sid)[0]["item_id"]
    stranger = w.picture("Lena", color=(5, 5, 5))
    refused(again(w, sid, [(item, p[0], stranger, "", "")]), "unknown_picture")
    refused(again(w, sid, [(item, p[0], p[1], "", "")], question=" "), "question_empty")
    refused(again(w, sid, []), "pairs_missing")
    refused(again(w, sid, [(12345, p[0], p[1], "", "")]), "unknown_item")
    db.expire_all()
    assert db.query(models.Round).count() == 1


# Deleting


def test_delete_keeps_pictures_by_default(w, db):
    p = w.pictures(2)
    sid = w.create_pictures([p])
    assert w.call("Admin", "DELETE", f"/api/surveys/{sid}").status_code == 204
    db.expire_all()
    assert db.query(models.Picture).count() == 2 and survey_count(db) == 0


def test_delete_with_pictures_removes_only_unshared(w, db):
    p = w.pictures(3)
    sid = w.create_pictures([(p[0], p[1]), (p[0], p[2])])
    # The other survey uses p[2] in its closed first round only
    other = w.create_pictures([(p[2], p[1])], title="Andere")
    close(w, other)
    other_item = items(w, other)[0]["item_id"]
    q = w.pictures(5)[3:]
    assert again(w, other, [(None, q[0], q[1], "", "")]).status_code == 200
    # The other survey also shares p[1]
    assert w.view("Admin", sid).json()["only_here_pictures"] == 1
    r = w.call("Admin", "DELETE", f"/api/surveys/{sid}", params={"pictures": "delete"})
    assert r.status_code == 204, r.text
    db.expire_all()
    left = {pic.id for pic in db.query(models.Picture)}
    assert p[0] not in left and {p[1], p[2], q[0], q[1]} <= left
    first = results(w, other)[0]["items"][0]
    assert (first["item_id"], first["picture_a"], first["picture_b"]) == (other_item, p[2], p[1])
    assert w.call("Admin", "GET", f"/api/pictures/{p[2]}").status_code == 200


def test_delete_with_other_pictures_value_is_refused(w, db):
    p = w.pictures(2)
    sid = w.create_pictures([p])
    assert w.call("Admin", "DELETE", f"/api/surveys/{sid}", params={"pictures": "keep"}).status_code == 422
    assert survey_count(db) == 1


def test_delete_yes_no_survey_with_pictures_flag(w, db):
    sid = w.create()
    assert w.call("Admin", "DELETE", f"/api/surveys/{sid}", params={"pictures": "delete"}).status_code == 204
    assert survey_count(db) == 0


def test_only_here_pictures_count(w):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1]), (p[2], p[3])])
    assert w.view("Admin", sid).json()["only_here_pictures"] == 4
    w.create_pictures([(p[3], p[0])], title="Andere")
    assert w.view("Admin", sid).json()["only_here_pictures"] == 2
    assert w.view("Lena", sid).json()["only_here_pictures"] is None
    # Pictures of earlier rounds count too
    close(w, sid)
    item = items(w, sid)[0]["item_id"]
    assert again(w, sid, [(item, p[0], p[1], "", "")]).status_code == 200
    assert w.view("Admin", sid).json()["only_here_pictures"] == 2


# Fields of the other kind


def test_create_refuses_the_other_kinds_fields(w, db):
    p = w.pictures(2)
    with_items = body(w, [p]) | {"items": ["Strand"]}
    refused(w.call("Admin", "POST", "/api/surveys", json=with_items), "fields_wrong_kind")
    yes_no = {"title": "Ausflug", "items": ["Zoo"], "participants": [w.id["Lena"]]}
    refused(w.call("Admin", "POST", "/api/surveys", json=yes_no | {"question": "?"}), "fields_wrong_kind")
    refused(w.call("Admin", "POST", "/api/surveys", json=yes_no | {"pairs": [pair_body(p)]}), "fields_wrong_kind")
    assert survey_count(db) == 0


def test_send_again_refuses_the_other_kinds_fields(w):
    p = w.pictures(2)
    sid = w.create_pictures([p])
    close(w, sid)
    item = items(w, sid)[0]["item_id"]
    r = w.call("Admin", "POST", f"/api/surveys/{sid}/rounds", json={
        "title": "Ferien", "question": "?", "items": [{"item_id": None, "text": "Zoo"}],
        "pairs": [{"item_id": item, "picture_a": p[0], "picture_b": p[1], "label_a": "", "label_b": ""}],
        "participants": [w.id["Lena"]],
    })
    refused(r, "fields_wrong_kind")
    yes = w.create()
    close(w, yes)
    entries = [{"item_id": i["item_id"], "text": i["text"]} for i in items(w, yes)]
    r = w.call("Admin", "POST", f"/api/surveys/{yes}/rounds",
               json={"title": "Ausflug", "items": entries, "question": "?", "participants": [w.id["Lena"]]})
    refused(r, "fields_wrong_kind")


def test_editing_a_yes_no_round_refuses_picture_fields(w):
    sid = w.create()
    first = items(w, sid)[0]["item_id"]
    url = f"/api/surveys/{sid}/round"
    refused(w.call("Admin", "PATCH", url, json={"question": "?"}), "fields_wrong_kind")
    labels = [{"item_id": first, "label_a": "a", "label_b": "b"}]
    refused(w.call("Admin", "PATCH", url, json={"labels": labels}), "fields_wrong_kind")


def test_label_change_with_the_same_summary_still_asks_again(w, now):
    # ("a / b", "c") and ("a", "b / c") read the same as one line: the labels changed all the same
    p = w.pictures(2)
    sid = w.create_pictures([(p[0], p[1], "a / b", "c")])
    assert answer(w, "Lena", sid, ["a"]).status_code == 200
    now(datetime(2026, 10, 30, 12, 5))
    r = w.call("Admin", "PATCH", f"/api/surveys/{sid}/round",
               json={"labels": labels_body(items(w, sid), p0=("a", "b / c"))})
    assert r.status_code == 200, r.text
    first = r.json()["round"]["items"][0]
    assert (first["label_a"], first["label_b"]) == ("a", "b / c")
    assert first["changed_at"] is not None
    assert r.json()["participants"][0]["needs_check"] is True


# Deleting and seeing, more cases


def test_delete_with_pictures_keeps_one_another_open_round_shows(w, db):
    p = w.pictures(3)
    sid = w.create_pictures([(p[0], p[1])])
    other = w.create_pictures([(p[1], p[2])], title="Andere", participants=("Tim",))
    r = w.call("Admin", "DELETE", f"/api/surveys/{sid}", params={"pictures": "delete"})
    assert r.status_code == 204, r.text
    db.expire_all()
    left = {pic.id for pic in db.query(models.Picture)}
    assert p[0] not in left and {p[1], p[2]} <= left
    assert w.call("Tim", "GET", f"/api/pictures/{p[1]}").status_code == 200
    assert [i["picture_a"] for i in items(w, other, "Tim")] == [p[1]]


def test_a_picture_only_in_an_earlier_round_is_gone_for_a_participant_of_both(w):
    p = w.pictures(4)
    sid = w.create_pictures([(p[0], p[1])])
    assert w.call("Lena", "GET", f"/api/pictures/{p[0]}").status_code == 200
    close(w, sid)
    assert again(w, sid, [(None, p[2], p[3], "", "")]).status_code == 200
    assert w.call("Lena", "GET", f"/api/pictures/{p[0]}").status_code == 404
    assert w.call("Lena", "GET", f"/api/pictures/{p[2]}").status_code == 200
    assert w.call("Admin", "GET", f"/api/pictures/{p[0]}").status_code == 200
