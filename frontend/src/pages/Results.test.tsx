// @vitest-environment jsdom
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as surveys from '../surveys';
import Results from './Results';
import { failure } from './Answer.test-helper';
import { pictureClosed, pictureOpen, pictureResults } from './Pictures.test-helper';
import { closedResults, closedView, FOOD, OUT, openView, openViewInactiveSubmitted, results, sectionedRounds } from './Results.test-helper';

vi.mock('../surveys', async (original) => ({
    ...(await original<typeof import('../surveys')>()),
    getSurvey: vi.fn(),
    getResults: vi.fn(),
    closeRound: vi.fn(),
    deleteSurvey: vi.fn(),
}));
const getSurvey = vi.mocked(surveys.getSurvey);
const getResults = vi.mocked(surveys.getResults);
const closeRound = vi.mocked(surveys.closeRound);
const deleteSurvey = vi.mocked(surveys.deleteSurvey);

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => {
    vi.resetAllMocks();
    // jsdom has no layout, so no scrolling
    Element.prototype.scrollTo = vi.fn();
});

function show() {
    const router = createMemoryRouter(
        [
            { path: '/s/:id/results', element: <Results /> },
            { path: '/s/:id/edit', element: null },
            { path: '/s/:id/again', element: null },
            { path: '/s/:id/draft', element: null },
            { path: '/', element: null },
        ],
        { initialEntries: ['/s/s1/results'] },
    );
    render(<RouterProvider router={router} />);
    return router;
}
const open = () => {
    getSurvey.mockResolvedValue(openView);
    getResults.mockResolvedValue(results);
};

describe('results page', () => {
    it('the author who takes part answers from here: Antworten, then Antwort ändern', async () => {
        getSurvey.mockResolvedValue({ ...openView, is_participant: true, my_submitted_at: null });
        getResults.mockResolvedValue(results);
        show();
        expect(await screen.findByRole('link', { name: 'Antworten' })).toHaveAttribute('href', '/s/s1');
    });

    it('after submitting, the link says Antwort ändern', async () => {
        getSurvey.mockResolvedValue({ ...openView, is_participant: true, my_submitted_at: '2026-12-05T11:00:00Z' });
        getResults.mockResolvedValue(results);
        show();
        expect(await screen.findByRole('link', { name: 'Antwort ändern' })).toHaveAttribute('href', '/s/s1');
    });

    it('no answer link for an author who takes no part, or once the round is closed', async () => {
        open();
        show();
        await screen.findByRole('button', { name: 'Schliessen' });
        expect(screen.queryByRole('link', { name: /^Antwort/ })).not.toBeInTheDocument();
        getSurvey.mockResolvedValue({ ...closedView, is_participant: true });
        getResults.mockResolvedValue(closedResults);
        show();
        await screen.findByRole('link', { name: 'Nochmals senden' });
        expect(screen.queryByRole('link', { name: /^Antwort/ })).not.toBeInTheDocument();
    });

    it('a draft has no results: its author is taken to the draft form', async () => {
        getSurvey.mockResolvedValue(openView);
        getResults.mockRejectedValue(failure(409, 'not_sent_yet'));
        const router = show();
        await waitFor(() => expect(router.state.location.pathname).toBe('/s/s1/draft'));
    });

    it('open round: who has submitted and who has not, with Schliessen and Bearbeiten', async () => {
        open();
        show();
        expect(await screen.findByText('1 von 4 abgeschickt', { selector: 'span:not(.block)' })).toBeInTheDocument();
        const done = screen.getByRole('group', { name: 'abgeschickt' });
        expect(within(done).getByText('Lena')).toBeInTheDocument();
        const waiting = screen.getByRole('group', { name: 'noch offen' });
        expect(within(waiting).getByText('Tim')).toBeInTheDocument();
        expect(within(done).getByText('Mia')).toBeInTheDocument();
        expect(within(done).getByText(/hat noch die alte Formulierung beantwortet/)).toBeInTheDocument();
        const gone = screen.getByRole('group', { name: 'nicht mehr in der App' });
        expect(within(gone).getByText('Admin')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Schliessen' })).toBeInTheDocument();
        expect(screen.getByRole('link', { name: 'Bearbeiten' })).toHaveAttribute('href', '/s/s1/edit');
        expect(screen.queryByRole('link', { name: 'Nochmals senden' })).not.toBeInTheDocument();
    });

    it('an inactive person who submitted is listed as submitted with a note, not under "nicht mehr in der App"', async () => {
        getSurvey.mockResolvedValue(openViewInactiveSubmitted);
        getResults.mockResolvedValue(results);
        show();
        const done = await screen.findByRole('group', { name: 'abgeschickt' });
        expect(within(done).getByText('Admin')).toBeInTheDocument();
        expect(within(done).getByText(/nicht mehr in der App/)).toBeInTheDocument();
        expect(screen.queryByRole('group', { name: 'nicht mehr in der App' })).not.toBeInTheDocument();
    });

    it('each round column says how many submitted', async () => {
        open();
        show();
        await screen.findByText('Kino');
        const table = screen.getByRole('table');
        expect(within(within(table).getByRole('columnheader', { name: /Runde 1/ })).getByText('3 von 4 abgeschickt')).toBeInTheDocument();
        expect(within(within(table).getByRole('columnheader', { name: /Runde 2/ })).getByText('1 von 4 abgeschickt')).toBeInTheDocument();
    });

    it('Schliessen closes the round and reloads', async () => {
        open();
        closeRound.mockResolvedValue(closedView);
        const user = userEvent.setup();
        show();
        await user.click(await screen.findByRole('button', { name: 'Schliessen' }));
        expect(closeRound).toHaveBeenCalledWith('s1');
        await waitFor(() => expect(getResults).toHaveBeenCalledTimes(2));
    });

    it('closed round: Nochmals senden instead of Schliessen and Bearbeiten', async () => {
        getSurvey.mockResolvedValue(closedView);
        getResults.mockResolvedValue(closedResults);
        show();
        expect(await screen.findByRole('link', { name: 'Nochmals senden' })).toHaveAttribute('href', '/s/s1/again');
        expect(screen.queryByRole('button', { name: 'Schliessen' })).not.toBeInTheDocument();
        expect(screen.queryByRole('link', { name: 'Bearbeiten' })).not.toBeInTheDocument();
        expect(screen.getByText('3 von 4 abgeschickt', { selector: 'span:not(.block)' })).toBeInTheDocument();
    });

    it('shows counts per cell, a dash where the item was not in the round, and scrolls to the newest round', async () => {
        open();
        show();
        await screen.findByText('Kino');
        const table = screen.getByRole('table');
        const row = (name: string) => within(table).getByRole('rowheader', { name }).closest('tr')!;
        const wandern = within(row('Wandern')).getAllByRole('button');
        expect(wandern[0]).toHaveTextContent('2·1·0');
        expect(wandern[1]).toHaveTextContent('1·0·0');
        expect(wandern[0]).toHaveAccessibleName(/Ja 2, Vielleicht 1, Nein 0/);
        expect(within(row('Kino')).getByText('–')).toBeInTheDocument();
        expect(within(table).getByRole('rowheader', { name: 'Zoo' })).toBeInTheDocument();
        await waitFor(() => expect(Element.prototype.scrollTo).toHaveBeenCalled());
    });

    it('shows the headings between the rows, each item under its latest heading', async () => {
        getSurvey.mockResolvedValue(openView);
        getResults.mockResolvedValue(sectionedRounds);
        show();
        await screen.findByText('Pizza');
        const firstCells = within(screen.getByRole('table'))
            .getAllByRole('row')
            .slice(1)
            .map((tr) => tr.querySelector('th')!.textContent);
        // Zoo was last asked without a heading: it is set apart, never shown under the section before it
        expect(firstCells).toEqual([FOOD, 'Pizza', 'Wandern', OUT, 'See', 'Kino', 'Ohne Abschnitt', 'Zoo']);
        // The title stays in view while the table is scrolled sideways (the heading cell spans every round)
        expect(within(screen.getByRole('table')).getByText(FOOD)).toHaveClass('sticky');
    });

    it('tapping a cell shows the names per answer, old wording marked', async () => {
        open();
        const user = userEvent.setup();
        show();
        await screen.findByText('Kino');
        const row = within(screen.getByRole('table')).getByRole('rowheader', { name: 'See' }).closest('tr')!;
        await user.click(within(row).getAllByRole('button')[1]);
        const dialog = screen.getByRole('dialog');
        expect(within(dialog).getByText('Lena (alte Formulierung)')).toBeInTheDocument();
        expect(within(dialog).getByRole('heading', { name: /Nein/ })).toBeInTheDocument();
        await user.click(within(dialog).getByRole('button', { name: 'Schliessen' }));
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    it('Löschen asks first, then deletes and goes home', async () => {
        open();
        deleteSurvey.mockResolvedValue(undefined);
        const user = userEvent.setup();
        const router = show();
        await user.click(await screen.findByRole('button', { name: 'Löschen' }));
        await user.click(screen.getByRole('button', { name: 'Abbrechen' }));
        expect(deleteSurvey).not.toHaveBeenCalled();
        await user.click(screen.getByRole('button', { name: 'Löschen' }));
        await user.click(screen.getByRole('button', { name: 'Endgültig löschen' }));
        expect(deleteSurvey).toHaveBeenCalledWith('s1', false);
        await waitFor(() => expect(router.state.location.pathname).toBe('/'));
    });

    describe('a picture survey', () => {
        const showPictures = () => {
            getSurvey.mockResolvedValue(pictureOpen);
            getResults.mockResolvedValue(pictureResults);
            return show();
        };
        const rowOf = (name: RegExp) => within(screen.getByRole('table')).getByRole('rowheader', { name }).closest('tr')!;

        it('a pair row shows its two thumbnails with the labels; a pair without labels says Bild A / Bild B', async () => {
            showPictures();
            await screen.findByRole('table');
            const row = rowOf(/Meer/);
            expect(row.querySelectorAll('img')).toHaveLength(2);
            expect(row.querySelector('img')).toHaveAttribute('src', '/api/pictures/p-strand?size=thumb');
            const bare = rowOf(/Bild A/);
            expect(within(bare).getByText('Bild B')).toBeInTheDocument();
        });

        it('cells read "3 : 1" with the larger side bold, an even one with none', async () => {
            showPictures();
            await screen.findByRole('table');
            const row = rowOf(/Meer/);
            const cell = within(row).getByRole('button', { name: /3 : 1/ });
            expect(cell.querySelector('strong')).toHaveTextContent('3');
            expect(cell.textContent).toBe('3 : 1');
            const even = within(rowOf(/Bild A/)).getByRole('button', { name: /1 : 1/ });
            expect(even.querySelector('strong')).toBeNull();
        });

        it('a pair replaced in round 2 has no cell there', async () => {
            showPictures();
            await screen.findByRole('table');
            const row = rowOf(/Bild A/);
            expect(within(row).getByTitle('nicht in dieser Runde')).toBeInTheDocument();
        });

        it('tapping a cell lists the names per picture, under the labels of that round', async () => {
            const user = userEvent.setup();
            showPictures();
            await screen.findByRole('table');
            // Round 1, where the pair was still called Strand / Berge (Meer since round 2)
            await user.click(within(rowOf(/Meer/)).getByRole('button', { name: /3 : 1/ }));
            const dialog = screen.getByRole('dialog');
            expect(within(dialog).getByRole('heading', { name: 'Strand / Berge, Runde 1' })).toBeInTheDocument();
            expect(within(dialog).getByRole('heading', { name: 'Strand' })).toBeInTheDocument();
            expect(within(dialog).queryByRole('heading', { name: 'Meer' })).not.toBeInTheDocument();
            expect(within(dialog).getByText('Tim')).toBeInTheDocument();
            expect(within(dialog).getByRole('heading', { name: 'Berge' })).toBeInTheDocument();
            expect(within(dialog).getByText('Admin')).toBeInTheDocument();
        });

        it('a pair without labels is named by its place in that round, not by its row', async () => {
            const user = userEvent.setup();
            showPictures();
            await screen.findByRole('table');
            // The third row, but the second pair of round 1
            await user.click(within(rowOf(/Bild A/)).getByRole('button', { name: /1 : 1/ }));
            expect(within(screen.getByRole('dialog')).getByRole('heading', { name: 'Paar 2, Runde 1' })).toBeInTheDocument();
        });

        it('deleting offers the pictures only this survey uses, unticked; ticking deletes them too', async () => {
            deleteSurvey.mockResolvedValue(undefined);
            const user = userEvent.setup();
            showPictures();
            await user.click(await screen.findByRole('button', { name: 'Löschen' }));
            const box = screen.getByRole('checkbox', { name: 'Auch die Bilder löschen, die nur diese Umfrage verwendet (2)' });
            expect(box).not.toBeChecked();
            await user.click(box);
            await user.click(screen.getByRole('button', { name: 'Endgültig löschen' }));
            expect(deleteSurvey).toHaveBeenCalledWith('s1', true);
        });

        it('no box when no picture is used only here', async () => {
            getSurvey.mockResolvedValue({ ...pictureClosed, only_here_pictures: 0 });
            getResults.mockResolvedValue(pictureResults);
            const user = userEvent.setup();
            show();
            await user.click(await screen.findByRole('button', { name: 'Löschen' }));
            expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
        });
    });

    it('no box when the number of pictures used only here is not known', async () => {
        getSurvey.mockResolvedValue({ ...pictureClosed, only_here_pictures: null });
        getResults.mockResolvedValue(pictureResults);
        const user = userEvent.setup();
        show();
        await user.click(await screen.findByRole('button', { name: 'Löschen' }));
        expect(screen.getByRole('button', { name: 'Endgültig löschen' })).toBeInTheDocument();
        expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    });

    it('404 says the survey is gone', async () => {
        getSurvey.mockRejectedValue(failure(404, 'not_found'));
        getResults.mockRejectedValue(failure(404, 'not_found'));
        show();
        expect(await screen.findByText('Diese Umfrage gibt es nicht mehr')).toBeInTheDocument();
    });
});
