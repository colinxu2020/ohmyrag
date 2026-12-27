import { Button } from '@/components/ui/button';
import { AccessError } from '@/services/knowledge-access-service';
import { useTranslation } from 'react-i18next';

export function RequestError({
  error,
  retry,
  saving = false,
}: {
  error: Error;
  retry: () => unknown;
  saving?: boolean;
}) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const code = error instanceof AccessError ? error.code : 0;
  const denied = code === 401 || code === 403 || code === 404;
  const reason = denied
    ? 'denied'
    : code === 409
      ? 'conflict'
      : saving
        ? 'saveUnknown'
        : 'failed';
  function reload() {
    void retry();
  }
  return (
    <div role="alert" className="space-y-2 py-3 text-sm">
      <p className="break-words text-state-error">{t(reason)}</p>
      <Button variant="outline" onClick={reload}>
        {t('reload')}
      </Button>
    </div>
  );
}
