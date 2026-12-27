import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import KnowledgeAccess from './index';
import PolicyEditor from './policy-editor';

jest.mock('@/components/truncated-text', () => ({
  TruncatedText: ({ children }: { children: string }) => (
    <span>{children}</span>
  ),
}));
jest.mock('@/utils/next-request', () => ({
  __esModule: true,
  default: jest.fn(),
}));
jest.mock('@/utils/api', () => ({ restAPIv1: '/api/v1' }));
jest.mock('@/components/ui/message', () => ({
  __esModule: true,
  default: { success: jest.fn() },
}));
jest.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, args?: { name: string }) =>
      args?.name ? key + ' ' + args.name : key,
  }),
}));

type AccessView = import('@/interfaces/database/knowledge-access').AccessView;

const request = jest.requireMock('@/utils/next-request').default as jest.Mock;
const readers = [
  { id: 'a', name: 'Design', type: 'group' as const, active: true },
  { id: 'b', name: 'Reader B', type: 'user' as const, active: true },
];
const policy: AccessView = {
  resource_id: 'ds',
  name: 'Sample',
  status: '1',
  resource_kind: 'dataset',
  revision: 'first',
  grants: readers,
  allowed_providers: [],
  effective: { grants: readers, allowed_providers: [] },
};

function response(data: AccessView) {
  return { status: 200, data: { code: 0, data } };
}

const button = (name: string) => screen.getByRole('button', { name });
const provider = () => screen.getByRole('checkbox', { name: 'DeepSeek' });

async function openEditor(view = policy) {
  request.mockReset().mockResolvedValueOnce(response(view));
  const onLock = jest.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <PolicyEditor
        target={{ kind: view.resource_kind, id: view.resource_id }}
        onLock={onLock}
      />
    </QueryClientProvider>,
  );
  await screen.findByText('Sample');
  return onLock;
}

it.each([
  [101, 'disabled_user', 1, 'disabledReader Reader B'],
  [101, 'unknown_principal', 0, 'unknownReader Design'],
  [403, 'group_out_of_scope', 0, 'outsideScope Design'],
] as const)(
  'keeps a rejected draft editable for %s %s',
  async (code, reason, index, label) => {
    const lock = await openEditor();
    const { type, id, name } = readers[index];
    request.mockResolvedValueOnce({
      status: 200,
      data: { code, detail: { reason, type, id }, message: 'raw error' },
    });
    fireEvent.click(provider());
    fireEvent.click(button('save'));
    expect(await screen.findByRole('alert')).toHaveTextContent(label);
    expect(screen.queryByText('raw error')).not.toBeInTheDocument();
    expect(provider()).toBeChecked();
    expect(lock).toHaveBeenLastCalledWith(true);
    fireEvent.click(button('remove ' + name));
    expect(button('save')).toBeEnabled();
    expect(request).toHaveBeenCalledTimes(2);
    fireEvent.click(button('cancel'));
    expect(lock).toHaveBeenLastCalledWith(false);
  },
);

it('keeps the draft through a failed read and retries only on request', async () => {
  const lock = await openEditor();
  request
    .mockRejectedValueOnce(new Error('timeout'))
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(response(policy))
    .mockResolvedValueOnce(
      response({
        ...policy,
        revision: 'second',
        effective: { grants: readers, allowed_providers: ['deepseek'] },
      }),
    );
  fireEvent.click(provider());
  fireEvent.click(button('save'));
  await screen.findByText('saveUnknown');
  expect(button('save')).toBeDisabled();
  fireEvent.click(button('reload'));
  await screen.findByText('failed');
  expect(lock).toHaveBeenLastCalledWith(true);
  fireEvent.click(button('reload'));
  await waitFor(() => expect(button('save')).toBeEnabled());
  expect(provider()).toBeChecked();
  expect(request.mock.calls.map(([config]) => config.method)).toEqual([
    'get',
    'put',
    'get',
    'get',
  ]);
  fireEvent.click(button('save'));
  await waitFor(() => expect(lock).toHaveBeenLastCalledWith(false));
  expect(request.mock.calls[4][0].data).toMatchObject({
    revision: 'first',
    allowed_providers: ['deepseek'],
  });
});

it.each([false, true])(
  'unlocks after resolving a conflict (lost reply: %s)',
  async (lostReply) => {
    const lock = await openEditor();
    request
      .mockResolvedValueOnce({ status: 200, data: { code: 409 } })
      .mockResolvedValueOnce(
        response({
          ...policy,
          revision: 'second',
          grants: [],
          effective: { grants: [], allowed_providers: ['openai'] },
        }),
      );
    fireEvent.click(provider());
    fireEvent.click(button('save'));
    await screen.findByText('conflict');
    fireEvent.click(button('reload'));
    await screen.findByText('compareDraft');
    expect(screen.getByRole('status')).toHaveTextContent('Design');
    expect(provider()).not.toBeChecked();
    expect(button('save')).toBeDisabled();
    const saved = response({
      ...policy,
      revision: 'third',
      grants: [],
      effective: { grants: [], allowed_providers: ['deepseek', 'openai'] },
    });
    if (lostReply) request.mockRejectedValueOnce(new Error('timeout'));
    request.mockResolvedValueOnce(saved);
    fireEvent.click(provider());
    fireEvent.click(button('save'));
    await waitFor(() => expect(request).toHaveBeenCalledTimes(4));
    expect(request.mock.calls[3][0].data).toEqual({
      revision: 'second',
      grants: [],
      allowed_providers: ['openai', 'deepseek'],
    });
    if (lostReply) {
      await screen.findByText('saveUnknown');
      fireEvent.click(button('reload'));
      await screen.findByText('matchesDraft');
    }
    await waitFor(() => expect(lock).toHaveBeenLastCalledWith(false));
    expect(screen.queryByText('compareDraft')).not.toBeInTheDocument();
    expect(button('save')).toBeDisabled();
    const leave = new Event('beforeunload', { cancelable: true });
    expect(window.dispatchEvent(leave)).toBe(true);
  },
);

it('keeps a custom draft while previewing inheritance on the same revision', async () => {
  const lock = await openEditor({
    ...policy,
    resource_kind: 'document',
    acl_mode: 'inherit',
    inherited: policy.effective,
  });
  fireEvent.click(screen.getByRole('radio', { name: 'override' }));
  fireEvent.click(provider());
  fireEvent.click(button('remove Design'));
  fireEvent.click(screen.getByRole('radio', { name: 'inherit' }));
  expect(button('save')).toBeDisabled();
  expect(lock).toHaveBeenLastCalledWith(false);
  fireEvent.click(screen.getByRole('radio', { name: 'override' }));
  expect(provider()).toBeChecked();
  expect(screen.queryByText('Design')).not.toBeInTheDocument();
  expect(button('remove Reader B')).toBeEnabled();
  expect(lock).toHaveBeenLastCalledWith(true);
});

it('refreshes reader metadata without undoing draft edits', async () => {
  await openEditor();
  const updated = [
    readers[0],
    { ...readers[1], name: 'Renamed', active: false },
  ];
  request.mockRejectedValueOnce(new Error('timeout')).mockResolvedValueOnce(
    response({
      ...policy,
      grants: updated,
      effective: { grants: updated, allowed_providers: [] },
    }),
  );
  fireEvent.click(provider());
  fireEvent.click(button('remove Design'));
  fireEvent.click(button('save'));
  await screen.findByText('saveUnknown');
  fireEvent.click(button('reload'));
  await screen.findByText('missing');
  expect(provider()).toBeChecked();
  expect(button('save')).toBeDisabled();
  expect(screen.queryByText('Design')).not.toBeInTheDocument();
  fireEvent.click(button('remove Renamed'));
  expect(button('save')).toBeEnabled();
});

it.each([200, 401])(
  'clears the page and hidden draft on session expiry (HTTP %s)',
  async (status) => {
    request.mockReset().mockImplementation(({ url, method }) => {
      if (method === 'put') {
        return { status, data: status === 401 ? '' : { code: 401 } };
      }
      if (url.endsWith('/resources')) {
        return {
          status: 200,
          data: {
            code: 0,
            data: {
              items: [
                { id: policy.resource_id, name: policy.name, status: '1' },
              ],
              more: false,
            },
          },
        };
      }
      return response(policy);
    });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <KnowledgeAccess />
      </QueryClientProvider>,
    );
    fireEvent.click(await screen.findByText('Sample'));
    fireEvent.click(await screen.findByRole('checkbox', { name: 'DeepSeek' }));
    fireEvent.click(button('save'));
    await screen.findByText('expired');
    expect(screen.queryByText('Sample')).not.toBeInTheDocument();
    expect(screen.queryByText('Design')).not.toBeInTheDocument();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  },
);

it('does not repeat a save when the new settings already match', async () => {
  const lock = await openEditor();
  request.mockRejectedValueOnce(new Error('timeout')).mockResolvedValueOnce(
    response({
      ...policy,
      revision: 'second',
      effective: { grants: readers, allowed_providers: ['deepseek'] },
    }),
  );
  fireEvent.click(provider());
  fireEvent.click(button('save'));
  await screen.findByText('saveUnknown');
  fireEvent.click(button('reload'));
  await screen.findByText('matchesDraft');
  expect(button('save')).toBeDisabled();
  expect(lock).toHaveBeenLastCalledWith(false);
  expect(request).toHaveBeenCalledTimes(3);
});

it('hides old settings after access is denied and allows discarding', async () => {
  const lock = await openEditor();
  request.mockResolvedValueOnce({ status: 403 });
  fireEvent.click(provider());
  fireEvent.click(button('save'));
  await screen.findByText('denied');
  expect(screen.queryByText('Sample')).not.toBeInTheDocument();
  expect(screen.queryByText('Design')).not.toBeInTheDocument();
  request.mockResolvedValueOnce({ status: 404 });
  fireEvent.click(button('cancel'));
  await waitFor(() => expect(lock).toHaveBeenLastCalledWith(false));
  await screen.findByText('denied');
});

it('keeps group prerequisites separate from editable grants', async () => {
  await openEditor({
    ...policy,
    resource_kind: 'document',
    acl_mode: 'inherit',
    inherited: policy.effective,
    dataset_group_required: true,
    dataset_group_name: 'Reviewers',
    source_group_required: true,
  });
  expect(screen.getByText('namedGroup Reviewers')).toBeInTheDocument();
  expect(screen.getByText('sourceGroup')).toBeInTheDocument();
  fireEvent.click(screen.getByRole('radio', { name: 'override' }));
  expect(screen.getByText('namedGroup Reviewers')).toBeInTheDocument();
  request.mockResolvedValueOnce({ status: 200, data: { code: 101 } });
  fireEvent.click(button('save'));
  await screen.findByText('invalidDraft');
  expect(request.mock.calls[1][0].data).toEqual({
    revision: 'first',
    acl_mode: 'override',
    grants: readers.map(({ type, id }) => ({ type, id })),
    allowed_providers: [],
  });
});
