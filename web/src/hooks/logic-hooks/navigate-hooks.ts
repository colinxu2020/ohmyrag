/*
 *  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
 *
 *  Licensed under the Apache License, Version 2.0 (the "License");
 *  you may not use this file except in compliance with the License.
 *  You may obtain a copy of the License at
 *
 *      http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 *  distributed under the License is distributed on an "AS IS" BASIS,
 *  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  See the License for the specific language governing permissions and
 *  limitations under the License.
 */

import { NavigateToDataflowResultProps } from '@/pages/dataflow-result/interface';
import { Routes } from '@/routes';
import { useCallback } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';

export enum QueryStringMap {
  KnowledgeId = 'knowledgeId',
  id = 'id',
}

type UserSettingLocationState = {
  returnTo?: string;
};

type DetailLocationState = {
  listReturnTo?: string;
};

export const useDetailSidebarNavigation = (listPath: string) => {
  const location = useLocation();
  const navigate = useNavigate();
  const listReturnTo = (location.state as DetailLocationState | null)
    ?.listReturnTo;

  const handleBack = useCallback(() => {
    navigate(listReturnTo || listPath);
  }, [listPath, listReturnTo, navigate]);

  return {
    locationState: location.state,
    onBack: handleBack,
  };
};

export const useNavigatePage = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const returnTo = (location.state as UserSettingLocationState | null)
    ?.returnTo;
  const listReturnTo = (location.state as DetailLocationState | null)
    ?.listReturnTo;

  const createDetailState = useCallback(
    (
      listRoute: Routes,
      detailRoute: Routes,
    ): DetailLocationState | undefined => {
      const isDetailRoute =
        location.pathname === detailRoute ||
        location.pathname.startsWith(`${detailRoute}/`);

      if (isDetailRoute && listReturnTo) {
        return { listReturnTo };
      }

      if (location.pathname !== listRoute) {
        return undefined;
      }

      return {
        listReturnTo: `${location.pathname}${location.search}${location.hash}`,
      };
    },
    [location.hash, location.pathname, location.search, listReturnTo],
  );

  const navigateToDatasetList = useCallback(
    ({ isCreate = false }: { isCreate?: boolean }) => {
      if (isCreate) {
        navigate(Routes.Datasets + '?isCreate=true');
      } else {
        navigate(Routes.Datasets);
      }
    },
    [navigate],
  );

  const navigateToMemoryList = useCallback(
    ({ isCreate = false }: { isCreate?: boolean }) => {
      if (isCreate) {
        navigate(Routes.Memories + '?isCreate=true');
      } else {
        navigate(Routes.Memories);
      }
    },
    [navigate],
  );

  const navigateToApplicationList = useCallback(
    (route: Routes, { isCreate = false }: { isCreate?: boolean } = {}) =>
      () => {
        navigate(isCreate ? `${route}?isCreate=true` : route);
      },
    [navigate],
  );

  const navigateToDataset = useCallback(
    (id: string) => () => {
      // navigate(`${Routes.DatasetBase}${Routes.DataSetOverview}/${id}`);
      navigate(`${Routes.Dataset}/${id}`, {
        state: createDetailState(Routes.Datasets, Routes.DatasetBase),
      });
    },
    [createDetailState, navigate],
  );
  const navigateToDatasetSection = useCallback(
    (id: string | undefined, section: Routes, state?: unknown) => () => {
      navigate(`${Routes.DatasetBase}${section}/${id}`, { state });
    },
    [navigate],
  );

  const navigateToDatasetOverview = useCallback(
    (id: string) => () => {
      navigate(`${Routes.DatasetBase}${Routes.DataSetOverview}/${id}`);
    },
    [navigate],
  );

  const navigateToDataFile = useCallback(
    (id: string) => () => {
      navigate(`${Routes.DatasetBase}${Routes.Files}/${id}`, {
        state: listReturnTo ? { listReturnTo } : undefined,
      });
    },
    [listReturnTo, navigate],
  );

  const navigateToDatasetSetting = useCallback(
    (id: string) => {
      navigate(`${Routes.DatasetBase}${Routes.DataSetSetting}/${id}`);
    },
    [navigate],
  );

  const navigateToCompilation = useCallback(
    (id: string) => () => {
      navigate(`${Routes.DatasetBase}${Routes.Compilation}/${id}`);
    },
    [navigate],
  );

  const navigateToHome = useCallback(() => {
    navigate(Routes.Root);
  }, [navigate]);

  const navigateToDefaultPage = useCallback(
    (pathname: string) => () => {
      navigate(pathname.startsWith(Routes.Admin) ? Routes.Admin : Routes.Root);
    },
    [navigate],
  );

  const navigateToProfile = useCallback(() => {
    navigate(Routes.ProfileSetting);
  }, [navigate]);

  const navigateToUserSetting = useCallback(
    (section: string) => {
      const isUserSettingPath =
        location.pathname === Routes.UserSetting ||
        location.pathname.startsWith(`${Routes.UserSetting}/`);
      const currentPath = `${location.pathname}${location.search}${location.hash}`;

      navigate(`${Routes.UserSetting}${section}`, {
        state: { returnTo: isUserSettingPath ? returnTo : currentPath },
      });
    },
    [location, navigate, returnTo],
  );

  const navigateToUserSettingProfile = useCallback(() => {
    navigateToUserSetting(Routes.Profile);
  }, [navigateToUserSetting]);

  const navigateToUserSettingApi = useCallback(() => {
    navigateToUserSetting(Routes.Api);
  }, [navigateToUserSetting]);

  const closeUserSetting = useCallback(() => {
    navigate(returnTo || Routes.Datasets, { replace: true });
  }, [navigate, returnTo]);

  const navigateToCompilationEditor = useCallback(
    (id?: string) => {
      const path = id
        ? `${Routes.CompilationTemplatesEditNext}/${id}`
        : Routes.CompilationTemplatesEditNext;
      navigate(path, {
        state: createDetailState(
          Routes.CompilationTemplates,
          Routes.CompilationTemplatesEditNext,
        ),
      });
    },
    [createDetailState, navigate],
  );

  const navigateToSearchList = useCallback(() => {
    navigate(Routes.Searches);
  }, [navigate]);

  const navigateToSearch = useCallback(
    (id: string) => () => {
      navigate(`${Routes.Search}/${id}`, {
        state: createDetailState(Routes.Searches, Routes.Search),
      });
    },
    [createDetailState, navigate],
  );
  const navigateToMemory = useCallback(
    (id: string) => () => {
      navigate(`${Routes.Memory}${Routes.MemoryMessage}/${id}`, {
        state: createDetailState(Routes.Memories, Routes.Memory),
      });
    },
    [createDetailState, navigate],
  );

  const navigateToMemorySection = useCallback(
    (id: string | undefined, section: Routes) => () => {
      navigate(`${Routes.Memory}${section}/${id}`);
    },
    [navigate],
  );

  const navigateToChunkParsedResult = useCallback(
    (id: string, knowledgeId?: string) => () => {
      navigate(`${Routes.ParsedResult}/chunks?id=${knowledgeId}&doc_id=${id}`, {
        state: createDetailState(Routes.Datasets, Routes.DatasetBase),
      });
    },
    [createDetailState, navigate],
  );

  const getQueryString = useCallback(
    (queryStringKey?: QueryStringMap) => {
      const allQueryString = {
        [QueryStringMap.KnowledgeId]: searchParams.get(
          QueryStringMap.KnowledgeId,
        ),
        [QueryStringMap.id]: searchParams.get(QueryStringMap.id),
      };
      if (queryStringKey) {
        return allQueryString[queryStringKey];
      }
      return allQueryString;
    },
    [searchParams],
  );

  const navigateToFiles = useCallback(
    (folderId?: string) => {
      const params = new URLSearchParams();
      if (folderId) {
        params.set('folderId', folderId);
      }
      const queryString = params.toString();
      navigate(`${Routes.Files}${queryString ? `?${queryString}` : ''}`);
    },
    [navigate],
  );

  const navigateToFolder = useCallback(
    (folderId?: string) => () => {
      navigateToFiles(folderId);
    },
    [navigateToFiles],
  );

  const navigateToSkills = useCallback(() => {
    navigate(Routes.Skills);
  }, [navigate]);

  const navigateToDataSourceDetail = useCallback(
    (id?: string) => {
      navigate(
        `${Routes.Integrations}${Routes.DataSource}${Routes.DataSourceDetailPage}?id=${id}`,
      );
    },
    [navigate],
  );

  const navigateToDataflowResult = useCallback(
    (props: NavigateToDataflowResultProps) => () => {
      const params: string[] = [];
      Object.keys(props).forEach((key) => {
        if (props[key as keyof typeof props]) {
          // Values may contain characters like `&`, `=` or `#` (e.g. file
          // names), which would corrupt the query string without encoding.
          params.push(
            `${key}=${encodeURIComponent(props[key as keyof typeof props] as string)}`,
          );
        }
      });
      navigate(
        // `${Routes.ParsedResult}/${id}?${QueryStringMap.KnowledgeId}=${knowledgeId}`,
        `${Routes.DataflowResult}?${params.join('&')}`,
      );
    },
    [navigate],
  );

  const navigateToModelSetting = useCallback(() => {
    navigate(`${Routes.Integrations}${Routes.Model}`);
  }, [navigate]);

  return {
    navigateToDatasetList,
    navigateToDataset,
    navigateToDatasetSection,
    navigateToDatasetOverview,
    navigateToHome,
    navigateToDefaultPage,
    navigateToProfile,
    navigateToChunkParsedResult,
    getQueryString,
    navigateToCompilationEditor,
    navigateToSearchList,
    navigateToSearch,
    navigateToFiles,
    navigateToFolder,
    navigateToSkills,
    navigateToUserSetting,
    navigateToUserSettingProfile,
    navigateToUserSettingApi,
    closeUserSetting,
    navigateToDataflowResult,
    navigateToDataFile,
    navigateToDatasetSetting,
    navigateToCompilation,
    navigateToDataSourceDetail,
    navigateToMemory,
    navigateToMemorySection,
    navigateToMemoryList,
    navigateToApplicationList,
    navigateToModelSetting,
  };
};
