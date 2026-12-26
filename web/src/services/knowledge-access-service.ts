import type {
  AccessPage,
  AccessSubject,
  AccessView,
  GrantRefusal,
  SubjectKind,
} from '@/interfaces/database/knowledge-access';
import type {
  AccessTarget,
  AccessUpdate,
} from '@/interfaces/request/knowledge-access';
import { restAPIv1 } from '@/utils/api';
import { registerNextServer } from '@/utils/register-server';

function policyUrl({ target }: { target: AccessTarget }) {
  return `${restAPIv1}/${target.kind}s/${encodeURIComponent(target.id)}/acl`;
}

const api = registerNextServer({
  resources: { method: 'get', url: `${restAPIv1}/acl/resources` },
  subjects: { method: 'get', url: `${restAPIv1}/acl/principals` },
  policy: { method: 'get', url: policyUrl },
  update: { method: 'put', url: policyUrl },
});

// The company gateway attaches the authenticated administrator's session.
// Never send a local RAGFlow login or put a company credential in web storage.
const AdminRequest = {
  skipToken: true,
  skipLoginRedirect: true,
  skipGlobalErrorNotification: true,
  headers: { 'X-Requested-With': 'XMLHttpRequest' },
  validateStatus: (status: number) =>
    [200, 401, 403, 404, 409].includes(status),
};

const AccessSession = new EventTarget();
export function onAccessExpiry(expire: () => void) {
  AccessSession.addEventListener('expired', expire);
  return () => AccessSession.removeEventListener('expired', expire);
}
export class AccessError extends Error {
  constructor(
    readonly code: number,
    readonly refusal?: GrantRefusal,
  ) {
    super('Access request failed');
  }
}
function unwrap<T>({
  data,
  status,
}: {
  data: { code?: number; data?: T; detail?: GrantRefusal };
  status: number;
}): T {
  if (status === 401 || data?.code === 401)
    AccessSession.dispatchEvent(new Event('expired'));
  if (status !== 200 || data?.code !== 0 || data.data === undefined)
    throw new AccessError(
      status === 200 ? (data?.code ?? 500) : status,
      status === 200 ? data?.detail : undefined,
    );
  return data.data;
}
export async function listResources(
  dataset: string,
  q: string,
  page: number,
  signal: AbortSignal,
) {
  return unwrap<AccessPage>(
    await api.resources(
      { ...AdminRequest, params: { dataset_id: dataset, q, page }, signal },
      true,
    ),
  );
}
export async function findSubjects(
  type: SubjectKind,
  q: string,
  signal: AbortSignal,
) {
  return unwrap<AccessSubject[]>(
    await api.subjects(
      { ...AdminRequest, params: { q, type, limit: 20 }, signal },
      true,
    ),
  );
}
export async function getPolicy(target: AccessTarget, signal: AbortSignal) {
  return unwrap<AccessView>(
    await api.policy({ ...AdminRequest, target, signal }, true),
  );
}
export async function savePolicy(target: AccessTarget, data: AccessUpdate) {
  return unwrap<AccessView>(
    await api.update({ ...AdminRequest, target, data }, true),
  );
}
