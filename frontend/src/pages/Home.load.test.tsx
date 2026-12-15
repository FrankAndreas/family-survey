// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import * as surveys from '../surveys';
import { failure } from './Answer.test-helper';
import Home from './Home';
import { toAnswer } from './Home.test-helper';

vi.mock('../surveys', async (original) => ({ ...(await original<typeof import('../surveys')>()), getHome: vi.fn() }));
const getHome = vi.mocked(surveys.getHome);
const TITLE = toAnswer.to_answer[1].title;
const AUTHOR = toAnswer.to_answer[1].author.name;

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => vi.resetAllMocks());

const show = (state?: unknown) =>
    render(
        <MemoryRouter initialEntries={[{ pathname: '/', state }]}>
            <Home />
        </MemoryRouter>,
    );

describe('start page loading', () => {
    it('shows the list once it is loaded', async () => {
        getHome.mockResolvedValue(toAnswer);
        show();
        expect(screen.getByText('Laden…')).toBeInTheDocument();
        expect(await screen.findByText('Wochenende')).toBeInTheDocument();
    });

    it('Neue Umfrage and Meine Bilder are at the top, also while loading', () => {
        getHome.mockReturnValue(new Promise(() => {}));
        show();
        expect(screen.getByRole('link', { name: 'Neue Umfrage' })).toHaveAttribute('href', '/new');
        expect(screen.getByRole('link', { name: 'Meine Bilder' })).toHaveAttribute('href', '/pictures');
    });

    it('says a survey was started, or answers were sent, when coming from there', async () => {
        getHome.mockResolvedValue(toAnswer);
        show({ notice: 'started', title: TITLE });
        expect(await screen.findByRole('status')).toHaveTextContent(`«${TITLE}» ist gestartet.`);
    });

    it('after sending answers it says so, with who closes the survey', async () => {
        getHome.mockResolvedValue(toAnswer);
        show({ notice: 'sent', title: TITLE, author: AUTHOR });
        expect(await screen.findByRole('status')).toHaveTextContent(`Antworten zu «${TITLE}» abgeschickt. Du kannst sie ändern, bis ${AUTHOR} die Umfrage schliesst.`);
    });

    it('a 503 shows the error instead of the list', async () => {
        getHome.mockRejectedValue(failure(503, 'hub_unavailable'));
        show();
        expect(await screen.findByRole('alert')).toHaveTextContent('Der Familien-Hub ist gerade nicht erreichbar');
        expect(screen.queryByText('Wochenende')).not.toBeInTheDocument();
    });
});
