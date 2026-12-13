import { expect, test } from '@playwright/test';
import { login, newPerson, startSurvey } from './helpers';

test('a survey is invisible to those it was not asked of', async ({ page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const tim = await newPerson(request);
    const id = await startSurvey(request, author, 'Weekend', ['Zoo'], [lena]);

    // Tim is not a participant: the answer page says it does not exist
    await login(page, tim.name);
    await page.goto(`/s/${id}`);
    await expect(page.getByRole('heading', { name: 'This survey no longer exists' })).toBeVisible();

    // Lena may answer, but the results are the author's
    await login(page, lena.name);
    await page.goto(`/s/${id}/results`);
    await expect(page.getByRole('heading', { name: 'This survey no longer exists' })).toBeVisible();
});
