"""Indexes on the pictures a pair uses: looking a picture up (who may see it, how many surveys use it) no longer reads
every round item

Revision ID: 0003
Revises: 0002
Create Date: 2026-12-13
"""

from alembic import op

revision = "0003"
down_revision = "0002"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_index("ix_round_items_picture_a_id", "round_items", ["picture_a_id"])
    op.create_index("ix_round_items_picture_b_id", "round_items", ["picture_b_id"])


def downgrade() -> None:
    op.drop_index("ix_round_items_picture_b_id", table_name="round_items")
    op.drop_index("ix_round_items_picture_a_id", table_name="round_items")
