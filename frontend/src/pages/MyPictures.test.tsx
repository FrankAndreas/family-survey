// @vitest-environment jsdom
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as pictures from '../pictures';
import { ESSEN, PASTA, PICTURE_LIMITS, berge, pizza, strandUsed } from '../pictures.test-helper';
import MyPictures from './MyPictures';

vi.mock('../pictures', async (original) => ({
    ...(await original<typeof import('../pictures')>()),
    listPictures: vi.fn(),
    pictureCategories: vi.fn(),
    pictureUsage: vi.fn(),
    loadPictureLimits: vi.fn(),
    patchPicture: vi.fn(),
    deletePicture: vi.fn(),
}));
const listPictures = vi.mocked(pictures.listPictures);

let collection = [strandUsed, berge, pizza];

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => {
    vi.resetAllMocks();
    collection = [strandUsed, berge, pizza];
    vi.mocked(pictures.loadPictureLimits).mockResolvedValue(PICTURE_LIMITS);
    vi.mocked(pictures.pictureUsage).mockResolvedValue({ count: 42, bytes: 9 * 1024 * 1024 });
    vi.mocked(pictures.pictureCategories).mockResolvedValue({ categories: [{ name: 'Ferien', count: 2 }], uncategorised: 1 });
    listPictures.mockImplementation(async ({ category, q }) =>
        collection
            .filter((p) => category === undefined || p.category === category)
            .filter((p) => !q || p.label.toLowerCase().includes(q.toLowerCase())),
    );
});

const open = () =>
    render(
        <MemoryRouter>
            <MyPictures />
        </MemoryRouter>,
    );

describe('MyPictures', () => {
    it('shows the usage line, the chips and the pictures', async () => {
        open();
        expect(await screen.findByText('42 Bilder, 9 MB')).toBeInTheDocument();
        expect(await screen.findByRole('button', { name: 'Pizza' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Ferien (2)' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Ohne Kategorie (1)' })).toBeInTheDocument();
    });

    it('the search and a chip narrow the pictures', async () => {
        const user = userEvent.setup();
        open();
        await screen.findByRole('button', { name: 'Pizza' });
        await user.type(screen.getByRole('searchbox'), 'ber');
        await waitFor(() => expect(screen.queryByRole('button', { name: 'Pizza' })).not.toBeInTheDocument());
        expect(screen.getByRole('button', { name: 'Berge' })).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: 'Ferien (2)' }));
        expect(listPictures).toHaveBeenLastCalledWith({ category: 'Ferien', q: 'ber' });
    });

    it('editing label and category saves them to the picture', async () => {
        const user = userEvent.setup();
        vi.mocked(pictures.patchPicture).mockImplementation(async (id, body) => ({ ...pizza, ...body, id }));
        open();
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        const dialog = screen.getByRole('dialog', { name: 'Bild bearbeiten' });
        const label = within(dialog).getByRole('textbox', { name: 'Beschriftung' });
        await user.clear(label);
        await user.type(label, PASTA);
        await user.type(within(dialog).getByRole('combobox', { name: 'Kategorie' }), ESSEN);
        await user.click(within(dialog).getByRole('button', { name: 'Speichern' }));
        await waitFor(() => expect(pictures.patchPicture).toHaveBeenCalledWith('p-pizza', { label: PASTA, category: ESSEN }));
        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    });

    it('a used picture shows in how many surveys and cannot be deleted', async () => {
        const user = userEvent.setup();
        open();
        await user.click(await screen.findByRole('button', { name: 'Strand' }));
        const dialog = screen.getByRole('dialog', { name: 'Bild bearbeiten' });
        expect(within(dialog).getByText('in 2 Umfragen')).toBeInTheDocument();
        expect(within(dialog).getByRole('button', { name: 'Bild löschen' })).toBeDisabled();
    });

    it('an unused picture is deleted after a confirmation', async () => {
        const user = userEvent.setup();
        vi.mocked(pictures.deletePicture).mockResolvedValue();
        open();
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        await user.click(screen.getByRole('button', { name: 'Bild löschen' }));
        expect(pictures.deletePicture).not.toHaveBeenCalled();
        expect(screen.getByText('Dieses Bild wirklich löschen?')).toBeInTheDocument();
        collection = [strandUsed, berge];
        await user.click(screen.getByRole('button', { name: 'Ja, löschen' }));
        await waitFor(() => expect(pictures.deletePicture).toHaveBeenCalledWith('p-pizza'));
        await waitFor(() => expect(screen.queryByRole('button', { name: 'Pizza' })).not.toBeInTheDocument());
    });

    it('cancelling the confirmation deletes nothing', async () => {
        const user = userEvent.setup();
        open();
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        await user.click(screen.getByRole('button', { name: 'Bild löschen' }));
        await user.click(screen.getByRole('button', { name: 'Abbrechen' }));
        expect(pictures.deletePicture).not.toHaveBeenCalled();
    });
    it('changing only the label sends only the label: a second spelling of a category stays as it is', async () => {
        const user = userEvent.setup();
        const spelled = { ...pizza, category: ESSEN.toLowerCase() };
        collection = [spelled];
        vi.mocked(pictures.patchPicture).mockImplementation(async (id, body) => ({ ...spelled, ...body, id }));
        open();
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        const label = within(screen.getByRole('dialog')).getByRole('textbox', { name: 'Beschriftung' });
        await user.clear(label);
        await user.type(label, PASTA);
        await user.click(screen.getByRole('button', { name: 'Speichern' }));
        await waitFor(() => expect(pictures.patchPicture).toHaveBeenCalledWith('p-pizza', { label: PASTA }));
    });

    it('saving without a change closes the dialog without a request', async () => {
        const user = userEvent.setup();
        open();
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        await user.click(screen.getByRole('button', { name: 'Speichern' }));
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
        expect(pictures.patchPicture).not.toHaveBeenCalled();
    });

    it('a category past the limit is named at once and cannot be saved', async () => {
        const user = userEvent.setup();
        open();
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        const dialog = screen.getByRole('dialog');
        await user.type(within(dialog).getByRole('combobox', { name: 'Kategorie' }), 'x'.repeat(PICTURE_LIMITS.max_category + 1));
        expect(within(dialog).getByRole('alert')).toHaveTextContent(i18n.t('errors.category_too_long', { max: PICTURE_LIMITS.max_category }));
        expect(within(dialog).getByRole('button', { name: 'Speichern' })).toBeDisabled();
        expect(pictures.patchPicture).not.toHaveBeenCalled();
    });
});
