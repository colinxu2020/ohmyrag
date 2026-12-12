import { Routes as AppRoutes } from '@/routes';
import { act, renderHook } from '@testing-library/react';
import { PropsWithChildren } from 'react';
import { MemoryRouter, useLocation } from 'react-router';
import { useDetailSidebarNavigation, useNavigatePage } from './navigate-hooks';

type InitialEntry =
  | string
  | {
      pathname: string;
      search?: string;
      hash?: string;
      state?: unknown;
    };

function createWrapper(initialEntry: InitialEntry) {
  return function Wrapper({ children }: PropsWithChildren) {
    return (
      <MemoryRouter initialEntries={[initialEntry]}>{children}</MemoryRouter>
    );
  };
}

function renderNavigatePage(initialEntry: InitialEntry) {
  return renderHook(
    () => ({
      navigation: useNavigatePage(),
      location: useLocation(),
    }),
    { wrapper: createWrapper(initialEntry) },
  );
}

function renderDetailNavigation(
  listPath: string,
  state: unknown = null,
  initialPath = '/detail/1',
) {
  return renderHook(
    () => ({
      navigation: useDetailSidebarNavigation(listPath),
      location: useLocation(),
    }),
    { wrapper: createWrapper({ pathname: initialPath, state }) },
  );
}

describe('useNavigatePage', () => {
  it('returns to the original location after switching between settings pages', () => {
    const { result } = renderNavigatePage('/datasets?isCreate=true#list');

    act(() => {
      result.current.navigation.navigateToUserSettingProfile();
    });

    expect(result.current.location.pathname).toBe('/user-setting/profile');
    expect(result.current.location.state).toEqual({
      returnTo: '/datasets?isCreate=true#list',
    });

    act(() => {
      result.current.navigation.navigateToUserSettingApi();
    });

    expect(result.current.location.pathname).toBe('/user-setting/api');
    expect(result.current.location.state).toEqual({
      returnTo: '/datasets?isCreate=true#list',
    });

    act(() => {
      result.current.navigation.closeUserSetting();
    });

    expect(result.current.location.pathname).toBe('/datasets');
    expect(result.current.location.search).toBe('?isCreate=true');
    expect(result.current.location.hash).toBe('#list');
  });

  it('builds the settings path from a menu section', () => {
    const { result } = renderNavigatePage('/datasets');

    act(() => {
      result.current.navigation.navigateToUserSetting('/team');
    });

    expect(result.current.location.pathname).toBe('/user-setting/team');
    expect(result.current.location.state).toEqual({ returnTo: '/datasets' });
  });

  it('falls back to datasets when settings are opened directly', () => {
    const { result } = renderNavigatePage('/user-setting/profile');

    act(() => {
      result.current.navigation.closeUserSetting();
    });

    expect(result.current.location.pathname).toBe('/datasets');
  });

  it('navigates to dataset pages and sections with state', () => {
    const { result } = renderNavigatePage('/datasets');

    act(() => {
      result.current.navigation.navigateToDataset('dataset-1')();
    });

    expect(result.current.location.pathname).toBe('/dataset/files/dataset-1');
    expect(result.current.location.state).toEqual({
      listReturnTo: '/datasets',
    });

    act(() => {
      result.current.navigation.navigateToDatasetSection(
        'dataset-1',
        AppRoutes.DataSetSetting,
        { from: 'logs' },
      )();
    });

    expect(result.current.location.pathname).toBe(
      '/dataset/configuration/dataset-1',
    );
    expect(result.current.location.state).toEqual({ from: 'logs' });
  });

  it('does not mark dataset navigation from other pages as list navigation', () => {
    const { result } = renderNavigatePage('/');

    act(() => {
      result.current.navigation.navigateToDataset('dataset-1')();
    });

    expect(result.current.location.pathname).toBe('/dataset/files/dataset-1');
    expect(result.current.location.state).toBeNull();
  });

  const DetailNavigationCases = [
    {
      name: 'search',
      initialPath: '/searches',
      expectedPath: '/search/search-1',
      navigate: (navigation: ReturnType<typeof useNavigatePage>) =>
        navigation.navigateToSearch('search-1')(),
    },
    {
      name: 'memory',
      initialPath: '/memories',
      expectedPath: '/memory/memory-message/memory-1',
      navigate: (navigation: ReturnType<typeof useNavigatePage>) =>
        navigation.navigateToMemory('memory-1')(),
    },
    {
      name: 'compilation template',
      initialPath: '/compilation-templates',
      expectedPath: '/compilation-templates/edit-next/group-1',
      navigate: (navigation: ReturnType<typeof useNavigatePage>) =>
        navigation.navigateToCompilationEditor('group-1'),
    },
  ];

  it.each(DetailNavigationCases)(
    'records the $name list location for the detail back button',
    ({ initialPath, expectedPath, navigate }) => {
      const { result } = renderNavigatePage(initialPath);

      act(() => {
        navigate(result.current.navigation);
      });

      expect(result.current.location.pathname).toBe(expectedPath);
      expect(result.current.location.state).toEqual({
        listReturnTo: initialPath,
      });
    },
  );

  it('navigates to memory sections', () => {
    const { result } = renderNavigatePage('/memories');

    act(() => {
      result.current.navigation.navigateToMemorySection(
        'memory-1',
        AppRoutes.MemorySetting,
      )();
    });

    expect(result.current.location.pathname).toBe(
      '/memory/memory-setting/memory-1',
    );
  });

  it('navigates to file roots, folders, and skills', () => {
    const { result } = renderNavigatePage('/datasets');

    act(() => {
      result.current.navigation.navigateToFolder()();
    });

    expect(result.current.location.pathname).toBe('/files');
    expect(result.current.location.search).toBe('');

    act(() => {
      result.current.navigation.navigateToFolder('folder & 1')();
    });

    expect(result.current.location.search).toBe('?folderId=folder+%26+1');

    act(() => {
      result.current.navigation.navigateToSkills();
    });

    expect(result.current.location.pathname).toBe('/files/skills');
  });

  it('navigates to application lists with the creation parameter', () => {
    const { result } = renderNavigatePage('/');

    act(() => {
      result.current.navigation.navigateToApplicationList(AppRoutes.Searches, {
        isCreate: true,
      })();
    });

    expect(result.current.location.pathname).toBe('/searches');
    expect(result.current.location.search).toBe('?isCreate=true');

    act(() => {
      result.current.navigation.navigateToApplicationList(AppRoutes.Searches)();
    });

    expect(result.current.location.pathname).toBe('/searches');
    expect(result.current.location.search).toBe('');
  });

  it('navigates from a missing page to the matching home page', () => {
    const { result } = renderNavigatePage('/admin/missing');

    act(() => {
      result.current.navigation.navigateToDefaultPage('/admin/missing')();
    });

    expect(result.current.location.pathname).toBe('/admin');

    act(() => {
      result.current.navigation.navigateToDefaultPage('/missing')();
    });

    expect(result.current.location.pathname).toBe('/');
  });
});

describe('useDetailSidebarNavigation', () => {
  const ListReturnTo = '/datasets?keywords=wiki&page=3';

  it('provides a back action without a list return location', () => {
    const { result } = renderDetailNavigation(AppRoutes.Datasets);

    expect(result.current.navigation.onBack).toEqual(expect.any(Function));

    act(() => {
      result.current.navigation.onBack();
    });

    expect(result.current.location.pathname).toBe('/datasets');
  });

  it('returns to the originating list location', () => {
    const { result } = renderDetailNavigation(AppRoutes.Datasets, {
      listReturnTo: ListReturnTo,
    });

    act(() => {
      result.current.navigation.onBack();
    });

    expect(result.current.location.pathname).toBe('/datasets');
    expect(result.current.location.search).toBe('?keywords=wiki&page=3');
  });

  it('hands the current location state to section links', () => {
    const state = { listReturnTo: ListReturnTo };
    const { result } = renderDetailNavigation(
      AppRoutes.Datasets,
      state,
      '/dataset/files/dataset-1',
    );

    expect(result.current.navigation.locationState).toEqual(state);
  });
});

describe('dataset and chunk navigation', () => {
  const ListReturnTo = '/datasets?keywords=wiki&page=3';

  it('keeps the dataset list location from the document list into the chunk page', () => {
    const { result } = renderNavigatePage({
      pathname: '/dataset/files/dataset-1',
      state: { listReturnTo: ListReturnTo },
    });

    act(() => {
      result.current.navigation.navigateToChunkParsedResult(
        'doc-1',
        'dataset-1',
      )();
    });

    expect(result.current.location.pathname).toBe('/chunk/parsed/chunks');
    expect(result.current.location.search).toBe('?id=dataset-1&doc_id=doc-1');
    expect(result.current.location.state).toEqual({
      listReturnTo: ListReturnTo,
    });
  });

  it('returns from the chunk page to its dataset without losing the list location', () => {
    const { result } = renderNavigatePage({
      pathname: '/chunk/parsed/chunks',
      search: '?id=dataset-1&doc_id=doc-1',
      state: { listReturnTo: ListReturnTo },
    });

    act(() => {
      result.current.navigation.navigateToDataFile('dataset-1')();
    });

    expect(result.current.location.pathname).toBe('/dataset/files/dataset-1');
    expect(result.current.location.state).toEqual({
      listReturnTo: ListReturnTo,
    });
  });

  it('returns from a directly opened chunk page to its dataset', () => {
    const { result } = renderNavigatePage(
      '/chunk/parsed/chunks?id=dataset-1&doc_id=doc-1',
    );

    act(() => {
      result.current.navigation.navigateToDataFile('dataset-1')();
    });

    expect(result.current.location.pathname).toBe('/dataset/files/dataset-1');
    expect(result.current.location.state).toBeNull();
  });
});
