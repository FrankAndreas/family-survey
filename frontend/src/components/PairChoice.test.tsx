// @vitest-environment jsdom
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { strandBerge, unlabelled } from '../pages/Pictures.test-helper';
import PairChoice from './PairChoice';

beforeAll(() => i18n.changeLanguage('de'));

const onChange = vi.fn();
function Harness({ item = strandBerge, start }: { item?: typeof strandBerge; start?: 'a' | 'b' }) {
    const [value, setValue] = useState<'a' | 'b' | undefined>(start);
    return (
        <PairChoice
            item={item}
            number={1}
            value={value}
            onChange={(v) => {
                onChange(v);
                setValue(v);
            }}
        />
    );
}

describe('PairChoice', () => {
    it('is a radio group named after the pair, with the labels as the names of the pictures', () => {
        render(<Harness />);
        const group = screen.getByRole('radiogroup', { name: 'Paar 1: Strand oder Berge' });
        expect(within(group).getAllByRole('radio').map((r) => r.getAttribute('aria-label') ?? r.textContent)).toEqual(['Strand', 'Berge']);
    });

    it('a pair without labels says Bild A and Bild B', () => {
        render(<Harness item={unlabelled} />);
        expect(screen.getByRole('radiogroup', { name: 'Paar 1' })).toBeInTheDocument();
        expect(screen.getByRole('radio', { name: 'Bild A' })).toBeInTheDocument();
        expect(screen.getByRole('radio', { name: 'Bild B' })).toBeInTheDocument();
    });

    it('a click selects, a click on the chosen one keeps it', async () => {
        const user = userEvent.setup();
        render(<Harness />);
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveAttribute('aria-checked', 'false');
        await user.click(screen.getByRole('radio', { name: 'Strand' }));
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveAttribute('aria-checked', 'true');
        await user.click(screen.getByRole('radio', { name: 'Strand' }));
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByRole('radio', { name: 'Berge' })).toHaveAttribute('aria-checked', 'false');
    });

    it('the arrow keys move the choice', async () => {
        const user = userEvent.setup();
        render(<Harness start="a" />);
        screen.getByRole('radio', { name: 'Strand' }).focus();
        await user.keyboard('{ArrowRight}');
        expect(screen.getByRole('radio', { name: 'Berge' })).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByRole('radio', { name: 'Berge' })).toHaveFocus();
        await user.keyboard('{ArrowLeft}');
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveAttribute('aria-checked', 'true');
    });

    it('at the ends the arrow keys keep the choice and the focus; with no choice yet they choose', async () => {
        const user = userEvent.setup();
        const { unmount } = render(<Harness start="b" />);
        screen.getByRole('radio', { name: 'Berge' }).focus();
        await user.keyboard('{ArrowRight}{ArrowDown}');
        expect(screen.getByRole('radio', { name: 'Berge' })).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByRole('radio', { name: 'Berge' })).toHaveFocus();
        unmount();
        render(<Harness />);
        screen.getByRole('radio', { name: 'Strand' }).focus();
        await user.keyboard('{ArrowLeft}');
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveFocus();
    });

    it('the magnifiers are not part of the radio group: the group holds only the two pictures', () => {
        render(<Harness />);
        const group = screen.getByRole('radiogroup');
        expect(within(group).queryAllByRole('button')).toHaveLength(0);
        expect(within(group).getAllByRole('radio')).toHaveLength(2);
        expect(screen.getAllByRole('button', { name: /gross anzeigen$/ })).toHaveLength(2);
    });

    it('the magnifier opens the picture large, Escape closes it', async () => {
        const user = userEvent.setup();
        render(<Harness />);
        await user.click(screen.getByRole('button', { name: 'Strand gross anzeigen' }));
        const dialog = screen.getByRole('dialog');
        expect(within(dialog).getByRole('img')).toHaveAttribute('src', '/api/pictures/p-strand');
        await user.keyboard('{Escape}');
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
        // Looking did not choose
        expect(screen.getByRole('radio', { name: 'Strand' })).toHaveAttribute('aria-checked', 'false');
    });
});
