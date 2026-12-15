// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import { RouterProvider, createMemoryRouter } from 'react-router-dom';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import Layout from './Layout';

vi.mock('../AuthContext', () => ({ useAuth: () => ({ user: null, logout: vi.fn() }) }));
vi.mock('../api', async (original) => ({
    ...(await original<typeof import('../api')>()),
    hubLinks: vi.fn().mockResolvedValue({ login_url: null, logout_url: null }),
}));

beforeAll(() => i18n.changeLanguage('de'));

describe('header', () => {
    it('the app name leads back to the start page', () => {
        const router = createMemoryRouter([{ path: '/', element: <Layout />, children: [{ path: 's/:id/results', element: null }] }], {
            initialEntries: ['/s/s1/results'],
        });
        render(<RouterProvider router={router} />);
        expect(screen.getByRole('link', { name: /Umfragen/ })).toHaveAttribute('href', '/');
    });
});
