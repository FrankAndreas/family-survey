"""The import format has one source: limits.py and the SurveyImport model. These tests keep everything else in step."""

import re
from pathlib import Path

import pytest
from helpers import login

from app import limits, schemas, surveys
from app.errors import Refused

APP = Path(__file__).resolve().parents[1] / "backend" / "app"


def test_schema_needs_login(client):
    assert client.get("/api/survey-schema").status_code == 401


def test_schema_has_id_and_limits(client):
    answer = client.get("/api/survey-schema", headers=login(client))
    assert answer.status_code == 200
    schema = answer.json()
    assert schema["$id"] == "family-survey/survey-import/v1"
    assert schema["$schema"] == "https://json-schema.org/draft/2020-12/schema"
    props = schema["properties"]
    assert props["title"]["maxLength"] == limits.MAX_TITLE
    assert props["title"]["minLength"] == 1
    assert props["items"]["maxItems"] == limits.MAX_ITEMS
    assert props["items"]["minItems"] == limits.MIN_ITEMS
    assert props["items"]["items"]["maxLength"] == limits.MAX_ITEM
    assert props["items"]["items"]["minLength"] == 1
    assert props["participants"]["items"]["type"] == "string"
    assert set(schema["required"]) == {"title", "items"}
    assert schema["additionalProperties"] is False


def test_schema_is_cached_an_hour(client):
    answer = client.get("/api/survey-schema", headers=login(client))
    assert answer.headers["Cache-Control"] == "private, max-age=3600"


def test_import_covers_every_create_field():
    # A new survey field must be importable too: fails here until SurveyImport has it
    assert set(schemas.SurveyIn.model_fields) - {"participants"} <= set(schemas.SurveyImport.model_fields)
    assert "participants" in schemas.SurveyImport.model_fields


@pytest.mark.parametrize(
    "title, items, code",
    [
        ("x" * (limits.MAX_TITLE + 1), ["a"], "title_too_long"),
        ("t", ["x" * (limits.MAX_ITEM + 1)], "item_too_long"),
        ("t", [f"i{n}" for n in range(limits.MAX_ITEMS + 1)], "too_many_items"),
    ],
)
def test_rules_refuse_one_past_each_limit(title, items, code):
    with pytest.raises(Refused) as e:
        surveys._clean(title, items)
    assert e.value.code == code


def test_rules_accept_each_limit():
    surveys._clean("x" * limits.MAX_TITLE, ["x" * limits.MAX_ITEM])
    surveys._clean("t", [f"i{n}" for n in range(limits.MAX_ITEMS)])


def test_no_other_copies_of_the_limits():
    pattern = re.compile(r"\b(120|200|30)\b")
    found = [
        f"{path.name}:{n}: {line.strip()}"
        for path in APP.glob("*.py")
        if path.name != "limits.py"
        for n, line in enumerate(path.read_text().splitlines(), 1)
        if pattern.search(line)
    ]
    assert found == []
