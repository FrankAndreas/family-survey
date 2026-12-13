import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage } from '../api';
import PictureBrowser from '../components/PictureBrowser';
import PictureEditDialog from '../components/PictureEditDialog';
import { loadPictureLimits, pictureUsage, sizeText, type PictureLimits, type PictureOut, type PictureUsage } from '../pictures';
import { CARD, ERROR, PAGE } from '../ui';

// "Meine Bilder": the collection with its search and chips; a picture opens to change its label and category or to
// delete it
export default function MyPictures() {
    const { t } = useTranslation();
    const [usage, setUsage] = useState<PictureUsage | null>(null);
    const [limits, setLimits] = useState<PictureLimits | null>(null);
    const [editing, setEditing] = useState<PictureOut | null>(null);
    const [reload, setReload] = useState(0);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        let current = true;
        Promise.all([pictureUsage(), loadPictureLimits()]).then(
            ([used, found]) => {
                if (!current) return;
                setUsage(used);
                setLimits(found);
            },
            (e: unknown) => current && setError(errorMessage(e)),
        );
        return () => {
            current = false;
        };
    }, [reload]);

    const changed = useCallback(() => setReload((n) => n + 1), []);

    return (
        <div className={`${PAGE} space-y-4`}>
            <h1 className="text-2xl font-bold">{t('pictures.mine')}</h1>
            {usage && <p className="text-muted">{t('pictures.usage', { count: usage.count, size: sizeText(usage.bytes) })}</p>}
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            <section className={`${CARD} space-y-3`} aria-label={t('pictures.mine')}>
                <PictureBrowser onPick={setEditing} reload={reload} />
            </section>
            {editing && limits && <PictureEditDialog picture={editing} limits={limits} onChanged={changed} onClose={() => setEditing(null)} />}
        </div>
    );
}
