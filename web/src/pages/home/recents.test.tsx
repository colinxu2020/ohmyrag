import { fireEvent, render, screen } from '@testing-library/react';

const mockNavigateToDataset = jest.fn();
const mockNavigateToMemory = jest.fn();
const mockNavigateToSearch = jest.fn();

const mockUseFetchRecentApps = jest.fn();

jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

jest.mock('@/hooks/logic-hooks/navigate-hooks', () => ({
  useNavigatePage: () => ({
    navigateToDataset: (id: string) => () => mockNavigateToDataset(id),
    navigateToMemory: (id: string) => () => mockNavigateToMemory(id),
    navigateToSearch: (id: string) => () => mockNavigateToSearch(id),
  }),
}));

jest.mock('@/hooks/use-recent-app-request', () => ({
  useFetchRecentApps: () => mockUseFetchRecentApps(),
}));

import { TooltipProvider } from '@/components/ui/tooltip';
import { RecentAppType } from '@/interfaces/database/recent-app';
import { Recents } from './recents';

const RecentApps = [
  {
    id: 'dataset-1',
    type: RecentAppType.Dataset,
    name: 'Dataset',
    update_time: 50,
  },
  {
    id: 'memory-1',
    type: RecentAppType.Memory,
    name: 'Memory',
    update_time: 40,
  },
  {
    id: 'search-1',
    type: RecentAppType.Search,
    name: 'Search',
    update_time: 20,
  },
];

beforeAll(() => {
  global.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

beforeEach(() => {
  jest.clearAllMocks();
  mockUseFetchRecentApps.mockReturnValue({
    recentApps: RecentApps,
    isLoading: false,
  });
});

function renderRecents() {
  return render(
    <TooltipProvider>
      <Recents />
    </TooltipProvider>,
  );
}

describe('Recents', () => {
  it('navigates each recent app to its destination', () => {
    renderRecents();

    expect(screen.getByText('home.recents')).toBeInTheDocument();

    fireEvent.click(screen.getByText('Dataset'));
    fireEvent.click(screen.getByText('Memory'));
    fireEvent.click(screen.getByText('Search'));

    expect(mockNavigateToDataset).toHaveBeenCalledWith('dataset-1');
    expect(mockNavigateToMemory).toHaveBeenCalledWith('memory-1');
    expect(mockNavigateToSearch).toHaveBeenCalledWith('search-1');
  });

  it('shows the empty state when there are no recent apps', () => {
    mockUseFetchRecentApps.mockReturnValue({
      recentApps: [],
      isLoading: false,
    });

    renderRecents();

    expect(screen.getByText('home.noRecents')).toBeInTheDocument();
    expect(
      screen.queryByTestId('recent-card-dataset-1'),
    ).not.toBeInTheDocument();
  });

  it('does not show the empty state while loading', () => {
    mockUseFetchRecentApps.mockReturnValue({
      recentApps: undefined,
      isLoading: true,
    });

    renderRecents();

    expect(screen.queryByText('home.noRecents')).not.toBeInTheDocument();
  });

  it('does not render rename or delete actions on recent cards', () => {
    renderRecents();

    expect(
      screen.queryByTestId('recent-menu-dataset-1'),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('common.rename')).not.toBeInTheDocument();
    expect(screen.queryByText('common.delete')).not.toBeInTheDocument();
  });
});
