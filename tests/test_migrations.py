from alembic import command
from sqlalchemy import create_engine, inspect

from app import database_setup, models


def _migrated(tmp_path):
    engine = create_engine(f"sqlite:///{tmp_path}/m.db")
    database_setup.setup(engine)
    return engine


def test_fresh_database_upgrades_to_head(tmp_path):
    engine = _migrated(tmp_path)
    assert {"users", "alembic_version"} <= set(inspect(engine).get_table_names())
    assert database_setup.HEAD == "0005"
    with engine.connect() as conn:
        assert conn.exec_driver_sql("SELECT version_num FROM alembic_version").scalar() == database_setup.HEAD


def test_setup_is_idempotent(tmp_path):
    engine = _migrated(tmp_path)
    database_setup.setup(engine)  # a second start must not fail


def test_migration_matches_models(tmp_path):
    """The migrations create exactly the columns the models declare (catches a forgotten migration)."""
    inspector = inspect(_migrated(tmp_path))
    for table in models.Base.metadata.sorted_tables:
        assert {c["name"] for c in inspector.get_columns(table.name)} == set(table.columns.keys()), table.name


def test_constraints_are_named(tmp_path):
    """Named constraints, so later batch migrations on SQLite can drop or change them."""
    inspector = inspect(_migrated(tmp_path))
    for table in models.Base.metadata.sorted_tables:
        for unique in inspector.get_unique_constraints(table.name):
            assert unique["name"], table.name


def test_one_open_round_index_is_partial(tmp_path):
    with _migrated(tmp_path).connect() as conn:
        sql = conn.exec_driver_sql("SELECT sql FROM sqlite_master WHERE name = 'ix_one_open_round'").scalar()
    assert "closed_at IS NULL" in sql


def test_0002_keeps_existing_surveys_as_yes_no(tmp_path):
    engine = create_engine(f"sqlite:///{tmp_path}/m.db")
    database_setup.run(engine, command.upgrade, "0001")
    with engine.begin() as conn:
        run = conn.exec_driver_sql
        run("INSERT INTO users (id, hub_id, name, name_key, role, is_active, created_at) "
            "VALUES (1, 1, 'Admin', 'admin', 'PARENT', 1, '2026-10-30 12:00:00')")
        run("INSERT INTO surveys (id, author_id, title, created_at) "
            "VALUES ('6f1c2d4e-8a9b-4c3d-9e8f-1a2b3c4d5e6f', 1, 'Ausflug', '2026-10-30 12:00:00')")
        run("INSERT INTO items (id, survey_id) VALUES (1, '6f1c2d4e-8a9b-4c3d-9e8f-1a2b3c4d5e6f')")
        run("INSERT INTO rounds (id, survey_id, number, opened_at) "
            "VALUES (1, '6f1c2d4e-8a9b-4c3d-9e8f-1a2b3c4d5e6f', 1, '2026-10-30 12:00:00')")
        run("INSERT INTO round_items (round_id, item_id, position, text) VALUES (1, 1, 1, 'Zoo')")
        run("INSERT INTO answers (round_id, item_id, user_id, value) VALUES (1, 1, 1, 'maybe')")

    database_setup.setup(engine)

    with engine.connect() as conn:
        run = conn.exec_driver_sql
        assert run("SELECT kind, question FROM surveys").all() == [("yes_no", None)]
        assert run("SELECT round_id, item_id, user_id, value FROM answers").all() == [(1, 1, 1, "maybe")]
        assert run("SELECT text, picture_a_id, picture_b_id, label_a, label_b FROM round_items").all() == [
            ("Zoo", None, None, None, None)
        ]
        assert run("PRAGMA foreign_key_check").all() == []


def test_0004_keeps_rounds_as_they_were(tmp_path):
    engine = create_engine(f"sqlite:///{tmp_path}/m.db")
    database_setup.run(engine, command.upgrade, "0003")
    with engine.begin() as conn:
        run = conn.exec_driver_sql
        run("INSERT INTO users (id, hub_id, name, name_key, role, is_active, created_at) "
            "VALUES (1, 1, 'Admin', 'admin', 'PARENT', 1, '2026-10-30 12:00:00')")
        for sid, closed in (("a" * 8 + "-0000-4000-8000-" + "0" * 12, None), ("b" * 8 + "-0000-4000-8000-" + "0" * 12,
                                                                                "2026-11-02 08:00:00")):
            run("INSERT INTO surveys (id, author_id, title, kind, created_at) "
                f"VALUES ('{sid}', 1, 'Ausflug', 'yes_no', '2026-10-30 12:00:00')")
            run("INSERT INTO rounds (survey_id, number, opened_at, closed_at) VALUES (?, 1, '2026-11-01 09:00:00', ?)",
                (sid, closed))

    database_setup.setup(engine)

    with engine.connect() as conn:
        rows = conn.exec_driver_sql("SELECT opened_at, closed_at FROM rounds ORDER BY survey_id").all()
    assert rows == [("2026-11-01 09:00:00", None), ("2026-11-01 09:00:00", "2026-11-02 08:00:00")]
    assert {c["name"]: c["nullable"] for c in inspect(engine).get_columns("rounds")}["opened_at"] is True


def test_0004_downgrade_removes_drafts_completely(tmp_path):
    engine = _migrated(tmp_path)
    sent, draft = "a" * 8 + "-0000-4000-8000-" + "0" * 12, "d" * 8 + "-0000-4000-8000-" + "0" * 12
    with engine.begin() as conn:
        run = conn.exec_driver_sql
        run("INSERT INTO users (id, hub_id, name, name_key, role, is_active, created_at) "
            "VALUES (1, 1, 'Admin', 'admin', 'PARENT', 1, '2026-10-30 12:00:00')")
        for sid, opened in ((sent, "2026-11-01 09:00:00"), (draft, None)):
            run("INSERT INTO surveys (id, author_id, title, kind, created_at) "
                f"VALUES ('{sid}', 1, 'Ausflug', 'yes_no', '2026-10-30 12:00:00')")
            run("INSERT INTO rounds (survey_id, number, opened_at) VALUES (?, 1, ?)", (sid, opened))
            item = run("INSERT INTO items (survey_id) VALUES (?)", (sid,)).lastrowid
            rnd = run("SELECT id FROM rounds WHERE survey_id = ?", (sid,)).scalar()
            run("INSERT INTO round_items (round_id, item_id, position, text) VALUES (?, ?, 0, 'Zoo')", (rnd, item))

    database_setup.run(engine, command.downgrade, "0003")

    with engine.connect() as conn:
        run = conn.exec_driver_sql
        assert run("SELECT id FROM surveys").scalars().all() == [sent]
        for table in ("rounds", "items"):
            assert run(f"SELECT survey_id FROM {table}").scalars().all() == [sent], table
        assert run("SELECT count(*) FROM round_items").scalar() == 1
        assert run("PRAGMA foreign_key_check").all() == []


def test_0005_adds_and_removes_round_sections(tmp_path):
    engine = create_engine(f"sqlite:///{tmp_path}/m.db")
    database_setup.setup(engine)
    columns = {c["name"] for c in inspect(engine).get_columns("round_sections")}
    assert columns == {"round_id", "position", "title", "start"}
    database_setup.run(engine, command.downgrade, "0004")
    assert "round_sections" not in inspect(create_engine(f"sqlite:///{tmp_path}/m.db")).get_table_names()
