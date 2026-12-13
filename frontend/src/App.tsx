import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './AuthContext';
import Layout from './components/Layout';
import Answer from './pages/Answer';
import Home from './pages/Home';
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

export default function App() {
    return (
        <AuthProvider>
            <BrowserRouter>
                <Routes>
                    <Route
                        element={
                            <RequireAuth>
                                <Layout />
                            </RequireAuth>
                        }
                    >
                        <Route index element={<Home />} />
                        <Route path="s/:id" element={<Answer />} />
                        <Route path="s/:id/results" element={<Results />} />
                        <Route path="new" element={<SurveyForm />} />
                        <Route path="s/:id/edit" element={<SurveyForm />} />
                        <Route path="s/:id/again" element={<SurveyForm />} />
                    </Route>
                    <Route path="*" element={<Navigate to="/" replace />} />
                </Routes>
            </BrowserRouter>
        </AuthProvider>
    );
}
