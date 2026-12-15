import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { errorMessage } from '../api';
import { getHome, type HomeOut } from '../surveys';
import { BUTTON, BUTTON_SECONDARY, CARD, ERROR, PAGE } from '../ui';

// What the start page says when it is reached from starting a survey or sending answers
export type HomeNotice = { notice: 'started'; title: string } | { notice: 'sent'; title: string; author: string };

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
                <p className="text-muted">{t('home.empty')}</p>
            </div>
        );
    }
    // A survey the person wrote and takes part in is shown once, among their own, with their answer's status
    const mineIds = new Set(home.mine.map((s) => s.id));
    const myStatus = new Map(home.to_answer.filter((s) => mineIds.has(s.id)).map((s) => [s.id, s.status]));
    const fromOthers = home.to_answer.filter((s) => !mineIds.has(s.id));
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
            {fromOthers.length > 0 && (
                <section className={CARD} aria-labelledby="to-answer">
                    <h2 id="to-answer" className="mb-2 text-lg font-semibold">
                        {t('home.toAnswer')}
                    </h2>
                    <ul>
                        {fromOthers.map((s) => (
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
            {home.mine.length > 0 && (
                <section className={CARD} aria-labelledby="mine">
                    <h2 id="mine" className="mb-2 text-lg font-semibold">
                        {t('home.mine')}
                    </h2>
                    <ul>
                        {home.mine.map((s) => {
                            const status = myStatus.get(s.id);
                            return (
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
                                    {status && (
                                        <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1 px-2 pb-3">
                                            <span className="text-sm">
                                                {t('home.yourAnswer')} <span aria-hidden>{STATUS_SIGN[status]}</span> {t(`home.status.${status}`)}
                                            </span>
                                            <Link to={`/s/${s.id}`} className={BUTTON_SECONDARY}>
                                                {t('home.answer')}
                                            </Link>
                                        </div>
                                    )}
                                </li>
                            );
                        })}
                    </ul>
                </section>
            )}
        </>
    );
}

export default function Home() {
    const { t } = useTranslation();
    const location = useLocation();
    const navigate = useNavigate();
    // Shown once: a reload or coming back later doesn't repeat it
    const [notice] = useState(() => location.state as HomeNotice | null);
    useEffect(() => {
        if (location.state) void navigate('.', { replace: true, state: null });
    }, [location.state, navigate]);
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
            <div className="flex flex-wrap items-center justify-between gap-3">
                <h1 className="text-2xl font-bold">{t('common.appName')}</h1>
                <div className="flex flex-wrap gap-2">
                    <Link to="/pictures" className={BUTTON_SECONDARY}>
                        {t('pictures.mine')}
                    </Link>
                    <Link to="/new" className={BUTTON}>
                        {t('home.newSurvey')}
                    </Link>
                </div>
            </div>
            {notice && (
                <p role="status" className="rounded-lg border border-success/30 bg-success/15 p-3 text-sm">
                    {notice.notice === 'started' ? t('home.started', { title: notice.title }) : t('home.sent', { title: notice.title, author: notice.author })}
                </p>
            )}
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
