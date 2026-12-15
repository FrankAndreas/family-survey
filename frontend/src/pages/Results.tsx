import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom';
import { errorMessage, errorStatus } from '../api';
import ComparisonTable from '../components/ComparisonTable';
import DeleteSurveyDialog from '../components/DeleteSurveyDialog';
import { buildRows } from '../comparison';
import { formatMoment } from '../format';
import { closeRound, deleteSurvey, errorCode, getResults, getSurvey, type ResultsOut, type SurveyView } from '../surveys';
import { BUTTON, BUTTON_DANGER, BUTTON_SECONDARY, CARD, ERROR, PAGE } from '../ui';

type Loaded = { view: SurveyView; results: ResultsOut };

export default function Results() {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const { id = '' } = useParams();
    const [data, setData] = useState<Loaded | null>(null);
    const [gone, setGone] = useState(false);
    // Not started yet: a draft has no results, its form is the place to be
    const [draft, setDraft] = useState(false);
    const [loadError, setLoadError] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);
    const [confirming, setConfirming] = useState(false);

    const fetchBoth = useCallback(async (): Promise<Loaded> => {
        const [view, results] = await Promise.all([getSurvey(id), getResults(id)]);
        return { view, results };
    }, [id]);

    useEffect(() => {
        let current = true;
        fetchBoth()
            .then((loaded) => {
                if (current) setData(loaded);
            })
            .catch((e: unknown) => {
                if (!current) return;
                if (errorStatus(e) === 404) setGone(true);
                else if (errorCode(e) === 'not_sent_yet') setDraft(true);
                else setLoadError(errorMessage(e));
            });
        return () => {
            current = false;
        };
    }, [fetchBoth]);

    const rows = useMemo(() => (data ? buildRows(data.results) : []), [data]);

    if (draft) return <Navigate to={`/s/${id}/draft`} replace />;
    if (gone) {
        return (
            <div className={`${PAGE} space-y-4`}>
                <div className={`${CARD} space-y-2 text-center`}>
                    <h1 className="text-xl font-bold">{t('answer.gone')}</h1>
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
    if (!data) return <p className="text-muted">{t('common.loading')}</p>;

    const { view, results } = data;
    const rounds = results.rounds;
    const newest = rounds[rounds.length - 1];
    const isOpen = newest.closed_at === null;
    const participants = view.participants ?? [];
    const active = participants.filter((p) => p.active);

    async function act(action: () => Promise<void>) {
        setBusy(true);
        setError(null);
        try {
            await action();
        } catch (e) {
            if (errorStatus(e) === 404) setGone(true);
            else setError(errorMessage(e));
        } finally {
            setBusy(false);
        }
    }
    const close = () =>
        act(async () => {
            await closeRound(view.id);
            setData(await fetchBoth());
        });
    const remove = (deletePictures: boolean) => {
        setConfirming(false);
        void act(async () => {
            await deleteSurvey(view.id, deletePictures);
            await navigate('/');
        });
    };

    return (
        <div className={`${PAGE} space-y-4`}>
            <div>
                <h1 className="text-2xl font-bold">{view.title}</h1>
                <p className="text-sm text-muted">
                    {t('results.roundHeading', { round: newest.number })} ·{' '}
                    <span>{t('results.progress', { submitted: newest.submitted, total: newest.total })}</span> ·{' '}
                    {isOpen ? t('results.opened', { date: formatMoment(newest.opened_at) }) : t('results.closedAt', { date: formatMoment(newest.closed_at!) })}
                </p>
            </div>
            {isOpen && view.is_participant && (
                <Link to={`/s/${view.id}`} className={`${BUTTON} inline-block`}>
                    {view.my_submitted_at ? t('results.changeAnswer') : t('results.answer')}
                </Link>
            )}
            {isOpen && participants.length > 0 && (
                <div className={`${CARD} space-y-3`}>
                    {/* Someone who left the app after submitting still counts in the header, so they stay under ✓ */}
                    <NameList label={t('results.submitted')} icon="✓" people={participants.filter((p) => p.submitted)} />
                    <NameList label={t('results.waiting')} icon="…" people={active.filter((p) => !p.submitted)} />
                    <NameList label={t('results.inactive')} icon="–" people={participants.filter((p) => !p.active && !p.submitted)} />
                </div>
            )}
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            <div className="flex flex-wrap gap-2">
                {isOpen ? (
                    <>
                        <button type="button" className={BUTTON} disabled={busy} onClick={close}>
                            {t(busy ? 'results.closing' : 'results.close')}
                        </button>
                        <Link to={`/s/${view.id}/edit`} className={BUTTON_SECONDARY}>
                            {t('results.edit')}
                        </Link>
                    </>
                ) : (
                    <Link to={`/s/${view.id}/again`} className={BUTTON}>
                        {t('results.again')}
                    </Link>
                )}
            </div>
            <ComparisonTable rounds={rounds} rows={rows} />
            <div>
                <button type="button" className={BUTTON_DANGER} disabled={busy} onClick={() => setConfirming(true)}>
                    {t('results.delete')}
                </button>
            </div>
            {confirming && <DeleteSurveyDialog onlyHere={view.only_here_pictures} onConfirm={remove} onCancel={() => setConfirming(false)} />}
        </div>
    );
}

type Entry = NonNullable<SurveyView['participants']>[number];

// A group of names; an empty group is left out. A person's colour dot is data, set inline (as in the people picker)
function NameList({ label, icon, people }: { label: string; icon: string; people: Entry[] }) {
    const { t } = useTranslation();
    if (people.length === 0) return null;
    return (
        <div role="group" aria-label={label}>
            <h2 className="text-sm font-medium text-muted">
                <span aria-hidden>{icon} </span>
                {label}
            </h2>
            <ul className="flex flex-wrap gap-x-4 gap-y-1">
                {people.map(({ person, needs_check, active }) => (
                    <li key={person.id} className="flex items-center gap-2">
                        <span
                            aria-hidden
                            className="inline-block h-3 w-3 rounded-full bg-line-strong"
                            style={person.color ? { backgroundColor: person.color } : undefined}
                        />
                        <span>{person.name}</span>
                        {!active && <span className="text-sm text-muted">{t('results.inactiveNote')}</span>}
                        {needs_check && (
                            <span className="text-sm text-muted">
                                <span aria-hidden>! </span>
                                {t('results.needsCheck')}
                            </span>
                        )}
                    </li>
                ))}
            </ul>
        </div>
    );
}
