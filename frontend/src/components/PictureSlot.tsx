import { useEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage } from '../api';
import {
    megabytes,
    patchPicture,
    pictureError,
    pictureFromLink,
    pictureUrl,
    uploadPicture,
    type PictureLimits,
    type PictureOut,
} from '../pictures';
import type { SlotValue } from '../surveyForm';
import { BUTTON_SECONDARY, ERROR, INPUT } from '../ui';
import CategoryInput from './CategoryInput';
import PicturePicker from './PicturePicker';

type Props = {
    value: SlotValue | null;
    onChange: (value: SlotValue | null) => void;
    limits: PictureLimits;
    side: 'A' | 'B';
    pairNumber: number;
    // The picture came with the round (edit, send again): its collection label and category aren't known here, so
    // neither is saved to the picture from this slot until another picture is taken
    carried?: boolean;
    // In an open round the picture can't be swapped, only its label changed
    locked?: boolean;
};

const size = (text: string) => [...text].length;
const asValue = (p: PictureOut): SlotValue => ({ pictureId: p.id, label: p.label, category: p.category });

// One side of a pair. Empty: the four ways to add a picture (file, paste, link, my pictures); filled: the picture
// with its label and category. The picture's own label and category (as saved in the collection) are kept apart from
// the slot's label: a label typed in is saved to the picture only if it had none, a category always is
export default function PictureSlot({ value, onChange, limits, side, pairNumber, carried = false, locked = false }: Props) {
    const { t } = useTranslation();
    const [busy, setBusy] = useState(false);
    // Also between a click and the next render: one upload at a time, whichever way it was started
    const running = useRef(false);
    const [error, setError] = useState<string | null>(null);
    const [link, setLink] = useState('');
    const [picking, setPicking] = useState(false);
    const [fromRound, setFromRound] = useState(carried && value !== null);
    // The picture's label and category in the collection; null: not known (the picture came with the form)
    const saved = useRef<{ label: string | null; category: string | null }>({ label: null, category: null });
    // The newest value, for a save that finishes after more typing
    const latest = useRef(value);
    // The newest onChange too: a request ends after the other slot of the pair may have changed the form
    const latestChange = useRef(onChange);
    useEffect(() => {
        latest.current = value;
        latestChange.current = onChange;
    });

    function take(picture: PictureOut) {
        saved.current = { label: picture.label, category: picture.category };
        setFromRound(false);
        setError(null);
        latestChange.current(asValue(picture));
    }

    async function run(request: () => Promise<PictureOut>) {
        if (running.current) return;
        running.current = true;
        setBusy(true);
        setError(null);
        try {
            take(await request());
        } catch (e) {
            setError(pictureError(e, limits));
        } finally {
            running.current = false;
            setBusy(false);
        }
    }

    function tooBig(file: File | Blob): boolean {
        if (file.size <= limits.max_upload_bytes) return false;
        setError(t('errors.picture_too_big', { max: megabytes(limits.max_upload_bytes) }));
        return true;
    }

    function chosen(input: HTMLInputElement) {
        const file = input.files?.[0];
        // Emptied, so choosing the same file again (after fixing it) is a change too
        input.value = '';
        if (file && !tooBig(file)) void run(() => uploadPicture(file));
    }

    function pasted(event: ClipboardEvent) {
        // Only into an empty slot: a filled one is emptied with "Bild ändern" first, so a stray paste never swaps
        // the picture (and a locked one keeps its picture anyway)
        if (locked || value !== null || running.current) return;
        const item = [...event.clipboardData.items].find((i) => i.kind === 'file' && i.type.startsWith('image/'));
        const file = item?.getAsFile();
        if (!file) return;
        event.preventDefault();
        if (!tooBig(file)) void run(() => uploadPicture(file, ''));
    }

    const fetchLink = () => {
        if (link.trim() && !running.current) void run(() => pictureFromLink(link.trim()));
    };
    const linkKey = (event: KeyboardEvent) => {
        // Enter here takes the link, not the whole form
        if (event.key !== 'Enter') return;
        event.preventDefault();
        fetchLink();
    };

    async function save(body: { label?: string; category?: string }, apply: (p: PictureOut) => SlotValue) {
        const pictureId = value!.pictureId;
        try {
            const updated = await patchPicture(pictureId, body);
            // Meanwhile the slot may hold another picture: the answer is about the old one, so it changes nothing here
            if (latest.current?.pictureId !== pictureId) return;
            saved.current = { label: updated.label, category: updated.category };
            latestChange.current(apply(updated));
        } catch (e) {
            if (latest.current?.pictureId === pictureId) setError(errorMessage(e));
        }
    }

    function labelDone() {
        const label = value!.label.trim();
        if (saved.current.label === '' && label && size(label) <= limits.max_label)
            void save({ label }, () => latest.current!);
    }

    function categoryDone() {
        const category = value!.category.trim();
        if (category === saved.current.category || size(category) > limits.max_category) return;
        // The backend joins spellings ("ferien" to "Ferien"): the slot shows the one it answers with
        void save({ category }, (p) => ({ ...latest.current!, category: p.category }));
    }

    const sideName = { side };
    return (
        <div
            role="group"
            aria-label={t('pictures.slot', { side, n: pairNumber })}
            tabIndex={0}
            onPaste={pasted}
            className="space-y-2 rounded-lg border border-line p-3 focus:outline-none focus:ring-2 focus:ring-accent"
        >
            {value ? (
                <>
                    <img
                        src={pictureUrl(value.pictureId, 'thumb')}
                        alt={t('pictures.alt', sideName)}
                        className="aspect-square w-full rounded-lg object-cover"
                    />
                    <input
                        className={INPUT}
                        aria-label={t('pictures.label', sideName)}
                        value={value.label}
                        onChange={(e) => onChange({ ...value, label: e.target.value })}
                        onBlur={labelDone}
                    />
                    {!fromRound && (
                        <CategoryInput
                            label={t('pictures.category', sideName)}
                            value={value.category}
                            onChange={(category) => onChange({ ...value, category })}
                            onBlur={categoryDone}
                        />
                    )}
                    {!locked && (
                        <button type="button" className={BUTTON_SECONDARY} onClick={() => onChange(null)}>
                            {t('pictures.change')}
                        </button>
                    )}
                </>
            ) : (
                <>
                    <div className="flex flex-wrap gap-2">
                        <label className={`${BUTTON_SECONDARY} cursor-pointer focus-within:ring-2 focus-within:ring-accent`}>
                            {t('pictures.chooseFile')}
                            <input type="file" accept="image/*" className="sr-only" onChange={(e) => chosen(e.target)} disabled={busy} />
                        </label>
                        <button type="button" className={BUTTON_SECONDARY} disabled={busy} onClick={() => setPicking(true)}>
                            {t('pictures.fromCollection')}
                        </button>
                    </div>
                    <div className="flex gap-2">
                        <input
                            className={INPUT}
                            aria-label={t('pictures.linkLabel')}
                            inputMode="url"
                            value={link}
                            onChange={(e) => setLink(e.target.value)}
                            onKeyDown={linkKey}
                        />
                        <button type="button" className={BUTTON_SECONDARY} disabled={busy || !link.trim()} onClick={fetchLink}>
                            {t('pictures.linkTake')}
                        </button>
                    </div>
                    <p className="text-sm text-muted">{t('pictures.pasteHint')}</p>
                </>
            )}
            {busy && (
                <p role="status" className="text-sm text-muted">
                    {t('pictures.busy')}
                </p>
            )}
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            {picking && (
                <PicturePicker
                    onClose={() => setPicking(false)}
                    onPick={(picture) => {
                        setPicking(false);
                        take(picture);
                    }}
                />
            )}
        </div>
    );
}
