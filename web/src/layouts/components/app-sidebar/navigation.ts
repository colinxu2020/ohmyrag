import { Routes } from '@/routes';
import {
  LucideHome,
  LucideLayoutGrid,
  LucideLibraryBig,
  LucidePlug,
  LucideServer,
  LucideSparkles,
  LucideUserGroup,
} from 'lucide-react';
import { useMemo, type ComponentType } from 'react';
import { useLocation } from 'react-router';
import { ContextIcon, ModelIcon } from './nav-icons';

export function matchesPath(pathname: string, candidate: string) {
  return pathname === candidate || pathname.startsWith(`${candidate}/`);
}

export enum NavItemKey {
  Home = 'home',
  Context = 'context',
  Application = 'application',
  Studio = 'studio',
  Library = 'library',
  Integrations = 'integrations',
  Team = 'team',
}

export type NavIcon = ComponentType<{ className?: string }>;

export interface NavItem {
  key: NavItemKey;
  path: string;
  search?: string;
  labelKey: string;
  icon: NavIcon;
  // Path prefixes (besides the destination itself) that keep this item
  // highlighted, e.g. detail pages living outside the list route.
  activeAliases: string[];
}

export const NavItems: NavItem[] = [
  {
    key: NavItemKey.Home,
    path: Routes.Root,
    labelKey: 'header.home',
    icon: LucideHome,
    activeAliases: [],
  },
  {
    key: NavItemKey.Context,
    path: Routes.Datasets,
    labelKey: 'sidebar.context',
    icon: ContextIcon,
    activeAliases: [Routes.DatasetBase, Routes.Memories, Routes.Memory],
  },
  {
    key: NavItemKey.Application,
    path: Routes.Searches,
    labelKey: 'header.search',
    icon: LucideLayoutGrid,
    activeAliases: [Routes.Search],
  },
  {
    key: NavItemKey.Studio,
    path: Routes.CompilationTemplates,
    labelKey: 'flow.tabList.compilationOperator',
    icon: LucideSparkles,
    activeAliases: [Routes.CompilationTemplatesEditNext],
  },
  {
    key: NavItemKey.Library,
    path: Routes.Files,
    labelKey: 'sidebar.library',
    icon: LucideLibraryBig,
    activeAliases: [],
  },
  {
    key: NavItemKey.Team,
    path: Routes.Team,
    labelKey: 'sidebar.team',
    icon: LucideUserGroup,
    activeAliases: [],
  },
];

export interface IntegrationChild {
  key: string;
  path: string;
  labelKey: string;
  icon: NavIcon;
  children?: Omit<IntegrationChild, 'children'>[];
}

export const IntegrationChildren: IntegrationChild[] = [
  {
    key: 'model',
    path: `${Routes.Integrations}${Routes.Model}`,
    labelKey: 'setting.model',
    icon: ModelIcon,
  },
  {
    key: 'data-source',
    path: `${Routes.Integrations}${Routes.DataSource}`,
    labelKey: 'setting.dataSources',
    icon: LucideServer,
  },
];

export const IntegrationsNavItem = {
  key: NavItemKey.Integrations,
  labelKey: 'sidebar.integrations',
  icon: LucidePlug,
};

// Page-level pill tabs rendered above the list pages of a sidebar group.
export interface PageTabGroup {
  key: NavItemKey.Context;
  tabs: { path: string; labelKey: string }[];
}

export const PageTabGroups: PageTabGroup[] = [
  {
    key: NavItemKey.Context,
    tabs: [
      { path: Routes.Datasets, labelKey: 'header.dataset' },
      { path: Routes.Memories, labelKey: 'header.memories' },
    ],
  },
];

export function getActiveNavItemKey(pathname: string): NavItemKey | undefined {
  const item = NavItems.find(
    (x) =>
      (x.path === Routes.Root
        ? pathname === Routes.Root
        : matchesPath(pathname, x.path)) ||
      x.activeAliases.some((alias) => matchesPath(pathname, alias)),
  );
  return item?.key;
}

export function getActiveIntegrationKey(pathname: string): string | undefined {
  return IntegrationChildren.find((x) => matchesPath(pathname, x.path))?.key;
}

export function getActivePageTab(pathname: string) {
  const group = PageTabGroups.find((g) =>
    g.tabs.some((tab) => matchesPath(pathname, tab.path)),
  );
  if (!group) {
    return undefined;
  }
  const activeTab = group.tabs.find((tab) => matchesPath(pathname, tab.path));
  return { group, activePath: activeTab?.path ?? group.tabs[0].path };
}

export function useActiveNavigation() {
  const { pathname } = useLocation();

  return useMemo(
    () => ({
      activeNavKey: getActiveNavItemKey(pathname),
      activeIntegrationKey: getActiveIntegrationKey(pathname),
      pageTab: getActivePageTab(pathname),
    }),
    [pathname],
  );
}
