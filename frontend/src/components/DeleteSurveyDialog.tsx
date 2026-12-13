import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { BUTTON_DANGER, BUTTON_SECONDARY, CARD } from '../ui';
import Modal from './Modal';

type Props = {
    // The survey's pictures that no other survey uses; the box shows only when there are some
    onlyHere: number | null;
    onConfirm: (deletePictures: boolean) => void;
    onCancel: () => void;
};

// The confirmation before a survey is deleted, with the choice to delete its own pictures too (unticked: they stay)
export default function DeleteSurveyDialog({ onlyHere, onConfirm, onCancel }: Props) {
    const { t } = useTranslation();
    const [pictures, setPictures] = useState(false);
    const label = t('results.delete');
    return (
        <Modal
            label={label}
            onClose={onCancel}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} w-full max-w-sm space-y-4 bg-card`}
        >
            <p>{t('results.confirmDelete')}</p>
            {onlyHere !== null && onlyHere > 0 && (
                <label className="flex items-start gap-2">
                    <input type="checkbox" className="mt-1" checked={pictures} onChange={(e) => setPictures(e.target.checked)} />
                    {t('results.deletePictures', { count: onlyHere })}
                </label>
            )}
            <div className="flex flex-wrap gap-2">
                <button type="button" className={BUTTON_DANGER} onClick={() => onConfirm(pictures)}>
                    {t('results.deleteNow')}
                </button>
                <button type="button" data-autofocus className={BUTTON_SECONDARY} onClick={onCancel}>
                    {t('form.cancel')}
                </button>
            </div>
        </Modal>
    );
}
