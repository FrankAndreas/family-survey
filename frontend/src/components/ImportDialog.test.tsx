// @vitest-environment jsdom
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { family, fenced, ferien } from '../surveyImport.test-helper';
import { LIMITS } from '../surveySchema.test-helper';
import ImportDialog from './ImportDialog';

beforeAll(() => i18n.changeLanguage('de'));
afterEach(() => vi.restoreAllMocks());

const SCHEMA = '{\n  "$id": "family-survey/survey-import/v1"\n}';

function open(onImport = vi.fn()) {
    render(<ImportDialog people={family} limits={LIMITS} schemaText={SCHEMA} onClose={vi.fn()} onImport={onImport} />);
    return onImport;
}
const box = () => screen.getByLabelText('Antwort der KI oder JSON');

describe('ImportDialog', () => {
    it('takes a pasted chat answer and hands over the filled form', async () => {
        const onImport = open();
        fireEvent.change(box(), { target: { value: fenced(ferien) } });
        await userEvent.click(screen.getByRole('button', { name: 'Übernehmen' }));
        expect(onImport).toHaveBeenCalledTimes(1);
        const result = onImport.mock.calls[0][0];
        expect(result.state.title).toBe('Ferien');
        expect(result.unknownNames).toEqual(['Oma']);
    });

    it('says what is wrong and keeps the text', async () => {
        const onImport = open();
        fireEvent.change(box(), { target: { value: 'Keine Ahnung' } });
        await userEvent.click(screen.getByRole('button', { name: 'Übernehmen' }));
        expect(screen.getByRole('alert')).toHaveTextContent('Darin ist kein JSON zu finden.');
        expect(box()).toHaveValue('Keine Ahnung');
        expect(onImport).not.toHaveBeenCalled();
    });

    it('shows limit errors with the number and does not hand over', async () => {
        const onImport = open();
        fireEvent.change(box(), { target: { value: JSON.stringify({ title: 'T', items: ['x'.repeat(201)] }) } });
        await userEvent.click(screen.getByRole('button', { name: 'Übernehmen' }));
        expect(screen.getByRole('alert')).toHaveTextContent('höchstens 200 Zeichen');
        expect(onImport).not.toHaveBeenCalled();
    });

    it('with limit errors, offers to take it anyway and fix it in the form', async () => {
        const onImport = open();
        fireEvent.change(box(), { target: { value: JSON.stringify({ title: 'T', items: ['x'.repeat(201)] }) } });
        await userEvent.click(screen.getByRole('button', { name: 'Übernehmen' }));
        await userEvent.click(screen.getByRole('button', { name: 'Trotzdem übernehmen' }));
        expect(onImport).toHaveBeenCalledTimes(1);
        expect(onImport.mock.calls[0][0].errors).toEqual(['item_too_long']);
        expect(onImport.mock.calls[0][0].state.items[0].text).toBe('x'.repeat(201));
    });

    it('does not offer to take it anyway when there is nothing to take', async () => {
        open();
        fireEvent.change(box(), { target: { value: 'Keine Ahnung' } });
        await userEvent.click(screen.getByRole('button', { name: 'Übernehmen' }));
        expect(screen.queryByRole('button', { name: 'Trotzdem übernehmen' })).toBeNull();
    });

    it('says so when a file cannot be read', async () => {
        open();
        const file = new File(['x'], 'kaputt.json');
        Object.defineProperty(file, 'text', { value: () => Promise.reject(new Error('gone')) });
        fireEvent.change(screen.getByLabelText('JSON-Datei wählen'), { target: { files: [file] } });
        expect(await screen.findByRole('alert')).toHaveTextContent('Die Datei konnte nicht gelesen werden.');
    });

    it('can take the same file again after it was chosen', async () => {
        open();
        const input = screen.getByLabelText('JSON-Datei wählen') as HTMLInputElement;
        // What a browser holds after a choice; while it stays, choosing the same file again fires no change
        let chosen = 'C:\\fakepath\\umfrage.json';
        Object.defineProperty(input, 'value', { configurable: true, get: () => chosen, set: (v: string) => (chosen = v) });
        const file = new File([ferien], 'umfrage.json');
        Object.defineProperty(file, 'text', { value: async () => ferien });
        fireEvent.change(input, { target: { files: [file] } });
        await waitFor(() => expect(box()).toHaveValue(ferien));
        expect(chosen).toBe('');
    });

    it('a chosen file fills the box', async () => {
        open();
        const file = new File([ferien], 'umfrage.json', { type: 'application/json' });
        // jsdom's File can't be read (neither text() nor FileReader finishes): give it what a browser's has
        Object.defineProperty(file, 'text', { value: async () => ferien });
        fireEvent.change(screen.getByLabelText('JSON-Datei wählen'), { target: { files: [file] } });
        // Not findByDisplayValue: its default matching squeezes the spaces in "  lena "
        await waitFor(() => expect(box()).toHaveValue(ferien));
    });

    it('copies the instruction and the schema for the AI', async () => {
        const writeText = vi.fn().mockResolvedValue(undefined);
        Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
        open();
        await userEvent.click(screen.getByRole('button', { name: 'Für die KI kopieren' }));
        expect(writeText).toHaveBeenCalledWith(
            `Erstelle aus unserem Gespräch eine Umfrage als JSON nach diesem Schema. Antworte nur mit dem JSON.\n\n${SCHEMA}`,
        );
        expect(await screen.findByText('Kopiert.')).toBeInTheDocument();
    });

    it('"Kopiert." goes away after a few seconds', async () => {
        // Only the timers the dialog uses: React's own scheduling stays real, so nothing races the clock
        vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
        Object.defineProperty(navigator, 'clipboard', { value: { writeText: vi.fn().mockResolvedValue(undefined) }, configurable: true });
        open();
        await act(async () => {
            fireEvent.click(screen.getByRole('button', { name: 'Für die KI kopieren' }));
        });
        expect(screen.getByText('Kopiert.')).toBeInTheDocument();
        act(() => {
            vi.advanceTimersByTime(4000);
        });
        expect(screen.queryByText('Kopiert.')).toBeNull();
        vi.useRealTimers();
    });

    it('without clipboard access, shows the text selected to copy by hand', async () => {
        Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true });
        open();
        // fireEvent, not userEvent: userEvent brings its own clipboard, which is what this test takes away
        fireEvent.click(screen.getByRole('button', { name: 'Für die KI kopieren' }));
        const manual = (await screen.findByLabelText('Zum Kopieren markiert')) as HTMLTextAreaElement;
        expect(manual.value).toContain(SCHEMA);
        expect(manual).toHaveAttribute('readonly');
        expect(screen.getByText(/von Hand kopieren/)).toBeInTheDocument();
    });

    it('selects the copy-by-hand text once, so typing in the answer box keeps working', async () => {
        Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true });
        const select = vi.spyOn(HTMLTextAreaElement.prototype, 'select');
        open();
        fireEvent.click(screen.getByRole('button', { name: 'Für die KI kopieren' }));
        await screen.findByLabelText('Zum Kopieren markiert');
        const before = select.mock.calls.length;
        expect(before).toBeGreaterThan(0);
        fireEvent.change(box(), { target: { value: '{' } });
        fireEvent.change(box(), { target: { value: '{"' } });
        expect(select.mock.calls.length).toBe(before);
    });

    it('keeps the download link alive until the browser has started the download', async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true });
        const revokeObjectURL = vi.fn();
        Object.assign(URL, { createObjectURL: vi.fn(() => 'blob:schema'), revokeObjectURL });
        let connected = false;
        vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
            connected = this.isConnected;
        });
        open();
        fireEvent.click(screen.getByRole('button', { name: 'Schema herunterladen' }));
        // Older Safari cancels a download whose link isn't in the page or whose URL is revoked at once
        expect(connected).toBe(true);
        expect(revokeObjectURL).not.toHaveBeenCalled();
        vi.advanceTimersByTime(1500);
        expect(revokeObjectURL).toHaveBeenCalledWith('blob:schema');
        vi.useRealTimers();
    });

    it('downloads the schema as survey-import.schema.json', async () => {
        const createObjectURL = vi.fn(() => 'blob:schema');
        Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() });
        const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
        open();
        await userEvent.click(screen.getByRole('button', { name: 'Schema herunterladen' }));
        const blob = (createObjectURL.mock.calls[0] as unknown as [Blob])[0];
        expect(blob.type).toBe('application/json');
        expect(await blob.text()).toBe(SCHEMA);
        const link = click.mock.instances[0] as unknown as HTMLAnchorElement;
        expect(link.download).toBe('survey-import.schema.json');
    });
});
