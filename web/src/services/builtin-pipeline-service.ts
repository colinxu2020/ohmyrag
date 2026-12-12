import api from '@/utils/api';
import { registerNextServer } from '@/utils/register-server';

const methods = {
  listBuiltinPipelines: { url: api.listBuiltinPipelines, method: 'get' },
  getBuiltinPipeline: { url: api.getBuiltinPipeline, method: 'get' },
} as const;

export default registerNextServer<keyof typeof methods>(methods);
