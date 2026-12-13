import { renderToStaticMarkup } from 'react-dom/server';
import { StaticRouter } from 'react-router-dom';
import { beforeAll, describe, expect, it } from 'vitest';
import { stubBrowser } from '../browserStubs.test-helper';
import type { HomeOut } from '../surveys';
import { mine, toAnswer, withDrafts } from './Home.test-helper';

stubBrowser('de');
let HomeLists: typeof import('./Home').HomeLists;
beforeAll(async () => {
    HomeLists = (await import('./Home')).HomeLists;
});

const show = (home: HomeOut) =>
    renderToStaticMarkup(
        <StaticRouter location="/">
            <HomeLists home={home} />
        </StaticRouter>,
    );

describe('start page', () => {
    it('lists what is open for the person, with the status in words and a link to answer', () => {
        const html = show(toAnswer);
        expect(html).toContain('Für dich offen');
        expect(html).toContain('Wochenende');
        expect(html).toContain('von Admin');
        expect(html).toContain('neu');
        expect(html).toContain('abgeschickt');
        expect(html).toContain('geändert, bitte prüfen');
        expect(html).toContain('href="/s/a1"');
    });

    it("lists the person's own surveys with progress and whether they are open, linking to the results", () => {
        const html = show(mine);
        expect(html).toContain('Meine Umfragen');
        expect(html).toContain('Runde 3 · 2 von 4');
        expect(html).toContain('offen');
        expect(html).toContain('geschlossen');
        expect(html).toContain('href="/s/m1/results"');
        expect(html).toContain('href="/pictures"');
        expect(html).toContain('Meine Bilder');
    });

    it('shows an empty state with the new-survey button when both lists are empty', () => {
        const html = show({ to_answer: [], mine: [], drafts: [] });
        expect(html).toContain('Noch keine Umfragen');
        expect(html).toContain('Neue Umfrage');
        expect(html).toContain('href="/new"');
        expect(html).toContain('href="/pictures"');
    });

    it('lists drafts first, untitled ones named so, linking to the draft', () => {
        const html = show({ ...withDrafts, to_answer: toAnswer.to_answer });
        expect(html).toContain('Entwürfe');
        expect(html).toContain('Ohne Titel');
        expect(html).toContain('Entwurf · 2 Punkte');
        expect(html).toContain('Entwurf · Bilder');
        expect(html).toContain('href="/s/d1/draft"');
        expect(html.indexOf('Entwürfe')).toBeLessThan(html.indexOf('Für dich offen'));
    });

    it('only drafts is not the empty state', () => {
        const html = show(withDrafts);
        expect(html).not.toContain('Noch keine Umfragen');
        expect(html).toContain('Meine Umfragen');
    });

    it('no drafts, no drafts section', () => expect(show(mine)).not.toContain('Entwürfe'));
});
