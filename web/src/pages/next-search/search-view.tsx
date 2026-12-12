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

import { EmptyType } from '@/components/empty/constant';
import Empty from '@/components/empty/empty';
import { FileIcon } from '@/components/icon-font';
import { ImageWithPopover } from '@/components/image';
import { TopSelect } from '@/components/top-select';
import { useAutoResizeTextarea } from '@/hooks/use-auto-resize-textarea';
import { cn } from '@/lib/utils';
import { Search, X } from 'lucide-react';
import {
  Dispatch,
  SetStateAction,
  useCallback,
  useEffect,
  useRef,
  useState,
} from 'react';
import { useTranslation } from 'react-i18next';
import { ISearchAppDetailProps } from '../next-searches/hooks';
import PdfDrawer from './document-preview-modal';
import { ISearchReturnProps } from './hooks';
import './index.less';
import { RAGFlowLogo } from './ragflow-logo';
import RetrievalDocuments from './retrieval-documents';
import { sanitizeChunkText } from '@/utils/dom-util';
import classNames from 'classnames';

export default function SearchingView({
  setIsSearching,
  searchData,
  handleTestChunk,
  setSelectedDocumentIds,
  selectedDocumentIds,
  isSearchStrEmpty,
  searchStr,
  visible,
  hideModal,
  documentId,
  selectedChunk,
  clickDocumentButton,
  chunks,
  documents,
  loading: retrievalLoading,
  total,
  handleSearch,
  pageSize,
  handleTopChange,
  showLogo = true,
}: ISearchReturnProps & {
  setIsSearching?: Dispatch<SetStateAction<boolean>>;
  searchData: ISearchAppDetailProps;
  showLogo?: boolean;
}) {
  const { t } = useTranslation();
  const handleLogoClick = useCallback(() => {
    setIsSearching?.(false);
  }, [setIsSearching]);

  const [searchText, setSearchText] = useState<string>('');
  const searchInputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    setSearchText(searchStr);
  }, [searchStr, setSearchText]);

  const isMultiLine = useAutoResizeTextarea(searchInputRef, searchText);
  return (
    <section
      className={cn(
        'relative w-full flex transition-all justify-start items-center h-full',
      )}
    >
      {/* search header */}
      <div
        className={cn(
          'relative z-10 mx-auto flex h-full w-full max-w-5xl items-start justify-start px-8 pt-8 text-transparent',
        )}
      >
        {showLogo && <RAGFlowLogo onClick={handleLogoClick} />}
        <div
          className={cn(
            'rounded-lg text-primary text-xl sticky flex h-full min-w-0 flex-1 flex-col justify-center',
            showLogo ? 'ml-16 3xl:w-2/3 3xl:flex-none' : 'ml-0',
          )}
        >
          <div className={cn('flex flex-col justify-start items-start w-full')}>
            <div className="relative w-full text-primary">
              <textarea
                ref={searchInputRef}
                rows={1}
                placeholder={t('search.searchGreeting')}
                className={cn(
                  'w-full rounded-full py-4 pl-4 !pr-[8rem] text-primary text-lg bg-bg-base border border-border-button resize-none scrollbar-thin outline-none focus-visible:ring-1 focus-visible:ring-text-primary/50 disabled:cursor-not-allowed disabled:opacity-50',
                  isMultiLine ? 'rounded-3xl' : 'rounded-full',
                )}
                value={searchText}
                onChange={(e) => {
                  setSearchText(e.target.value);
                }}
                onKeyDown={(e) => {
                  if (
                    e.key === 'Enter' &&
                    !e.shiftKey &&
                    !e.nativeEvent.isComposing
                  ) {
                    e.preventDefault();
                    handleSearch(searchText);
                  }
                }}
              />
              <div
                className={cn(
                  'absolute  right-3 flex items-center gap-3',
                  isMultiLine ? 'bottom-3' : 'top-1/2 -translate-y-1/2',
                )}
              >
                {searchText && (
                  <X
                    className="text-text-secondary cursor-pointer opacity-80 hover:opacity-100"
                    size={16}
                    onClick={() => {
                      setSearchText('');
                      handleSearch('');
                    }}
                  />
                )}
                <span className="h-4 w-px bg-border-button" aria-hidden />
                <button
                  type="button"
                  className="flex size-9 items-center justify-center rounded-full bg-text-primary text-bg-base shadow transition-opacity hover:opacity-90"
                  onClick={() => {
                    handleSearch(searchText);
                  }}
                >
                  <Search size={18} />
                </button>
              </div>
            </div>
          </div>
          {/* search body */}
          <div
            className="w-full mt-5 overflow-auto scrollbar-thin "
            style={{ height: 'calc(100vh - 250px)' }}
          >
            {/* retrieval documents */}
            {!isSearchStrEmpty && (
              <section className="flex justify-start items-center gap-4">
                <div className="w-44 ">
                  <RetrievalDocuments
                    selectedDocumentIds={selectedDocumentIds}
                    setSelectedDocumentIds={setSelectedDocumentIds}
                    onTesting={handleTestChunk}
                    documents={documents}
                  ></RetrievalDocuments>
                </div>
                <div className="w-44">
                  <TopSelect
                    max={
                      searchData.search_config.rerank_candidates_count ?? 100
                    }
                    value={pageSize}
                    onChange={handleTopChange}
                  ></TopSelect>
                </div>
                <span className="ml-auto text-sm text-text-secondary pr-2">
                  {t('common.total')}: {total}
                </span>
              </section>
            )}
            <div className="mt-3 ">
              {chunks?.length > 0 && (
                <>
                  {chunks.map((chunk, index) => {
                    return (
                      <div key={index}>
                        <div className="w-full flex flex-col">
                          <div className="w-full">
                            {chunk.image_id && (
                              <ImageWithPopover
                                id={chunk.image_id}
                                documentId={chunk.document_id}
                              ></ImageWithPopover>
                            )}
                            <div
                              dangerouslySetInnerHTML={{
                                __html: sanitizeChunkText(
                                  chunk.highlight || chunk.content,
                                ).trim(),
                              }}
                              className={classNames(
                                // Keep whitespaces?
                                'text-wrap break-words whitespace-pre text-base overflow-x-auto scrollbar-thin',
                                '[&_em]:text-accent-primary [&_em]:not-italic',
                                '[&_table]:w-full [&_table]:min-w-max [&_table]:border-collapse [&_table]:text-sm',
                                '[&_th]:border [&_th]:border-border-button [&_th]:bg-bg-card [&_th]:px-2 [&_th]:py-1 [&_th]:text-left',
                                '[&_td]:border [&_td]:border-border-button [&_td]:px-2 [&_td]:py-1 [&_td]:whitespace-nowrap',
                              )}
                            />
                          </div>
                          {chunk.document_id !== chunk.dataset_id && (
                            <div
                              className="flex gap-2 items-center text-xs text-text-secondary border p-1 rounded-lg w-fit mt-3"
                              onClick={() =>
                                clickDocumentButton(
                                  chunk.document_id,
                                  chunk as any,
                                )
                              }
                            >
                              <FileIcon
                                name={chunk.document_keyword}
                              ></FileIcon>
                              {chunk.document_keyword}
                            </div>
                          )}
                        </div>
                        {index < chunks.length - 1 && (
                          <div className="w-full border-b border-border-default/80 mt-6 mb-2"></div>
                        )}
                      </div>
                    );
                  })}
                </>
              )}
            </div>
            {!isSearchStrEmpty &&
              !retrievalLoading &&
              total <= 0 &&
              chunks?.length <= 0 && (
                <div className="h-2/5 flex items-center justify-center">
                  <Empty type={EmptyType.SearchData} iconWidth={80} />
                </div>
              )}
          </div>
        </div>
      </div>

      {visible && (
        <PdfDrawer
          visible={visible}
          hideModal={hideModal}
          documentId={documentId}
          chunk={selectedChunk}
        ></PdfDrawer>
      )}
    </section>
  );
}

/*
 * Enterprise modifications - keep on sync from open-source ragflow.
 * - Constrain search result widths and make wide chunk tables horizontally
 *   scrollable; this page-specific markup cannot be replaced by an overlay.
 */
