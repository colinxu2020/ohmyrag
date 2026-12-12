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

import { ITestingResult } from '@/interfaces/database/dataset';
import kbService from '@/services/knowledge-service';
import { useMutation } from '@tanstack/react-query';
import {
  Dispatch,
  SetStateAction,
  useCallback,
  useEffect,
  useState,
} from 'react';
import { ISearchAppDetailProps } from '../next-searches/hooks';
import { useClickDrawer } from './document-preview-modal/hooks';

export interface ISearchingProps {
  searchText?: string;
  data: ISearchAppDetailProps;
  setIsSearching?: Dispatch<SetStateAction<boolean>>;
  setSearchText?: Dispatch<SetStateAction<string>>;
}

export type ISearchReturnProps = ReturnType<typeof useSearching>;

type SearchRequest = {
  question: string;
  documentIds: string[];
  size: number;
};

export const useSearching = ({
  searchText,
  data,
  setSearchText,
}: ISearchingProps) => {
  const [searchStr, setSearchStr] = useState('');
  const [selectedDocumentIds, setSelectedDocumentIds] = useState<string[]>([]);
  const [documents, setDocuments] = useState<ITestingResult['documents']>([]);
  const [pageSize, setPageSize] = useState(10);
  const drawer = useClickDrawer();
  const {
    mutate,
    data: result,
    isPending,
    reset,
  } = useMutation({
    mutationKey: ['searchDatasets', data.id],
    mutationFn: async ({
      question,
      documentIds,
      size,
    }: SearchRequest): Promise<ITestingResult> => {
      const { data: response } = await kbService.retrievalTest({
        kb_id: data.search_config.kb_ids,
        search_id: data.id,
        document_ids: documentIds,
        question,
        highlight: true,
        page: 1,
        page_size: size,
      });
      const matches = response.code === 0 ? response.data : null;
      return {
        chunks: matches?.chunks ?? [],
        total: matches?.total ?? 0,
        documents: matches?.doc_aggs ?? [],
      };
    },
  });

  const search = useCallback(
    (question: string, documentIds: string[], size: number) => {
      if (!question) return;
      mutate(
        { question, documentIds, size },
        {
          onSuccess: (matches) => {
            if (!documentIds.length) setDocuments(matches.documents);
          },
        },
      );
    },
    [mutate],
  );

  const handleSearch = useCallback(
    (value: string) => {
      const question = value.trim();
      setSearchStr(question);
      setDocuments([]);
      setSelectedDocumentIds([]);
      if (!question) {
        reset();
        return;
      }
      search(question, [], pageSize);
    },
    [pageSize, reset, search],
  );

  useEffect(() => {
    if (searchText) {
      handleSearch(searchText);
      setSearchText?.('');
    }
  }, [searchText, handleSearch, setSearchText]);

  const handleTestChunk = useCallback(
    (ids: string[]) => {
      search(searchStr, ids, pageSize);
    },
    [pageSize, search, searchStr],
  );

  const handleTopChange = useCallback(
    (size: number) => {
      setPageSize(size);
      search(searchStr, selectedDocumentIds, size);
    },
    [search, searchStr, selectedDocumentIds],
  );

  return {
    ...drawer,
    handleTestChunk,
    setSelectedDocumentIds,
    selectedDocumentIds,
    searchStr,
    isSearchStrEmpty: !searchStr,
    loading: isPending,
    documents,
    chunks: result?.chunks ?? [],
    total: result?.total ?? 0,
    handleSearch,
    pageSize,
    handleTopChange,
  };
};

export const useCheckSettings = (data: ISearchAppDetailProps) => {
  if (!data) {
    return {
      openSetting: false,
    };
  }
  const { search_config, name } = data;
  const { kb_ids } = search_config;
  return {
    openSetting: kb_ids && kb_ids.length > 0 && name ? false : true,
  };
};
