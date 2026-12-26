export type SubjectKind = 'group' | 'user' | 'department';
export type ModelDestination = 'deepseek' | 'openai';
export type AccessMode = 'inherit' | 'override';

export interface AccessSubject {
  id: string;
  type: SubjectKind;
  name?: string;
  detail?: string;
  active: boolean;
  missing?: boolean;
}

export interface AccessPolicy {
  grants: AccessSubject[];
  allowed_providers: ModelDestination[];
}

export interface GrantRefusal extends Pick<AccessSubject, 'id' | 'type'> {
  reason: 'unknown_principal' | 'disabled_user' | 'group_out_of_scope';
}

export interface AccessView extends AccessPolicy {
  name: string;
  status: string;
  revision: string;
  resource_id: string;
  resource_kind: 'dataset' | 'document';
  effective: AccessPolicy;
  inherited?: AccessPolicy;
  acl_mode?: AccessMode;
  owner_department?: AccessSubject;
  names_unavailable?: boolean;
  readonly dataset_group_required?: boolean;
  readonly dataset_group_name?: string;
  readonly source_group_required?: boolean;
}

export interface AccessItem {
  id: string;
  name: string;
  status: string;
  acl_mode?: AccessMode;
}
export interface AccessPage {
  items: AccessItem[];
  more: boolean;
}
