import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage } from '../api';
import { listPictures, pictureCategories, pictureUrl, type CategoriesOut, type PictureOut } from '../pictures';
import { ERROR, INPUT } from '../ui';

type Props = {
    onPick: (picture: PictureOut) => void;
    // Changes when the collection did (a picture edited or deleted): the list and chips load again
    reload?: number;
};

const CHIP = 'rounded-full border px-3 py-1 text-sm min-h-9';

// The owner's collection: a label search, category chips with counts and a grid of thumbnails (newest first). Shared by
// the picker in a slot and the "Meine Bilder" page; tapping a picture hands it to onPick
export default function PictureBrowser({ onPick, reload = 0 }: Props) {
    const { t } = useTranslation();
    const [categories, setCategories] = useState<CategoriesOut | null>(null);
    // undefined: all; '': the pictures without a category
    const [category, setCategory] = useState<string | undefined>(undefined);
    const [query, setQuery] = useState('');
    const [found, setFound] = useState<PictureOut[] | null>(null);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        let current = true;
        pictureCategories().then(
            (list) => {
                if (!current) return;
                setError(null);
                setCategories(list);
                // The chosen category is gone (its last picture moved or was deleted): back to all
                setCategory((chosen) => (chosen && !list.categories.some((c) => c.name === chosen) ? undefined : chosen));
            },
            (e: unknown) => current && setError(errorMessage(e)),
        );
        return () => {
            current = false;
        };
    }, [reload]);

    useEffect(() => {
        let current = true;
        listPictures({ category, q: query.trim() || undefined }).then(
            (list) => {
                if (!current) return;
                // A load that works again clears the error of one that failed
                setError(null);
                setFound(list);
            },
            (e: unknown) => current && setError(errorMessage(e)),
        );
        return () => {
            current = false;
        };
    }, [category, query, reload]);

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
        <>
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
        </>
    );
}
