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

import { FilterValue } from '@/components/list-filter-bar/interface';
import { hasActiveFilter } from '@/components/list-filter-bar/utils';
import { FormInstance } from '@/interfaces/antd-compat';
import { Pagination } from '@/interfaces/common';
import { IKnowledgeFile } from '@/interfaces/database/dataset';
import { changeLanguageAsync } from '@/locales/config';
import {
  consumeListDeletionMarker,
  discardListDeletionMarker,
} from '@/utils/list-deletion-util';
import axios from 'axios';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslate } from './common-hooks';
import { useSetPaginationParams } from './route-hook';
import { useSaveSetting } from './use-user-setting-request';

export function usePrevious<T>(value: T) {
  const ref = useRef<T>();
  useEffect(() => {
    ref.current = value;
  }, [value]);
  return ref.current;
}

export const useSetSelectedRecord = <T = IKnowledgeFile>() => {
  const [currentRecord, setCurrentRecord] = useState<T>({} as T);

  const setRecord = (record: T) => {
    setCurrentRecord(record);
  };

  return { currentRecord, setRecord };
};

export const useChangeLanguage = () => {
  const { saveSetting } = useSaveSetting();

  const changeLanguage = useCallback(
    (lng: string) => {
      changeLanguageAsync(lng);
      saveSetting({ language: lng });
    },
    [saveSetting],
  );

  return changeLanguage;
};

export const useGetPaginationWithRouter = () => {
  const { t } = useTranslate('common');
  const {
    setPaginationParams,
    page,
    size: pageSize,
  } = useSetPaginationParams();

  const onPageChange: Pagination['onChange'] = useCallback(
    (pageNumber: number, size?: number) => {
      if (size !== pageSize) {
        setPaginationParams(1, size);
      } else {
        setPaginationParams(pageNumber, size);
      }
    },
    [setPaginationParams, pageSize],
  );

  const setCurrentPagination = useCallback(
    (pagination: { page: number; pageSize?: number; total?: number }) => {
      if (pagination.pageSize !== pageSize) {
        pagination.page = 1; // Reset to first page if pageSize changes
      }
      setPaginationParams(pagination.page, pagination.pageSize);
    },
    [setPaginationParams, pageSize],
  );

  const pagination: Pagination = useMemo(() => {
    return {
      showQuickJumper: true,
      total: 0,
      showSizeChanger: true,
      current: page,
      pageSize: pageSize,
      pageSizeOptions: [1, 2, 10, 20, 50, 100],
      onChange: onPageChange,
      showTotal: (total: number) => `${t('total')} ${total}`,
    };
  }, [t, onPageChange, page, pageSize]);

  return {
    pagination,
    setPagination: setCurrentPagination,
  };
};

// When the current page becomes empty (e.g. after deleting the last card on
// the last page), navigate back to the previous page automatically. When the
// empty page was caused by a deletion (recorded via markListItemsDeleted) and
// a search or filter is active, clear them and jump to the first page of the
// unfiltered list instead — the filtered result set no longer exists, so the
// previous page of it would be meaningless.
export const useGoToPreviousPageOnEmpty = (
  listLength: number | undefined,
  loading: boolean = false,
  options?: {
    deletionKey?: string;
    searchString?: string;
    setSearchString?: (value: string) => void;
    filterValue?: FilterValue;
    setFilterValue?: (value: FilterValue) => void;
  },
) => {
  const { pagination, setPagination } = useGetPaginationWithRouter();
  const optionsRef = useRef(options);
  optionsRef.current = options;

  useEffect(() => {
    if (loading || listLength !== 0 || pagination.current <= 1) {
      return;
    }

    const {
      deletionKey,
      searchString,
      setSearchString,
      filterValue,
      setFilterValue,
    } = optionsRef.current ?? {};
    const clearedByDeletion =
      deletionKey &&
      (Boolean(searchString) || hasActiveFilter(filterValue)) &&
      consumeListDeletionMarker(deletionKey);

    if (clearedByDeletion) {
      setSearchString?.('');
      setFilterValue?.({});
      setPagination({ page: 1, pageSize: pagination.pageSize });
    } else {
      if (deletionKey) {
        // The empty page was not caused by a deletion (e.g. a search with no
        // matches); drop any stale marker so it cannot fire later.
        discardListDeletionMarker(deletionKey);
      }
      setPagination({
        page: pagination.current - 1,
        pageSize: pagination.pageSize,
      });
    }
  }, [listLength, loading, pagination, setPagination]);
};

export const useHandleSearchChange = () => {
  const [searchString, setSearchString] = useState('');
  const { pagination, setPagination } = useGetPaginationWithRouter();
  const handleInputChange = useCallback(
    (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const value = e.target.value;
      setSearchString(value);
      setPagination({ page: 1 });
    },
    [setPagination],
  );

  return {
    handleInputChange,
    searchString,
    setSearchString,
    pagination,
    setPagination,
  };
};

export const useGetPagination = (options?: { pageSize?: number }) => {
  const [pagination, setPagination] = useState({
    page: 1,
    pageSize: options?.pageSize ?? 10,
    total: 0,
  });
  const { t } = useTranslate('common');

  const onPageChange: Pagination['onChange'] = useCallback(
    (pageNumber: number, pageSize?: number) => {
      setPagination((pre) => ({
        ...pre,
        page: pageNumber,
        pageSize: pageSize ?? pre.pageSize,
      }));
    },
    [],
  );

  const changePagination = useCallback(
    (pagination: { page: number; pageSize?: number; total?: number }) => {
      setPagination((prev) => ({ ...prev, ...pagination }));
    },
    [],
  );

  const currentPagination: Pagination = useMemo(() => {
    return {
      showQuickJumper: true,
      total: pagination.total ?? 0,
      showSizeChanger: true,
      current: pagination.page,
      pageSize: pagination.pageSize,
      pageSizeOptions: [1, 2, 10, 20, 50, 100],
      onChange: onPageChange,
      showTotal: (total: number) => `${t('total')} ${total}`,
    };
  }, [t, onPageChange, pagination]);

  return {
    pagination: currentPagination,
    changePagination,
    setPagination,
  };
};

export interface AppConf {
  appName: string;
}

export const useFetchAppConf = () => {
  const [appConf, setAppConf] = useState<AppConf>({} as AppConf);
  const fetchAppConf = useCallback(async () => {
    const ret = await axios.get('/conf.json');

    setAppConf(ret.data);
  }, []);

  useEffect(() => {
    fetchAppConf();
  }, [fetchAppConf]);

  return appConf;
};

export const useSelectItem = (defaultId?: string) => {
  const [selectedId, setSelectedId] = useState('');

  const handleItemClick = useCallback(
    (id: string) => () => {
      setSelectedId(id);
    },
    [],
  );

  useEffect(() => {
    if (defaultId) {
      setSelectedId(defaultId);
    }
  }, [defaultId]);

  return { selectedId, handleItemClick };
};

// reset form fields when modal is form, closed
export const useResetFormOnCloseModal = ({
  form,
  visible,
}: {
  form: FormInstance;
  visible?: boolean;
}) => {
  const prevOpenRef = useRef<boolean>();
  useEffect(() => {
    prevOpenRef.current = visible;
  }, [visible]);
  const prevOpen = prevOpenRef.current;

  useEffect(() => {
    if (!visible && prevOpen) {
      form.resetFields();
    }
  }, [form, prevOpen, visible]);
};
