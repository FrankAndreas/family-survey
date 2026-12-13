import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { errorMessage } from '../api';
import { getHome, type HomeOut } from '../surveys';
import { BUTTON, BUTTON_SECONDARY, CARD, ERROR, PAGE } from '../ui';

// The status is a word and a sign, never only a colour
const STATUS_SIGN = { new: '●', submitted: '✓', check: '!' } as const;

const ROW = 'flex flex-wrap items-baseline gap-x-3 gap-y-1 rounded-lg px-2 py-3 hover:bg-hover';

// Separate from Home (which loads) so it renders from plain data
export function HomeLists({ home }: { home: HomeOut }) {
    const { t } = useTranslation();
    if (!home.to_answer.length && !home.mine.length && !home.drafts.length) {
        return (
            <div className={`${CARD} text-center`}>
                <p className="text-lg font-semibold">{t('home.emptyTitle')}</p>
                <p className="mb-4 text-muted">{t('home.empty')}</p>
                <div className="flex flex-wrap justify-center gap-2">
                    <Link to="/new" className={BUTTON}>
                        {t('home.newSurvey')}
                    </Link>
                    <Link to="/pictures" className={BUTTON_SECONDARY}>
                        {t('pictures.mine')}
                    </Link>
                </div>
            </div>
        );
    }
    return (
        <>
            {home.drafts.length > 0 && (
                <section className={CARD} aria-labelledby="drafts">
                    <h2 id="drafts" className="mb-2 text-lg font-semibold">
                        {t('home.drafts')}
                    </h2>
                    <ul>
                        {home.drafts.map((d) => (
                            <li key={d.id}>
                                <Link to={`/s/${d.id}/draft`} className={ROW}>
                                    <span className="font-medium">{d.title || t('home.untitled')}</span>
                                    <span className="ml-auto text-sm text-muted">
                                        {d.kind === 'pictures' ? t('home.draftPictures') : t('home.draftItems', { count: d.size })}
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                </section>
            )}
            {home.to_answer.length > 0 && (
                <section className={CARD} aria-labelledby="to-answer">
                    <h2 id="to-answer" className="mb-2 text-lg font-semibold">
                        {t('home.toAnswer')}
                    </h2>
                    <ul>
                        {home.to_answer.map((s) => (
                            <li key={s.id}>
                                <Link to={`/s/${s.id}`} className={ROW}>
                                    <span className="font-medium">{s.title}</span>
                                    <span className="text-sm text-muted">{t('home.from', { name: s.author.name })}</span>
                                    <span className="ml-auto text-sm">
                                        <span aria-hidden>{STATUS_SIGN[s.status]}</span> {t(`home.status.${s.status}`)}
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                </section>
            )}
            <section className={CARD} aria-labelledby="mine">
                <div className="mb-2 flex items-center justify-between gap-3">
                    <h2 id="mine" className="text-lg font-semibold">
                        {t('home.mine')}
                    </h2>
                    <div className="flex flex-wrap gap-2">
                        <Link to="/pictures" className={BUTTON_SECONDARY}>
                            {t('pictures.mine')}
                        </Link>
                        <Link to="/new" className={BUTTON}>
                            {t('home.newSurvey')}
                        </Link>
                    </div>
                </div>
                <ul>
                    {home.mine.map((s) => (
                        <li key={s.id}>
                            <Link to={`/s/${s.id}/results`} className={ROW}>
                                <span className="font-medium">{s.title}</span>
                                <span className="text-sm text-muted">
                                    {s.open
                                        ? t('home.roundProgress', { round: s.round, submitted: s.submitted, total: s.total })
                                        : t('home.round', { round: s.round })}
                                </span>
                                <span className="ml-auto text-sm">{s.open ? t('home.open') : t('home.closed')}</span>
                            </Link>
                        </li>
                    ))}
                </ul>
            </section>
        </>
    );
}

export default function Home() {
    const { t } = useTranslation();
    const [home, setHome] = useState<HomeOut | null>(null);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        let current = true;
        getHome()
            .then((found) => current && setHome(found))
            .catch((e: unknown) => current && setError(errorMessage(e)));
        return () => {
            current = false;
        };
    }, []);

    return (
        <div className={`${PAGE} space-y-4`}>
            <h1 className="text-2xl font-bold">{t('common.appName')}</h1>
            {error && (
                <p role="alert" className={ERROR}>
                    {error}
                </p>
            )}
            {!home && !error && <p className="text-muted">{t('common.loading')}</p>}
            {home && <HomeLists home={home} />}
        </div>
    );
}
