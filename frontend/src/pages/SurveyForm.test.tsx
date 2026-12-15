// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as pictures from '../pictures';
import { berge, pizza, strand, KATZE, PICTURE_LIMITS } from '../pictures.test-helper';
import * as surveys from '../surveys';
import * as surveySchema from '../surveySchema';
import { sampleSchema } from '../surveySchema.test-helper';
import { fenced, ferien, twice } from '../surveyImport.test-helper';
import { failure } from './Answer.test-helper';
import SurveyForm from './SurveyForm';
import { pictureClosed, pictureOpen, QUESTION } from './Pictures.test-helper';
import { againBody, closed, DRAFT_TITLE, draftView, newBody, open, people, participantOnly } from './SurveyForm.test-helper';
import { SECTION_TITLE } from '../sections.test-helper';

vi.mock('../surveys', async (original) => ({
    ...(await original<typeof import('../surveys')>()),
    getSurvey: vi.fn(),
    getPeople: vi.fn(),
    createSurvey: vi.fn(),
    editRound: vi.fn(),
    sendAgain: vi.fn(),
    createDraft: vi.fn(),
    saveDraft: vi.fn(),
    sendDraft: vi.fn(),
    deleteSurvey: vi.fn(),
}));
vi.mock('../pictures', async (original) => ({
    ...(await original<typeof import('../pictures')>()),
    loadPictureLimits: vi.fn(),
    uploadPicture: vi.fn(),
    patchPicture: vi.fn(),
}));
vi.mock('../surveySchema', async (original) => ({
    ...(await original<typeof import('../surveySchema')>()),
    loadSchema: vi.fn(),
}));
const loadSchema = vi.mocked(surveySchema.loadSchema);
const loaded = () => {
    const schema = sampleSchema();
    return { schema, text: JSON.stringify(schema), limits: surveySchema.limitsOf(schema) };
};
const getSurvey = vi.mocked(surveys.getSurvey);
const createSurvey = vi.mocked(surveys.createSurvey);
const editRound = vi.mocked(surveys.editRound);
const sendAgain = vi.mocked(surveys.sendAgain);

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(surveys.getPeople).mockResolvedValue(people);
    loadSchema.mockResolvedValue(loaded());
    vi.mocked(pictures.loadPictureLimits).mockResolvedValue(PICTURE_LIMITS);
});

function show(path: string) {
    const router = createMemoryRouter(
        [
            { path: '/new', element: <SurveyForm /> },
            { path: '/s/:id/edit', element: <SurveyForm /> },
            { path: '/s/:id/again', element: <SurveyForm /> },
            { path: '/s/:id/draft', element: <SurveyForm /> },
            { path: '/s/:id', element: null },
            { path: '/s/:id/results', element: null },
            { path: '/', element: null },
        ],
        { initialEntries: [path] },
    );
    render(<RouterProvider router={router} />);
    return router;
}
const chip = (name: string) => screen.getByRole('button', { name: new RegExp(name) });

describe('edit mode', () => {
    beforeEach(() => getSurvey.mockResolvedValue(open));

    it('add, remove and reorder are disabled, with the hint', async () => {
        show('/s/s1/edit');
        await screen.findByDisplayValue('Wandern');
        expect(screen.getByRole('button', { name: /Punkt hinzufügen/ })).toBeDisabled();
        expect(screen.getByRole('button', { name: 'Punkt 1 entfernen' })).toBeDisabled();
        expect(screen.getByRole('button', { name: 'Punkt 1 nach unten' })).toBeDisabled();
        expect(screen.getByRole('button', { name: 'Punkt 2 nach oben' })).toBeDisabled();
        expect(screen.getByText('Neue oder entfernte Punkte gelten ab der nächsten Runde')).toBeInTheDocument();
    });

    it('a participant who submitted cannot be unticked, one who did not can', async () => {
        const user = userEvent.setup();
        show('/s/s1/edit');
        await screen.findByDisplayValue('Wandern');
        expect(chip('Lena')).toBeDisabled();
        expect(chip('Lena')).toHaveAttribute('aria-pressed', 'true');
        await user.click(chip('Mia'));
        expect(chip('Mia')).toHaveAttribute('aria-pressed', 'false');
    });

    it('rewording an item that 2 people answered says so; an unchanged one does not', async () => {
        const user = userEvent.setup();
        show('/s/s1/edit');
        const field = await screen.findByDisplayValue('Wandern');
        expect(screen.queryByText(/schon geantwortet/)).not.toBeInTheDocument();
        await user.type(field, ' im Wald');
        expect(screen.getByText('2 haben schon geantwortet. Sie werden gebeten, nochmals zu prüfen.')).toBeInTheDocument();
        expect(screen.getAllByText(/schon geantwortet/)).toHaveLength(1);
    });

    it('saves only what changed and goes to the results', async () => {
        editRound.mockResolvedValue(open);
        const user = userEvent.setup();
        const router = show('/s/s1/edit');
        await screen.findByDisplayValue('Wandern');
        await user.click(chip('Mia'));
        await user.click(screen.getByRole('button', { name: 'Änderungen speichern' }));
        expect(editRound).toHaveBeenCalledWith('s1', { add: [], remove: [4] });
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/results'));
    });

    it('a closed round goes to the results', async () => {
        getSurvey.mockResolvedValue(closed);
        const router = show('/s/s1/edit');
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/results'));
    });

    it('a backend refusal is shown with its text', async () => {
        editRound.mockRejectedValue(failure(409, 'participant_has_submitted'));
        const user = userEvent.setup();
        show('/s/s1/edit');
        await screen.findByDisplayValue('Wandern');
        await user.click(screen.getByRole('button', { name: 'Änderungen speichern' }));
        expect(await screen.findByRole('alert')).toHaveTextContent('Wer schon abgeschickt hat');
    });
});

describe('people chips', () => {
    it('show the person colour as a dot next to the name', async () => {
        show('/new');
        await screen.findByRole('button', { name: /Lena/ });
        const dot = within(chip('Lena')).getByTestId('person-dot');
        expect(dot).toHaveStyle({ backgroundColor: '#f472b6' });
    });
});

describe('new mode', () => {
    it('starts a survey with headings; an empty heading is named and holds it back', async () => {
        createSurvey.mockResolvedValue('n1');
        const user = userEvent.setup();
        show('/new');
        await screen.findByRole('button', { name: /Admin/ });
        await user.type(screen.getByLabelText('Titel'), 'Ferien');
        await user.type(screen.getByLabelText('Punkt 1'), 'Meer');
        await user.click(chip('Lena'));
        await user.click(screen.getByRole('button', { name: '+ Abschnitt' }));
        await user.type(screen.getByRole('textbox', { name: 'Abschnitt 1' }), SECTION_TITLE);
        await user.click(screen.getByRole('button', { name: 'Umfrage starten' }));
        expect(await screen.findByRole('alert')).toHaveTextContent(`Der Abschnitt «${SECTION_TITLE}» hat keine Punkte.`);
        expect(createSurvey).not.toHaveBeenCalled();
        await user.click(screen.getByRole('button', { name: /Punkt hinzufügen/ }));
        await user.type(screen.getByLabelText('Punkt 2'), 'Berge');
        await user.click(screen.getByRole('button', { name: 'Umfrage starten' }));
        expect(createSurvey).toHaveBeenCalledWith({ ...newBody, items: ['Meer', 'Berge'], sections: [{ title: SECTION_TITLE, start: 1 }] });
    });

    it('starts with the author unticked, shows what is missing, then saves', async () => {
        createSurvey.mockResolvedValue('n1');
        const user = userEvent.setup();
        const router = show('/new');
        await screen.findByRole('button', { name: /Admin/ });
        expect(chip('Admin')).toHaveAttribute('aria-pressed', 'false');
        await user.click(screen.getByRole('button', { name: 'Umfrage starten' }));
        const alert = await screen.findByRole('alert');
        expect(alert).toHaveTextContent('Bitte gib einen Titel ein.');
        expect(alert).toHaveTextContent('Ein Punkt ist leer.');
        expect(alert).toHaveTextContent('Wähle mindestens eine Person aus.');
        expect(createSurvey).not.toHaveBeenCalled();

        await user.type(screen.getByLabelText('Titel'), 'Ferien');
        await user.type(screen.getByLabelText('Punkt 1'), 'Meer');
        await user.click(screen.getByRole('button', { name: /Punkt hinzufügen/ }));
        await user.type(screen.getByLabelText('Punkt 2'), 'Berge');
        await user.click(screen.getByRole('button', { name: 'Punkt 2 nach oben' }));
        await user.click(chip('Lena'));
        await user.click(screen.getByRole('button', { name: 'Umfrage starten' }));
        expect(createSurvey).toHaveBeenCalledWith(newBody);
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/n1'));
    });
});

describe('drafts', () => {
    const createDraft = vi.mocked(surveys.createDraft);
    const saveDraft = vi.mocked(surveys.saveDraft);
    const sendDraft = vi.mocked(surveys.sendDraft);
    const saveButton = () => screen.getByRole('button', { name: 'Entwurf speichern' });
    const sendButton = () => screen.getByRole('button', { name: 'Umfrage starten' });

    it('a new survey is saved as a draft unfinished, without people, and goes to the draft', async () => {
        createDraft.mockResolvedValue('d1');
        getSurvey.mockResolvedValue(draftView);
        const user = userEvent.setup();
        const router = show('/new');
        await user.type(await screen.findByLabelText('Punkt 1'), 'Zoo');
        await user.click(chip('Lena'));
        await user.click(saveButton());
        expect(createDraft).toHaveBeenCalledWith({ title: '', kind: 'yes_no', items: ['Zoo'], question: null, pairs: [], sections: [] });
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/d1/draft'));
    });

    it('a draft too long is not saved', async () => {
        const user = userEvent.setup();
        show('/new');
        fireEvent.change(await screen.findByLabelText('Titel'), { target: { value: 'x'.repeat(121) } });
        await user.click(saveButton());
        expect(await screen.findByRole('alert')).toHaveTextContent('Der Titel darf höchstens 120 Zeichen lang sein.');
        expect(createDraft).not.toHaveBeenCalled();
    });

    it('a draft asks for people only when sending', async () => {
        getSurvey.mockResolvedValue(draftView);
        const user = userEvent.setup();
        show('/s/d1/draft');
        await screen.findByDisplayValue('Wandern');
        expect(screen.getByRole('heading', { name: 'Entwurf' })).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /Lena/ })).not.toBeInTheDocument();
        await user.click(sendButton());
        expect(await screen.findByText('Wähle, wer die Umfrage bekommt.')).toBeInTheDocument();
        expect(chip('Lena')).toBeInTheDocument();
        expect(saveDraft).not.toHaveBeenCalled();
        expect(sendDraft).not.toHaveBeenCalled();
    });

    it('sending checks everything, then saves and sends, and goes to the survey (answer page, or results for an author who takes no part)', async () => {
        getSurvey.mockResolvedValue(draftView);
        saveDraft.mockResolvedValue(draftView);
        sendDraft.mockResolvedValue({ ...draftView, draft: false });
        const user = userEvent.setup();
        const router = show('/s/d1/draft');
        await screen.findByDisplayValue('Wandern');
        await user.click(sendButton());
        await user.click(sendButton());
        expect(await screen.findByRole('alert')).toHaveTextContent('Bitte gib einen Titel ein.');
        expect(screen.getByRole('alert')).toHaveTextContent('Wähle mindestens eine Person aus.');
        expect(sendDraft).not.toHaveBeenCalled();
        await user.type(screen.getByLabelText('Titel'), DRAFT_TITLE);
        await user.click(chip('Lena'));
        await user.click(sendButton());
        expect(saveDraft).toHaveBeenCalledWith('d1', { title: DRAFT_TITLE, kind: 'yes_no', items: ['Wandern'], question: null, pairs: [], sections: [] });
        expect(sendDraft).toHaveBeenCalledWith('d1', [2]);
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/d1'));
    });

    it('saving a draft stays, says so, and leaving afterwards does not ask', async () => {
        getSurvey.mockResolvedValue(draftView);
        saveDraft.mockResolvedValue({ ...draftView, title: DRAFT_TITLE });
        const ask = vi.spyOn(window, 'confirm');
        const user = userEvent.setup();
        const router = show('/s/d1/draft');
        await user.type(await screen.findByLabelText('Titel'), DRAFT_TITLE);
        await user.click(saveButton());
        expect(await screen.findByText('Gespeichert.')).toBeInTheDocument();
        expect(router.state.location.pathname).toBe('/s/d1/draft');
        await user.click(screen.getByRole('link', { name: 'Abbrechen' }));
        await waitFor(() => expect(router.state.location.pathname).toBe('/'));
        expect(ask).not.toHaveBeenCalled();
        ask.mockRestore();
    });

    it('a draft can be deleted', async () => {
        getSurvey.mockResolvedValue(draftView);
        vi.mocked(surveys.deleteSurvey).mockResolvedValue(undefined);
        const user = userEvent.setup();
        const router = show('/s/d1/draft');
        await user.click(await screen.findByRole('button', { name: 'Löschen' }));
        await user.click(screen.getByRole('button', { name: 'Endgültig löschen' }));
        expect(surveys.deleteSurvey).toHaveBeenCalledWith('d1', false);
        await waitFor(() => expect(router.state.location.pathname).toBe('/'));
    });

    it('a picture draft switched to yes/no has a row to type into', async () => {
        getSurvey.mockResolvedValue({ ...draftView, kind: 'pictures', question: '', round: { ...draftView.round, items: [] } });
        const user = userEvent.setup();
        show('/s/d1/draft');
        await user.click(await screen.findByRole('radio', { name: 'Ja / Vielleicht / Nein' }));
        expect(screen.getByLabelText('Punkt 1')).toBeInTheDocument();
    });

    it('saved but not started: leaving does not ask about changes already saved', async () => {
        getSurvey.mockResolvedValue(draftView);
        saveDraft.mockResolvedValue({ ...draftView, title: DRAFT_TITLE });
        sendDraft.mockRejectedValue(failure(400, 'unknown_person'));
        const ask = vi.spyOn(window, 'confirm');
        const user = userEvent.setup();
        const router = show('/s/d1/draft');
        await user.type(await screen.findByLabelText('Titel'), DRAFT_TITLE);
        await user.click(sendButton());
        await user.click(chip('Lena'));
        await user.click(sendButton());
        await screen.findByRole('alert');
        await user.click(screen.getByRole('link', { name: 'Abbrechen' }));
        await waitFor(() => expect(router.state.location.pathname).toBe('/'));
        expect(ask).not.toHaveBeenCalled();
        ask.mockRestore();
    });

    it('delete waits while a save is on its way', async () => {
        getSurvey.mockResolvedValue(draftView);
        saveDraft.mockReturnValue(new Promise(() => {}));
        const user = userEvent.setup();
        show('/s/d1/draft');
        await screen.findByDisplayValue('Wandern');
        await user.click(saveButton());
        expect(screen.getByRole('button', { name: 'Löschen' })).toBeDisabled();
    });

    it('a sent survey at the draft address goes to its results; a draft at edit goes to the draft', async () => {
        getSurvey.mockResolvedValue(open);
        const router = show('/s/s1/draft');
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/results'));
        getSurvey.mockResolvedValue(draftView);
        const other = show('/s/d1/edit');
        await waitFor(() => expect(other.state.location.pathname).toBe('/s/d1/draft'));
    });
});

describe('again mode', () => {
    it('on a closed round starts from the default participants and sends item ids', async () => {
        getSurvey.mockResolvedValue({ ...closed, default_participants: [2, 3] });
        sendAgain.mockResolvedValue(open);
        const user = userEvent.setup();
        const router = show('/s/s1/again');
        await screen.findByDisplayValue('Wandern');
        expect(chip('Mia')).toHaveAttribute('aria-pressed', 'false');
        expect(screen.getByRole('button', { name: /Punkt hinzufügen/ })).toBeEnabled();
        await user.click(screen.getByRole('button', { name: /Punkt hinzufügen/ }));
        await user.type(screen.getByLabelText('Punkt 3'), 'Museum');
        await user.click(screen.getByRole('button', { name: 'Neue Runde starten' }));
        expect(sendAgain).toHaveBeenCalledWith('s1', againBody);
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1'));
    });

    it('on an open round goes to the results', async () => {
        getSurvey.mockResolvedValue(open);
        const router = show('/s/s1/again');
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/results'));
    });
});

describe('someone who is not the author', () => {
    it.each(['/s/s1/edit', '/s/s1/again'])('%s goes to the survey itself', async (path) => {
        getSurvey.mockResolvedValue(path.endsWith('edit') ? participantOnly(open) : participantOnly(closed));
        const router = show(path);
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1'));
    });
});

describe('the limits come from the served schema', () => {
    it('Save waits while the schema loads', async () => {
        loadSchema.mockReturnValue(new Promise(() => {}));
        show('/new');
        await screen.findByRole('button', { name: /Admin/ });
        expect(screen.getByRole('button', { name: 'Umfrage starten' })).toBeDisabled();
        expect(screen.getByRole('status')).toHaveTextContent('Die Regeln für Umfragen werden geladen …');
    });

    it('a failed load shows an error and a retry that loads again', async () => {
        loadSchema.mockRejectedValueOnce(new Error('down'));
        const user = userEvent.setup();
        show('/new');
        const retry = await screen.findByRole('button', { name: 'Nochmals versuchen' });
        expect(screen.getByRole('button', { name: 'Umfrage starten' })).toBeDisabled();
        await user.click(retry);
        await waitFor(() => expect(screen.getByRole('button', { name: 'Umfrage starten' })).toBeEnabled());
        expect(loadSchema).toHaveBeenCalledTimes(2);
    });
});

describe('import from JSON', () => {
    it('is offered for a new survey only', async () => {
        show('/new');
        expect(await screen.findByRole('button', { name: 'JSON importieren' })).toBeInTheDocument();
    });

    it('is not offered when editing', async () => {
        getSurvey.mockResolvedValue(open);
        show('/s/s1/edit');
        await screen.findByDisplayValue('Wandern');
        expect(screen.queryByRole('button', { name: 'JSON importieren' })).toBeNull();
    });

    it('fills the form, ticks known people and names the unknown ones', async () => {
        const user = userEvent.setup();
        show('/new');
        await user.click(await screen.findByRole('button', { name: 'JSON importieren' }));
        fireEvent.change(screen.getByLabelText('Antwort der KI oder JSON'), { target: { value: fenced(ferien) } });
        await user.click(screen.getByRole('button', { name: 'Übernehmen' }));
        expect(screen.getByLabelText('Titel')).toHaveValue('Ferien');
        expect(screen.getByDisplayValue('Meer')).toBeInTheDocument();
        expect(screen.getByDisplayValue('Berge')).toBeInTheDocument();
        expect(chip('Lena')).toHaveAttribute('aria-pressed', 'true');
        expect(screen.getByText('Nicht gefunden: Oma')).toBeInTheDocument();
        expect(createSurvey).not.toHaveBeenCalled();
    });

    it('taken anyway with an error, the form shows the error to fix', async () => {
        const user = userEvent.setup();
        show('/new');
        await user.click(await screen.findByRole('button', { name: 'JSON importieren' }));
        fireEvent.change(screen.getByLabelText('Antwort der KI oder JSON'), { target: { value: twice } });
        await user.click(screen.getByRole('button', { name: 'Übernehmen' }));
        await user.click(screen.getByRole('button', { name: 'Trotzdem übernehmen' }));
        expect(screen.getByLabelText('Titel')).toHaveValue(JSON.parse(twice).title);
        expect(screen.getByRole('alert')).toHaveTextContent('Zwei Punkte sind gleich.');
    });
});

describe('picture surveys', () => {
    const choose = async (user: ReturnType<typeof userEvent.setup>, kind: 'Bilder vergleichen' | 'Ja / Vielleicht / Nein') =>
        user.click(await screen.findByRole('radio', { name: kind }));

    it('the kind choice is there in new mode only', async () => {
        show('/new');
        expect(await screen.findByRole('radio', { name: 'Bilder vergleichen' })).toBeInTheDocument();
        expect(screen.getByRole('radio', { name: 'Ja / Vielleicht / Nein' })).toBeChecked();
    });

    it('is not offered when editing', async () => {
        getSurvey.mockResolvedValue(open);
        show('/s/s1/edit');
        await screen.findByDisplayValue('Wandern');
        expect(screen.queryByRole('radio')).not.toBeInTheDocument();
    });

    it('"Bilder vergleichen" shows the question with the default and one empty pair; no import', async () => {
        const user = userEvent.setup();
        show('/new');
        expect(await screen.findByRole('button', { name: 'JSON importieren' })).toBeInTheDocument();
        await choose(user, 'Bilder vergleichen');
        expect(await screen.findByLabelText('Frage')).toHaveValue('Welches gefällt dir besser?');
        expect(screen.getAllByRole('group', { name: /^Bild [AB], Paar/ })).toHaveLength(2);
        expect(screen.queryByRole('button', { name: 'JSON importieren' })).not.toBeInTheDocument();
        expect(screen.queryByLabelText('Punkt 1')).not.toBeInTheDocument();
        // Back: the items again
        await choose(user, 'Ja / Vielleicht / Nein');
        expect(screen.getByLabelText('Punkt 1')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'JSON importieren' })).toBeInTheDocument();
    });

    it('an incomplete pair is shown, nothing is sent', async () => {
        const user = userEvent.setup();
        show('/new');
        await choose(user, 'Bilder vergleichen');
        await user.type(screen.getByLabelText('Titel'), 'Ferien');
        await user.click(chip('Lena'));
        await user.click(screen.getByRole('button', { name: 'Umfrage starten' }));
        expect(await screen.findByRole('alert')).toHaveTextContent('Bei einem Paar fehlt ein Bild.');
        expect(createSurvey).not.toHaveBeenCalled();
    });

    it('saving sends the picture body', async () => {
        createSurvey.mockResolvedValue('n1');
        vi.mocked(pictures.uploadPicture).mockResolvedValueOnce(strand).mockResolvedValueOnce(berge);
        const user = userEvent.setup();
        const router = show('/new');
        await choose(user, 'Bilder vergleichen');
        await user.type(screen.getByLabelText('Titel'), 'Ferien');
        await user.click(chip('Lena'));
        await user.upload(screen.getAllByLabelText('Datei wählen')[0], new File(['x'], 'strand.png', { type: 'image/png' }));
        await screen.findByDisplayValue('Strand');
        await user.upload(screen.getByLabelText('Datei wählen'), new File(['x'], 'berge.png', { type: 'image/png' }));
        await screen.findByDisplayValue('Berge');
        await user.click(screen.getByRole('button', { name: 'Umfrage starten' }));
        expect(createSurvey).toHaveBeenCalledWith({
            ...newBody,
            kind: 'pictures',
            question: 'Welches gefällt dir besser?',
            items: [],
            pairs: [{ picture_a: strand.id, picture_b: berge.id, label_a: strand.label, label_b: berge.label }],
        });
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/n1'));
    });
});

describe('picture surveys: edit and send again', () => {
    it('edit: question and labels change; pictures, pairs and the kind are fixed, and the form says so', async () => {
        getSurvey.mockResolvedValue(pictureOpen);
        editRound.mockResolvedValue(pictureOpen);
        const user = userEvent.setup();
        const router = show('/s/s1/edit');
        const question = await screen.findByLabelText('Frage');
        expect(question).toHaveValue(QUESTION);
        expect((await screen.findAllByLabelText('Beschriftung A')).map((e) => (e as HTMLInputElement).value)).toEqual(['Strand', '']);
        expect(screen.queryByRole('radio', { name: 'Bilder vergleichen' })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Bild ändern' })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /Paar hinzufügen|Paar 1 entfernen|Paar 1 nach unten/ })).not.toBeInTheDocument();
        expect(screen.getByText(/lassen sich nur die Beschriftungen ändern/)).toBeInTheDocument();
        await user.clear(question);
        await user.type(question, 'Was mehr?');
        await user.clear(screen.getAllByLabelText('Beschriftung A')[0]);
        await user.type(screen.getAllByLabelText('Beschriftung A')[0], 'Meer');
        await user.click(screen.getByRole('button', { name: 'Änderungen speichern' }));
        await waitFor(() =>
            expect(editRound).toHaveBeenCalledWith('s1', {
                add: [],
                remove: [],
                question: 'Was mehr?',
                labels: [{ item_id: 20, label_a: 'Meer', label_b: 'Berge' }],
            }),
        );
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/results'));
    });

    it('edit: a pair whose label changed says that the two who answered will be asked again; the other pair says nothing', async () => {
        getSurvey.mockResolvedValue(pictureOpen);
        const user = userEvent.setup();
        show('/s/s1/edit');
        const [firstLabel] = await screen.findAllByLabelText('Beschriftung A');
        expect(screen.queryByText(/schon geantwortet/)).not.toBeInTheDocument();
        await user.type(firstLabel, '!');
        const [firstPair, secondPair] = screen.getAllByRole('listitem').filter((li) => li.querySelector('h3'));
        expect(within(firstPair).getByText(i18n.t('form.answered', { count: 2 }))).toBeInTheDocument();
        expect(within(secondPair).queryByText(/schon geantwortet/)).not.toBeInTheDocument();
        // Back to the old label: nobody is asked again
        await user.type(firstLabel, '{Backspace}');
        expect(screen.queryByText(/schon geantwortet/)).not.toBeInTheDocument();
    });

    it('send again: a carried pair keeps its labels, a changed label is sent, and it has no category field', async () => {
        getSurvey.mockResolvedValue(pictureClosed);
        sendAgain.mockResolvedValue(pictureClosed);
        const user = userEvent.setup();
        show('/s/s1/again');
        const labelsA = await screen.findAllByLabelText('Beschriftung A');
        expect(labelsA.map((e) => (e as HTMLInputElement).value)).toEqual(['Strand', '']);
        expect(screen.getAllByLabelText('Beschriftung B').map((e) => (e as HTMLInputElement).value)).toEqual(['Berge', '']);
        expect(screen.queryByRole('combobox', { name: /Kategorie/ })).not.toBeInTheDocument();
        await user.clear(labelsA[0]);
        await user.type(labelsA[0], 'Meer');
        await user.click(screen.getByRole('button', { name: 'Neue Runde starten' }));
        await waitFor(() =>
            expect(sendAgain).toHaveBeenCalledWith('s1', {
                title: pictureClosed.title,
                question: QUESTION,
                items: [],
                pairs: [
                    { item_id: 20, picture_a: 'p-strand', picture_b: 'p-berge', label_a: 'Meer', label_b: 'Berge' },
                    { item_id: 21, picture_a: 'p-katze', picture_b: 'p-hund', label_a: '', label_b: '' },
                ],
                sections: [],
                participants: [2, 3, 4],
            }),
        );
        expect(vi.mocked(pictures.patchPicture)).not.toHaveBeenCalled();
    });

    it('edit: one label of two pairs changed sends only that pair', async () => {
        getSurvey.mockResolvedValue(pictureOpen);
        editRound.mockResolvedValue(pictureOpen);
        const user = userEvent.setup();
        show('/s/s1/edit');
        const labelsB = await screen.findAllByLabelText('Beschriftung B');
        await user.type(labelsB[1], KATZE);
        await user.click(screen.getByRole('button', { name: 'Änderungen speichern' }));
        await waitFor(() =>
            expect(editRound).toHaveBeenCalledWith('s1', { add: [], remove: [], labels: [{ item_id: 21, label_a: '', label_b: KATZE }] }),
        );
    });

    it('send again: pairs carry over, a picture can be replaced, a pair added and removed', async () => {
        getSurvey.mockResolvedValue(pictureClosed);
        sendAgain.mockResolvedValue(pictureClosed);
        vi.mocked(pictures.uploadPicture).mockResolvedValue(pizza);
        const user = userEvent.setup();
        show('/s/s1/again');
        expect(await screen.findByLabelText('Frage')).toHaveValue(QUESTION);
        expect(await screen.findAllByRole('button', { name: 'Bild ändern' })).toHaveLength(4);
        await user.click(screen.getAllByRole('button', { name: 'Bild ändern' })[0]);
        await user.upload(screen.getAllByLabelText('Datei wählen')[0], new File(['x'], 'strand.png', { type: 'image/png' }));
        await waitFor(() => expect(screen.getAllByLabelText('Beschriftung A')[0]).toHaveValue('Pizza'));
        await user.click(screen.getByRole('button', { name: 'Paar 2 entfernen' }));
        await user.click(screen.getByRole('button', { name: 'Neue Runde starten' }));
        await waitFor(() =>
            expect(sendAgain).toHaveBeenCalledWith('s1', {
                title: pictureClosed.title,
                question: QUESTION,
                items: [],
                pairs: [{ item_id: 20, picture_a: pizza.id, picture_b: 'p-berge', label_a: 'Pizza', label_b: 'Berge' }],
                sections: [],
                participants: [2, 3, 4],
            }),
        );
    });
});
