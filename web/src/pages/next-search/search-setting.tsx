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

import AvatarNameDescription from '@/components/avatar-name-description';
import { SettingsFormLayout } from '@/components/settings-form-layout';
import { KnowledgeBaseFormField } from '@/components/knowledge-base-item';
import { MetadataFilter } from '@/components/metadata-filter';
import { RerankCandidatesCountFormField } from '@/components/rerank-candidates-count-item';
import { SimilaritySliderFormField } from '@/components/similarity-slider';
import { Button } from '@/components/ui/button';
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form';
import { Spin } from '@/components/ui/spin';
import { Switch } from '@/components/ui/switch';
import {
  useRevalidateStaleDatasetIds,
  useStaleDatasetFormSchema,
} from '@/hooks/use-stale-dataset-validation';
import { useFetchTenantInfo } from '@/hooks/use-user-setting-request';
import {
  ModelResourceAccessUserIdContext,
  ModelResourceTenantIdContext,
} from '@/hooks/use-llm-request';
import { zodResolver } from '@hookform/resolvers/zod';
import { useCallback, useEffect, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import {
  ISearchAppDetailProps,
  IUpdateSearchProps,
  useUpdateSearch,
} from '../next-searches/hooks';
import { RerankFormFields } from '@/components/rerank';
import { useCanManageSearch } from '@/ee/pages/next-searches/search-dropdown-guard';
import {
  SearchSettingFormData,
  useRevalidatePersistedModels,
  useSearchSettingFormSchema,
} from './search-setting-hooks';

interface SearchSettingProps {
  onClose: () => void;
  data: ISearchAppDetailProps;
}

function SearchSetting({ onClose, data }: SearchSettingProps) {
  const canEdit = useCanManageSearch(
    data?.operator_permission ?? 0,
    data?.tenant_id,
  );
  const { search_config } = data || {};
  const { t } = useTranslation();
  const { formSchema: searchSettingSchema, modelsFetched } =
    useSearchSettingFormSchema(data?.tenant_id, data?.user_id ?? null);
  const { formSchema, datasetsFetched } = useStaleDatasetFormSchema(
    searchSettingSchema,
    search_config?.kb_ids,
    {
      fieldName: 'search_config.kb_ids',
      accessUserId: data?.user_id ?? null,
    },
  );
  const formMethods = useForm<SearchSettingFormData>({
    resolver: zodResolver(formSchema),
    mode: 'onChange',
    // Radix sliders are span-based and ignore <fieldset disabled>, so disable
    // the whole form to also lock slider dragging for read-only users.
    disabled: !canEdit,
  });

  useRevalidateStaleDatasetIds(
    formMethods,
    datasetsFetched,
    'search_config.kb_ids',
  );
  const descriptionDefaultValue = t('search.descriptionValue');
  const resetForm = useCallback(() => {
    formMethods.reset({
      search_id: data?.id,
      name: data?.name || '',
      avatar: data?.avatar || '',
      description: data?.description || descriptionDefaultValue,
      search_config: {
        kb_ids: search_config?.kb_ids || [],
        keywords_similarity_weight:
          search_config?.keywords_similarity_weight ?? 0.7,
        web_search: search_config?.web_search || false,
        doc_ids: [],
        similarity_threshold: search_config?.similarity_threshold ?? 0.2,
        use_kg: false,
        rerank_id: search_config?.rerank_id || '',
        use_rerank: search_config?.rerank_id ? true : false,
        rerank_candidates_count: search_config?.rerank_candidates_count ?? 100,
        highlight: false,
        keyword: false,
        meta_data_filter: search_config?.meta_data_filter,
      },
    });
  }, [data, search_config, formMethods, descriptionDefaultValue]);

  useEffect(() => {
    resetForm();
  }, [resetForm]);

  const handleCancel = useCallback(() => {
    resetForm();
    onClose();
  }, [onClose, resetForm]);

  const { rerankModelEnabled } = useRevalidatePersistedModels({
    control: formMethods.control,
    trigger: formMethods.trigger,
    modelsFetched,
  });

  const { updateSearch } = useUpdateSearch();
  const [formSubmitLoading, setFormSubmitLoading] = useState(false);
  const { data: systemSetting } = useFetchTenantInfo();
  const onSubmit = async (
    formData: IUpdateSearchProps & { tenant_id: string },
  ) => {
    if (!canEdit) return;
    try {
      setFormSubmitLoading(true);
      const { search_config, ...other_formdata } = formData;
      const {
        keywords_similarity_weight,
        use_rerank,
        rerank_id,
        ...other_config
      } = search_config;
      await updateSearch({
        ...other_formdata,
        search_config: {
          ...other_config,
          keywords_similarity_weight,
          rerank_id: use_rerank ? rerank_id : '',
        },
        tenant_id: systemSetting.tenant_id,
      });
      onClose();
    } catch (error) {
      console.error('Failed to update search:', error);
    } finally {
      setFormSubmitLoading(false);
    }
  };

  const handleFormSubmit = formMethods.handleSubmit(
    (data) => {
      onSubmit(data as unknown as IUpdateSearchProps);
    },
    (error) => {
      console.error(error, formMethods.getValues());
    },
  );

  const searchActions = (
    <>
      <Button type="button" variant="transparent" onClick={handleCancel}>
        {t('search.cancelText')}
      </Button>
      {canEdit && (
        <Button
          data-testid="search-settings-save"
          type="submit"
          disabled={formSubmitLoading}
        >
          {formSubmitLoading && (
            <div className="size-4">
              <Spin size="small" />
            </div>
          )}
          {t('search.okText')}
        </Button>
      )}
    </>
  );

  return (
    <ModelResourceTenantIdContext.Provider value={data?.tenant_id}>
      <ModelResourceAccessUserIdContext.Provider value={data?.user_id ?? null}>
        <Form {...formMethods}>
          <form
            onSubmit={handleFormSubmit}
            className="flex h-full min-h-0 flex-col"
          >
            <SettingsFormLayout
              className="text-text-primary"
              data-testid="search-detail-settings"
              header={
                <div className="mb-8 text-base text-text-primary">
                  {t('search.searchSettings')}
                </div>
              }
              actions={searchActions}
            >
              <fieldset disabled={!canEdit} className="contents">
                <div className="space-y-6 p-1 text-text-secondary">
                  <AvatarNameDescription avatarField="avatar" />

                  <KnowledgeBaseFormField
                    name="search_config.kb_ids"
                    required
                    accessUserId={data?.user_id}
                  ></KnowledgeBaseFormField>
                  <MetadataFilter prefix="search_config."></MetadataFilter>
                  <SimilaritySliderFormField
                    isTooltipShown
                    similarityName="search_config.similarity_threshold"
                    similarityWeightName="search_config.keywords_similarity_weight"
                    numberInputClassName="rounded-sm"
                  ></SimilaritySliderFormField>
                  <RerankCandidatesCountFormField
                    name="search_config.rerank_candidates_count"
                    defaultValue={100}
                  ></RerankCandidatesCountFormField>
                  {/* Rerank Model */}
                  <FormField
                    control={formMethods.control}
                    name="search_config.use_rerank"
                    render={({ field }) => (
                      <FormItem className="flex flex-row items-start space-x-3 space-y-0">
                        <FormControl>
                          <Switch
                            checked={field.value}
                            onCheckedChange={field.onChange}
                          />
                        </FormControl>
                        <FormLabel>{t('search.rerankModel')}</FormLabel>
                      </FormItem>
                    )}
                  />
                  {rerankModelEnabled && (
                    <>
                      <RerankFormFields
                        prefix={'search_config.'}
                        required
                      ></RerankFormFields>
                    </>
                  )}
                </div>
              </fieldset>
            </SettingsFormLayout>
          </form>
        </Form>
      </ModelResourceAccessUserIdContext.Provider>
    </ModelResourceTenantIdContext.Provider>
  );
}

export { SearchSetting };
