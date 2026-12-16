import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible';
import { Progress } from '@/components/ui/progress';
import type { RetrievalProfile } from '@/interfaces/database/dataset';
import { ChevronDown, Timer } from 'lucide-react';
import { useTranslation } from 'react-i18next';

function milliseconds(ms: number) {
  return `${ms.toFixed(ms < 1 ? 3 : 1)} ms`;
}

export function RetrievalTimings({ profile }: { profile: RetrievalProfile }) {
  const { t } = useTranslation('translation', {
    keyPrefix: 'knowledgeDetails.retrievalProfile',
  });
  const stages = [...profile.stages].sort(
    (a, b) => b.duration_ms - a.duration_ms,
  );
  if (!stages.length) return null;
  const share = (ms: number) =>
    profile.total_ms > 0 ? Math.min(100, (100 * ms) / profile.total_ms) : 0;
  const label = (name: string) => t(`stages.${name}`, { defaultValue: name });
  const slowest = stages[0];

  return (
    <Collapsible className="mx-5 mb-4 max-h-[45%] shrink-0 overflow-y-auto rounded-lg border border-border-button bg-bg-card text-sm scrollbar-thin">
      <CollapsibleTrigger className="group flex w-full items-center gap-2 px-3 py-2 text-start">
        <Timer className="size-4 shrink-0 text-text-secondary" />
        <span className="min-w-0 flex-1 break-words">
          {t('title')}{' '}
          <strong className="tabular-nums">
            {milliseconds(profile.total_ms)}
          </strong>
        </span>
        {slowest.duration_ms > 0 && (
          <span className="min-w-0 truncate text-xs text-text-secondary">
            {label(slowest.name)} · {share(slowest.duration_ms).toFixed(0)}%
          </span>
        )}
        <ChevronDown className="size-4 shrink-0 group-data-[state=open]:rotate-180" />
      </CollapsibleTrigger>
      <CollapsibleContent className="px-3 pb-3">
        <ol className="space-y-2 border-t border-border-button pt-3 text-xs">
          {stages.map(({ name, duration_ms, visits }) => (
            <li
              key={name}
              className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-center gap-3"
            >
              <span className="break-words">
                {label(name)}
                {visits > 1 && (
                  <span className="text-text-secondary"> ×{visits}</span>
                )}
              </span>
              <Progress
                aria-hidden="true"
                className="h-1.5"
                value={share(duration_ms)}
              />
              <span className="min-w-20 text-end tabular-nums">
                {milliseconds(duration_ms)}
              </span>
            </li>
          ))}
        </ol>
        <p className="mt-3 text-xs text-text-secondary">{t('hint')}</p>
      </CollapsibleContent>
    </Collapsible>
  );
}
