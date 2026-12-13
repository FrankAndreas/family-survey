from typing import Literal

from pydantic import BaseModel

from .models import UserRole

Language = Literal["de", "en"]


class MeOut(BaseModel):
    id: int
    name: str
    role: UserRole
    # The language the person sees: their own choice in the hub, or the default language
    language: Language
    # The person's look from the family hub (family-hub-theme); the page shows the default for one it doesn't know
    theme: str
    # The person's colour from the hub (#rrggbb), None: none chosen
    color: str | None
    # Through the Cloudflare tunnel (spec); the page can hide things for it
    outside: bool


class PersonOut(BaseModel):
    """What a person picker needs of a person."""

    id: int
    name: str
    role: UserRole


class ConfigOut(BaseModel):
    hub_public_url: str
    logout_url: str
    default_language: Language
