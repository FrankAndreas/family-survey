"""Drafts: a survey's round 1 may not be sent yet (opened_at NULL). Existing rounds keep their dates

Revision ID: 0004
Revises: 0003
Create Date: 2026-12-13
"""

import sqlalchemy as sa
from alembic import op

revision = "0004"
down_revision = "0003"
branch_labels = None
depends_on = None


def upgrade() -> None:
    with op.batch_alter_table("rounds") as batch:
        batch.alter_column("opened_at", existing_type=sa.DateTime(), nullable=True)


def downgrade() -> None:
    # Drafts have no date to give: they go
    op.execute("DELETE FROM surveys WHERE id IN (SELECT survey_id FROM rounds WHERE opened_at IS NULL)")
    with op.batch_alter_table("rounds") as batch:
        batch.alter_column("opened_at", existing_type=sa.DateTime(), nullable=False)
