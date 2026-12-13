import pytest
from sqlalchemy.exc import IntegrityError

from app import models
from app.timeutil import utcnow


def _survey(db):
    author = models.User(hub_id=2, name="Lena", name_key="lena")
    db.add(author)
    db.flush()
    survey = models.Survey(author_id=author.id, title="Ausflug")
    db.add(survey)
    db.flush()
    return author, survey


def test_second_open_round_is_refused_by_the_database(db):
    _, survey = _survey(db)
    db.add(models.Round(survey_id=survey.id, number=1, opened_at=utcnow()))
    db.flush()
    db.add(models.Round(survey_id=survey.id, number=2, opened_at=utcnow()))
    with pytest.raises(IntegrityError):
        db.flush()


def test_a_closed_round_does_not_block_a_new_one(db):
    _, survey = _survey(db)
    db.add(models.Round(survey_id=survey.id, number=1, opened_at=utcnow(), closed_at=utcnow()))
    db.add(models.Round(survey_id=survey.id, number=2, opened_at=utcnow()))
    db.flush()


def test_deleting_a_survey_deletes_everything(db):
    author, survey = _survey(db)
    item = models.Item(survey_id=survey.id)
    rnd = models.Round(survey_id=survey.id, number=1, opened_at=utcnow())
    db.add_all([item, rnd])
    db.flush()
    db.add_all(
        [
            models.RoundItem(round_id=rnd.id, item_id=item.id, position=1, text="Zoo"),
            models.RoundParticipant(round_id=rnd.id, user_id=author.id),
            models.Submission(round_id=rnd.id, user_id=author.id, submitted_at=utcnow()),
            models.Answer(round_id=rnd.id, item_id=item.id, user_id=author.id, value=models.AnswerValue.MAYBE),
        ]
    )
    db.commit()

    db.delete(db.get(models.Survey, survey.id))
    db.commit()

    for table in (models.Item, models.Round, models.RoundItem, models.RoundParticipant, models.Submission, models.Answer, models.Survey):
        assert db.query(table).count() == 0, table.__tablename__
    assert db.query(models.User).count() == 1
