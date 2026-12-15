import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useBlocker, useNavigate, useParams } from 'react-router-dom';
import type { HomeNotice } from './Home';
import { errorMessage, errorStatus } from '../api';
import AnswerButtons from '../components/AnswerButtons';
import PairChoice from '../components/PairChoice';
import { groups } from '../sections';
import { errorCode, getSurvey, submitAnswers, type AnswerValue, type SurveyView } from '../surveys';
import { BUTTON, CARD, ERROR, PAGE } from '../ui';

type Answers = Record<number, AnswerValue>;
// Why there is nothing to answer: closed meanwhile (409 round_closed), or gone / not for this person (404)
type Blocked = 'closed' | 'gone';

function blockedBy(e: unknown): Blocked | null {
    if (errorStatus(e) === 404) return 'gone';
    return errorCode(e) === 'round_closed' ? 'closed' : null;
}

const savedAnswers = (view: SurveyView): Answers =>
    Object.fromEntries(Object.entries(view.my_answers ?? {}).map(([id, value]) => [Number(id), value]));

export default function Answer() {
    const { t } = useTranslation();
    const navigate = useNavigate();
    // Sent: the way home is not "leaving with unsent answers"
    const sent = useRef(false);
    const { id = '' } = useParams();
    const [view, setView] = useState<SurveyView | null>(null);
    const [answers, setAnswers] = useState<Answers>({});
    const [blocked, setBlocked] = useState<Blocked | null>(null);
    // Why it didn't load, and why a submit failed: the first replaces the page, the second shows above the button
    const [loadError, setLoadError] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [sending, setSending] = useState(false);
    const [closedNow, setClosedNow] = useState(false);
    // Reworded or sent again while the page was open: shown above the entries
    const [changedNotice, setChangedNotice] = useState(false);

    useEffect(() => {
        let current = true;
        getSurvey(id)
            .then((found) => {
                if (!current) return;
                setView(found);
                setAnswers(savedAnswers(found));
            })
            .catch((e: unknown) => {
                if (!current) return;
                const why = blockedBy(e);
                if (why) setBlocked(why);
                else setLoadError(errorMessage(e));
            });
        return () => {
            current = false;
        };
    }, [id]);

    // Unsent changes: what is on screen differs from what the server has
    const saved = view ? savedAnswers(view) : {};
    const dirty = Object.entries(answers).some(([item, value]) => saved[Number(item)] !== value);

    // In-app leaving (links, back button) asks via the router; closing the tab or reloading via the browser
    // Once it turned out to be closed nothing can be sent, so there is nothing to protect
    const blocker = useBlocker(({ currentLocation, nextLocation }) => !sent.current && dirty && !closedNow && currentLocation.pathname !== nextLocation.pathname);
    useEffect(() => {
        if (blocker.state !== 'blocked') return;
        if (window.confirm(t('answer.leave'))) blocker.proceed();
        else blocker.reset();
    }, [blocker, t]);
    useEffect(() => {
        if (!dirty || closedNow) return;
        const ask = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener('beforeunload', ask);
        return () => window.removeEventListener('beforeunload', ask);
    }, [dirty, closedNow]);

    if (blocked || view?.round.closed_at) {
        return (
            <div className={`${PAGE} space-y-4`}>
                <div className={`${CARD} space-y-2 text-center`}>
                    <h1 className="text-xl font-bold">{t(blocked === 'gone' ? 'answer.gone' : 'answer.closedTitle')}</h1>
                    {blocked !== 'gone' && <p className="text-muted">{t('answer.closed')}</p>}
                    <Link to="/" className={BUTTON}>
                        {t('answer.backHome')}
                    </Link>
                </div>
            </div>
        );
    }
    if (loadError) {
        return (
            <p role="alert" className={`${PAGE} ${ERROR}`}>
                {loadError}
            </p>
        );
    }
    if (!view) return <p className="text-muted">{t('common.loading')}</p>;
    // The author's own draft is finished in its form
    if (view.draft && view.is_author) return <Navigate to={`/s/${view.id}/draft`} replace />;
    // Someone who only asked the question has nothing to answer: their place is the results
    if (view.is_author && !view.is_participant) return <Navigate to={`/s/${view.id}/results`} replace />;

    const items = view.round.items;
    const complete = items.every((item) => answers[item.item_id]);
    const anyChanged = items.some((item) => item.changed_since_my_submit);

    // The survey changed under the page: show it as it is now, keep what the person chose for entries that still exist
    async function reload() {
        try {
            const fresh = await getSurvey(view!.id);
            const kept = Object.fromEntries(fresh.round.items.filter((i) => answers[i.item_id]).map((i) => [i.item_id, answers[i.item_id]]));
            setView(fresh);
            setAnswers(kept);
            setChangedNotice(true);
        } catch (e) {
            const why = blockedBy(e);
            if (why) setBlocked(why);
            else setError(errorMessage(e));
        }
    }

    async function send() {
        setSending(true);
        setError(null);
        try {
            const updated = await submitAnswers(view!.id, view!, answers);
            sent.current = true;
            await navigate('/', { state: { notice: 'sent', title: updated.title, author: updated.author.name } satisfies HomeNotice });
        } catch (e) {
            if (errorCode(e) === 'survey_changed') {
                await reload();
                return;
            }
            const why = blockedBy(e);
            if (why === 'gone') setBlocked('gone');
            // Closed meanwhile: the choices stay on screen (nothing is lost), but a new submit can't succeed
            else if (why === 'closed') {
                setError(t('answer.closedTitle'));
                setClosedNow(true);
            } else setError(errorMessage(e));
        } finally {
            setSending(false);
        }
    }

    return (
        <div className={`${PAGE} space-y-4`}>
            <div>
                <h1 className="text-2xl font-bold">{view.title}</h1>
                <p className="text-sm text-muted">{t('answer.from', { name: view.author.name })}</p>
            </div>
            {view.is_author && (
                <Link to={`/s/${view.id}/results`} className="inline-block text-accent underline">
                    {t('answer.results')}
                </Link>
            )}
            {changedNotice && (
                <p role="alert" className="rounded-lg border border-warning/30 bg-warning/15 p-3 text-sm">
                    {t('answer.surveyChanged')}
                </p>
            )}
            {view.my_submitted_at && !dirty && !anyChanged && !error && !changedNotice && (
                <p role="status" className="rounded-lg border border-success/30 bg-success/15 p-3 text-sm">
                    {t('answer.submitted', { name: view.author.name })}
                </p>
            )}
            {view.kind === 'pictures' && <p className="text-xl font-medium">{view.question}</p>}
            <ul className="space-y-3">
                {groups(view.round.sections, items.length).flatMap(({ section, from, to }) => [
                    ...(section
                        ? [
                              <li key={`section-${section.position}`} className="space-y-2 pt-3">
                                  <h2 className="text-xl font-semibold">{section.title}</h2>
                                  {view.kind === 'yes_no' && from < to && (
                                      <SetAll
                                          title={section.title}
                                          onPick={(value) =>
                                              setAnswers((now) => ({ ...now, ...Object.fromEntries(items.slice(from, to).map((item) => [item.item_id, value])) }))
                                          }
                                      />
                                  )}
                              </li>,
                          ]
                        : []),
                    ...items.slice(from, to).map((item, k) => {
                        const i = from + k;
                        return (
                    <li
                        key={item.item_id}
                        className={`${CARD} space-y-3 ${item.changed_since_my_submit ? 'border-2 border-warning' : ''}`}
                    >
                        {view.kind === 'yes_no' && <p className="text-lg font-medium">{item.text}</p>}
                        {item.changed_since_my_submit && (
                            <p className="text-sm font-medium">
                                <span aria-hidden>! </span>
                                {t('answer.changed', { previous: item.previous_text || (view.kind === 'pictures' ? t('form.pair', { n: i + 1 }) : '') })}
                            </p>
                        )}
                        {view.kind === 'pictures' ? (
                            <PairChoice
                                item={item}
                                number={i + 1}
                                value={answers[item.item_id] as 'a' | 'b' | undefined}
                                onChange={(value) => setAnswers((now) => ({ ...now, [item.item_id]: value }))}
                            />
                        ) : (
                            <AnswerButtons
                                itemText={item.text}
                                value={answers[item.item_id] ?? null}
                                onChange={(value) => setAnswers((now) => ({ ...now, [item.item_id]: value }))}
                            />
                        )}
                    </li>
                        );
                    }),
                ])}
            </ul>
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            {!complete && <p className="text-sm text-muted">{t('answer.incomplete')}</p>}
            <button type="button" className={`${BUTTON} min-h-12`} disabled={!complete || sending || closedNow} onClick={send}>
                {t(sending ? 'answer.sending' : 'answer.submit')}
            </button>
        </div>
    );
}

// A section's shortcut: one tap gives each of its entries the same answer; each can still change, nothing is sent
function SetAll({ title, onPick }: { title: string; onPick: (value: AnswerValue) => void }) {
    const { t } = useTranslation();
    return (
        <div role="group" aria-label={t('answer.setAllGroup', { title })} className="flex flex-wrap items-center gap-2 text-sm">
            <span className="text-muted" aria-hidden>
                {t('answer.setAll')}
            </span>
            {(['yes', 'maybe', 'no'] as const).map((value) => (
                <button
                    key={value}
                    type="button"
                    className="min-h-11 rounded-lg border border-line-strong px-3 hover:bg-hover focus:outline-none focus:ring-2 focus:ring-accent"
                    aria-label={t('answer.setAllTo', { title, value: t(`answer.${value}`) })}
                    onClick={() => onPick(value)}
                >
                    {t(`answer.${value}`)}
                </button>
            ))}
        </div>
    );
}
