import { act, render } from '@testing-library/react';
import { ParserTreeSelect } from './index';

const mockTreeProps: any = {};
jest.mock('@/components/tree-select', () => ({
  TreeSelect: (props: any) => {
    Object.assign(mockTreeProps, props);
    return null;
  },
}));

jest.mock('@/components/ui/tooltip', () => ({
  RAGFlowTooltip: ({ children }: any) => children,
}));

jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (k: string) => k }),
}));

let mockBuiltinOptions = [{ label: 'General', value: 'general' }];
jest.mock('@/hooks/use-pipeline-request', () => ({
  useFetchBuiltinPipelines: () => ({
    options: mockBuiltinOptions,
    loading: false,
  }),
}));
beforeEach(() => {
  for (const key of Object.keys(mockTreeProps)) delete mockTreeProps[key];
  mockBuiltinOptions = [{ label: 'General', value: 'general' }];
});

describe('ParserTreeSelect', () => {
  it.each(['outline', 'summary', 'enriched'])(
    'selects %s directly as a built-in parsing mode',
    (id) => {
      const { title } = require(
        `../../../../internal/ingestion/pipeline/template/ingestion_pipeline_${id}.json`,
      );
      mockBuiltinOptions.push({ label: title.en, value: id });
      const onChange = jest.fn();
      render(<ParserTreeSelect value={`builtin:${id}`} onChange={onChange} />);

      const option = mockTreeProps.data.find(
        (node: any) => node.id === `builtin:${id}`,
      );
      expect(option.title).toBe(title.en);
      expect(option.children).toBeUndefined();
      expect(mockTreeProps.renderSelected(option)).toBe(option.label);
      act(() => mockTreeProps.onChange(option.id));
      expect(onChange).toHaveBeenCalledWith('builtin', id, undefined);
    },
  );

  it('decodes a builtin leaf into kind + raw id', () => {
    const onChange = jest.fn();
    render(<ParserTreeSelect value={undefined} onChange={onChange} />);
    mockTreeProps.onChange('builtin:general');
    expect(onChange).toHaveBeenCalledWith('builtin', 'general', undefined);
  });

  it('emits null for an unrecognized selection', () => {
    const onChange = jest.fn();
    render(<ParserTreeSelect value={undefined} onChange={onChange} />);
    mockTreeProps.onChange('garbage');
    expect(onChange).toHaveBeenCalledWith(null, '');
  });
});
