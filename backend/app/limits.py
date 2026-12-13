"""The survey limits, in one place: the rules (surveys.py), the columns (models.py) and the import schema
(schemas.SurveyImport, served at /api/survey-schema) all take them from here, and the page reads them from that
schema. Change a limit here and everything follows; the migrations keep the lengths they were written with."""

MAX_TITLE = 120
MAX_ITEM = 200
MAX_ITEMS = 30
MIN_ITEMS = 1
