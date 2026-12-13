import { Button } from '@/components/ui/button';
import { SearchInput } from '@/components/ui/input';
import { useAccessSubjects } from '@/hooks/use-knowledge-access';
import type {
  AccessSubject,
  SubjectKind,
} from '@/interfaces/database/knowledge-access';
import { useDebounce } from 'ahooks';
import { Plus, X } from 'lucide-react';
import { useState, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { subjectKey } from './policy';
import { RequestError } from './request-error';

type PickSubject = (item: AccessSubject) => void;

function SubjectRow({
  item,
  select,
  remove = false,
}: {
  item: AccessSubject;
  select?: PickSubject;
  remove?: boolean;
}) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const label = item.name || item.id;
  const Icon = remove ? X : Plus;
  function handleClick() {
    select?.(item);
  }
  return (
    <li className="flex min-w-0 items-center gap-3 border-b border-border-button py-2 last:border-none">
      <span className="shrink-0 rounded-md bg-bg-card px-2 py-1 text-xs">
        {t(item.type)}
      </span>
      <div className="min-w-0 flex-1 break-all">
        <span>{label}</span>
        {item.detail && (
          <div className="mt-0.5 text-xs text-text-secondary">
            {item.detail}
          </div>
        )}
        {(!item.active || item.missing) && (
          <span className="block text-xs text-state-error">
            {t('unavailable')}
          </span>
        )}
      </div>
      {select && (
        <Button
          size="icon-sm"
          variant="ghost"
          onClick={handleClick}
          aria-label={t(remove ? 'remove' : 'add') + ' ' + label}
        >
          <Icon />
        </Button>
      )}
    </li>
  );
}

function SubjectSearch({
  excluded,
  add,
}: {
  excluded: Set<string>;
  add: PickSubject;
}) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const [type, setType] = useState<SubjectKind>('group');
  const [value, setValue] = useState('');
  const q = useDebounce(value.trim(), { wait: 250 });
  const query = useAccessSubjects(type, q);
  function switchType(e: React.MouseEvent<HTMLButtonElement>) {
    const next = e.currentTarget.value;
    if (next === 'group' || next === 'user' || next === 'department')
      setType(next);
  }
  function change(e: ChangeEvent<HTMLInputElement>) {
    setValue(e.target.value);
  }
  const waiting = query.isLoading || q !== value.trim();
  const items = query.data?.filter((item) => !excluded.has(subjectKey(item)));
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-1">
        {(['group', 'user', 'department'] as const).map((kind) => (
          <Button
            key={kind}
            size="sm"
            variant={kind === type ? 'secondary' : 'ghost'}
            aria-pressed={kind === type}
            value={kind}
            onClick={switchType}
          >
            {t(kind)}
          </Button>
        ))}
      </div>
      <SearchInput
        value={value}
        onChange={change}
        maxLength={100}
        aria-label={t('lookup')}
        placeholder={t('lookup')}
      />
      {value.trim() && (
        <div
          className="max-h-52 overflow-y-auto rounded-lg border border-border-button px-3"
          aria-busy={waiting}
        >
          {waiting ? (
            <p className="py-3">{t('loading')}</p>
          ) : query.error ? (
            <RequestError error={query.error} retry={query.refetch} />
          ) : items?.length ? (
            <ul>
              {items.map((item) => (
                <SubjectRow item={item} key={subjectKey(item)} select={add} />
              ))}
            </ul>
          ) : (
            <p className="py-3 text-text-secondary">{t('noMatch')}</p>
          )}
        </div>
      )}
    </div>
  );
}

export function Readers({
  readOnly,
  grants,
  update,
}: {
  readOnly: boolean;
  grants: AccessSubject[];
  update: (grants: AccessSubject[]) => void;
}) {
  const { t } = useTranslation('translation', { keyPrefix: 'knowledgeAccess' });
  const keys = new Set(grants.map(subjectKey));
  function remove(item: AccessSubject) {
    update(grants.filter((g) => subjectKey(g) !== subjectKey(item)));
  }
  function add(item: AccessSubject) {
    if (!keys.has(subjectKey(item))) update([...grants, item]);
  }
  return (
    <section className="space-y-3">
      <div className="flex min-w-0 items-center gap-2">
        <h3 className="font-semibold">{t('readers')}</h3>
        <span className="font-mono text-xs text-text-secondary">
          {grants.length}/500
        </span>
      </div>
      {!readOnly && grants.length < 500 && (
        <SubjectSearch excluded={keys} add={add} />
      )}
      {grants.length ? (
        <ul className="max-h-64 overflow-y-auto rounded-lg border border-border-button px-3">
          {grants.map((item) => (
            <SubjectRow
              key={subjectKey(item)}
              item={item}
              remove
              select={readOnly ? undefined : remove}
            />
          ))}
        </ul>
      ) : (
        <p className="text-text-secondary">{t('noReaders')}</p>
      )}
    </section>
  );
}
