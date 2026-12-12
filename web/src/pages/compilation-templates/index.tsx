import { CardContainer } from '@/components/card-container';
import { PageFrame } from '@/components/page-frame';
import { Button } from '@/components/ui/button';
import { Spin } from '@/components/ui/spin';
import { useNavigatePage } from '@/hooks/logic-hooks/navigate-hooks';
import {
  useDeleteCompilationTemplateGroup,
  useFetchAllCompilationTemplateGroups,
} from '@/hooks/use-compilation-template-group-request';
import { useTranslation } from 'react-i18next';
import { CompilationTemplateCard } from './compilation-template-card';

export default function CompilationTemplates() {
  const { t } = useTranslation();
  const { groups, loading } = useFetchAllCompilationTemplateGroups();
  const { deleteGroup } = useDeleteCompilationTemplateGroup();
  const { navigateToCompilationEditor } = useNavigatePage();
  const createGroup = () => navigateToCompilationEditor();
  const editGroup = (id: string) => () => navigateToCompilationEditor(id);

  return (
    <PageFrame className="overflow-y-auto px-5 py-3">
      <header className="mb-5 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">
          {t('flow.tabList.compilationOperator')}
        </h1>
        <Button onClick={createGroup}>{t('common.create')}</Button>
      </header>
      {loading ? (
        <Spin />
      ) : (
        <CardContainer>
          {groups.map((group) => (
            <CompilationTemplateCard
              key={group.id}
              data={group}
              onClick={editGroup(group.id)}
              onDelete={deleteGroup}
            />
          ))}
        </CardContainer>
      )}
    </PageFrame>
  );
}
