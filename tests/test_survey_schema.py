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
    # Entries may all sit in sections, so plain items may be empty; one entry in all is checked on import
    assert props["items"].get("minItems", 0) == 0
    assert props["items"]["items"]["maxLength"] == limits.MAX_ITEM
    assert props["items"]["items"]["minLength"] == 1
    assert props["participants"]["items"]["type"] == "string"
    assert schema["x-min-entries"] == limits.MIN_ITEMS
    assert set(schema["required"]) == {"title"}
    section = schema["$defs"][props["sections"]["items"]["$ref"].split("/")[-1]]
    assert props["sections"]["maxItems"] == limits.MAX_SECTIONS
    assert section["properties"]["title"]["maxLength"] == limits.MAX_SECTION_TITLE
    assert section["properties"]["title"]["minLength"] == 1
    assert section["properties"]["items"]["items"]["maxLength"] == limits.MAX_ITEM
    assert section["properties"]["items"]["minItems"] == 1
    assert section["additionalProperties"] is False
    assert schema["additionalProperties"] is False


def test_schema_is_cached_an_hour(client):
    answer = client.get("/api/survey-schema", headers=login(client))
    assert answer.headers["Cache-Control"] == "private, max-age=3600"


# Picture surveys can't be imported (an AI can't hand over pictures): their fields stay out of the import
PICTURE_FIELDS = {"kind", "question", "pairs"}


def test_import_covers_every_create_field():
    # A new survey field must be importable too: fails here until SurveyImport has it
    fields = set(schemas.SurveyIn.model_fields) - {"participants"} - PICTURE_FIELDS
    assert fields <= set(schemas.SurveyImport.model_fields)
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


# Where a limit would be copied: a column length, a pydantic length, a comparison. Not any 200 or 30 (a status code, a
# number of days). Migrations are history and keep the numbers they were written with. MAX_PAIRS (20) only in a
# pydantic length or a comparison: String(20) is the theme column, not a copy
LIMIT_COPY = re.compile(r"(String\(|_length\s*=\s*|[<>]=?\s*)(120|200|30|40|60|1600|400)\b|(_length\s*=\s*|[<>]=?\s*)20\b")


def test_the_limit_scan_finds_copies_and_nothing_else():
    copies = ['String(120)', 'max_length=200', 'if len(items) > 30:', 'n >= 30', 'String(40)', 'edge > 1600']
    copies += ['String(60)', 'w <= 400', 'if len(pairs) > 20:', 'max_length=20']
    for copy in copies:
        assert LIMIT_COPY.search(copy), copy
    for other in ['status_code=200', 'timedelta(days=30)', 'return 120', 'String(1200)', 'status = 400', 'String(20)',
                  'max_length=2048', 'n > 200_000']:
        assert not LIMIT_COPY.search(other), other


def test_no_other_copies_of_the_limits():
    found = [
        f"{path.relative_to(APP)}:{n}: {line.strip()}"
        for path in APP.rglob("*.py")
        if path.name != "limits.py" and "migrations" not in path.parts
        for n, line in enumerate(path.read_text().splitlines(), 1)
        if LIMIT_COPY.search(line)
    ]
    assert found == []
