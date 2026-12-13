import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toFormState, type ImportError, type ImportResult } from '../surveyImport';
import type { Limits } from '../surveySchema';
import type { PersonOut } from '../surveys';
import { BUTTON, BUTTON_SECONDARY, CARD, ERROR, INPUT } from '../ui';
import Modal from './Modal';

type Props = {
    people: PersonOut[];
    limits: Limits;
    // The served import schema, pretty-printed: what the AI gets and what the download holds
    schemaText: string;
    onClose: () => void;
    onImport: (result: ImportResult) => void;
};

const SCHEMA_FILE = 'survey-import.schema.json';

// file.text() where the browser has it, FileReader for older Safari (the family's iPads)
function readText(file: File): Promise<string> {
    if (typeof file.text === 'function') return file.text();
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result ?? ''));
        reader.onerror = () => reject(reader.error ?? new Error('read failed'));
        reader.readAsText(file);
    });
}

// A survey from the family chat: the AI answers with JSON following the served schema, the answer is pasted here (or
// a file chosen), and the new survey's form is filled. Nothing is saved here
export default function ImportDialog({ people, limits, schemaText, onClose, onImport }: Props) {
    const { t } = useTranslation();
    const [text, setText] = useState('');
    const [errors, setErrors] = useState<ImportError[]>([]);
    // The last import with limit errors: it can still be taken and fixed in the form, where Save checks it again
    const [flawed, setFlawed] = useState<ImportResult | null>(null);
    const [fileFailed, setFileFailed] = useState(false);
    const [copied, setCopied] = useState(false);
    // Without clipboard access (plain http at home, older browsers) the text is shown selected, to copy by hand
    const [manual, setManual] = useState<string | null>(null);
    const manualBox = useRef<HTMLTextAreaElement | null>(null);
    // Selected once when it appears, not on every render: selecting moves focus, which would pull it out of the
    // answer box at each keystroke. setSelectionRange too, for iOS Safari, where select() on read-only text is ignored
    useEffect(() => {
        const el = manualBox.current;
        if (manual === null || !el) return;
        el.select();
        el.setSelectionRange(0, manual.length);
    }, [manual]);
    const max = { title_too_long: limits.maxTitle, item_too_long: limits.maxItem, too_many_items: limits.maxItems } as Partial<Record<ImportError, number>>;

    function take() {
        const result = toFormState(text, people, limits);
        setErrors(result.errors);
        setFlawed(result.state && result.errors.length > 0 ? result : null);
        if (result.errors.length === 0 && result.state) hand(result);
    }

    function hand(result: ImportResult) {
        onImport(result);
        onClose();
    }

    useEffect(() => {
        if (!copied) return;
        const hide = setTimeout(() => setCopied(false), 3000);
        return () => clearTimeout(hide);
    }, [copied]);

    async function copy() {
        const forAi = `${t('import.instruction')}\n\n${schemaText}`;
        try {
            if (!navigator.clipboard) throw new Error('no clipboard');
            await navigator.clipboard.writeText(forAi);
            setCopied(true);
            setManual(null);
        } catch {
            setCopied(false);
            setManual(forAi);
        }
    }

    function download() {
        const url = URL.createObjectURL(new Blob([schemaText], { type: 'application/json' }));
        const link = document.createElement('a');
        link.href = url;
        link.download = SCHEMA_FILE;
        // In the page and revoked a moment later: older Safari (the family's iPads) cancels the download otherwise
        document.body.appendChild(link);
        link.click();
        link.remove();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
    }

    return (
        <Modal
            label={t('import.title')}
            onClose={onClose}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} w-full max-w-lg space-y-4 bg-card`}
        >
            <h2 className="text-xl font-bold">{t('import.title')}</h2>
            <p className="text-sm text-muted">{t('import.how')}</p>
            <div className="flex flex-wrap gap-2">
                <button type="button" className={BUTTON_SECONDARY} onClick={() => void copy()}>
                    {t('import.copy')}
                </button>
                <button type="button" className={BUTTON_SECONDARY} onClick={download}>
                    {t('import.download')}
                </button>
                {copied && (
                    <span role="status" className="self-center text-sm text-success">
                        {t('import.copied')}
                    </span>
                )}
            </div>
            {manual !== null && (
                <div className="space-y-1">
                    <label htmlFor="import-manual" className="text-sm">
                        {t('import.manualLabel')}
                    </label>
                    <textarea
                        id="import-manual"
                        className={`${INPUT} h-28 font-mono text-xs`}
                        readOnly
                        value={manual}
                        ref={manualBox}
                    />
                    <p className="text-sm text-muted">{t('import.manualHint')}</p>
                </div>
            )}
            <div className="space-y-1">
                <label htmlFor="import-text" className="font-medium">
                    {t('import.textLabel')}
                </label>
                <textarea id="import-text" className={`${INPUT} h-40 font-mono text-sm`} value={text} onChange={(e) => setText(e.target.value)} data-autofocus />
            </div>
            <div className="space-y-1">
                <label htmlFor="import-file" className="text-sm">
                    {t('import.fileLabel')}
                </label>
                <input
                    id="import-file"
                    type="file"
                    accept="application/json,.json"
                    className="block text-sm"
                    onChange={(e) => {
                        const file = e.target.files?.[0];
                        // Cleared, so choosing the same file again (after fixing it) fires a change
                        e.target.value = '';
                        if (!file) return;
                        setFileFailed(false);
                        readText(file).then(setText, () => setFileFailed(true));
                    }}
                />
            </div>
            {fileFailed && (
                <p role="alert" className={ERROR}>
                    {t('import.fileFailed')}
                </p>
            )}
            {errors.length > 0 && (
                <div role="alert" className={`${ERROR} space-y-2`}>
                    <ul className="list-inside list-disc">
                        {errors.map((code) => (
                            <li key={code}>{t(`errors.${code}`, { max: max[code] })}</li>
                        ))}
                    </ul>
                    {flawed && (
                        <button type="button" className={BUTTON_SECONDARY} onClick={() => hand(flawed)}>
                            {t('import.takeAnyway')}
                        </button>
                    )}
                </div>
            )}
            <div className="flex flex-wrap gap-3">
                <button type="button" className={`${BUTTON} min-h-12`} onClick={take}>
                    {t('import.take')}
                </button>
                <button type="button" className={`${BUTTON_SECONDARY} min-h-12`} onClick={onClose}>
                    {t('form.cancel')}
                </button>
            </div>
        </Modal>
    );
}
