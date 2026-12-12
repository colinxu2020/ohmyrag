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

// src/pages/next-searches/hooks.ts

import { useHandleFilterSubmit } from '@/components/list-filter-bar/use-handle-filter-submit';
import message from '@/components/ui/message';
import { getPermissionListParams } from '@/ee/hooks/permission-list-params';
import { ListDeletionKey } from '@/constants/list-deletion';
import { useSetModalState } from '@/hooks/common-hooks';
import { useHandleSearchChange } from '@/hooks/logic-hooks';
import { useNavigatePage } from '@/hooks/logic-hooks/navigate-hooks';
import searchService from '@/services/search-service';
import { markListItemsDeleted } from '@/utils/list-deletion-util';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useDebounce } from 'ahooks';
import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams } from 'react-router';

export const SearchKeys = {
  filters: () => ['searchFilters'] as const,
};

interface CreateSearchProps {
  name: string;
  description?: string;
}

interface CreateSearchResponse {
  search_id: string;
}

export const useCreateSearch = () => {
  const { t } = useTranslation();
  const {
    data,
    isError,
    mutateAsync: createSearchMutation,
  } = useMutation<CreateSearchResponse, Error, CreateSearchProps>({
    mutationKey: ['createSearch'],
    mutationFn: async (props) => {
      const { data: response } = await searchService.createSearch(props);
      if (response.code !== 0) {
        throw new Error(response.message || 'Failed to create search');
      }
      return response.data;
    },
    onSuccess: () => {
      message.success(t('message.created'));
    },
  });

  const createSearch = useCallback(
    (props: CreateSearchProps) => {
      return createSearchMutation(props);
    },
    [createSearchMutation],
  );

  return { data, isError, createSearch };
};

export interface SearchListParams {
  keywords?: string;
  parser_id?: string;
  page?: number;
  page_size?: number;
  orderby?: string;
  desc?: boolean;
  owner_ids?: string;
  permissions?: string;
}
export interface ISearchAppProps {
  avatar: any;
  create_time: number;
  created_by: string;
  user_id?: string;
  description: string;
  id: string;
  name: string;
  nickname: string;
  operator_permission?: number;
  status: string;
  tenant_avatar: any;
  tenant_id: string;
  update_time: number;
}
interface SearchListResponse {
  code: number;
  data: {
    search_apps: Array<ISearchAppProps>;
    total: number;
  };
  message: string;
}

export interface SearchFiltersResponse {
  filter: {
    owner: Array<{ id: string; label: string; count: number }>;
    permission?: Array<{ id: string; count: number }>;
  };
  total: number;
}

export const useFetchSearchList = () => {
  const {
    handleInputChange,
    searchString,
    setSearchString,
    pagination,
    setPagination,
  } = useHandleSearchChange();
  const debouncedSearchString = useDebounce(searchString, { wait: 500 });
  const { filterValue, setFilterValue, handleFilterSubmit } =
    useHandleFilterSubmit();
  const { data, isLoading, isError, refetch } = useQuery<
    SearchListResponse,
    Error
  >({
    queryKey: [
      'searchList',
      {
        debouncedSearchString,
        filterValue,
        ...pagination,
      },
    ],
    queryFn: async () => {
      const { data: response } = await searchService.getSearchList(
        {
          params: {
            keywords: debouncedSearchString,
            page_size: pagination.pageSize,
            page: pagination.current,
            owner_ids: filterValue.owner,
            ...getPermissionListParams(filterValue),
          },
          paramsSerializer: { indexes: null },
        },
        true,
      );
      if (response.code !== 0) {
        throw new Error(response.message || 'Failed to fetch search list');
      }
      return response;
    },
  });

  return {
    data,
    isLoading,
    isError,
    pagination,
    searchString,
    setSearchString,
    handleInputChange,
    setPagination,
    refetch,
    filterValue,
    setFilterValue,
    handleFilterSubmit,
  };
};

export const useFetchSearchFilters = () => {
  const {
    data,
    isFetching: isLoading,
    isError,
  } = useQuery<SearchFiltersResponse, Error>({
    queryKey: SearchKeys.filters(),
    initialData: { filter: { owner: [], permission: [] }, total: 0 },
    queryFn: async () => {
      const { data: response } = await searchService.getSearchList(
        { params: { type: 'filter' } },
        true,
      );
      if (response.code !== 0) {
        throw new Error(response.message || 'Failed to fetch search filters');
      }
      return response.data;
    },
  });

  return { data, isLoading, isError };
};

interface DeleteSearchProps {
  search_id: string;
}

interface DeleteSearchResponse {
  code: number;
  message: string;
}

export interface ISearchAppDetailProps {
  avatar: any;
  created_by: string;
  user_id?: string;
  description: string;
  id: string;
  name: string;
  search_config: {
    cross_languages: string[];
    doc_ids: string[];
    highlight: boolean;
    kb_ids: string[];
    keyword: boolean;
    rerank_id: string;
    use_rerank?: boolean;
    similarity_threshold: number;
    top_k: number;
    rerank_candidates_count: number;
    use_kg: boolean;
    keywords_similarity_weight?: number;
    web_search: boolean;
    meta_data_filter?: {
      method: string;
      manual: { key: string; op: string; value: string }[];
    };
  };
  tenant_id: string;
  update_time: number;
  operator_permission?: number;
}

interface SearchDetailResponse {
  code: number;
  data: ISearchAppDetailProps;
  message: string;
}

export const useFetchSearchDetail = () => {
  const { id: searchId } = useParams();

  const { data, isLoading, isError } = useQuery<SearchDetailResponse, Error>({
    queryKey: ['searchDetail', searchId],
    queryFn: async () => {
      const res = await searchService.getSearchDetail({ search_id: searchId });
      const response = res.data;
      if (response.code !== 0) {
        throw new Error(response.message || 'Failed to fetch search detail');
      }
      return response;
    },
  });

  return { data: data?.data, isLoading, isError };
};

export const useDeleteSearch = () => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const {
    data,
    isError,
    mutateAsync: deleteSearchMutation,
  } = useMutation<DeleteSearchResponse, Error, DeleteSearchProps>({
    mutationKey: ['deleteSearch'],
    mutationFn: async (props) => {
      const { data: response } = await searchService.deleteSearch(props);
      if (response.code !== 0) {
        throw new Error(response.message || 'Failed to delete search');
      }

      queryClient.invalidateQueries({ queryKey: ['searchList'] });
      queryClient.invalidateQueries({ queryKey: SearchKeys.filters() });
      markListItemsDeleted(ListDeletionKey.SearchList);
      return response;
    },
    onSuccess: () => {
      message.success(t('message.deleted'));
    },
  });

  const deleteSearch = useCallback(
    (props: DeleteSearchProps) => {
      return deleteSearchMutation(props);
    },
    [deleteSearchMutation],
  );

  return { data, isError, deleteSearch };
};

export type IUpdateSearchProps = Omit<ISearchAppDetailProps, 'id'> & {
  search_id: string;
};

export const useUpdateSearch = () => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const {
    data,
    isError,
    mutateAsync: updateSearchMutation,
  } = useMutation<any, Error, IUpdateSearchProps>({
    mutationKey: ['updateSearch'],
    mutationFn: async (formData) => {
      const { data: response } =
        await searchService.updateSearchSetting(formData);
      if (response.code !== 0) {
        throw new Error(response.message || 'Failed to update search');
      }
      return response.data;
    },
    onSuccess: (_, variables) => {
      message.success(t('message.updated'));
      queryClient.invalidateQueries({
        queryKey: ['searchDetail', variables.search_id],
      });
    },
  });

  const updateSearch = useCallback(
    (formData: IUpdateSearchProps) => {
      return updateSearchMutation(formData);
    },
    [updateSearchMutation],
  );

  return { data, isError, updateSearch };
};

export const useRenameSearch = () => {
  const [search, setSearch] = useState<ISearchAppProps>({} as ISearchAppProps);
  const { navigateToSearch } = useNavigatePage();
  const {
    visible: openCreateModal,
    hideModal: hideSearchRenameModal,
    showModal: showSearchRenameModal,
  } = useSetModalState();
  const { updateSearch } = useUpdateSearch();
  const { createSearch } = useCreateSearch();
  const [loading, setLoading] = useState(false);

  const handleShowSearchRenameModal = useCallback(
    (record?: ISearchAppProps) => {
      if (record) {
        setSearch(record);
      }
      showSearchRenameModal();
    },
    [showSearchRenameModal],
  );

  const handleHideModal = useCallback(() => {
    hideSearchRenameModal();
    setSearch({} as ISearchAppProps);
  }, [hideSearchRenameModal]);

  const onSearchRenameOk = useCallback(
    async (name: string, callBack?: () => void) => {
      setLoading(true);
      let saved = false;
      try {
        if (search?.id) {
          const response = await searchService.getSearchDetail({
            search_id: search.id,
          });
          const detail = response.data?.data;

          // oxlint-disable-next-line typescript/no-unused-vars
          const { id, created_by, update_time, ...searchDataTemp } = detail;
          await updateSearch({
            ...searchDataTemp,
            name,
            search_id: search.id,
          } as unknown as IUpdateSearchProps);
          saved = true;
        } else {
          const created = await createSearch({ name });
          if (created && !search?.id) {
            navigateToSearch(created.search_id)();
            saved = true;
          }
        }
      } catch {
        // Request failures are already reported by the request layer; keep
        // the dialog open so the user can retry.
      } finally {
        // Always release the loading state, even when the request throws.
        setLoading(false);
      }
      if (saved) {
        callBack?.();
        handleHideModal();
      }
    },
    [search, createSearch, handleHideModal, navigateToSearch, updateSearch],
  );
  return {
    searchRenameLoading: loading,
    initialSearchName: search?.name,
    onSearchRenameOk,
    openCreateModal,
    hideSearchRenameModal: handleHideModal,
    showSearchRenameModal: handleShowSearchRenameModal,
  };
};
