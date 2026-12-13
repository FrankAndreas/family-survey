import { useTranslation } from 'react-i18next';
import type { PictureOut } from '../pictures';
import { BUTTON_SECONDARY, CARD } from '../ui';
import Modal from './Modal';
import PictureBrowser from './PictureBrowser';

type Props = { onPick: (picture: PictureOut) => void; onClose: () => void };

// "Aus meinen Bildern": the owner's collection in a dialog; tapping a picture returns it
export default function PicturePicker({ onPick, onClose }: Props) {
    const { t } = useTranslation();
    return (
        <Modal
            label={t('pictures.pickerTitle')}
            onClose={onClose}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} flex max-h-full w-full max-w-3xl flex-col gap-3 overflow-y-auto bg-card`}
        >
            <h2 className="text-xl font-bold">{t('pictures.pickerTitle')}</h2>
            <PictureBrowser onPick={onPick} />
            <button type="button" className={BUTTON_SECONDARY} onClick={onClose}>
                {t('pictures.close')}
            </button>
        </Modal>
    );
}
