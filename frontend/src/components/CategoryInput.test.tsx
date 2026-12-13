// @vitest-environment jsdom
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import * as pictures from '../pictures';
import { ESSEN } from '../pictures.test-helper';
import CategoryInput from './CategoryInput';

vi.mock('../pictures', async (original) => ({
    ...(await original<typeof import('../pictures')>()),
    pictureCategories: vi.fn(),
}));
const pictureCategories = vi.mocked(pictures.pictureCategories);

beforeEach(() => vi.resetAllMocks());

const options = () => [...document.querySelectorAll('datalist option')].map((o) => o.getAttribute('value'));

describe('CategoryInput', () => {
    it('suggests the existing categories once the field is focused', async () => {
        const user = userEvent.setup();
        pictureCategories.mockResolvedValue({ categories: [{ name: ESSEN, count: 2 }], uncategorised: 0 });
        render(<CategoryInput label={ESSEN} value="" onChange={vi.fn()} />);
        expect(pictureCategories).not.toHaveBeenCalled();
        await user.click(screen.getByRole('combobox'));
        await waitFor(() => expect(options()).toEqual([ESSEN]));
    });

    it('no suggestions when they cannot be loaded; the field still works', async () => {
        const user = userEvent.setup();
        const onChange = vi.fn();
        pictureCategories.mockRejectedValue(new Error('offline'));
        render(<CategoryInput label={ESSEN} value="" onChange={onChange} />);
        await user.type(screen.getByRole('combobox'), 'x');
        expect(options()).toEqual([]);
        expect(onChange).toHaveBeenCalledWith('x');
    });
});
