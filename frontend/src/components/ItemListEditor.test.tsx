// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeAll, describe, expect, it } from 'vitest';
import i18n from '../i18n';
import type { FormSection } from '../sections';
import { heading, SECTION_TITLE } from '../sections.test-helper';
import type { FormItem } from '../surveyForm';
import ItemListEditor from './ItemListEditor';

beforeAll(() => i18n.changeLanguage('de'));

const item = (key: string, text: string): FormItem => ({ key, itemId: null, text });
function Harness({ items, sections, fixed = false }: { items: FormItem[]; sections: FormSection[]; fixed?: boolean }) {
    const [state, setState] = useState({ items, sections });
    return (
        <ItemListEditor
            items={state.items}
            sections={state.sections}
            fixed={fixed}
            maxItems={30}
            maxSections={2}
            onChange={(next, nextSections) => setState({ items: next, sections: nextSections })}
        />
    );
}
// The rows in order: an item by its text, a heading as "# title"
const rows = () =>
    screen.getAllByRole('listitem').map((li) => {
        const input = li.querySelector('input')!;
        return input.getAttribute('aria-label')!.startsWith('Abschnitt') ? `# ${input.value}` : input.value;
    });

describe('ItemListEditor with sections', () => {
    it('shows each heading before its first item and moves items across it', async () => {
        const user = userEvent.setup();
        render(<Harness items={[item('a', 'Hotel'), item('b', 'Kochen')]} sections={[heading(1)]} />);
        expect(rows()).toEqual(['Hotel', `# ${SECTION_TITLE}`, 'Kochen']);
        await user.click(screen.getByRole('button', { name: 'Punkt 1 nach unten' }));
        expect(rows()).toEqual([`# ${SECTION_TITLE}`, 'Hotel', 'Kochen']);
        // The first item can still move above the first heading
        await user.click(screen.getByRole('button', { name: 'Punkt 1 nach oben' }));
        expect(rows()).toEqual(['Hotel', `# ${SECTION_TITLE}`, 'Kochen']);
    });
    it('adds a heading at the end, renames and removes it; its items stay', async () => {
        const user = userEvent.setup();
        render(<Harness items={[item('a', 'Hotel')]} sections={[]} />);
        await user.click(screen.getByRole('button', { name: '+ Abschnitt' }));
        await user.type(screen.getByRole('textbox', { name: 'Abschnitt 1' }), 'Relax');
        expect(rows()).toEqual(['Hotel', '# Relax']);
        await user.click(screen.getByRole('button', { name: 'Abschnitt 1 nach oben' }));
        expect(rows()).toEqual(['# Relax', 'Hotel']);
        await user.click(screen.getByRole('button', { name: /Abschnitt 1 entfernen/ }));
        expect(rows()).toEqual(['Hotel']);
    });
    it('removing an item keeps later headings over their items', async () => {
        const user = userEvent.setup();
        render(<Harness items={[item('a', 'Hotel'), item('b', 'Camping'), item('c', 'Kochen')]} sections={[heading(2)]} />);
        await user.click(screen.getByRole('button', { name: 'Punkt 1 entfernen' }));
        expect(rows()).toEqual(['Camping', `# ${SECTION_TITLE}`, 'Kochen']);
    });
    it('stops adding headings at the limit', async () => {
        const user = userEvent.setup();
        render(<Harness items={[item('a', 'Hotel')]} sections={[]} />);
        await user.click(screen.getByRole('button', { name: '+ Abschnitt' }));
        await user.click(screen.getByRole('button', { name: '+ Abschnitt' }));
        expect(screen.getByRole('button', { name: '+ Abschnitt' })).toBeDisabled();
    });
    it('an open round renames headings only', () => {
        render(<Harness items={[item('a', 'Hotel')]} sections={[heading(0)]} fixed />);
        expect(screen.getByRole('textbox', { name: 'Abschnitt 1' })).toBeEnabled();
        expect(screen.getByRole('button', { name: /Abschnitt 1 entfernen/ })).toBeDisabled();
        expect(screen.getByRole('button', { name: '+ Abschnitt' })).toBeDisabled();
    });
    it('a moved item keeps its row: focus stays on its button', async () => {
        const user = userEvent.setup();
        render(<Harness items={[item('a', 'Hotel'), item('b', 'Camping'), item('c', 'Kochen')]} sections={[heading(2)]} />);
        await user.click(screen.getByRole('button', { name: 'Punkt 1 nach unten' }));
        expect(rows()).toEqual(['Camping', 'Hotel', `# ${SECTION_TITLE}`, 'Kochen']);
        expect(document.activeElement).toHaveAccessibleName('Punkt 2 nach unten');
    });
});
