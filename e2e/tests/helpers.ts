import fs from 'node:fs';
import path from 'node:path';
import { expect, request as playwrightRequest, type APIRequestContext, type Browser, type Page } from '@playwright/test';

// The Python with the backend's packages; a path is made absolute (Python warns about relative ones with "..")
const configured = process.env.E2E_PYTHON ?? 'python3';
export const PYTHON = configured.includes('/') ? path.resolve(configured) : configured;

export const API = 'http://localhost:8101/api';
// The family hub the surveys logs in through (a real one, from a family-hub checkout: playwright.config.ts)
export const HUB = 'http://localhost:8131';
export const FRONTEND = 'http://localhost:3101';
export const ADMIN_PIN = '1111';
export const PIN = '2468';
// The hub takes changes only with its own header, and the manage cookie of the login
const HUB_HEADERS = { 'X-Requested-With': 'hub' };

// token: the hub login the surveys gets (hub_session, also as Bearer); hubCookies: what the hub needs for a change
export interface Person { name: string; token: string; hubCookies: string }

// The hub writes its mails here in the tests (MAIL_OUTBOX, inside the hub's data, which every run starts afresh)
export const HUB_OUTBOX = path.resolve(__dirname, '..', '.tmp', 'hub', 'outbox.jsonl');

export const uniqueName = (prefix: string) => `${prefix}${Date.now().toString(36).slice(-4)}${Math.random().toString(36).slice(2, 5)}`;

// A login at the hub, in a throwaway API context: logging out would end the login, so the cookies are only read
async function hubCookies(name: string, pin: string): Promise<{ token: string; cookies: string }> {
    const context = await playwrightRequest.newContext();
    try {
        const response = await context.post(`${HUB}/api/login`, { data: { name, pin }, headers: HUB_HEADERS });
        expect(response.ok(), await response.text()).toBeTruthy();
        const found = response.headersArray()
            .filter(h => h.name.toLowerCase() === 'set-cookie' && /^hub_(session|manage)=/.test(h.value))
            .map(h => h.value.split(';')[0]);
        const session = found.find(c => c.startsWith('hub_session='));
        expect(session, 'the hub sets hub_session').toBeTruthy();
        return { token: session!.slice('hub_session='.length), cookies: found.join('; ') };
    } finally {
        await context.dispose();
    }
}

async function asHubAdmin<T = any>(request: APIRequestContext, method: string, path: string, data?: unknown): Promise<T> {
    const { cookies } = await hubCookies('Admin', ADMIN_PIN);
    const response = await request.fetch(`${HUB}${path}`, { method, data, headers: { ...HUB_HEADERS, Cookie: cookies } });
    expect(response.ok(), `${method} ${path}: ${await response.text()}`).toBeTruthy();
    return response.json();
}

// Who may use the surveys: the hub tile with the key "survey" (made on first use, with Admin)
export async function giveAccess(request: APIRequestContext, personId: number, access: boolean): Promise<void> {
    const tiles = await asHubAdmin<{ id: number; app_key: string | null; people: number[] }[]>(request, 'GET', '/api/tiles/manage');
    let tile = tiles.find(t => t.app_key === 'survey');
    if (!tile) {
        const admin = (await asHubAdmin<{ id: number; name: string }[]>(request, 'GET', '/api/people')).find(p => p.name === 'Admin')!;
        tile = await asHubAdmin(request, 'POST', '/api/tiles', { name: 'Umfragen', local_url: FRONTEND, app_key: 'survey', people: [admin.id] });
    }
    const people = access ? [...new Set([...tile!.people, personId])] : tile!.people.filter(id => id !== personId);
    await asHubAdmin(request, 'PATCH', `/api/tiles/${tile!.id}`, { people });
}

// A person added in the hub, with access to the surveys unless access=false
export async function addToHub(request: APIRequestContext, name: string, role: 'PARENT' | 'CHILD', access = true): Promise<number> {
    const person = await asHubAdmin<{ id: number }>(request, 'POST', '/api/people', { name, pin: PIN, role });
    if (access) await giveAccess(request, person.id, true);
    return person.id;
}

export async function hubLogin(name: string, pin = name === 'Admin' ? ADMIN_PIN : PIN): Promise<Person> {
    const { token, cookies } = await hubCookies(name, pin);
    return { name, token, hubCookies: cookies };
}

// A person of the test's own, added in the hub with access to the surveys, and logged in there
export async function newPerson(request: APIRequestContext, role: 'PARENT' | 'CHILD' = 'PARENT'): Promise<Person> {
    const name = uniqueName(role === 'PARENT' ? 'P' : 'K');
    await addToHub(request, name, role);
    return hubLogin(name);
}

const pageErrors = new WeakMap<Page, string[]>();

// Log in with the person's hub login (the cookie the hub sets at home), and collect errors in the browser console (the
// test checks they are empty). The listeners go on once per page: a test that logs in twice would otherwise accept
// each dialog twice.
export async function login(page: Page, name: string, pin?: string): Promise<string[]> {
    let errors = pageErrors.get(page);
    if (!errors) {
        const collected: string[] = [];
        errors = collected;
        pageErrors.set(page, collected);
        page.on('pageerror', e => collected.push(String(e)));
        page.on('console', m => { if (m.type() === 'error') collected.push(m.text()); });
        page.on('dialog', d => d.accept());
    }
    const { token: session } = await hubLogin(name, pin);
    await page.context().clearCookies();
    await page.context().addCookies([{ name: 'hub_session', value: session, url: FRONTEND }]);
    await page.goto('/');
    await expect(page.getByRole('button', { name: /log out|abmelden/i })).toBeVisible();
    return errors;
}

export async function call<T = any>(
    request: APIRequestContext, person: Person, method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE', path: string, data?: unknown,
): Promise<T> {
    const response = await request.fetch(`${API}${path}`, { method, data, headers: { Authorization: `Bearer ${person.token}` } });
    expect(response.ok(), `${method} ${path}: ${await response.text()}`).toBeTruthy();
    return response.status() === 204 ? (undefined as T) : response.json();
}

// A page of its own (own cookies) for a second person; the config's baseURL and language, which a bare newContext lacks
export async function otherPage(browser: Browser): Promise<Page> {
    return (await browser.newContext({ baseURL: FRONTEND, locale: 'en-US' })).newPage();
}

// The person's id in the surveys (not the hub's)
export async function surveyId(request: APIRequestContext, as: Person, name: string): Promise<number> {
    const people = await call<{ id: number; name: string }[]>(request, as, 'GET', '/users');
    return people.find(p => p.name === name)!.id;
}

// A survey started through the API, with the given people (who have all logged in at least once); returns its id
export async function startSurvey(
    request: APIRequestContext, author: Person, title: string, items: string[], who: Person[],
): Promise<string> {
    const ids = [] as number[];
    for (const p of who) ids.push(await surveyId(request, author, p.name));
    return (await call<{ id: string }>(request, author, 'POST', '/surveys', { title, items, participants: ids })).id;
}

// Everything answered "yes" and submitted, through the API
export async function answerAll(request: APIRequestContext, person: Person, id: string, value = 'yes'): Promise<void> {
    const view = await call<{ round: { number: number; items: { item_id: number; changed_at: string | null }[] } }>(
        request, person, 'GET', `/surveys/${id}`,
    );
    // The round and changed_at the page would send: the backend refuses answers made from an out-of-date view
    await call(request, person, 'PUT', `/surveys/${id}/answers`, {
        round: view.round.number,
        answers: view.round.items.map(i => ({ item_id: i.item_id, value, changed_at: i.changed_at })),
    });
}

// The person's theme in the answer the page sees (the hub holds the real one; only what the page gets is changed)
export async function withTheme(page: Page, theme: string): Promise<void> {
    await page.route('**/api/me', async route => {
        if (route.request().method() !== 'GET') return route.fallback();
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), theme } });
    });
}

export const personButton = (page: Page, name: string) => page.getByRole('button', { name: new RegExp(`^(✓ )?${name}$`) });

// A fixture picture (e2e/fixtures: generated, small)
export const fixture = (name: string) => path.resolve(__dirname, '..', 'fixtures', name);

// A picture into the person's collection, through the API; returns its id
export async function uploadPicture(request: APIRequestContext, person: Person, file: string, label?: string): Promise<string> {
    const response = await request.post(`${API}/pictures`, {
        headers: { Authorization: `Bearer ${person.token}` },
        multipart: { file: { name: file, mimeType: 'image/jpeg', buffer: fs.readFileSync(fixture(file)) }, ...(label === undefined ? {} : { label }) },
    });
    expect(response.ok(), await response.text()).toBeTruthy();
    return (await response.json()).id;
}

// A picture survey started through the API: one pair of two fixture pictures; returns its id
export async function startPictureSurvey(
    request: APIRequestContext, author: Person, title: string, who: Person[],
): Promise<string> {
    const a = await uploadPicture(request, author, 'blue.jpg', 'Blue');
    const b = await uploadPicture(request, author, 'yellow.jpg', 'Yellow');
    const ids = [] as number[];
    for (const p of who) ids.push(await surveyId(request, author, p.name));
    return (await call<{ id: string }>(request, author, 'POST', '/surveys', {
        title, kind: 'pictures', question: 'Which one do you like better?', pairs: [{ picture_a: a, picture_b: b, label_a: 'Blue', label_b: 'Yellow' }], participants: ids,
    })).id;
}

// Starting a survey goes to the start page, which says so; the survey's row under "My surveys" opens its results
export async function openStarted(page: Page, title: string): Promise<void> {
    await expect(page.getByRole('status')).toContainText(`«${title}» has started.`);
    await page.getByRole('region', { name: 'My surveys' }).getByRole('link', { name: new RegExp(`^${title}`) }).click();
    await expect(page.getByRole('heading', { name: title })).toBeVisible();
}

// Sending answers goes to the start page, which says so
export async function sentHome(page: Page, title: string): Promise<void> {
    await expect(page.getByRole('status')).toContainText(`Answers to «${title}» sent.`);
}
