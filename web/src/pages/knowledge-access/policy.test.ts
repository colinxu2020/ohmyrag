import type {
  AccessPolicy,
  AccessSubject,
  AccessView,
} from '@/interfaces/database/knowledge-access';
import {
  accessUpdate,
  changed,
  preview,
  startEdit,
  subjectKey,
} from './policy';

const team: AccessSubject = {
  id: 'group-1',
  type: 'group',
  name: 'Design',
  active: true,
};
const parent: AccessPolicy = { grants: [team], allowed_providers: [] };
const view: AccessView = {
  resource_id: 'doc-1',
  name: 'Sample',
  status: '1',
  resource_kind: 'document',
  acl_mode: 'inherit',
  revision: 'revision-1',
  grants: [],
  allowed_providers: ['openai'],
  inherited: parent,
  effective: parent,
};

it('starts with active readers and never silently enables a provider on override', () => {
  const draft = startEdit(view);
  expect(changed(view, draft)).toBe(false);
  expect(preview(view, draft)).toEqual(parent);
  draft.mode = 'override';
  expect(changed(view, draft)).toBe(true);
  expect(accessUpdate(view, draft)).toEqual({
    revision: view.revision,
    acl_mode: 'override',
    grants: [{ id: 'group-1', type: 'group' }],
    allowed_providers: [],
  });
});

it('previews inherited access and clears local overrides in one request', () => {
  const active: AccessView = {
    ...view,
    acl_mode: 'override',
    effective: { grants: [], allowed_providers: ['openai'] },
  };
  const draft = startEdit(active);
  draft.mode = 'inherit';
  expect(preview(active, draft)).toEqual(parent);
  expect(accessUpdate(active, draft)).toEqual({
    revision: view.revision,
    acl_mode: 'inherit',
  });
});

it('does not confuse a department with a group of the same name or ID', () => {
  const draft = startEdit(view);
  const dept: AccessSubject = { ...team, type: 'department' };
  expect(subjectKey(team)).not.toEqual(subjectKey(dept));
  const dataset: AccessView = {
    ...view,
    resource_kind: 'dataset',
    acl_mode: undefined,
  };
  expect(
    accessUpdate(dataset, { ...draft, mode: 'override', grants: [dept] }),
  ).toEqual({
    revision: view.revision,
    grants: [{ type: 'department', id: 'group-1' }],
    allowed_providers: [],
  });
});
