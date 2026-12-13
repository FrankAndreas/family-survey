import { useTranslation } from 'react-i18next';
import { PAGE } from '../ui';

// Empty for now: the survey list comes with the next tasks
export default function Home() {
    const { t } = useTranslation();
    return (
        <div className={PAGE}>
            <h1 className="text-2xl font-bold">{t('common.appName')}</h1>
        </div>
    );
}
