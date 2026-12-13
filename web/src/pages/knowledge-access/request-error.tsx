import { Button } from '@/components/ui/button';
import { AccessError } from '@/services/knowledge-access-service';
import { useTranslation } from 'react-i18next';

export function RequestError({
  error,
  retry,
}: {
  error: Error;
  retry: () => unknown;
}) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const code = error instanceof AccessError ? error.code : 0;
  const denied = code === 401 || code === 403;
  function reload() {
    void retry();
  }
  return (
    <div role="alert" className="space-y-2 py-3 text-sm">
      <p className="break-words text-state-error">
        {t(denied ? 'denied' : code === 409 ? 'conflict' : 'failed')}
      </p>
      <Button variant="outline" onClick={reload}>
        {t('reload')}
      </Button>
    </div>
  );
}
