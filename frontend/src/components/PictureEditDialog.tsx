import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage } from '../api';
import { deletePicture, patchPicture, pictureUrl, type PictureLimits, type PictureOut } from '../pictures';
import { BUTTON, BUTTON_DANGER, BUTTON_SECONDARY, CARD, ERROR, INPUT } from '../ui';
import CategoryInput from './CategoryInput';
import Modal from './Modal';

type Props = {
    picture: PictureOut;
    limits: PictureLimits;
    // The collection changed (saved or deleted): the page loads it again
    onChanged: () => void;
    onClose: () => void;
};

// One picture of the collection: its label and category to change, and the way to delete it (a used picture says in
// how many surveys instead; an unused one asks first)
export default function PictureEditDialog({ picture, limits, onChanged, onClose }: Props) {
    const { t } = useTranslation();
    const [label, setLabel] = useState(picture.label);
    const [category, setCategory] = useState(picture.category);
    const [confirming, setConfirming] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const inUse = picture.uses > 0;

    async function run(action: () => Promise<unknown>) {
        setBusy(true);
        setError(null);
        try {
            await action();
            onChanged();
            onClose();
        } catch (e) {
            setError(errorMessage(e));
            setBusy(false);
        }
    }

    const categoryTooLong = [...category.trim()].length > limits.max_category;

    function save(e: FormEvent) {
        e.preventDefault();
        if (categoryTooLong) return;
        // Only what changed: sending the category unchanged would turn a second spelling ("ferien") into the first one
        const body: { label?: string; category?: string } = {};
        if (label !== picture.label) body.label = label;
        if (category.trim() !== picture.category) body.category = category;
        if (body.label === undefined && body.category === undefined) {
            onClose();
            return;
        }
        void run(() => patchPicture(picture.id, body));
    }

    return (
        <Modal
            label={t('pictures.editTitle')}
            onClose={onClose}
            onSubmit={save}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} flex max-h-full w-full max-w-md flex-col gap-3 overflow-y-auto bg-card`}
        >
            <h2 className="text-xl font-bold">{t('pictures.editTitle')}</h2>
            <img src={pictureUrl(picture.id, 'thumb')} alt="" className="mx-auto max-h-48 rounded-lg object-contain" />
            <input
                className={INPUT}
                aria-label={t('pictures.editLabel')}
                maxLength={limits.max_label}
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                data-autofocus
            />
            <CategoryInput label={t('pictures.editCategory')} value={category} onChange={setCategory} />
            {categoryTooLong && (
                <p role="alert" className={ERROR}>
                    {t('errors.category_too_long', { max: limits.max_category })}
                </p>
            )}
            <p className="text-sm text-muted">{inUse ? t('pictures.inSurveys', { count: picture.uses }) : t('pictures.unused')}</p>
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            {confirming ? (
                <div className="space-y-2">
                    <p>{t('pictures.confirmDelete')}</p>
                    <div className="flex flex-wrap gap-2">
                        <button type="button" className={BUTTON_DANGER} disabled={busy} onClick={() => void run(() => deletePicture(picture.id))}>
                            {t('pictures.deleteNow')}
                        </button>
                        <button type="button" className={BUTTON_SECONDARY} onClick={() => setConfirming(false)}>
                            {t('pictures.cancel')}
                        </button>
                    </div>
                </div>
            ) : (
                <div className="flex flex-wrap gap-2">
                    <button type="submit" className={BUTTON} disabled={busy || categoryTooLong}>
                        {t('pictures.save')}
                    </button>
                    <button type="button" className={BUTTON_SECONDARY} onClick={onClose}>
                        {t('pictures.cancel')}
                    </button>
                    <button type="button" className={`${BUTTON_DANGER} ml-auto`} disabled={inUse || busy} onClick={() => setConfirming(true)}>
                        {t('pictures.delete')}
                    </button>
                </div>
            )}
        </Modal>
    );
}
