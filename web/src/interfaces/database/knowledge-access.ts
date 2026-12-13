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
