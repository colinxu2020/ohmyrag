import type {
  AccessMode,
  AccessPolicy,
  AccessSubject,
  AccessView,
} from '@/interfaces/database/knowledge-access';
import type { AccessUpdate } from '@/interfaces/request/knowledge-access';

export interface Draft extends AccessPolicy {
  mode: AccessMode;
}

export const subjectKey = (subject: AccessSubject) =>
  subject.type + '-' + subject.id;

export function startEdit(view: AccessView): Draft {
  // Starting an override copies exactly what was active, never a dormant grant.
  return { mode: view.acl_mode ?? 'override', ...view.effective };
}

export function preview(view: AccessView, draft: Draft): AccessPolicy {
  return draft.mode === 'inherit' && view.inherited ? view.inherited : draft;
}

export function accessUpdate(view: AccessView, draft: Draft): AccessUpdate {
  const revision = view.revision;
  if (view.resource_kind === 'document' && draft.mode === 'inherit')
    return { revision, acl_mode: 'inherit' };
  return {
    revision,
    ...(view.resource_kind === 'document'
      ? { acl_mode: 'override' as const }
      : {}),
    grants: draft.grants.map(({ type, id }) => ({ type, id })),
    allowed_providers: draft.allowed_providers,
  };
}

export function changed(view: AccessView, draft: Draft) {
  if ((view.acl_mode ?? 'override') !== draft.mode) return true;
  if (draft.mode === 'inherit') return false;
  const original = view.effective;
  const prior = new Set(original.grants.map(subjectKey));
  return (
    prior.size !== draft.grants.length ||
    draft.grants.some((item) => !prior.has(subjectKey(item))) ||
    original.allowed_providers.length !== draft.allowed_providers.length ||
    draft.allowed_providers.some(
      (item) => !original.allowed_providers.includes(item),
    )
  );
}
