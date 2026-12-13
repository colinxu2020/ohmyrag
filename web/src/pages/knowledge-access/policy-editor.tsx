import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import {
  usePolicy,
  useSavePolicy,
  useRefreshCatalog,
} from '@/hooks/use-knowledge-access';
import type {
  AccessView,
  AccessSubject,
  ModelDestination,
} from '@/interfaces/database/knowledge-access';
import type { AccessTarget } from '@/interfaces/request/knowledge-access';
import {
  Check,
  ChevronRight,
  FileText,
  FolderOpen,
  LockKeyhole,
  Users,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  accessUpdate,
  changed,
  preview,
  startEdit,
  type Draft,
} from './policy';
import { RequestError } from './request-error';
import { Readers } from './readers';

type Props = {
  target: AccessTarget;
  onLock: (on: boolean) => void;
};
const Destinations: Record<ModelDestination, string> = {
  deepseek: 'DeepSeek',
  openai: 'OpenAI',
};

function Destination({
  name,
  checked,
  toggle,
}: {
  name: ModelDestination;
  checked: boolean;
  toggle: (value: ModelDestination) => void;
}) {
  function handleChange() {
    toggle(name);
  }
  return (
    <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-border-button px-3 py-2">
      <Checkbox checked={checked} onCheckedChange={handleChange} />
      {Destinations[name]}
    </label>
  );
}

function Form({
  view,
  target,
  onLock,
  reload,
}: Props & { view: AccessView; reload: () => void }) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const [draft, setDraft] = useState(() => startEdit(view));
  const save = useSavePolicy(target);
  const dirty = changed(view, draft);
  const locked = dirty || save.isPending;
  const effective = preview(view, draft);
  const linked = draft.mode === 'inherit';
  const missing = effective.grants.some(
    (entry) => entry.missing || !entry.active,
  );
  const providers = effective.allowed_providers;
  const hasAccess = effective.grants.length > 0;

  useEffect(() => {
    onLock(locked);
    return () => onLock(false);
  }, [locked, onLock]);
  useEffect(() => {
    if (!locked) return;
    function protect(e: BeforeUnloadEvent) {
      e.preventDefault();
      e.returnValue = true;
    }
    window.addEventListener('beforeunload', protect);
    return () => window.removeEventListener('beforeunload', protect);
  }, [locked]);

  function edit(change: Partial<Draft>) {
    setDraft((prev) => ({ ...prev, ...change }));
  }
  function changeMode(mode: string) {
    if (mode === 'inherit' || mode === 'override') edit({ mode });
  }
  function updateReaders(grants: AccessSubject[]) {
    edit({ grants });
  }
  function toggle(name: ModelDestination) {
    edit({
      allowed_providers: providers.includes(name)
        ? providers.filter((item) => item !== name)
        : [...providers, name],
    });
  }
  function reset() {
    setDraft(startEdit(view));
    save.reset();
  }
  function submit() {
    save.mutate(accessUpdate(view, draft));
  }
  if (save.error) return <RequestError error={save.error} retry={reload} />;
  if (view.names_unavailable)
    return <RequestError error={new Error()} retry={reload} />;

  return (
    <div className="space-y-6 text-sm">
      <fieldset className="min-w-0 space-y-6" disabled={save.isPending}>
        {view.inherited && (
          <RadioGroup
            aria-label={t('source')}
            value={draft.mode}
            onValueChange={changeMode}
            className="flex flex-wrap gap-4"
          >
            <label className="flex cursor-pointer items-center gap-2">
              <RadioGroupItem value="inherit" />
              {t('inherit')}
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <RadioGroupItem value="override" />
              {t('override')}
            </label>
          </RadioGroup>
        )}
        <Readers
          readOnly={linked}
          grants={effective.grants}
          update={updateReaders}
        />
        <div className="space-y-2">
          <h3 className="font-semibold">{t('destinations')}</h3>
          <div className="flex flex-wrap gap-2">
            {linked ? (
              providers.map((name) => (
                <span key={name} className="rounded-md bg-bg-card px-3 py-2">
                  {Destinations[name]}
                </span>
              ))
            ) : (
              <>
                <Destination
                  name="deepseek"
                  checked={providers.includes('deepseek')}
                  toggle={toggle}
                />
                <Destination
                  name="openai"
                  checked={providers.includes('openai')}
                  toggle={toggle}
                />
              </>
            )}
          </div>
          <p className="text-xs leading-5 text-text-secondary">
            {providers.length ? t('modelNote') : t('noCloud')}
          </p>
        </div>
      </fieldset>

      <div
        className="space-y-2 rounded-xl border border-border-button bg-bg-card p-4"
        aria-live="polite"
      >
        <div className="flex flex-wrap items-center gap-2 text-xs text-text-secondary">
          <span>{dirty ? t('after') : t('current')}</span>
          <ChevronRight className="size-3" />
          <span>
            {target.kind === 'dataset'
              ? t('defaults')
              : linked
                ? t('inherit')
                : t('override')}
          </span>
        </div>
        <div className="flex min-w-0 flex-wrap items-center gap-2 font-medium">
          <Users className="size-4 shrink-0" />
          <span className="min-w-0 break-all">
            {effective.grants.map((g) => g.name || g.id).join(' · ') ||
              t('noReaders')}
          </span>
          <ChevronRight className="size-4 shrink-0 text-text-secondary" />
          <span>
            {view.status !== '1'
              ? t('inactive')
              : !providers.length
                ? t('noCloud')
                : !hasAccess
                  ? t('managersOnly')
                  : providers.map((name) => Destinations[name]).join(' · ')}
          </span>
        </div>
        <p className="text-xs leading-5 text-text-secondary">
          {t('managerNote')}
        </p>
        {linked && dirty && (
          <p className="text-xs font-medium">{t('replace')}</p>
        )}
        {missing && <p className="text-state-error">{t('missing')}</p>}
      </div>
      <div className="flex flex-wrap items-center justify-end gap-3">
        <Button
          variant="outline"
          disabled={!dirty || save.isPending}
          onClick={reset}
        >
          {t('cancel')}
        </Button>
        <Button
          loading={save.isPending}
          disabled={
            !dirty || save.isPending || (!linked && missing) || save.isError
          }
          onClick={submit}
        >
          <Check />
          {t('save')}
        </Button>
      </div>
    </div>
  );
}

export default function PolicyEditor(props: Props) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const { data, error, refetch, isFetching } = usePolicy(props.target);
  const refreshCatalog = useRefreshCatalog();
  const [reloadCount, setReloadCount] = useState(0);
  function reload() {
    setReloadCount((value) => value + 1);
    void refreshCatalog();
    void refetch();
  }
  const Icon = props.target.kind === 'document' ? FileText : FolderOpen;
  return (
    <>
      <header className="mb-6 space-y-2">
        <div className="flex min-w-0 items-start gap-2">
          <Icon className="mt-1 size-5 shrink-0 text-text-secondary" />
          <h2 className="min-w-0 break-all text-lg font-semibold">
            {data?.name || data?.resource_id}
          </h2>
        </div>
        {data?.owner_department && (
          <p className="break-all text-xs text-text-secondary">
            {t('owner')} ·{' '}
            {data.owner_department.name || data.owner_department.id}
          </p>
        )}
        {data && data.status !== '1' && (
          <div className="flex gap-2 text-sm text-text-secondary">
            <LockKeyhole className="size-4" />
            {t('inactiveNote')}
          </div>
        )}
      </header>
      {isFetching ? (
        <p>{t('loading')}</p>
      ) : error ? (
        <RequestError error={error} retry={reload} />
      ) : (
        data && (
          <Form
            key={data.revision + '-' + reloadCount}
            {...props}
            view={data}
            reload={reload}
          />
        )
      )}
    </>
  );
}
