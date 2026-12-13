import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router';
import ListFilterBar from '@/components/list-filter-bar';
import NavGroupLayout from './nav-group-layout';

jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

function renderListPage(pathname: string) {
  return render(
    <MemoryRouter initialEntries={[pathname]}>
      <Routes>
        <Route element={<NavGroupLayout />}>
          <Route path="/datasets" element={<ListFilterBar />} />
        </Route>
      </Routes>
    </MemoryRouter>,
  );
}

describe('NavGroupLayout list page header', () => {
  it('renders the dataset heading above the toolbar', () => {
    renderListPage('/datasets');
    const heading = screen.getByRole('heading', { name: 'header.dataset' });
    expect(heading.compareDocumentPosition(screen.getByRole('toolbar'))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });
});
