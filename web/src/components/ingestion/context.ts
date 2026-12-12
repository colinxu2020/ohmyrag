import { RAGFlowNodeType } from '@/interfaces/database/agent';
import { createContext, useContext } from 'react';

export const AgentFormContext = createContext<RAGFlowNodeType | undefined>(
  undefined,
);

export const ResourceTenantIdContext = createContext<string | undefined>(
  undefined,
);

// oxlint-disable-next-line react-refresh/only-export-components
export const useResourceTenantId = () => useContext(ResourceTenantIdContext);

// CanvasReadonlyContext marks the canvas as view-only (e.g. the built-in
// pipeline preview page). Node/toolbar/form components consume it to disable
// every editing entry point while keeping viewing interactions (pan, zoom,
// selection highlight, opening the parameter sheet) intact.
export const CanvasReadonlyContext = createContext(false);

// oxlint-disable-next-line react-refresh/only-export-components
export const useCanvasReadonly = () => useContext(CanvasReadonlyContext);
