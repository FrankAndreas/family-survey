import { expect, test } from '@playwright/test';
import { answerAll, call, login, newPerson, openStarted, startPictureSurvey, startSurvey } from './helpers';

// Nothing is wider than the screen
const sideways = () => document.documentElement.scrollWidth - document.documentElement.clientWidth;

test('the pages fit the phone', async ({ page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const id = await startSurvey(request, author, 'A long title for a weekend away with the whole family', ['Zoo', 'Cinema'], [lena]);

    // Lena: home and answer page
    const errors = await login(page, lena.name);
    await expect(page.getByRole('heading', { name: 'Surveys', exact: true })).toBeVisible();
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);
    await page.goto(`/s/${id}`);
    await expect(page.getByRole('button', { name: 'Submit' })).toBeVisible();
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);
    await answerAll(request, lena, id);

    // A picture survey: the answer page with two pictures side by side, and "Meine Bilder"
    const colours = await startPictureSurvey(request, author, 'Colours', [lena]);
    await page.goto(`/s/${colours}`);
    await expect(page.getByRole('radio')).toHaveCount(2);
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);

    // The author: results with the table, and the form
    errors.push(...await login(page, author.name));
    await page.goto('/pictures');
    await expect(page.getByRole('button', { name: 'Blue' })).toBeVisible();
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);
    await page.goto(`/s/${id}/results`);
    await page.getByRole('button', { name: 'Close', exact: true }).click();
    await page.getByRole('link', { name: 'Send again' }).click();
    for (const n of [3, 4]) {
        await page.getByRole('button', { name: '+ Add item' }).click();
        await page.getByRole('textbox', { name: `Item ${n}` }).fill(`An item with a rather long wording number ${n}`);
    }
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);
    await page.getByRole('button', { name: 'Start new round' }).click();
    await openStarted(page, 'A long title for a weekend away with the whole family');
    await page.getByRole('button', { name: 'Close', exact: true }).click();
    await expect(page.getByRole('link', { name: 'Send again' })).toBeVisible();
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);

    // More rounds, through the API: the table gets wider than the screen
    for (let i = 0; i < 2; i++) {
        const view = await call<any>(request, author, 'GET', `/surveys/${id}`);
        await call(request, author, 'POST', `/surveys/${id}/rounds`, {
            title: view.title,
            items: view.round.items.map((it: any) => ({ item_id: it.item_id, text: it.text })),
            participants: view.default_participants,
        });
        await call(request, author, 'POST', `/surveys/${id}/round/close`);
    }
    await page.reload();
    await expect(page.getByRole('columnheader', { name: /^Round \d/ })).toHaveCount(4);
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);

    // The table scrolls inside itself, and its cells do not peek out beside the fixed item column
    const scroller = page.locator('section[aria-label="Comparison of the rounds"] > div');
    expect(await scroller.evaluate(el => el.scrollWidth > el.clientWidth)).toBe(true);
    expect(await scroller.evaluate(el => getComputedStyle(el).paddingLeft)).toBe('0px');
    expect(errors).toEqual([]);
});
