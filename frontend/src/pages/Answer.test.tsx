// @vitest-environment jsdom
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as surveys from '../surveys';
import Answer from './Answer';
import { pictureAsParticipant, pictureChanged, QUESTION } from './Pictures.test-helper';
import { asAuthor, authorAndParticipant, closedForAuthor, failure, INSIDE, OUTSIDE, reworded, rewordedLater, sectioned, submitted, survey } from './Answer.test-helper';

// Only the two calls the page makes are replaced: errorCode stays real
vi.mock('../surveys', async (original) => ({
    ...(await original<typeof import('../surveys')>()),
    getSurvey: vi.fn(),
    submitAnswers: vi.fn(),
}));
const getSurvey = vi.mocked(surveys.getSurvey);
const submitAnswers = vi.mocked(surveys.submitAnswers);

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => vi.resetAllMocks());

function show() {
    const router = createMemoryRouter(
        [
            { path: '/s/:id', element: <Answer /> },
            { path: '/s/:id/results', element: null },
            { path: '/s/:id/draft', element: null },
            { path: '/', element: null },
        ],
        { initialEntries: ['/s/s1'] },
    );
    render(<RouterProvider router={router} />);
    return router;
}

const submit = () => screen.getByRole('button', { name: 'Abschicken' });
// The buttons of one item sit in a group named after it
const choice = (item: string, answer: string) => {
    const group = screen.getByRole('group', { name: item });
    return Array.from(group.querySelectorAll('button')).find((b) => b.textContent?.includes(answer))!;
};

describe('answer page', () => {
    it("the author's own draft goes to the draft form", async () => {
        getSurvey.mockResolvedValue({ ...asAuthor, draft: true, round: { ...asAuthor.round, opened_at: null } });
        const router = show();
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/draft'));
    });

    it('Submit is disabled until every item has an answer', async () => {
        getSurvey.mockResolvedValue(survey);
        const user = userEvent.setup();
        show();
        await screen.findByText('Wandern');
        expect(submit()).toBeDisabled();
        await user.click(choice('Wandern', 'Ja'));
        expect(submit()).toBeDisabled();
        await user.click(choice('See', 'Vielleicht'));
        expect(submit()).toBeEnabled();
        expect(choice('See', 'Vielleicht')).toHaveAttribute('aria-pressed', 'true');
        expect(choice('See', 'Nein')).toHaveAttribute('aria-pressed', 'false');
    });

    it('after submit says it is sent and keeps the buttons usable', async () => {
        getSurvey.mockResolvedValue(survey);
        submitAnswers.mockResolvedValue(submitted);
        const user = userEvent.setup();
        show();
        await screen.findByText('Wandern');
        await user.click(choice('Wandern', 'Ja'));
        await user.click(choice('See', 'Nein'));
        await user.click(submit());
        expect(submitAnswers).toHaveBeenCalledWith('s1', survey, { 10: 'yes', 11: 'no' });
        expect(
            await screen.findByText('Abgeschickt. Du kannst deine Antworten ändern, bis Admin die Umfrage schliesst.'),
        ).toBeInTheDocument();
        await user.click(choice('See', 'Ja'));
        expect(choice('See', 'Ja')).toHaveAttribute('aria-pressed', 'true');
    });

    it('a changed item is highlighted with the old wording, and the earlier answer stays selected', async () => {
        getSurvey.mockResolvedValue(reworded);
        show();
        expect(await screen.findByText('Geändert, vorher: «Strand»')).toBeInTheDocument();
        expect(choice('See', 'Nein')).toHaveAttribute('aria-pressed', 'true');
        expect(choice('Wandern', 'Ja')).toHaveAttribute('aria-pressed', 'true');
        // Only the reworded item says so
        expect(screen.getAllByText(/Geändert, vorher/)).toHaveLength(1);
    });

    it('Submit is disabled while sending', async () => {
        getSurvey.mockResolvedValue(submitted);
        submitAnswers.mockReturnValue(new Promise(() => undefined));
        const user = userEvent.setup();
        show();
        await screen.findByText('Wandern');
        await user.click(submit());
        expect(screen.getByRole('button', { name: 'Wird abgeschickt…' })).toBeDisabled();
        expect(submitAnswers).toHaveBeenCalledTimes(1);
    });

    it('409 round_closed on submit says it is closed and keeps the choices', async () => {
        getSurvey.mockResolvedValue(survey);
        submitAnswers.mockRejectedValue(failure(409, 'round_closed'));
        const user = userEvent.setup();
        show();
        await screen.findByText('Wandern');
        await user.click(choice('Wandern', 'Ja'));
        await user.click(choice('See', 'Nein'));
        await user.click(submit());
        expect(await screen.findByRole('alert')).toHaveTextContent('Inzwischen geschlossen');
        expect(choice('Wandern', 'Ja')).toHaveAttribute('aria-pressed', 'true');
        expect(choice('See', 'Nein')).toHaveAttribute('aria-pressed', 'true');
    });

    it('409 round_closed on load shows that the survey is closed', async () => {
        getSurvey.mockRejectedValue(failure(409, 'round_closed'));
        show();
        expect(await screen.findByText('Inzwischen geschlossen')).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Abschicken' })).not.toBeInTheDocument();
    });

    it('404 on load says the survey is gone', async () => {
        getSurvey.mockRejectedValue(failure(404, 'not_found'));
        show();
        expect(await screen.findByText('Diese Umfrage gibt es nicht mehr')).toBeInTheDocument();
    });

    it('404 on submit says the survey is gone', async () => {
        getSurvey.mockResolvedValue(submitted);
        submitAnswers.mockRejectedValue(failure(404, 'not_found'));
        const user = userEvent.setup();
        show();
        await screen.findByText('Wandern');
        await user.click(submit());
        expect(await screen.findByText('Diese Umfrage gibt es nicht mehr')).toBeInTheDocument();
    });

    it('any other error on submit is shown and the choices stay', async () => {
        getSurvey.mockResolvedValue(submitted);
        submitAnswers.mockRejectedValue(failure(409, 'answers_incomplete'));
        const user = userEvent.setup();
        show();
        await screen.findByText('Wandern');
        await user.click(submit());
        expect(await screen.findByRole('alert')).toBeInTheDocument();
        expect(choice('Wandern', 'Ja')).toHaveAttribute('aria-pressed', 'true');
    });

    it('leaving with unsent changes asks first', async () => {
        getSurvey.mockResolvedValue(submitted);
        const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
        const user = userEvent.setup();
        const router = show();
        await screen.findByText('Wandern');
        await user.click(choice('Wandern', 'Nein'));
        // beforeunload is only set while there are unsent changes
        const unload = new Event('beforeunload', { cancelable: true });
        window.dispatchEvent(unload);
        expect(unload.defaultPrevented).toBe(true);

        void router.navigate('/');
        await waitFor(() => expect(confirm).toHaveBeenCalledTimes(1));
        expect(router.state.location.pathname).toBe('/s/s1');
        confirm.mockReturnValue(true);
        void router.navigate('/');
        await waitFor(() => expect(router.state.location.pathname).toBe('/'));
    });

    it('leaving without changes does not ask', async () => {
        getSurvey.mockResolvedValue(submitted);
        const confirm = vi.spyOn(window, 'confirm');
        const router = show();
        await screen.findByText('Wandern');
        const unload = new Event('beforeunload', { cancelable: true });
        window.dispatchEvent(unload);
        expect(unload.defaultPrevented).toBe(false);
        await router.navigate('/');
        expect(confirm).not.toHaveBeenCalled();
        expect(router.state.location.pathname).toBe('/');
    });

    it('the author who is no participant is sent to the results', async () => {
        getSurvey.mockResolvedValue(asAuthor);
        const router = show();
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/results'));
    });

    it('an author who is a participant answers, with a link to the results', async () => {
        getSurvey.mockResolvedValue(authorAndParticipant);
        show();
        const link = await screen.findByRole('link', { name: 'Ergebnis ansehen' });
        expect(link).toHaveAttribute('href', '/s/s1/results');
    });

    it('409 survey_changed reloads, keeps the choices, shows the new wording and a notice', async () => {
        getSurvey.mockResolvedValueOnce(submitted).mockResolvedValueOnce(rewordedLater);
        submitAnswers.mockRejectedValue(failure(409, 'survey_changed'));
        const user = userEvent.setup();
        show();
        await screen.findByText('See');
        await user.click(choice('See', 'Vielleicht'));
        await user.click(submit());
        expect(await screen.findByText('Badesee')).toBeInTheDocument();
        expect(screen.getByRole('alert')).toHaveTextContent('Die Umfrage wurde inzwischen geändert. Bitte prüfe deine Antworten und schicke sie nochmals ab.');
        expect(screen.getByText('Geändert, vorher: «See»')).toBeInTheDocument();
        expect(getSurvey).toHaveBeenCalledTimes(2);
        // What the person chose stays, also on the reworded entry
        expect(choice('Badesee', 'Vielleicht')).toHaveAttribute('aria-pressed', 'true');
        expect(choice('Wandern', 'Ja')).toHaveAttribute('aria-pressed', 'true');
        // The next submit carries the reloaded view
        submitAnswers.mockResolvedValue(submitted);
        await user.click(submit());
        expect(submitAnswers).toHaveBeenLastCalledWith('s1', rewordedLater, { 10: 'yes', 11: 'maybe' });
    });

    it('a closed round opened by its author who is a participant shows the closed card, no buttons', async () => {
        getSurvey.mockResolvedValue(closedForAuthor);
        show();
        expect(await screen.findByText('Inzwischen geschlossen')).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Abschicken' })).not.toBeInTheDocument();
        expect(screen.queryByRole('group', { name: 'Wandern' })).not.toBeInTheDocument();
    });

    it('does not ask before leaving once the round turned out to be closed', async () => {
        getSurvey.mockResolvedValue(survey);
        submitAnswers.mockRejectedValue(failure(409, 'round_closed'));
        const confirm = vi.spyOn(window, 'confirm');
        const user = userEvent.setup();
        const router = show();
        await screen.findByText('Wandern');
        await user.click(choice('Wandern', 'Ja'));
        await user.click(choice('See', 'Nein'));
        await user.click(submit());
        await screen.findByRole('alert');
        await router.navigate('/');
        expect(confirm).not.toHaveBeenCalled();
        expect(router.state.location.pathname).toBe('/');
    });

    describe('a picture survey', () => {
        it('shows the question and the pairs; Abschicken waits for every pair and sends a / b', async () => {
            getSurvey.mockResolvedValue(pictureAsParticipant);
            submitAnswers.mockResolvedValue(pictureAsParticipant);
            const user = userEvent.setup();
            show();
            expect(await screen.findByText(QUESTION)).toBeInTheDocument();
            expect(screen.getByRole('radiogroup', { name: 'Paar 1: Strand oder Berge' })).toBeInTheDocument();
            expect(screen.getByRole('radiogroup', { name: 'Paar 2' })).toBeInTheDocument();
            expect(submit()).toBeDisabled();
            await user.click(screen.getByRole('radio', { name: 'Berge' }));
            expect(submit()).toBeDisabled();
            await user.click(screen.getAllByRole('radio', { name: 'Bild A' })[0]);
            expect(submit()).toBeEnabled();
            await user.click(submit());
            expect(submitAnswers).toHaveBeenCalledWith('s1', pictureAsParticipant, { 20: 'b', 21: 'a' });
        });

        it('a pair whose labels changed is marked, with the labels it had', async () => {
            getSurvey.mockResolvedValue(pictureChanged);
            show();
            expect(await screen.findByText('Geändert, vorher: «Strand / Berge»')).toBeInTheDocument();
            // The earlier choices are shown
            expect(screen.getByRole('radio', { name: 'Meer' })).toHaveAttribute('aria-checked', 'true');
            expect(screen.getAllByRole('radio', { name: 'Bild B' })[0]).toHaveAttribute('aria-checked', 'true');
        });
    });
});

describe('sections', () => {
    const pressed = (item: string) => Array.from(screen.getByRole('group', { name: item }).querySelectorAll('button')).find((b) => b.getAttribute('aria-pressed') === 'true')?.textContent;
    it('shows the headings between the entries', async () => {
        getSurvey.mockResolvedValue(sectioned);
        show();
        expect(await screen.findByRole('heading', { name: OUTSIDE })).toBeInTheDocument();
        expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([OUTSIDE, INSIDE]);
    });
    it('the shortcut sets every entry of its section, and only those; nothing is sent', async () => {
        getSurvey.mockResolvedValue(sectioned);
        const user = userEvent.setup();
        show();
        await screen.findByRole('heading', { name: OUTSIDE });
        await user.click(choice('Wandern', 'Ja'));
        await user.click(choice('See', 'Ja'));
        await user.click(screen.getByRole('button', { name: `Alle in «${INSIDE}»: Nein` }));
        await user.click(screen.getByRole('button', { name: `Alle in «${OUTSIDE}»: Nein` }));
        expect(pressed('Wandern')).toContain('Ja');
        expect(pressed('See')).toContain('Nein');
        expect(pressed('Kino')).toContain('Nein');
        expect(submitAnswers).not.toHaveBeenCalled();
        // Each entry can still change afterwards
        await user.click(choice('See', 'Vielleicht'));
        expect(pressed('See')).toContain('Vielleicht');
        expect(submit()).toBeEnabled();
    });
    it('the shortcut counts as an unsent change', async () => {
        getSurvey.mockResolvedValue({ ...sectioned, my_answers: { '10': 'yes', '11': 'yes', '12': 'yes' }, my_submitted_at: '2026-12-02T10:00:00Z' });
        const user = userEvent.setup();
        show();
        // Sent and unchanged: the page says so; a shortcut that changes an answer makes it unsent
        expect(await screen.findByRole('status')).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: `Alle in «${INSIDE}»: Ja` }));
        expect(screen.getByRole('status')).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: `Alle in «${INSIDE}»: Nein` }));
        expect(screen.queryByRole('status')).not.toBeInTheDocument();
    });
    it('no shortcut before the first heading', async () => {
        getSurvey.mockResolvedValue(sectioned);
        show();
        await screen.findByRole('heading', { name: OUTSIDE });
        expect(screen.getAllByRole('button', { name: /^Alle in/ })).toHaveLength(6);
    });
    it('a picture survey shows headings without a shortcut', async () => {
        getSurvey.mockResolvedValue({ ...pictureAsParticipant, round: { ...pictureAsParticipant.round, sections: [{ position: 0, title: OUTSIDE, start: 0 }] } });
        show();
        expect(await screen.findByRole('heading', { name: OUTSIDE })).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /^Alle in/ })).not.toBeInTheDocument();
    });
});
