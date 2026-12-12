import { useFetchBuiltinPipelines } from '@/hooks/use-pipeline-request';
import {
  buildParserOptionValue,
  ParserOptionKind,
} from '@/hooks/use-parser-options';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { TreeSelectNode } from '../tree-select-utils';

export function useParserTreeData({
  value,
  accessUserId,
}: {
  value?: string;
  accessUserId?: string;
}) {
  const { t } = useTranslation();
  const { options: builtinOptions, loading: builtinLoading } =
    useFetchBuiltinPipelines(accessUserId);
  const builtInTag = t('knowledgeConfiguration.builtInSuffix').trim();
  const treeData = useMemo(
    () =>
      builtinOptions.map((option): TreeSelectNode => ({
        id: buildParserOptionValue(ParserOptionKind.BuiltIn, option.value),
        title: option.label,
        searchKeywords: [option.label],
        label: (
          <span className="flex items-center gap-1.5 min-w-0">
            <span className="truncate">{option.label}</span>
            <span className="shrink-0 rounded-md bg-bg-card px-1.5 py-0.5 text-xs text-text-secondary">
              {builtInTag}
            </span>
          </span>
        ),
      })),
    [builtinOptions, builtInTag],
  );
  return {
    treeData,
    loading: builtinLoading,
    selectedLeafExists: treeData.some((node) => node.id === value),
  };
}
