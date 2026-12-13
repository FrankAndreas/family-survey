import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import { Navigate, RouterProvider, createBrowserRouter } from 'react-router-dom';
import { AuthProvider, useAuth } from './AuthContext';
import Layout from './components/Layout';
import Answer from './pages/Answer';
import Home from './pages/Home';
import MyPictures from './pages/MyPictures';
import NoAccess from './pages/NoAccess';
import Results from './pages/Results';
import SurveyForm from './pages/SurveyForm';

// Not logged in: the API's 401 has already sent the browser to the family hub's login
function RequireAuth({ children }: { children: ReactElement }) {
    const { t } = useTranslation();
    const { state } = useAuth();
    if (state === 'no_access') return <NoAccess />;
    if (state === 'hub_unavailable') return <NoAccess hubDown />;
    if (state !== 'in') return <p className="p-6 text-muted">{t('common.loading')}</p>;
    return children;
}

// A data router (not <BrowserRouter>): the answer page's "leave with unsent changes?" needs useBlocker
const router = createBrowserRouter([
    {
        element: (
            <RequireAuth>
                <Layout />
            </RequireAuth>
        ),
        children: [
            { index: true, element: <Home /> },
            { path: 's/:id', element: <Answer /> },
            { path: 's/:id/results', element: <Results /> },
            { path: 'pictures', element: <MyPictures /> },
            { path: 'new', element: <SurveyForm /> },
            { path: 's/:id/edit', element: <SurveyForm /> },
            { path: 's/:id/again', element: <SurveyForm /> },
            { path: 's/:id/draft', element: <SurveyForm /> },
        ],
    },
    { path: '*', element: <Navigate to="/" replace /> },
]);

export default function App() {
    return (
        <AuthProvider>
            <RouterProvider router={router} />
        </AuthProvider>
    );
}
