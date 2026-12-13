import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useBlocker, useLocation, useNavigate, useParams } from 'react-router-dom';
import { errorMessage, errorStatus } from '../api';
import ImportDialog from '../components/ImportDialog';
import ItemListEditor from '../components/ItemListEditor';
import PairListEditor from '../components/PairListEditor';
import PeoplePicker, { type Choosable } from '../components/PeoplePicker';
import { loadPictureLimits, type PictureLimits } from '../pictures';
import { answeredCount, initialState, newPair, toBody, validate, type FormError, type FormPair, type FormState, type Mode, type SurveyKind } from '../surveyForm';
import { loadSchema, type Limits } from '../surveySchema';
import { createSurvey, editRound, getPeople, getSurvey, sendAgain, type PersonOut, type SurveyView } from '../surveys';
import { BUTTON, BUTTON_SECONDARY, CARD, ERROR, INPUT, PAGE } from '../ui';

// The number a code's text names (errors.<code> uses {{max}}), from the served limits
const maxOf = (code: FormError, limits: Limits | null, picture: PictureLimits | null): number | undefined =>
    ({
        title_too_long: limits?.maxTitle,
        item_too_long: limits?.maxItem,
        too_many_items: limits?.maxItems,
        question_too_long: picture?.max_question,
        too_many_pairs: picture?.max_pairs,
        label_too_long: picture?.max_label,
        category_too_long: picture?.max_category,
    })[code as string];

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
    // The limits come from the backend's schema; until they're here Save waits, so no form skips its checks
    const [limits, setLimits] = useState<Limits | null>(null);
    // The picture limits, asked for once a picture survey is chosen
    const [pictureLimits, setPictureLimits] = useState<PictureLimits | null>(null);
    const [schemaText, setSchemaText] = useState('');
    const [importing, setImporting] = useState(false);
    // Names from an import that match nobody in the app, shown above the people
    const [unknownNames, setUnknownNames] = useState<string[]>([]);
    const [schemaFailed, setSchemaFailed] = useState(false);
    const [schemaTry, setSchemaTry] = useState(0);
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

    useEffect(() => {
        let current = true;
        loadSchema()
            .then((loaded) => {
                if (!current) return;
                setLimits(loaded.limits);
                setSchemaText(loaded.text);
            })
            .catch(() => current && setSchemaFailed(true));
        return () => {
            current = false;
        };
    }, [schemaTry]);

    const pictureKind = state?.kind === 'pictures';
    useEffect(() => {
        if (!pictureKind) return;
        let current = true;
        loadPictureLimits()
            .then((loaded) => current && setPictureLimits(loaded))
            .catch(() => current && setSchemaFailed(true));
        return () => {
            current = false;
        };
    }, [pictureKind, schemaTry]);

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

    // Pair labels changed in the open round: those who already answered it are asked to check again
    const labelsChangedFor = (pair: FormPair) => {
        if (mode !== 'edit' || !view || pair.itemId === null) return 0;
        const before = view.round.items.find((i) => i.item_id === pair.itemId);
        const changed = before && (pair.a?.label.trim() !== (before.label_a ?? '') || pair.b?.label.trim() !== (before.label_b ?? ''));
        return changed ? answeredCount(view, pair.itemId) : 0;
    };

    async function save() {
        if (!limits) return;
        if (state!.kind === 'pictures' && !pictureLimits) return;
        const found = validate(state!, limits, pictureLimits ?? undefined);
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

    // Only in new mode, and only then the pair lists have pairs to fill
    const chooseKind = (kind: SurveyKind) =>
        setState({
            ...state,
            kind,
            question: state.question || (kind === 'pictures' ? t('form.defaultQuestion') : ''),
            pairs: kind === 'pictures' && state.pairs.length === 0 ? [newPair()] : state.pairs,
        });
    const pictures = state.kind === 'pictures';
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
            <div className="flex flex-wrap items-center justify-between gap-3">
                <h1 className="text-2xl font-bold">{t(heading)}</h1>
                {mode === 'new' && !pictures && (
                    <button type="button" className={BUTTON_SECONDARY} disabled={!limits} onClick={() => setImporting(true)}>
                        {t('import.open')}
                    </button>
                )}
            </div>
            {importing && limits && (
                <ImportDialog
                    people={people}
                    limits={limits}
                    schemaText={schemaText}
                    onClose={() => setImporting(false)}
                    onImport={(result) => {
                        if (result.state) setState(result.state);
                        setUnknownNames(result.unknownNames);
                        // Taken anyway: its limit errors are what is left to fix here
                        setProblems(result.errors.filter((code): code is FormError => !code.startsWith('import_')));
                    }}
                />
            )}
            {mode === 'new' && (
                <fieldset className="flex flex-wrap gap-4">
                    <legend className="font-medium">{t('form.kind')}</legend>
                    {(['yes_no', 'pictures'] as const).map((kind) => (
                        <label key={kind} className="flex min-h-11 items-center gap-2">
                            <input type="radio" name="survey-kind" checked={state.kind === kind} onChange={() => chooseKind(kind)} />
                            {t(kind === 'yes_no' ? 'form.kindYesNo' : 'form.kindPictures')}
                        </label>
                    ))}
                </fieldset>
            )}
            <div className="space-y-1">
                <label htmlFor="survey-title" className="font-medium">
                    {t('form.title')}
                </label>
                <input id="survey-title" className={INPUT} value={state.title} onChange={(e) => setState({ ...state, title: e.target.value })} />
            </div>
            {pictures ? (
                <>
                    <div className="space-y-1">
                        <label htmlFor="survey-question" className="font-medium">
                            {t('form.question')}
                        </label>
                        <input id="survey-question" className={INPUT} value={state.question} onChange={(e) => setState({ ...state, question: e.target.value })} />
                    </div>
                    <fieldset className="space-y-2">
                        <legend className="font-medium">{t('form.pairs')}</legend>
                        {pictureLimits && (
                            <PairListEditor
                                pairs={state.pairs}
                                limits={pictureLimits}
                                locked={mode === 'edit'}
                                answeredAfterChange={labelsChangedFor}
                                onChange={(pairs) => setState((current) => ({ ...current!, pairs }))}
                            />
                        )}
                    </fieldset>
                </>
            ) : (
            <fieldset className="space-y-2">
                <legend className="font-medium">{t('form.items')}</legend>
                <ItemListEditor
                    items={state.items}
                    fixed={mode === 'edit'}
                    maxItems={limits?.maxItems ?? null}
                    answeredAfterChange={answeredAfterChange}
                    onChange={(items) => setState({ ...state, items })}
                />
            </fieldset>
            )}
            <fieldset className="space-y-2">
                <legend className="font-medium">{t('form.people')}</legend>
                {unknownNames.length > 0 && <p className="text-sm text-warning">{t('import.unknown', { names: unknownNames.join(', ') })}</p>}
                <PeoplePicker people={choosable} selected={state.participants} onChange={(participants) => setState({ ...state, participants })} />
            </fieldset>
            {problems.length > 0 && (
                <ul role="alert" className={`${ERROR} list-inside list-disc`}>
                    {problems.map((code) => (
                        <li key={code}>{t(`errors.${code}`, { max: maxOf(code, limits, pictureLimits) })}</li>
                    ))}
                </ul>
            )}
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            {schemaFailed && (
                <div role="alert" className={`${ERROR} flex flex-wrap items-center gap-3`}>
                    <span>{t('form.schemaFailed')}</span>
                    <button type="button" className={BUTTON_SECONDARY} onClick={() => {
                            setSchemaFailed(false);
                            setSchemaTry((n) => n + 1);
                        }}>
                        {t('form.retry')}
                    </button>
                </div>
            )}
            {(!limits || (pictures && !pictureLimits)) && !schemaFailed && (
                <p role="status" className="text-sm text-muted">
                    {t('form.schemaLoading')}
                </p>
            )}
            <div className="flex flex-wrap gap-3">
                <button type="submit" className={`${BUTTON} min-h-12`} disabled={saving || !limits || (pictures && !pictureLimits)}>
                    {t(saving ? 'form.saving' : label)}
                </button>
                <Link to={view ? `/s/${view.id}/results` : '/'} className={`${BUTTON_SECONDARY} min-h-12`}>
                    {t('form.cancel')}
                </Link>
            </div>
        </form>
    );
}
