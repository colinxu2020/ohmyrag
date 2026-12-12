import { useTranslation } from 'react-i18next';
import { CompilationView } from './compilation-view';

export function Templates() {
  const { t } = useTranslation();
  return (
    <section aria-labelledby="home-templates-title">
      <h2 id="home-templates-title" className="mb-5 text-2xl font-semibold">
        {t('home.templates')}
      </h2>
      <CompilationView />
    </section>
  );
}
