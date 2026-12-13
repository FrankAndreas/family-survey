// @vitest-environment jsdom
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as pictures from '../pictures';
import { berge, pizza, strand } from '../pictures.test-helper';
import { failure } from '../pages/Answer.test-helper';
import PicturePicker from './PicturePicker';

vi.mock('../pictures', async (original) => ({
    ...(await original<typeof import('../pictures')>()),
    listPictures: vi.fn(),
    pictureCategories: vi.fn(),
}));
const listPictures = vi.mocked(pictures.listPictures);

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(pictures.pictureCategories).mockResolvedValue({ categories: [{ name: 'Ferien', count: 2 }], uncategorised: 1 });
    listPictures.mockImplementation(async ({ category, q }) =>
        [strand, berge, pizza]
            .filter((p) => category === undefined || p.category === category)
            .filter((p) => !q || p.label.toLowerCase().includes(q.toLowerCase())),
    );
});

const open = () => {
    const onPick = vi.fn();
    const onClose = vi.fn();
    render(<PicturePicker onPick={onPick} onClose={onClose} />);
    return { onPick, onClose };
};

describe('PicturePicker', () => {
    it('shows every picture and the chips with their counts', async () => {
        open();
        expect(await screen.findByRole('button', { name: 'Strand' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Pizza' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Ferien (2)' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Ohne Kategorie (1)' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Alle (3)' })).toHaveAttribute('aria-pressed', 'true');
    });

    it('a category chip filters, "Ohne Kategorie" asks for the empty category', async () => {
        const user = userEvent.setup();
        open();
        await screen.findByRole('button', { name: 'Pizza' });
        await user.click(screen.getByRole('button', { name: 'Ferien (2)' }));
        await waitFor(() => expect(screen.queryByRole('button', { name: 'Pizza' })).not.toBeInTheDocument());
        expect(screen.getByRole('button', { name: 'Berge' })).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: 'Ohne Kategorie (1)' }));
        expect(listPictures).toHaveBeenLastCalledWith({ category: '', q: undefined });
        await screen.findByRole('button', { name: 'Pizza' });
        expect(screen.queryByRole('button', { name: 'Berge' })).not.toBeInTheDocument();
    });

    it('the search filters by label', async () => {
        const user = userEvent.setup();
        open();
        await screen.findByRole('button', { name: 'Pizza' });
        await user.type(screen.getByRole('searchbox', { name: 'Nach Beschriftung suchen' }), 'ber');
        await waitFor(() => expect(screen.queryByRole('button', { name: 'Pizza' })).not.toBeInTheDocument());
        expect(screen.getByRole('button', { name: 'Berge' })).toBeInTheDocument();
    });

    it('tapping a picture returns it', async () => {
        const user = userEvent.setup();
        const { onPick } = open();
        await user.click(await screen.findByRole('button', { name: 'Strand' }));
        expect(onPick).toHaveBeenCalledWith(strand);
    });

    it('closes', async () => {
        const user = userEvent.setup();
        const { onClose } = open();
        await screen.findByRole('button', { name: 'Pizza' });
        await user.click(screen.getByRole('button', { name: 'Schliessen' }));
        expect(onClose).toHaveBeenCalled();
    });
    it('an error from a failed load goes away once a load works again', async () => {
        const user = userEvent.setup();
        listPictures.mockRejectedValueOnce(failure(500, 'internal'));
        open();
        expect(await screen.findByRole('alert')).toBeInTheDocument();
        await user.type(screen.getByRole('searchbox'), 'str');
        expect(await screen.findByRole('button', { name: 'Strand' })).toBeInTheDocument();
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    });
});
