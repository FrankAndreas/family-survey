// @vitest-environment jsdom
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as pictures from '../pictures';
import { berge, PICTURE_LIMITS, strand } from '../pictures.test-helper';
import type { FormSection } from '../sections';
import { heading } from '../sections.test-helper';
import type { FormPair } from '../surveyForm';
import PairListEditor from './PairListEditor';

vi.mock('../pictures', async (original) => ({ ...(await original<typeof import('../pictures')>()), pictureCategories: vi.fn(), uploadPicture: vi.fn() }));
beforeAll(() => i18n.changeLanguage('de'));

const filled = (key: string, id: string) => ({ key, itemId: null, a: { pictureId: id, label: id, category: '' }, b: null });
function Harness({ start, max = PICTURE_LIMITS.max_pairs, locked = false, headings = [] }: { start: FormPair[]; max?: number; locked?: boolean; headings?: FormSection[] }) {
    const [state, setState] = useState({ pairs: start, sections: headings });
    return (
        <PairListEditor
            pairs={state.pairs}
            sections={state.sections}
            maxSections={10}
            onChange={(pairs, sections) => setState({ pairs, sections })}
            limits={{ ...PICTURE_LIMITS, max_pairs: max }}
            locked={locked}
        />
    );
}
const carried = (key: string, itemId: number): FormPair => ({ ...filled(key, 'x'), itemId, b: { pictureId: 'y', label: 'y', category: '' } });
// The list's rows in order: a pair by its heading ("Paar 1"), a section by its title field's name
const rows = () =>
    screen.getAllByRole('listitem').map((li) => li.querySelector('h3')?.textContent ?? li.querySelector('input')?.getAttribute('aria-label'));
const first = (): FormPair[] => [filled('k1', 'eins'), filled('k2', 'zwei')];

describe('PairListEditor', () => {
    it('both pictures of a pair arriving together are both kept', async () => {
        const user = userEvent.setup();
        const arrivals: ((p: pictures.PictureOut) => void)[] = [];
        vi.mocked(pictures.uploadPicture).mockImplementation(() => new Promise((resolve) => arrivals.push(resolve)));
        render(<Harness start={[{ key: 'k1', itemId: null, a: null, b: null }]} />);
        const [a, b] = screen.getAllByLabelText('Datei wählen');
        await user.upload(a, new File(['x'], 'a.png', { type: 'image/png' }));
        await user.upload(b, new File(['x'], 'b.png', { type: 'image/png' }));
        await act(async () => {
            arrivals[0](strand);
            arrivals[1](berge);
        });
        expect(screen.getByLabelText('Beschriftung A')).toHaveValue(strand.label);
        expect(screen.getByLabelText('Beschriftung B')).toHaveValue(berge.label);
    });

    it('adds a pair, removes one and moves one', async () => {
        const user = userEvent.setup();
        render(<Harness start={first()} />);
        expect(screen.getAllByRole('group', { name: /^Bild A/ })).toHaveLength(2);
        await user.click(screen.getByRole('button', { name: /Paar hinzufügen/ }));
        expect(screen.getAllByRole('group', { name: /^Bild A/ })).toHaveLength(3);
        await user.click(screen.getByRole('button', { name: 'Paar 1 nach unten' }));
        expect(screen.getAllByLabelText('Beschriftung A').map((e) => (e as HTMLInputElement).value)).toEqual(['zwei', 'eins']);
        await user.click(screen.getByRole('button', { name: 'Paar 1 entfernen' }));
        expect(screen.getAllByLabelText('Beschriftung A')).toHaveLength(1);
    });

    it('the ends cannot move further, and adding stops at the limit', () => {
        render(<Harness start={first()} max={2} />);
        expect(screen.getByRole('button', { name: 'Paar 1 nach oben' })).toBeDisabled();
        expect(screen.getByRole('button', { name: 'Paar 2 nach unten' })).toBeDisabled();
        expect(screen.getByRole('button', { name: /Paar hinzufügen/ })).toBeDisabled();
    });

    it('locked (open round): no adding, removing or moving, no swapping a picture, and the hint says why', () => {
        render(<Harness start={[carried('k1', 1), carried('k2', 2)]} locked />);
        expect(screen.queryByRole('button', { name: /Paar hinzufügen/ })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /entfernen|nach oben|nach unten/ })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Bild ändern' })).not.toBeInTheDocument();
        expect(screen.getAllByRole('textbox', { name: 'Beschriftung A' })).toHaveLength(2);
        expect(screen.getByText(/lassen sich nur die Beschriftungen ändern/)).toBeInTheDocument();
    });

    it('an answered pair whose labels changed says how many will be asked again', () => {
        render(<PairListEditor pairs={first()} sections={[]} maxSections={10} onChange={() => {}} limits={PICTURE_LIMITS} answeredAfterChange={(p) => (p.key === 'k1' ? 2 : 0)} />);
        expect(screen.getAllByText(/2 haben schon geantwortet/)).toHaveLength(1);
    });

    it('a pair moved up across a heading joins the section above; a locked round can only rename headings', async () => {
        const user = userEvent.setup();
        const { unmount } = render(<Harness start={first()} headings={[heading(1)]} />);
        expect(rows()).toEqual(['Paar 1', 'Abschnitt 1', 'Paar 2']);
        await user.click(screen.getByRole('button', { name: 'Paar 2 nach oben' }));
        expect(rows()).toEqual(['Paar 1', 'Paar 2', 'Abschnitt 1']);
        unmount();
        render(<Harness start={[carried('k1', 1)]} locked headings={[heading(0, 0)]} />);
        expect(screen.getByRole('textbox', { name: 'Abschnitt 1' })).toBeEnabled();
        expect(screen.queryByRole('button', { name: /Abschnitt$/ })).not.toBeInTheDocument();
    });
});
