import message from '@/components/ui/message';
import { useState, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import type {
  AccessView,
  SubjectKind,
} from '@/interfaces/database/knowledge-access';
import type {
  AccessTarget,
  AccessUpdate,
} from '@/interfaces/request/knowledge-access';
import {
  listResources,
  onAccessExpiry,
  findSubjects,
  getPolicy,
  savePolicy,
} from '@/services/knowledge-access-service';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

const AccessKeys = {
  all: () => ['knowledge-access'] as const,
  resources: () => ['knowledge-access', 'resources'] as const,
  page: (dataset: string, q: string, page: number) =>
    [...AccessKeys.resources(), dataset, q, page] as const,
  subjects: (kind: SubjectKind, q: string) =>
    ['knowledge-access', 'subjects', kind, q] as const,
  policy: (target: AccessTarget) =>
    ['knowledge-access', 'policy', target.kind, target.id] as const,
};

const SessionQuery = {
  gcTime: 0,
  retry: false,
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
};

export function useAccessExpired() {
  const client = useQueryClient();
  const [expired, setExpired] = useState(false);
  useEffect(
    () =>
      onAccessExpiry(() => {
        setExpired(true);
        client.removeQueries({ queryKey: AccessKeys.all() });
      }),
    [client],
  );
  return expired;
}

export function useRefreshCatalog() {
  const client = useQueryClient();
  return () => client.invalidateQueries({ queryKey: AccessKeys.resources() });
}
export function useAccessResources(
  dataset: string,
  query: string,
  page: number,
) {
  return useQuery({
    ...SessionQuery,
    queryKey: AccessKeys.page(dataset, query, page),
    queryFn: ({ signal }) => listResources(dataset, query, page, signal),
  });
}
export function useAccessSubjects(kind: SubjectKind, query: string) {
  return useQuery({
    ...SessionQuery,
    enabled: query.length > 0,
    queryKey: AccessKeys.subjects(kind, query),
    queryFn: ({ signal }) => findSubjects(kind, query, signal),
  });
}
export function usePolicy(target: AccessTarget) {
  return useQuery({
    ...SessionQuery,
    queryKey: AccessKeys.policy(target),
    networkMode: 'always',
    queryFn: ({ signal }) => getPolicy(target, signal),
  });
}
export function useSavePolicy(target: AccessTarget) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const client = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: (data: AccessUpdate) => savePolicy(target, data),
    // An offline save must fail visibly, never queue a write for reconnect.
    networkMode: 'always',
    retry: false,
    onSuccess: (saved: AccessView) => {
      message.success(t('saved'));
      client.setQueryData(AccessKeys.policy(target), saved);
      return client.invalidateQueries({ queryKey: AccessKeys.resources() });
    },
  });
}
