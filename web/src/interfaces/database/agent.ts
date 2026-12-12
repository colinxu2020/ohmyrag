import { Edge, Node } from '@xyflow/react';
export type DSLComponents = Record<string, IOperator>;

export interface DSL {
  components: DSLComponents;
  graph?: IGraph;
  globals: Record<string, any>;
  variables: Record<string, GlobalVariableType>;
}

export interface IOperator {
  obj: IOperatorNode;
  downstream: string[];
  upstream: string[];
  parent_id?: string;
}

export interface IOperatorNode {
  component_name: string;
  params: Record<string, unknown>;
}

export type BaseNodeData<TForm = any> = {
  label: string; // operator type
  name: string; // operator name
  color?: string;
  form?: TForm;
  operatorId?: string;
};

export type BaseNode<T = any> = Node<BaseNodeData<T>>;

export type RAGFlowNodeType = BaseNode;

export interface IGraph {
  nodes: RAGFlowNodeType[];
  edges: Edge[];
}

export interface IBuiltinPipeline {
  id: string;
  title: string;
  description?: string;
  filename?: string;
}

export interface IBuiltinPipelineListResponse {
  canvas: IBuiltinPipeline[];
  total: number;
}

export interface GlobalVariableType {
  name: string;
  value: any;
  description: string;
  type: string;
}
