import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { AppSidebar } from './index';

const mockToggleDatasetSidebar = jest.fn();
const mockToggleFilesSidebar = jest.fn();
const mockToggleSearchSidebar = jest.fn();
const mockToggleCompilationTemplateSidebar = jest.fn();
const mockToggleMemorySidebar = jest.fn();
const mockTogglePrimarySidebar = jest.fn();
let mockPrimarySidebarCollapsed = false;
let mockDatasetSidebarCollapsed = false;
let mockFilesSidebarCollapsed = false;
let mockSearchSidebarCollapsed = false;
let mockCompilationTemplateSidebarCollapsed = false;
let mockMemorySidebarCollapsed = false;

jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

jest.mock('@/hooks/use-dataset-sidebar-collapse', () => ({
  useDatasetSidebarCollapse: () => ({
    collapsed: mockDatasetSidebarCollapsed,
    toggleCollapsed: mockToggleDatasetSidebar,
  }),
}));

jest.mock('@/hooks/use-files-sidebar-collapse', () => ({
  useFilesSidebarCollapse: () => ({
    collapsed: mockFilesSidebarCollapsed,
    toggleCollapsed: mockToggleFilesSidebar,
  }),
}));

jest.mock('@/hooks/use-search-sidebar-collapse', () => ({
  useSearchSidebarCollapse: () => ({
    collapsed: mockSearchSidebarCollapsed,
    toggleCollapsed: mockToggleSearchSidebar,
  }),
}));

jest.mock('@/hooks/use-compilation-template-sidebar-collapse', () => ({
  useCompilationTemplateSidebarCollapse: () => ({
    collapsed: mockCompilationTemplateSidebarCollapsed,
    toggleCollapsed: mockToggleCompilationTemplateSidebar,
  }),
}));

jest.mock('@/hooks/use-memory-sidebar-collapse', () => ({
  useMemorySidebarCollapse: () => ({
    collapsed: mockMemorySidebarCollapsed,
    toggleCollapsed: mockToggleMemorySidebar,
  }),
}));

jest.mock('./use-sidebar-collapse', () => ({
  useSidebarCollapse: () => ({
    collapsed: mockPrimarySidebarCollapsed,
    toggleCollapsed: mockTogglePrimarySidebar,
  }),
}));

jest.mock('@/ee/hooks/use-visible-nav-items', () => ({
  useVisibleNavItems: (items: unknown[]) => items,
}));

jest.mock('@/ee/layouts/components/app-sidebar/organization-nav-group', () => ({
  OrganizationNavGroup: () => null,
}));

jest.mock('./nav-item', () => ({
  IntegrationsNavGroup: () => <span data-testid="integrations-nav" />,
  NavItemLink: ({ item }: { item: { key: string } }) => (
    <span data-testid={`nav-item-${item.key}`} />
  ),
}));

jest.mock('./user-footer', () => ({
  UserFooter: () => null,
}));

function renderAppSidebar(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppSidebar />
    </MemoryRouter>,
  );
}

describe('AppSidebar navigation order', () => {
  it('places Team immediately after Integrations', () => {
    renderAppSidebar('/team');

    const integrations = screen.getByTestId('integrations-nav');
    const team = screen.getByTestId('nav-item-team');

    expect(integrations.parentElement?.nextElementSibling).toContainElement(
      team,
    );
  });
});

describe('AppSidebar secondary sidebar expansion', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockPrimarySidebarCollapsed = false;
    mockDatasetSidebarCollapsed = false;
    mockFilesSidebarCollapsed = false;
    mockSearchSidebarCollapsed = false;
    mockCompilationTemplateSidebarCollapsed = false;
    mockMemorySidebarCollapsed = false;
  });

  it('expands the Library secondary sidebar on the Files route', () => {
    mockFilesSidebarCollapsed = true;
    mockDatasetSidebarCollapsed = true;
    renderAppSidebar('/files?folderId=folder-1');

    fireEvent.click(
      screen.getByRole('button', { name: 'sidebar.expandSidebar' }),
    );

    expect(mockToggleFilesSidebar).toHaveBeenCalledTimes(1);
    expect(mockToggleDatasetSidebar).not.toHaveBeenCalled();
  });

  it('does not show the Library expander on the Skills route', () => {
    mockFilesSidebarCollapsed = true;
    renderAppSidebar('/files/skills');

    expect(
      screen.queryByRole('button', { name: 'sidebar.expandSidebar' }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'RAGFlow' })).toBeInTheDocument();
  });

  it('expands the search secondary sidebar on search detail routes', () => {
    mockSearchSidebarCollapsed = true;
    renderAppSidebar('/search/search-1');

    fireEvent.click(
      screen.getByRole('button', { name: 'sidebar.expandSidebar' }),
    );

    expect(mockToggleSearchSidebar).toHaveBeenCalledTimes(1);
  });

  it('does not show a secondary sidebar expander on built-in pipeline routes', () => {
    renderAppSidebar('/pipeline/general');

    expect(
      screen.queryByRole('button', { name: 'sidebar.expandSidebar' }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'RAGFlow' })).toBeInTheDocument();
  });

  it('expands the compilation template secondary sidebar on its editor routes', () => {
    mockCompilationTemplateSidebarCollapsed = true;
    renderAppSidebar('/compilation-templates/edit-next/group-1');

    fireEvent.click(
      screen.getByRole('button', { name: 'sidebar.expandSidebar' }),
    );

    expect(mockToggleCompilationTemplateSidebar).toHaveBeenCalledTimes(1);
    expect(mockToggleDatasetSidebar).not.toHaveBeenCalled();
  });

  it('expands the memory secondary sidebar on memory detail routes', () => {
    mockMemorySidebarCollapsed = true;
    renderAppSidebar('/memory/memory-setting/memory-1');

    fireEvent.click(
      screen.getByRole('button', { name: 'sidebar.expandSidebar' }),
    );

    expect(mockToggleMemorySidebar).toHaveBeenCalledTimes(1);
    expect(mockToggleDatasetSidebar).not.toHaveBeenCalled();
  });

  it('keeps the dataset expansion behavior on dataset routes', () => {
    mockDatasetSidebarCollapsed = true;
    renderAppSidebar('/dataset/files/dataset-1');

    fireEvent.click(
      screen.getByRole('button', { name: 'sidebar.expandSidebar' }),
    );

    expect(mockToggleDatasetSidebar).toHaveBeenCalledTimes(1);
  });
});

describe('AppSidebar primary sidebar border', () => {
  beforeEach(() => {
    mockPrimarySidebarCollapsed = true;
    mockDatasetSidebarCollapsed = false;
    mockFilesSidebarCollapsed = false;
    mockSearchSidebarCollapsed = false;
    mockCompilationTemplateSidebarCollapsed = false;
    mockMemorySidebarCollapsed = false;
  });

  it('is hidden on list pages without a secondary sidebar', () => {
    renderAppSidebar('/searches');

    expect(screen.getByRole('complementary')).not.toHaveClass('border-r');
  });

  it('is shown on memory detail routes with a secondary sidebar', () => {
    renderAppSidebar('/memory/memory-message/memory-1');

    expect(screen.getByRole('complementary')).toHaveClass('border-r');
  });

  it('is hidden when the primary sidebar is expanded', () => {
    mockPrimarySidebarCollapsed = false;
    renderAppSidebar('/search/search-1');

    expect(screen.getByRole('complementary')).not.toHaveClass('border-r');
  });
});
