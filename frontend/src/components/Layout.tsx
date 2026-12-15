import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Outlet } from 'react-router-dom';
import { useAuth } from '../AuthContext';
import { hubLinks } from '../api';

export default function Layout() {
    const { t } = useTranslation();
    const { user, logout } = useAuth();
    // Where the hub is, for the way back to the tiles; outside (Cloudflare) its home address is out of reach: no link
    const [hubUrl, setHubUrl] = useState<string | null>(null);

    useEffect(() => {
        document.title = t('common.appName');
    }, [t]);

    useEffect(() => {
        let current = true;
        hubLinks()
            .then((links) => current && !links.logout_url.startsWith('/') && setHubUrl(links.login_url))
            .catch(() => undefined);
        return () => {
            current = false;
        };
    }, []);

    return (
        <div className="min-h-screen">
            {/* The first thing a keyboard reaches: past the header to the page (shown only while focused) */}
            <a
                href="#main"
                onClick={(e) => {
                    e.preventDefault();
                    document.getElementById('main')?.focus();
                }}
                className="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 focus:rounded-lg focus:bg-page focus:px-3 focus:py-2 focus:text-ink"
            >
                {t('nav.skipToContent')}
            </a>
            <header className="sticky top-0 z-10 border-b border-line bg-page/70 backdrop-blur-md">
                <div className="mx-auto flex max-w-7xl items-center gap-3 px-4 py-3">
                    <Link to="/" className="mr-auto rounded-lg text-lg font-bold hover:opacity-80">
                        <span aria-hidden>🗳️</span> <span className="bg-gradient-to-r from-accent to-accent-2 bg-clip-text text-transparent">{t('common.appName')}</span>
                    </Link>
                    {hubUrl && (
                        <a href={hubUrl} className="text-sm text-muted hover:text-ink">
                            {t('nav.hub')}
                        </a>
                    )}
                    <span className="text-sm text-muted">{user?.name}</span>
                    <button type="button" onClick={logout} className="text-sm text-muted hover:text-ink">
                        {t('nav.logout')}
                    </button>
                </div>
            </header>
            <main id="main" tabIndex={-1} className="mx-auto max-w-7xl px-4 py-6 focus:outline-none">
                <Outlet />
            </main>
        </div>
    );
}
