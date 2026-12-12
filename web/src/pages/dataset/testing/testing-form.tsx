'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import { useForm, useWatch } from 'react-hook-form';
import { z } from 'zod';

import { CrossLanguageFormField } from '@/components/cross-language-form-field';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { ArrowUp } from 'lucide-react';
import { RerankCandidatesCountFormField } from '@/components/rerank-candidates-count-item';
import {
  MetadataFilter,
  MetadataFilterSchema,
} from '@/components/metadata-filter';
import { RerankFormFields } from '@/components/rerank';
import {
  SimilaritySliderFormField,
  initialSimilarityThresholdValue,
  initialKeywordsSimilarityWeightValue,
  similarityThresholdSchema,
  keywordsSimilarityWeightSchema,
} from '@/components/similarity-slider';
import { TopSelectFormItem } from '@/components/top-select';
import { Form, FormField, FormItem, FormMessage } from '@/components/ui/form';

import { useTestRetrieval } from '@/hooks/use-knowledge-request';
import { ITestRetrievalRequestBody } from '@/interfaces/request/knowledge';
import { trim } from 'lodash';
import { useCallback, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams } from 'react-router';
import { useResourceTenantId } from '../contexts/knowledge-base-context';

type TestingFormProps = Pick<
  ReturnType<typeof useTestRetrieval>,
  'loading' | 'refetch' | 'setValues'
>;

export default function TestingForm({
  loading,
  refetch,
  setValues,
}: TestingFormProps) {
  const { t } = useTranslation();
  const { id } = useParams();
  const resourceTenantId = useResourceTenantId();
  const knowledgeBaseId = id;
  const integerValidationMessage = t('knowledgeDetails.testIntegerValidation');

  const formSchema = z
    .object({
      question: z.string().min(1, {
        message: t('knowledgeDetails.testTextPlaceholder'),
      }),
      ...similarityThresholdSchema,
      ...keywordsSimilarityWeightSchema,
      dataset_ids: z.array(z.string()).optional(),
      ...MetadataFilterSchema,
      page_size: z.number().int(integerValidationMessage).min(1).max(100),
      rerank_candidates_count: z
        .number()
        .int(integerValidationMessage)
        .min(64)
        .max(256),
    })
    .refine((values) => values.rerank_candidates_count >= values.page_size, {
      message: t('chat.rerankCandidatesCountValidation'),
      path: ['rerank_candidates_count'],
    });

  const form = useForm<z.infer<typeof formSchema>>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      ...initialSimilarityThresholdValue,
      ...initialKeywordsSimilarityWeightValue,
      dataset_ids: [knowledgeBaseId],
      page_size: 10,
      rerank_candidates_count: 64,
    },
  });

  const question = form.watch('question');

  const values = useWatch({ control: form.control });

  useEffect(() => {
    setValues(values as ITestRetrievalRequestBody);
  }, [setValues, values]);

  const onSubmit = useCallback(() => {
    refetch();
  }, [refetch]);

  const submit = form.handleSubmit(onSubmit);
  const disabled = loading || !trim(question);
  const handleKeyDown = (event: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (
      event.key === 'Enter' &&
      !event.shiftKey &&
      !event.nativeEvent.isComposing
    ) {
      event.preventDefault();
      if (!disabled) void submit();
    }
  };

  return (
    <Form {...form}>
      <div className="size-full flex flex-col">
        <div className="px-5 h-0 flex-1">
          <section className="h-full overflow-auto space-y-5">
            <SimilaritySliderFormField
              isTooltipShown={true}
            ></SimilaritySliderFormField>
            <RerankFormFields
              resourceTenantId={resourceTenantId}
            ></RerankFormFields>
            <CrossLanguageFormField
              name={'cross_languages'}
            ></CrossLanguageFormField>
            <MetadataFilter prefix=""></MetadataFilter>
            <RerankCandidatesCountFormField></RerankCandidatesCountFormField>
            <TopSelectFormItem></TopSelectFormItem>
          </section>
        </div>

        <footer className="flex-0 p-5">
          <FormField
            control={form.control}
            name="question"
            render={({ field }) => (
              <FormItem>
                <form
                  onSubmit={submit}
                  className="flex items-end gap-2 rounded-[28px] border-0.5 border-border-default bg-bg-card p-2 focus-within:outline focus-within:outline-accent-primary"
                >
                  <Textarea
                    {...field}
                    value={field.value ?? ''}
                    disabled={loading}
                    onKeyDown={handleKeyDown}
                    placeholder={t('knowledgeDetails.testTextPlaceholder')}
                    className="min-h-10 flex-1 overflow-auto !border-transparent !bg-transparent !shadow-none !ring-transparent"
                    autoSize={{ minRows: 1, maxRows: 8 }}
                    resize="none"
                  />
                  <Button
                    type="submit"
                    size="icon"
                    className="rounded-full"
                    disabled={disabled}
                    loading={loading}
                    aria-label={t('header.search')}
                  >
                    <ArrowUp className="size-5" />
                  </Button>
                </form>
                <FormMessage />
              </FormItem>
            )}
          />
        </footer>
      </div>
    </Form>
  );
}
