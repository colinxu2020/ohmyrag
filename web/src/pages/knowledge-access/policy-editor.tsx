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
import { AccessError } from '@/services/knowledge-access-service';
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
  subjectKey,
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

function GroupRequirements({ view }: { view: AccessView }) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  if (!view.dataset_group_required && !view.source_group_required) return null;
  return (
    <div className="space-y-1 break-words rounded-lg bg-bg-card p-3">
      {view.dataset_group_required && (
        <p>
          {view.dataset_group_name
            ? t('namedGroup', { name: view.dataset_group_name })
            : t('requiredGroup')}
        </p>
      )}
      {view.source_group_required && <p>{t('sourceGroup')}</p>}
    </div>
  );
}

function EarlierDraft({ draft }: { draft: Draft }) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  return (
    <aside
      className="space-y-2 rounded-lg border border-border-button p-3"
      role="status"
    >
      <p className="break-words font-medium">{t('compareDraft')}</p>
      {draft.mode === 'inherit' ? (
        <p>{t('inherit')}</p>
      ) : (
        <>
          <ul className="max-h-40 overflow-y-auto break-all">
            {draft.grants.map((entry) => (
              <li key={subjectKey(entry)}>
                {t(entry.type)} · {entry.name || entry.id}
                {entry.detail && <span> · {entry.detail}</span>}
              </li>
            ))}
          </ul>
          {!draft.grants.length && <p>{t('noReaders')}</p>}
          <p>
            {draft.allowed_providers.map((p) => Destinations[p]).join(' · ') ||
              t('noCloud')}
          </p>
        </>
      )}
    </aside>
  );
}

function validationMessage(error: Error | null, draft: Draft) {
  if (!(error instanceof AccessError)) return;
  const issue = error.refusal;
  const subject = draft.grants.find(
    (entry) => entry.id === issue?.id && entry.type === issue?.type,
  );
  if (subject && issue) {
    const name = subject.name || subject.id;
    if (error.code === 403 && issue.reason === 'group_out_of_scope')
      return { key: 'outsideScope', name } as const;
    if (error.code === 101 && issue.reason === 'disabled_user')
      return { key: 'disabledReader', name } as const;
    if (error.code === 101 && issue.reason === 'unknown_principal')
      return { key: 'unknownReader', name } as const;
  }
  if (error.code === 101) return { key: 'invalidDraft', name: '' } as const;
}

// Directory labels and account status can change without a new ACL revision.
function refreshReaders(view: AccessView, draft: Draft): Draft {
  const latest = new Map(
    [...view.effective.grants, ...(view.inherited?.grants ?? [])].map(
      (entry) => [subjectKey(entry), entry] as const,
    ),
  );
  return {
    ...draft,
    grants: draft.grants.map((entry) => latest.get(subjectKey(entry)) ?? entry),
  };
}

export default function PolicyEditor({ target, onLock: setLocked }: Props) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const { data: view, error, refetch, isFetching } = usePolicy(target);
  const refreshCatalog = useRefreshCatalog();
  const save = useSavePolicy(target);
  // Workspace keys each editor by resource. Never persist drafts across sessions.
  const [editing, setEditing] = useState<{ revision: string; draft: Draft }>();
  const [comparison, setComparison] = useState<Draft>();
  const outdated =
    editing && editing.revision !== view?.revision ? editing.draft : undefined;
  const matches = view && outdated && !changed(view, outdated);
  const earlier = outdated ?? comparison;
  const dirty =
    !!editing && !!view && !outdated && changed(view, editing.draft);
  const locked = save.isPending || dirty || (!!earlier && !matches);

  useEffect(() => {
    setLocked(locked);
    return () => setLocked(false);
  }, [locked, setLocked]);
  useEffect(() => {
    if (!locked) return;
    function protect(e: BeforeUnloadEvent) {
      e.preventDefault();
      e.returnValue = true;
    }
    window.addEventListener('beforeunload', protect);
    return () => window.removeEventListener('beforeunload', protect);
  }, [locked]);

  const refusal = editing && validationMessage(save.error, editing.draft);
  async function reload() {
    void refreshCatalog();
    const latest = await refetch();
    if (latest.isSuccess) save.reset();
  }
  function reset() {
    setEditing(undefined);
    setComparison(undefined);
    if (save.error && !refusal && !error) {
      void reload();
    } else {
      save.reset();
    }
  }
  const cancel = (
    <Button
      variant="outline"
      disabled={!locked || save.isPending || isFetching}
      onClick={reset}
    >
      {t('cancel')}
    </Button>
  );
  if (isFetching) return <p>{t('loading')}</p>;
  const denied =
    save.error instanceof AccessError &&
    !refusal &&
    [401, 403, 404].includes(save.error.code);
  if (!view || error || view.names_unavailable || denied) {
    return (
      <>
        <RequestError
          error={error ?? save.error ?? new Error()}
          retry={reload}
        />
        {locked && cancel}
      </>
    );
  }
  const current = view;
  const draft =
    editing && !outdated
      ? refreshReaders(current, editing.draft)
      : startEdit(current);
  const effective = preview(current, draft);
  const linked = draft.mode === 'inherit';
  const missing = effective.grants.some(
    (entry) => entry.missing || !entry.active,
  );
  const providers = effective.allowed_providers;
  const hasAccess = effective.grants.length > 0;
  const blocked = save.isPending || (save.isError && !refusal);

  function edit(change: Partial<Draft>) {
    if (blocked) return;
    if (outdated) setComparison(matches ? undefined : outdated);
    if (refusal) save.reset();
    // Switching to inheritance hides the local override without discarding it.
    setEditing({ revision: current.revision, draft: { ...draft, ...change } });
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
  function submit() {
    if (!dirty || blocked || refusal || (!linked && missing)) return;
    save.mutate(accessUpdate(current, draft), {
      onSuccess: () => {
        setEditing(undefined);
        setComparison(undefined);
      },
    });
  }
  const Icon = target.kind === 'document' ? FileText : FolderOpen;

  return (
    <div className="space-y-6 text-sm">
      <header className="mb-6 space-y-2">
        <div className="flex min-w-0 items-start gap-2">
          <Icon className="mt-1 size-5 shrink-0 text-text-secondary" />
          <h2 className="min-w-0 break-all text-lg font-semibold">
            {view.name || view.resource_id}
          </h2>
        </div>
        {view.owner_department && (
          <p className="break-all text-xs text-text-secondary">
            {t('owner')} ·{' '}
            {view.owner_department.name || view.owner_department.id}
          </p>
        )}
        {view.status !== '1' && (
          <div className="flex gap-2 text-sm text-text-secondary">
            <LockKeyhole className="size-4" />
            {t('inactiveNote')}
          </div>
        )}
      </header>
      {!save.isPending &&
        (matches ? (
          <p role="status">{t('matchesDraft')}</p>
        ) : (
          earlier && <EarlierDraft draft={earlier} />
        ))}
      {refusal ? (
        <p role="alert" className="break-words text-state-error">
          {t(refusal.key, { name: refusal.name })}
        </p>
      ) : (
        save.error && <RequestError error={save.error} retry={reload} saving />
      )}
      <fieldset className="min-w-0 space-y-6" disabled={blocked}>
        <GroupRequirements view={view} />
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
        {cancel}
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
