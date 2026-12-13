import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useBlocker, useLocation, useNavigate, useParams } from 'react-router-dom';
import { errorMessage, errorStatus } from '../api';
import ItemListEditor from '../components/ItemListEditor';
import PeoplePicker, { type Choosable } from '../components/PeoplePicker';
import { MAX_ITEM, MAX_ITEMS, MAX_TITLE, answeredCount, initialState, toBody, validate, type FormError, type FormState, type Mode } from '../surveyForm';
import { createSurvey, editRound, getPeople, getSurvey, sendAgain, type PersonOut, type SurveyView } from '../surveys';
import { BUTTON, BUTTON_SECONDARY, CARD, ERROR, INPUT, PAGE } from '../ui';

// The number a code's text names (errors.<code> uses {{max}})
const MAX_OF: Partial<Record<FormError, number>> = { title_too_long: MAX_TITLE, item_too_long: MAX_ITEM, too_many_items: MAX_ITEMS };

function modeOf(pathname: string): Mode {
    if (pathname.endsWith('/edit')) return 'edit';
    if (pathname.endsWith('/again')) return 'again';
    return 'new';
}

export default function SurveyForm() {
    const { t } = useTranslation();
    const { id = '' } = useParams();
    const mode = modeOf(useLocation().pathname);
    const navigate = useNavigate();
    const [view, setView] = useState<SurveyView | null>(null);
    const [people, setPeople] = useState<PersonOut[] | null>(null);
    const [state, setState] = useState<FormState | null>(null);
    const [start, setStart] = useState('');
    const [loadError, setLoadError] = useState<string | null>(null);
    const [gone, setGone] = useState(false);
    const [problems, setProblems] = useState<FormError[]>([]);
    const [error, setError] = useState<string | null>(null);
    const [saving, setSaving] = useState(false);
    // Set once saved: the way to the results is not "leaving with unsaved changes"
    const done = useRef(false);

    useEffect(() => {
        let current = true;
        Promise.all([getPeople(), mode === 'new' ? Promise.resolve(undefined) : getSurvey(id)])
            .then(([found, loaded]) => {
                if (!current) return;
                const first = initialState(mode, loaded);
                setPeople(found);
                setView(loaded ?? null);
                setState(first);
                setStart(JSON.stringify(first));
            })
            .catch((e: unknown) => {
                if (!current) return;
                if (errorStatus(e) === 404) setGone(true);
                else setLoadError(errorMessage(e));
            });
        return () => {
            current = false;
        };
    }, [id, mode]);

    const dirty = state !== null && JSON.stringify(state) !== start;
    const blocker = useBlocker(({ currentLocation, nextLocation }) => !done.current && dirty && currentLocation.pathname !== nextLocation.pathname);
    useEffect(() => {
        if (blocker.state !== 'blocked') return;
        if (window.confirm(t('form.leave'))) blocker.proceed();
        else blocker.reset();
    }, [blocker, t]);
    useEffect(() => {
        if (!dirty) return;
        const ask = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener('beforeunload', ask);
        return () => window.removeEventListener('beforeunload', ask);
    }, [dirty]);

    if (gone) {
        return (
            <div className={`${PAGE} ${CARD} space-y-2 text-center`}>
                <h1 className="text-xl font-bold">{t('form.gone')}</h1>
                <Link to="/" className={BUTTON}>
                    {t('answer.backHome')}
                </Link>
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
    if (!state || !people) return <p className="text-muted">{t('common.loading')}</p>;
    // Only the author edits or sends again: a participant's place is the survey itself
    if (view && !view.is_author) return <Navigate to={`/s/${view.id}`} replace />;
    // Editing is for the open round, sending again for a closed one: otherwise the results are the place to be
    if (view && (mode === 'edit') !== (view.round.closed_at === null)) return <Navigate to={`/s/${view.id}/results`} replace />;

    const choosable: Choosable[] = people.map((p) => ({ ...p }));
    for (const p of view?.participants ?? []) {
        const known = choosable.find((c) => c.id === p.person.id);
        const locked = mode === 'edit' && p.submitted ? 'submitted' : !p.active ? 'inactive' : undefined;
        if (known) known.locked = mode === 'edit' ? locked : undefined;
        else if (mode === 'edit') choosable.push({ ...p.person, locked: locked ?? 'inactive' });
    }

    // Reworded in the open round: those who already answered it are asked to check again
    const answeredAfterChange = (item: { itemId: number | null; text: string }) => {
        if (mode !== 'edit' || !view || item.itemId === null) return 0;
        const before = view.round.items.find((i) => i.item_id === item.itemId);
        return before && before.text !== item.text.trim() ? answeredCount(view, item.itemId) : 0;
    };

    async function save() {
        const found = validate(state!);
        setProblems(found);
        setError(null);
        if (found.length > 0) return;
        setSaving(true);
        try {
            let target = id;
            if (mode === 'new') target = await createSurvey(toBody('new', state!));
            else if (mode === 'edit') await editRound(id, toBody('edit', state!, view!));
            else await sendAgain(id, toBody('again', state!, view!));
            done.current = true;
            await navigate(`/s/${target}/results`);
        } catch (e) {
            setError(errorMessage(e));
        } finally {
            setSaving(false);
        }
    }

    const heading = mode === 'new' ? 'form.newTitle' : mode === 'edit' ? 'form.editTitle' : 'form.againTitle';
    const label = mode === 'new' ? 'form.saveNew' : mode === 'edit' ? 'form.saveEdit' : 'form.saveAgain';
    return (
        <form
            className={`${PAGE} space-y-5`}
            noValidate
            onSubmit={(e) => {
                e.preventDefault();
                void save();
            }}
        >
            <h1 className="text-2xl font-bold">{t(heading)}</h1>
            <div className="space-y-1">
                <label htmlFor="survey-title" className="font-medium">
                    {t('form.title')}
                </label>
                <input id="survey-title" className={INPUT} value={state.title} onChange={(e) => setState({ ...state, title: e.target.value })} />
            </div>
            <fieldset className="space-y-2">
                <legend className="font-medium">{t('form.items')}</legend>
                <ItemListEditor
                    items={state.items}
                    fixed={mode === 'edit'}
                    answeredAfterChange={answeredAfterChange}
                    onChange={(items) => setState({ ...state, items })}
                />
            </fieldset>
            <fieldset className="space-y-2">
                <legend className="font-medium">{t('form.people')}</legend>
                <PeoplePicker people={choosable} selected={state.participants} onChange={(participants) => setState({ ...state, participants })} />
            </fieldset>
            {problems.length > 0 && (
                <ul role="alert" className={`${ERROR} list-inside list-disc`}>
                    {problems.map((code) => (
                        <li key={code}>{t(`errors.${code}`, { max: MAX_OF[code] })}</li>
                    ))}
                </ul>
            )}
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            <div className="flex flex-wrap gap-3">
                <button type="submit" className={`${BUTTON} min-h-12`} disabled={saving}>
                    {t(saving ? 'form.saving' : label)}
                </button>
                <Link to={view ? `/s/${view.id}/results` : '/'} className={`${BUTTON_SECONDARY} min-h-12`}>
                    {t('form.cancel')}
                </Link>
            </div>
        </form>
    );
}
