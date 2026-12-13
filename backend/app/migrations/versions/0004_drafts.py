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
    # Drafts have no date to give: they go. Migrations run with link checking off (database_setup.run), so nothing
    # cascades: the children first
    drafts = "SELECT survey_id FROM rounds WHERE opened_at IS NULL"
    rounds = "SELECT id FROM rounds WHERE opened_at IS NULL"
    for table in ("answers", "submissions", "round_participants", "round_items"):
        op.execute(f"DELETE FROM {table} WHERE round_id IN ({rounds})")
    op.execute(f"DELETE FROM items WHERE survey_id IN ({drafts})")
    op.execute(f"DELETE FROM surveys WHERE id IN ({drafts})")
    op.execute("DELETE FROM rounds WHERE opened_at IS NULL")
    with op.batch_alter_table("rounds") as batch:
        batch.alter_column("opened_at", existing_type=sa.DateTime(), nullable=False)
