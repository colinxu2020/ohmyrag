import en from '@/locales/en';
import { fireEvent, render, screen } from '@testing-library/react';
import i18next from 'i18next';
import { I18nextProvider, initReactI18next } from 'react-i18next';
import { RetrievalTimings } from './retrieval-timings';

it('summarizes the slowest stage and expands the timing breakdown', async () => {
  const instance = i18next.createInstance();
  await instance.use(initReactI18next).init({
    lng: 'en',
    resources: { en },
  });
  const profile = {
    total_ms: 100,
    stages: [
      { name: 'embedding', duration_ms: 30, visits: 1 },
      { name: 'search', duration_ms: 70, visits: 2 },
    ],
  };
  render(
    <I18nextProvider i18n={instance}>
      <RetrievalTimings profile={profile} />
    </I18nextProvider>,
  );
  const button = screen.getByRole('button', { name: /Retrieval time/ });
  expect(button.textContent).toContain('Index search · 70%');
  expect(screen.queryByRole('list')).toBeNull();
  fireEvent.click(button);
  const stages = screen.getAllByRole('listitem');
  expect(stages[0].textContent).toContain('Index search ×2');
  expect(stages[1].textContent).toContain('30.0 ms');
  expect(profile.stages[0].name).toBe('embedding');
});
