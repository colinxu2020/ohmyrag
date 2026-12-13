import { TruncatedText } from '@/components/truncated-text';
import { Button } from '@/components/ui/button';
import { SearchInput } from '@/components/ui/input';
import {
  useAccessResources,
  useAccessExpired,
} from '@/hooks/use-knowledge-access';
import type { AccessItem } from '@/interfaces/database/knowledge-access';
import { cn } from '@/lib/utils';
import { useDebounce } from 'ahooks';
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  FileText,
  FolderOpen,
  Library,
  ShieldCheck,
} from 'lucide-react';
import { useState, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import PolicyEditor from './policy-editor';
import { RequestError } from './request-error';

function ResourceButton({
  item,
  active,
  choose,
  disabled,
  folder = false,
}: {
  item: AccessItem;
  active: boolean;
  choose: (item: AccessItem) => void;
  disabled: boolean;
  folder?: boolean;
}) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  function select() {
    choose(item);
  }
  const Icon = folder ? FolderOpen : FileText;
  return (
    <Button
      onClick={select}
      disabled={disabled}
      variant="ghost"
      aria-pressed={active}
      className={cn(
        'h-auto min-h-11 w-full min-w-0 justify-start rounded-lg px-3 py-2 text-start disabled:opacity-90 focus-visible:ring-2 focus-visible:ring-accent-primary',
        active && 'bg-accent-primary/10 text-text-primary disabled:opacity-100',
      )}
    >
      <Icon className={cn('shrink-0', active && 'text-accent-primary')} />
      <TruncatedText
        as="span"
        tooltip={item.name || item.id}
        className="min-w-0 flex-1 truncate"
      >
        {item.name || item.id}
      </TruncatedText>
      {!folder && (
        <span className="text-xs text-text-secondary">
          {active && disabled
            ? t('editing')
            : item.status !== '1'
              ? t('inactive')
              : t(item.acl_mode === 'override' ? 'custom' : 'linked')}
        </span>
      )}
    </Button>
  );
}

interface BrowserProps {
  dataset: AccessItem | null;
  document: AccessItem | null;
  chooseDataset: (item: AccessItem | null) => void;
  chooseDocument: (item: AccessItem | null) => void;
  locked: boolean;
}

function Resources({
  dataset,
  document,
  chooseDataset,
  chooseDocument,
  locked,
}: BrowserProps) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const [filter, setFilter] = useState('');
  const [page, setPage] = useState(1);
  const q = useDebounce(filter.trim(), { wait: 250 });
  const { data, isLoading, error, refetch } = useAccessResources(
    dataset?.id ?? '',
    q,
    page,
  );
  function filterChange(e: ChangeEvent<HTMLInputElement>) {
    setFilter(e.target.value);
    setPage(1);
  }
  function back() {
    chooseDataset(null);
  }
  function defaults() {
    chooseDocument(null);
  }
  function prev() {
    setPage(page - 1);
  }
  function next() {
    setPage(page + 1);
  }
  const waiting = isLoading || q !== filter.trim();
  const label = t(dataset ? 'searchFiles' : 'searchDatasets');
  return (
    <nav className="min-w-0 space-y-3" aria-label={t('resources')}>
      {dataset && (
        <>
          <Button
            variant="ghost"
            className="disabled:opacity-90"
            onClick={back}
            disabled={locked}
          >
            <ArrowLeft />
            {t('datasets')}
          </Button>
          <Button
            variant="outline"
            className={cn(
              'h-auto w-full min-w-0 justify-start disabled:opacity-90 whitespace-normal px-3 py-3 text-start',
              !document && 'border-accent-primary',
            )}
            onClick={defaults}
            disabled={locked}
            aria-pressed={!document}
          >
            <Library />
            <span className="min-w-0 break-all">
              <span className="block text-xs text-text-secondary">
                {t('defaults')}
              </span>
              {dataset.name || dataset.id}
            </span>
          </Button>
        </>
      )}
      <SearchInput
        aria-label={label}
        disabled={locked}
        placeholder={label}
        maxLength={100}
        value={filter}
        onChange={filterChange}
      />
      <div
        aria-busy={waiting}
        className="max-h-64 min-w-0 space-y-1 overflow-y-auto px-1 py-1 md:max-h-[55vh]"
      >
        {waiting ? (
          <p className="p-2 text-sm text-text-secondary">{t('loading')}</p>
        ) : error ? (
          <RequestError error={error} retry={refetch} />
        ) : data?.items.length ? (
          data.items.map((item) => (
            <ResourceButton
              key={item.id}
              folder={!dataset}
              item={item}
              active={document?.id === item.id}
              choose={dataset ? chooseDocument : chooseDataset}
              disabled={locked}
            />
          ))
        ) : (
          <p className="p-2 text-sm text-text-secondary">
            {t(filter ? 'noMatch' : dataset ? 'noFiles' : 'noDatasets')}
          </p>
        )}
      </div>
      {(page > 1 || data?.more) && (
        <div className="flex items-center justify-between">
          <Button
            variant="ghost"
            onClick={prev}
            disabled={locked || page === 1 || waiting}
            aria-label={t('previous')}
          >
            <ChevronLeft />
          </Button>
          <span className="font-mono text-sm">{page}</span>
          <Button
            variant="ghost"
            onClick={next}
            disabled={locked || !data?.more || waiting}
            aria-label={t('next')}
          >
            <ChevronRight />
          </Button>
        </div>
      )}
      {locked && (
        <p className="text-xs text-text-secondary">{t('finishFirst')}</p>
      )}
    </nav>
  );
}

export default function KnowledgeAccess() {
  const expired = useAccessExpired();
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  if (expired)
    return (
      <main className="mx-auto max-w-lg px-6 py-12" role="alert">
        <h1 className="mb-3 text-lg font-semibold">{t('title')}</h1>
        <p>{t('expired')}</p>
      </main>
    );
  return <Workspace />;
}

function Workspace() {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const [dataset, setDataset] = useState<AccessItem | null>(null);
  const [document, setDocument] = useState<AccessItem | null>(null);
  const [locked, setLocked] = useState(false);
  function chooseDataset(item: AccessItem | null) {
    setDataset(item);
    setDocument(null);
  }
  const item = document ?? dataset;
  return (
    <main className="h-dvh overflow-y-auto bg-bg-base text-text-primary">
      <div className="mx-auto max-w-6xl px-4 py-6 sm:px-8 md:py-10">
        <header className="mb-6 flex min-w-0 items-center gap-3 border-b border-border-button pb-5">
          <ShieldCheck className="size-7 shrink-0 text-accent-primary" />
          <h1 className="text-xl font-semibold tracking-tight">{t('title')}</h1>
        </header>
        <div className="grid min-w-0 gap-7 md:grid-cols-[minmax(240px,30%)_minmax(0,1fr)]">
          <Resources
            key={dataset?.id ?? 'datasets'}
            dataset={dataset}
            document={document}
            chooseDataset={chooseDataset}
            chooseDocument={setDocument}
            locked={locked}
          />
          <section className="min-w-0 md:border-s md:border-border-button md:ps-7">
            {item ? (
              <PolicyEditor
                key={(document ? 'doc-' : 'ds-') + item.id}
                target={{
                  kind: document ? 'document' : 'dataset',
                  id: item.id,
                }}
                onLock={setLocked}
              />
            ) : (
              <div className="mx-auto max-w-md space-y-3 py-14 text-center md:py-28">
                <Library className="mx-auto size-8 text-text-secondary" />
                <h2 className="text-lg font-medium">{t('choose')}</h2>
                <p className="text-sm leading-6 text-text-secondary">
                  {t('guide')}
                </p>
              </div>
            )}
          </section>
        </div>
      </div>
    </main>
  );
}
