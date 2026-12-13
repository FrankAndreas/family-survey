"""Picture surveys: the picture collection, a survey's kind and question, pairs of pictures in round items, answers a/b

Revision ID: 0002
Revises: 0001
Create Date: 2026-12-13
"""

import sqlalchemy as sa
from alembic import op

revision = "0002"
down_revision = "0001"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "pictures",
        sa.Column("id", sa.String(36), primary_key=True),
        sa.Column("owner_id", sa.Integer, sa.ForeignKey("users.id", name="fk_pictures_owner_id_users"), nullable=False),
        sa.Column("label", sa.String(40), nullable=False, server_default=""),
        sa.Column("category", sa.String(30), nullable=False, server_default=""),
        sa.Column("created_at", sa.DateTime, nullable=False),
        sa.Column("sha256", sa.String(64), nullable=False),
        sa.Column("content", sa.LargeBinary, nullable=False),
        sa.Column("thumb", sa.LargeBinary, nullable=False),
        sa.Column("width", sa.Integer, nullable=False),
        sa.Column("height", sa.Integer, nullable=False),
        sa.UniqueConstraint("owner_id", "sha256", name="uq_pictures_owner_id"),
    )
    # Existing surveys are yes/no surveys
    with op.batch_alter_table("surveys") as batch:
        batch.add_column(
            sa.Column(
                "kind", sa.Enum("yes_no", "pictures", name="surveykind"), nullable=False, server_default="yes_no"
            )
        )
        batch.add_column(sa.Column("question", sa.String(120)))
    with op.batch_alter_table("round_items") as batch:
        batch.add_column(sa.Column("picture_a_id", sa.String(36)))
        batch.add_column(sa.Column("picture_b_id", sa.String(36)))
        batch.add_column(sa.Column("label_a", sa.String(40)))
        batch.add_column(sa.Column("label_b", sa.String(40)))
        batch.create_foreign_key(
            "fk_round_items_picture_a_id_pictures", "pictures", ["picture_a_id"], ["id"], ondelete="RESTRICT"
        )
        batch.create_foreign_key(
            "fk_round_items_picture_b_id_pictures", "pictures", ["picture_b_id"], ["id"], ondelete="RESTRICT"
        )
    with op.batch_alter_table("answers") as batch:
        batch.alter_column(
            "value",
            existing_type=sa.Enum("yes", "maybe", "no", name="answervalue"),
            type_=sa.Enum("yes", "maybe", "no", "a", "b", name="answervalue"),
            existing_nullable=False,
        )

