// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { PICTURE_LIMITS } from '../pictures.test-helper';
import type { FormPair } from '../surveyForm';
import PairListEditor from './PairListEditor';

vi.mock('../pictures', async (original) => ({ ...(await original<typeof import('../pictures')>()), pictureCategories: vi.fn() }));
beforeAll(() => i18n.changeLanguage('de'));

const filled = (key: string, id: string) => ({ key, itemId: null, a: { pictureId: id, label: id, category: '' }, b: null });
function Harness({ start, max = PICTURE_LIMITS.max_pairs }: { start: FormPair[]; max?: number }) {
    const [pairs, setPairs] = useState(start);
    return <PairListEditor pairs={pairs} onChange={setPairs} limits={{ ...PICTURE_LIMITS, max_pairs: max }} />;
}
const first = (): FormPair[] => [filled('k1', 'eins'), filled('k2', 'zwei')];

describe('PairListEditor', () => {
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
});
