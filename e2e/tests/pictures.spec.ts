import { expect, test } from '@playwright/test';
import { API, fixture, login, newPerson, openStarted, otherPage, personButton, sentHome } from './helpers';

// A 1x1 PNG, the third picture of the test (the two fixtures are JPEGs)
const DOT = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg==', 'base64');

const slot = (page: import('@playwright/test').Page, side: 'A' | 'B', pair: number) => page.getByRole('group', { name: `Picture ${side}, pair ${pair}` });

test('a picture survey: made from uploads and the collection, answered by tapping, compared', async ({ browser, page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const guest = await newPerson(request);
    const lenaPage = await otherPage(browser);
    const errors = await login(page, author.name);
    const lenaErrors = await login(lenaPage, lena.name);
    const guestPage = await otherPage(browser);
    const guestErrors = await login(guestPage, guest.name);

    // The author: pair 1 from two uploaded files, pair 2 with a picture from the collection and one more upload
    await page.getByRole('link', { name: 'New survey' }).click();
    await page.getByRole('radio', { name: 'Compare pictures' }).check();
    await page.getByRole('textbox', { name: 'Title' }).fill('Colours');
    await expect(page.getByRole('textbox', { name: 'Question' })).toHaveValue('Which one do you like better?');
    await slot(page, 'A', 1).locator('input[type=file]').setInputFiles(fixture('blue.jpg'));
    await slot(page, 'B', 1).locator('input[type=file]').setInputFiles(fixture('yellow.jpg'));
    await expect(slot(page, 'A', 1).getByRole('textbox', { name: 'Label A' })).toHaveValue('blue');

    // The category is saved to the picture where it comes in
    await slot(page, 'A', 1).getByRole('combobox', { name: 'Category A' }).fill('Colours');
    await slot(page, 'A', 1).getByRole('textbox', { name: 'Label A' }).fill('Blue');
    await slot(page, 'B', 1).getByRole('textbox', { name: 'Label B' }).fill('Yellow');
    await page.getByRole('button', { name: 'Add pair' }).click();
    await slot(page, 'A', 2).getByRole('button', { name: 'From my pictures' }).click();
    await page.getByRole('dialog', { name: 'From my pictures' }).getByRole('button', { name: /^yellow/ }).click();
    await slot(page, 'B', 2).locator('input[type=file]').setInputFiles({ name: 'dot.png', mimeType: 'image/png', buffer: DOT });
    await expect(slot(page, 'B', 2).getByRole('textbox', { name: 'Label B' })).toHaveValue('dot');
    await personButton(page, lena.name).click();
    await page.getByRole('button', { name: 'Start survey' }).click();
    await openStarted(page, 'Colours');
    await expect(page.getByText('0 of 1 submitted').first()).toBeVisible();

    // Lena taps the first picture of pair 1 and the second of pair 2
    await lenaPage.reload();
    await lenaPage.getByRole('link', { name: /Colours/ }).click();
    await expect(lenaPage.getByRole('button', { name: 'Submit' })).toBeDisabled();
    const pairs = lenaPage.getByRole('radiogroup');
    await expect(pairs).toHaveCount(2);
    await pairs.nth(0).getByRole('radio').first().click();
    await pairs.nth(1).getByRole('radio').last().click();
    await lenaPage.getByRole('button', { name: 'Submit' }).click();
    await sentHome(lenaPage, 'Colours');
    await lenaPage.getByRole('link', { name: /Colours/ }).click();
    const pictureUrl = await pairs.nth(0).locator('img').first().getAttribute('src');
    expect(pictureUrl).toMatch(/^\/api\/pictures\/[0-9a-f-]{36}$/);

    // The author sees 1 : 0 for pair 1 (and 0 : 1 for pair 2)
    await page.reload();
    await expect(page.getByText('1 of 1 submitted').first()).toBeVisible();
    const cells = page.getByRole('cell').filter({ hasText: /^\s*\d\s*:\s*\d\s*$/ });
    await expect(cells).toHaveCount(2);
    await expect(cells.nth(0)).toHaveText(/^\s*1\s*:\s*0\s*$/);
    await expect(cells.nth(1)).toHaveText(/^\s*0\s*:\s*1\s*$/);

    // Someone who was not asked doesn't see the survey on their start page, nor can they get the picture; Lena and the
    // author can
    await guestPage.reload();
    await expect(guestPage.getByRole('heading', { name: 'Surveys', level: 1 })).toBeVisible();
    await expect(guestPage.getByRole('link', { name: /Colours/ })).toHaveCount(0);
    const idOfPicture = pictureUrl!.split('/').pop()!;
    const headers = (token: string) => ({ Authorization: `Bearer ${token}` });
    expect((await request.get(`${API}/pictures/${idOfPicture}`, { headers: headers(guest.token) })).status()).toBe(404);
    expect((await request.get(`${API}/pictures/${idOfPicture}`, { headers: headers(lena.token) })).status()).toBe(200);
    expect((await request.get(`${API}/pictures/${idOfPicture}`, { headers: headers(author.token) })).status()).toBe(200);

    // "Meine Bilder": three pictures in use, the category chip, and a used picture cannot be deleted
    await page.goto('/');
    await page.getByRole('link', { name: 'My pictures' }).click();
    await expect(page.getByText('3 pictures,')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Colours (1)' })).toBeVisible();
    await page.getByRole('button', { name: 'Blue' }).click();
    const dialog = page.getByRole('dialog', { name: 'Edit picture' });
    await expect(dialog.getByText('in 1 survey')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Delete picture' })).toBeDisabled();
    await dialog.getByRole('textbox', { name: 'Label' }).fill('Sky');
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('button', { name: 'Sky' })).toBeVisible();
    expect(errors).toEqual([]);
    expect(lenaErrors).toEqual([]);
    expect(guestErrors).toEqual([]);
});
