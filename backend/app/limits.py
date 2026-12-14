"""The survey limits, in one place: the rules (surveys.py, pictures.py), the columns (models.py) and the import schema
(schemas.SurveyImport, served at /api/survey-schema) all take them from here, and the page reads them from that
schema (the picture limits from /api/config). Change a limit here and everything follows; the migrations keep the
lengths they were written with."""

MAX_TITLE = 120
MAX_ITEM = 200
MAX_ITEMS = 30
MIN_ITEMS = 1
# Headings between the entries (or pairs) of a round
MAX_SECTIONS = 10
MAX_SECTION_TITLE = 60

# Picture surveys
MAX_QUESTION = 120
MAX_LABEL = 40
MAX_CATEGORY = 30
MAX_PAIRS = 20
# An upload (or a fetched link) before processing
MAX_UPLOAD_BYTES = 15 * 1024 * 1024
# The long side of a stored picture and of its thumbnail, in pixels
PICTURE_EDGE = 1600
THUMB_EDGE = 400
