import type {
  AccessSubject,
  AccessMode,
  ModelDestination,
} from '@/interfaces/database/knowledge-access';

export type AccessTarget = { kind: 'document' | 'dataset'; id: string };
export interface AccessUpdate {
  revision: string;
  acl_mode?: AccessMode;
  grants?: Pick<AccessSubject, 'id' | 'type'>[];
  allowed_providers?: ModelDestination[];
}
