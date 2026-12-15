import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useBlocker, useLocation, useNavigate, useParams } from 'react-router-dom';
import { errorMessage, errorStatus } from '../api';
import DeleteSurveyDialog from '../components/DeleteSurveyDialog';
import ImportDialog from '../components/ImportDialog';
import ItemListEditor from '../components/ItemListEditor';
import PairListEditor from '../components/PairListEditor';
import PeoplePicker, { type Choosable } from '../components/PeoplePicker';
import { loadPictureLimits, type PictureLimits } from '../pictures';
import { answeredCount, emptySection, initialState, newItem, newPair, toBody, toDraftBody, validate, validateDraft, type FormError, type FormPair, type FormState, type Mode, type SurveyKind } from '../surveyForm';
import { loadSchema, type Limits } from '../surveySchema';
import type { HomeNotice } from './Home';
import { createDraft, createSurvey, deleteSurvey, editRound, getPeople, getSurvey, saveDraft, sendAgain, sendDraft, type PersonOut, type SurveyView } from '../surveys';
import { BUTTON, BUTTON_DANGER, BUTTON_SECONDARY, CARD, ERROR, INPUT, PAGE } from '../ui';

// The number a code's text names (errors.<code> uses {{max}}), from the served limits
const maxOf = (code: FormError, limits: Limits | null, picture: PictureLimits | null): number | undefined =>
    ({
        title_too_long: limits?.maxTitle,
        item_too_long: limits?.maxItem,
        too_many_items: limits?.maxItems,
        too_many_sections: limits?.maxSections,
        section_title_too_long: limits?.maxSectionTitle,
        question_too_long: picture?.max_question,
        too_many_pairs: picture?.max_pairs,
        label_too_long: picture?.max_label,
        category_too_long: picture?.max_category,
    })[code as string];

function modeOf(pathname: string): Mode {
    if (pathname.endsWith('/edit')) return 'edit';
    if (pathname.endsWith('/again')) return 'again';
    if (pathname.endsWith('/draft')) return 'draft';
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
    // A draft has no people: they are asked for once "send" is pressed
    const [askPeople, setAskPeople] = useState(false);
    const [savedNote, setSavedNote] = useState(false);
    const [confirmingDelete, setConfirmingDelete] = useState(false);

    useEffect(() => {
        let current = true;
        Promise.all([getPeople(), mode === 'new' ? Promise.resolve(undefined) : getSurvey(id)])
            .then(([found, loaded]) => {
                if (!current) return;
                const first = initialState(mode, loaded);
                // The same form may go on from /new to the saved draft: that one starts unsaved-free again
                done.current = false;
                setAskPeople(false);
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
        if (!savedNote) return;
        const timer = window.setTimeout(() => setSavedNote(false), 3000);
        return () => window.clearTimeout(timer);
    }, [savedNote]);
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
    // A draft is finished in its own form; a sent survey has no draft form
    if (view?.draft && mode !== 'draft') return <Navigate to={`/s/${view.id}/draft`} replace />;
    if (view && !view.draft && mode === 'draft') return <Navigate to={`/s/${view.id}/results`} replace />;
    // Editing is for the open round, sending again for a closed one: otherwise the results are the place to be
    if (view && mode !== 'draft' && (mode === 'edit') !== (view.round.closed_at === null))
        return <Navigate to={`/s/${view.id}/results`} replace />;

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
        if (mode === 'draft' && !askPeople) {
            setProblems([]);
            setAskPeople(true);
            return;
        }
        const found = validate(state!, limits, pictureLimits ?? undefined);
        setProblems(found);
        setError(null);
        if (found.length > 0) return;
        setSaving(true);
        try {
            let target = id;
            if (mode === 'new') target = await createSurvey(toBody('new', state!));
            else if (mode === 'draft') {
                // What the form shows is what is sent: saved first, then sent as it is stored
                setView(await saveDraft(id, toDraftBody(state!)));
                // Saved even if sending is refused: leaving then loses nothing
                setStart(JSON.stringify(state));
                await sendDraft(id, state!.participants);
            }
            else if (mode === 'edit') await editRound(id, toBody('edit', state!, view!));
            else await sendAgain(id, toBody('again', state!, view!));
            done.current = true;
            // An edit of a running round shows its results; a started round goes home, which says so
            if (mode === 'edit') await navigate(`/s/${target}/results`);
            else await navigate('/', { state: { notice: 'started', title: state!.title.trim() } satisfies HomeNotice });
        } catch (e) {
            setError(errorMessage(e));
        } finally {
            setSaving(false);
        }
    }

    async function saveAsDraft() {
        if (!limits) return;
        if (state!.kind === 'pictures' && !pictureLimits) return;
        const found = validateDraft(state!, limits, pictureLimits ?? undefined);
        setProblems(found);
        setError(null);
        if (found.length > 0) return;
        setSaving(true);
        try {
            if (mode === 'new') {
                const created = await createDraft(toDraftBody(state!));
                done.current = true;
                await navigate(`/s/${created}/draft`, { replace: true });
                return;
            }
            setView(await saveDraft(id, toDraftBody(state!)));
            setStart(JSON.stringify(state));
            setSavedNote(true);
        } catch (e) {
            setError(errorMessage(e));
        } finally {
            setSaving(false);
        }
    }

    async function remove(deletePictures: boolean) {
        setConfirmingDelete(false);
        try {
            await deleteSurvey(id, deletePictures);
            done.current = true;
            await navigate('/');
        } catch (e) {
            setError(errorMessage(e));
        }
    }

    // In a new survey or a draft; the list switched to gets a row to fill if it has none
    const chooseKind = (kind: SurveyKind) =>
        setState({
            ...state,
            kind,
            question: state.question || (kind === 'pictures' ? t('form.defaultQuestion') : ''),
            items: kind === 'yes_no' && state.items.length === 0 ? [newItem()] : state.items,
            pairs: kind === 'pictures' && state.pairs.length === 0 ? [newPair()] : state.pairs,
            // The headings stay, within the list switched to
            sections: state.sections.map((s) => ({
                ...s,
                start: Math.min(s.start, kind === 'pictures' ? Math.max(state.pairs.length, 1) : Math.max(state.items.length, 1)),
            })),
        });
    const pictures = state.kind === 'pictures';
    const heading = ({ new: 'form.newTitle', edit: 'form.editTitle', again: 'form.againTitle', draft: 'form.draftTitle' } as const)[mode];
    const canDraft = mode === 'new' || mode === 'draft';
    const showPeople = mode !== 'draft' || askPeople;
    const label = canDraft ? 'form.saveNew' : mode === 'edit' ? 'form.saveEdit' : 'form.saveAgain';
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
            {canDraft && (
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
                                sections={state.sections}
                                maxSections={limits?.maxSections ?? null}
                                limits={pictureLimits}
                                locked={mode === 'edit'}
                                answeredAfterChange={labelsChangedFor}
                                onChange={(pairs, sections) => setState((current) => ({ ...current!, pairs, sections }))}
                            />
                        )}
                    </fieldset>
                </>
            ) : (
            <fieldset className="space-y-2">
                <legend className="font-medium">{t('form.items')}</legend>
                <ItemListEditor
                    items={state.items}
                    sections={state.sections}
                    fixed={mode === 'edit'}
                    maxItems={limits?.maxItems ?? null}
                    maxSections={limits?.maxSections ?? null}
                    answeredAfterChange={answeredAfterChange}
                    onChange={(items, sections) => setState({ ...state, items, sections })}
                />
            </fieldset>
            )}
            {showPeople && (
                <fieldset className="space-y-2">
                    <legend className="font-medium">{t('form.people')}</legend>
                    {mode === 'draft' && <p className="text-sm">{t('form.choosePeopleToSend')}</p>}
                    {mode === 'new' && <p className="text-sm text-muted">{t('form.peopleNotInDraft')}</p>}
                    {unknownNames.length > 0 && <p className="text-sm text-warning">{t('import.unknown', { names: unknownNames.join(', ') })}</p>}
                    <PeoplePicker people={choosable} selected={state.participants} onChange={(participants) => setState({ ...state, participants })} />
                </fieldset>
            )}
            {problems.length > 0 && (
                <ul role="alert" className={`${ERROR} list-inside list-disc`}>
                    {problems.map((code) => (
                        <li key={code}>{t(`errors.${code}`, { max: maxOf(code, limits, pictureLimits), title: emptySection(state) ?? '' })}</li>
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
                {canDraft && (
                    <button
                        type="button"
                        className={`${BUTTON_SECONDARY} min-h-12`}
                        disabled={saving || !limits || (pictures && !pictureLimits)}
                        onClick={() => void saveAsDraft()}
                    >
                        {t('form.saveDraft')}
                    </button>
                )}
                <Link to={view && !view.draft ? `/s/${view.id}/results` : '/'} className={`${BUTTON_SECONDARY} min-h-12`}>
                    {t('form.cancel')}
                </Link>
                {mode === 'draft' && (
                    <button type="button" className={`${BUTTON_DANGER} min-h-12`} disabled={saving} onClick={() => setConfirmingDelete(true)}>
                        {t('results.delete')}
                    </button>
                )}
            </div>
            {savedNote && (
                <p role="status" className="text-sm">
                    {t('form.saved')}
                </p>
            )}
            {confirmingDelete && (
                <DeleteSurveyDialog onlyHere={view?.only_here_pictures ?? null} onConfirm={(p) => void remove(p)} onCancel={() => setConfirmingDelete(false)} />
            )}
        </form>
    );
}
