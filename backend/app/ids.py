"""Ids as the app hands them out (UUID4, lower case, with dashes). Its own module, as both the survey and the picture
rules use it."""

import uuid

from .errors import NotFound


def parse_id(raw: str) -> str:
    """A survey's or picture's id as the database holds it; anything else is not found."""
    try:
        # uuid.UUID also takes braces, urn: prefixes and missing dashes: only the spelling we hand out is an id
        parsed = uuid.UUID(raw, version=4)
    except ValueError:
        raise NotFound("not_found") from None
    if str(parsed) != raw.lower():
        raise NotFound("not_found")
    # The database holds the lower-case form
    return str(parsed)
