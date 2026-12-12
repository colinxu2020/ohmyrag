import { DSL, IBuiltinPipelineListResponse } from '@/interfaces/database/agent';
import { ModelResourceAccessUserIdContext } from '@/hooks/use-llm-request';
import pipelineService from '@/services/builtin-pipeline-service';
import { useQuery } from '@tanstack/react-query';
import { useContext } from 'react';

export const BuiltinPipelineKeys = {
  list: (type: string, accessUserId?: string | null) =>
    ['builtinPipelines', type, accessUserId] as const,
  detail: (id: string) => ['builtinPipeline', id] as const,
};

export const useFetchBuiltinPipelines = (requestedAccessUserId?: string) => {
  const contextAccessUserId = useContext(ModelResourceAccessUserIdContext);
  const accessUserId = requestedAccessUserId ?? contextAccessUserId;
  const {
    data,
    isFetching: loading,
    isError,
  } = useQuery<IBuiltinPipelineListResponse>({
    queryKey: BuiltinPipelineKeys.list('builtin', accessUserId),
    enabled: accessUserId !== null && accessUserId !== '',
    initialData: { canvas: [], total: 0 },
    gcTime: 0,
    queryFn: async () => {
      const { data } = await pipelineService.listBuiltinPipelines(
        {
          params: {
            type: 'builtin',
            ...(accessUserId ? { access_user_id: accessUserId } : {}),
          },
        },
        true,
      );
      return data?.data ?? { canvas: [], total: 0 };
    },
  });

  const options =
    data?.canvas?.map((item) => ({
      label: item.title,
      value: item.id,
    })) ?? [];

  return { data, loading, isError, options };
};

export const useFetchPipelineDslByPipelineId = (pipelineId?: string) => {
  const { data: builtinDsl, isFetching: builtinLoading } = useQuery({
    queryKey: BuiltinPipelineKeys.detail(pipelineId!),
    gcTime: 0,
    enabled: !!pipelineId,
    queryFn: async (): Promise<DSL | undefined> => {
      const { data } = await pipelineService.getBuiltinPipeline(pipelineId!);
      return data?.data?.dsl;
    },
  });
  return {
    dsl: builtinDsl,
    loading: builtinLoading,
  };
};
