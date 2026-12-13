import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage } from '../api';
import { listPictures, pictureCategories, pictureUrl, type CategoriesOut, type PictureOut } from '../pictures';
import { BUTTON_SECONDARY, CARD, ERROR, INPUT } from '../ui';
import Modal from './Modal';

type Props = { onPick: (picture: PictureOut) => void; onClose: () => void };

const CHIP = 'rounded-full border px-3 py-1 text-sm min-h-9';

// "Aus meinen Bildern": the owner's collection with a label search and category chips; tapping a picture returns it
export default function PicturePicker({ onPick, onClose }: Props) {
    const { t } = useTranslation();
    const [categories, setCategories] = useState<CategoriesOut | null>(null);
    // undefined: all; '': the pictures without a category
    const [category, setCategory] = useState<string | undefined>(undefined);
    const [query, setQuery] = useState('');
    const [found, setFound] = useState<PictureOut[] | null>(null);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        pictureCategories().then(setCategories, (e: unknown) => setError(errorMessage(e)));
    }, []);

    useEffect(() => {
        let current = true;
        listPictures({ category, q: query.trim() || undefined }).then(
            (list) => current && setFound(list),
            (e: unknown) => current && setError(errorMessage(e)),
        );
        return () => {
            current = false;
        };
    }, [category, query]);

    const total = categories ? categories.categories.reduce((sum, c) => sum + c.count, categories.uncategorised) : null;
    const chip = (key: string, value: string | undefined, text: string) => (
        <button
            key={key}
            type="button"
            aria-pressed={category === value}
            className={`${CHIP} ${category === value ? 'border-accent bg-hover text-ink' : 'border-line text-ink hover:bg-hover'}`}
            onClick={() => setCategory(value)}
        >
            {text}
        </button>
    );

    return (
        <Modal
            label={t('pictures.pickerTitle')}
            onClose={onClose}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} flex max-h-full w-full max-w-3xl flex-col gap-3 overflow-y-auto bg-card`}
        >
            <h2 className="text-xl font-bold">{t('pictures.pickerTitle')}</h2>
            <input
                type="search"
                className={INPUT}
                aria-label={t('pictures.search')}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                data-autofocus
            />
            {categories && (
                <div className="flex flex-wrap gap-2">
                    {chip('all', undefined, `${t('pictures.all')} (${total})`)}
                    {categories.categories.map((c) => chip(`c-${c.name}`, c.name, `${c.name} (${c.count})`))}
                    {categories.uncategorised > 0 && chip('none', '', `${t('pictures.uncategorised')} (${categories.uncategorised})`)}
                </div>
            )}
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            {found && found.length === 0 && <p className="text-muted">{t('pictures.none')}</p>}
            <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                {(found ?? []).map((picture) => (
                    <li key={picture.id}>
                        <button type="button" className="w-full space-y-1 text-left" onClick={() => onPick(picture)}>
                            <img src={pictureUrl(picture.id, 'thumb')} alt="" className="aspect-square w-full rounded-lg object-cover" />
                            <span className="block truncate text-sm">{picture.label || t('pictures.unnamed')}</span>
                        </button>
                    </li>
                ))}
            </ul>
            <button type="button" className={BUTTON_SECONDARY} onClick={onClose}>
                {t('pictures.close')}
            </button>
        </Modal>
    );
}
