// The servers page: each server with its relay, sessions and instances; add a
// server and see its credential once; change what it runs, cap the sessions
// an instance takes, hold, release, retire and replace credentials, one row
// never blocking another; and a server's latest test results, one server's
// at a time.
import { define, type Command } from '@gyral/core';
import { AgentList, Instance, Server, ServerCredential, ServerList, TestResultList, type Agent, type TestResult } from '@lfm/contracts';
import { call, type Session } from './api.ts';
import { emitPage, pageProps, type PageOut, type PageProps } from './page.ts';
import { view } from './servers-view.ts';

/** The add-a-server form, bound to state. */
export interface AddForm {
  readonly id: string;
  readonly owner: string;
  readonly deployments: string;
}
const emptyAdd: AddForm = { id: '', owner: 'operator', deployments: '' };

export interface State {
  readonly servers: readonly Server[] | undefined; // undefined until loaded
  readonly listError: string | undefined;
  readonly add: AddForm & { readonly busy: boolean; readonly error: string | undefined };
  /** A credential fleet control just issued: shown once, until dismissed. */
  readonly issued: ServerCredential | undefined;
  /** Each server's action in flight, and its last refusal: one row never blocks another. */
  readonly busy: Readonly<Record<string, boolean>>;
  readonly rowError: Readonly<Record<string, string>>;
  /** The server whose tests are open: its latest results, undefined until loaded. */
  readonly tests: Tests | undefined;
  /** Each server's fleet agent, and the image fleet control wants; undefined until loaded. */
  readonly agents: Agents | undefined;
  readonly agentsError: string | undefined;
}

/** The image fleet control wants agents to run, and each server's agent. */
export interface Agents {
  readonly wanted: string;
  readonly of: Readonly<Record<string, Agent>>;
}

/** One server's latest test results, as the page shows them. */
export interface Tests {
  readonly server: string;
  readonly results: readonly TestResult[] | undefined;
  readonly error: string | undefined;
}

/** What a row's action asks of fleet control. */
export type Action =
  | { readonly _tag: 'Hold'; readonly server: string; readonly deployment: string; readonly rotation: Instance['rotation'] }
  | { readonly _tag: 'Release'; readonly server: string; readonly deployment: string }
  | { readonly _tag: 'Retire'; readonly server: string }
  | { readonly _tag: 'NewCredential'; readonly server: string }
  | { readonly _tag: 'SetDeployments'; readonly server: string; readonly deployments: readonly string[] }
  | { readonly _tag: 'Cap'; readonly server: string; readonly deployment: string; readonly capacity: number };

export type Msg =
  | { readonly _tag: 'Refresh' }
  | { readonly _tag: 'Listed'; readonly servers: readonly Server[] }
  | { readonly _tag: 'ListFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'AddEdited'; readonly field: keyof AddForm; readonly value: string }
  | { readonly _tag: 'Add' }
  | { readonly _tag: 'Added'; readonly issued: ServerCredential }
  | { readonly _tag: 'AddFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Dismiss' }
  | { readonly _tag: 'Act'; readonly action: Action }
  | { readonly _tag: 'Acted'; readonly server: string; readonly issued: ServerCredential | undefined }
  | { readonly _tag: 'ActFailed'; readonly server: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'AgentsListed'; readonly wanted: string; readonly agents: readonly Agent[] }
  | { readonly _tag: 'AgentsFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'ShowTests'; readonly server: string }
  | { readonly _tag: 'HideTests' }
  | { readonly _tag: 'TestsListed'; readonly server: string; readonly results: readonly TestResult[] }
  | { readonly _tag: 'TestsFailed'; readonly server: string; readonly reason: string; readonly status: number };

/** The servers, and the image each one's agent runs. */
const list = (session: Session): Command<Msg>[] => [
  call<ServerList, Msg>(session, 'GET', '/v1/servers', {
    schema: ServerList,
    onSuccess: (l) => ({ _tag: 'Listed', servers: l.servers }),
    onFailure: (reason, status) => ({ _tag: 'ListFailed', reason, status }),
    key: 'servers',
  }),
  call<AgentList, Msg>(session, 'GET', '/v1/agents', {
    schema: AgentList,
    onSuccess: (l) => ({ _tag: 'AgentsListed', wanted: l.wanted, agents: l.agents }),
    onFailure: (reason, status) => ({ _tag: 'AgentsFailed', reason, status }),
    key: 'agents',
  }),
];

/** A server's latest test results: fleet control keeps a hundred, from the last two weeks. */
const testsOf = (session: Session, server: string): Command<Msg> =>
  call<TestResultList, Msg>(session, 'GET', `/v1/servers/${encodeURIComponent(server)}/test-results`, {
    schema: TestResultList,
    onSuccess: (l) => ({ _tag: 'TestsListed', server, results: l.results }),
    onFailure: (reason, status) => ({ _tag: 'TestsFailed', server, reason, status }),
    key: 'tests',
  });

/** A row's action, as the Control API request it is. */
function request(s: Session, a: Action): Command<Msg> {
  const done = (issued?: ServerCredential): Msg => ({ _tag: 'Acted', server: a.server, issued });
  const failed = (reason: string, status: number): Msg => ({ _tag: 'ActFailed', server: a.server, reason, status });
  const instance = (d: string) => `/v1/servers/${encodeURIComponent(a.server)}/instances/${encodeURIComponent(d)}/hold`;
  const key = `row:${a.server}`;
  switch (a._tag) {
    case 'Hold':
      return call(s, 'PUT', instance(a.deployment), {
        body: { rotation: a.rotation, reason: '' }, schema: Instance, onSuccess: () => done(), onFailure: failed, key,
      });
    case 'Release':
      return call(s, 'DELETE', instance(a.deployment), { schema: Instance, onSuccess: () => done(), onFailure: failed, key });
    case 'Retire':
      return call(s, 'POST', `/v1/servers/${encodeURIComponent(a.server)}/retire`, {
        schema: Server, onSuccess: () => done(), onFailure: failed, key,
      });
    case 'NewCredential':
      return call(s, 'POST', `/v1/servers/${encodeURIComponent(a.server)}/credential`, {
        schema: ServerCredential, onSuccess: (issued) => done(issued), onFailure: failed, key,
      });
    case 'Cap':
      return call(s, 'PUT', `/v1/servers/${encodeURIComponent(a.server)}/instances/${encodeURIComponent(a.deployment)}/capacity`, {
        body: { capacity: a.capacity }, schema: Instance, onSuccess: () => done(), onFailure: failed, key,
      });
    case 'SetDeployments':
      return call(s, 'PUT', `/v1/servers/${encodeURIComponent(a.server)}/deployments`, {
        body: { deployments: a.deployments }, schema: Server, onSuccess: () => done(), onFailure: failed, key,
      });
  }
}

const field = (data: FormData | undefined, name: string): string => {
  const v = data?.get(name);
  return typeof v === 'string' ? v : '';
};

/** Deployment ids as typed: separated by commas, with blanks dropped. */
const ids = (typed: string): string[] => typed.split(',').map((d) => d.trim()).filter((d) => d !== '');

/** Reads a row's form: which action, on which server and instance. */
export function parseAction(data: FormData | undefined): Action | undefined {
  const server = field(data, 'server');
  const deployment = field(data, 'deployment');
  if (server === '') {
    return undefined;
  }
  switch (field(data, 'action')) {
    case 'in':
    case 'out':
    case 'probation': {
      const rotation = field(data, 'action') as Instance['rotation'];
      return deployment === '' ? undefined : { _tag: 'Hold', server, deployment, rotation };
    }
    case 'release':
      return deployment === '' ? undefined : { _tag: 'Release', server, deployment };
    case 'retire':
      return { _tag: 'Retire', server };
    case 'credential':
      return { _tag: 'NewCredential', server };
    case 'deployments':
      return { _tag: 'SetDeployments', server, deployments: ids(field(data, 'deployments')) };
    case 'capacity': {
      // Blank gives the instance its deployment's capacity again.
      const typed = field(data, 'capacity').trim();
      const capacity = typed === '' ? 0 : Number(typed);
      return deployment === '' || !Number.isInteger(capacity) ? undefined : { _tag: 'Cap', server, deployment, capacity };
    }
  }
  return undefined;
}

const addFields = ['id', 'owner', 'deployments'] as const;

/** A 401 means fleet control no longer knows the token: the shell signs out. */
const unauthorized = (status: number): Command<Msg>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);

export const FleetServers = define<State, Msg, PageProps, PageOut>()('fleet-servers', {
  shadow: false,
  props: pageProps,
  init: (props) => [
    {
      servers: undefined, listError: undefined, add: { ...emptyAdd, busy: false, error: undefined }, issued: undefined, busy: {},
      rowError: {}, tests: undefined, agents: undefined, agentsError: undefined,
    },
    list(props.session),
  ],
  intent: {
    Refresh: true,
    AddEdited: ({ target, value }) => {
      const name = target.getAttribute('name');
      const f = addFields.find((x) => x === name);
      return f === undefined ? undefined : { _tag: 'AddEdited', field: f, value: value ?? '' };
    },
    Add: true,
    Dismiss: true,
    Act: ({ formData }) => {
      const action = parseAction(formData);
      return action === undefined ? undefined : { _tag: 'Act', action };
    },
    ShowTests: ({ target }) => {
      const server = target.getAttribute('value') ?? '';
      return server === '' ? undefined : { _tag: 'ShowTests', server };
    },
    HideTests: true,
  },
  update: {
    Refresh: (s, _m, { props }) => [s, [...list(props.session), ...(s.tests === undefined ? [] : [testsOf(props.session, s.tests.server)])]],
    Listed: (s, m) => ({ ...s, servers: m.servers, listError: undefined }),
    ListFailed: (s, m) => [{ ...s, listError: m.reason }, unauthorized(m.status)],
    AddEdited: (s, m) => ({ ...s, add: { ...s.add, [m.field]: m.value, error: undefined } }),
    Add: (s, _m, { props }) => {
      if (s.add.busy) {
        return s;
      }
      const deployments = ids(s.add.deployments);
      return [
        { ...s, add: { ...s.add, busy: true, error: undefined } },
        [
          call<ServerCredential, Msg>(props.session, 'POST', '/v1/servers', {
            body: { id: s.add.id.trim(), owner_id: s.add.owner.trim(), deployments },
            schema: ServerCredential,
            onSuccess: (issued) => ({ _tag: 'Added', issued }),
            onFailure: (reason, status) => ({ _tag: 'AddFailed', reason, status }),
            key: 'add',
          }),
        ],
      ];
    },
    Added: (s, m, { props }) => [
      { ...s, issued: m.issued, add: { ...emptyAdd, busy: false, error: undefined } },
      list(props.session),
    ],
    AddFailed: (s, m) => [{ ...s, add: { ...s.add, busy: false, error: m.reason } }, unauthorized(m.status)],
    Dismiss: (s) => ({ ...s, issued: undefined }),
    Act: (s, m, { props }) => {
      if (s.busy[m.action.server] === true) {
        return s;
      }
      const { [m.action.server]: _, ...rowError } = s.rowError;
      return [{ ...s, busy: { ...s.busy, [m.action.server]: true }, rowError }, [request(props.session, m.action)]];
    },
    Acted: (s, m, { props }) => {
      const { [m.server]: _, ...busy } = s.busy;
      return [{ ...s, busy, issued: m.issued ?? s.issued }, list(props.session)];
    },
    ActFailed: (s, m) => {
      const { [m.server]: _, ...busy } = s.busy;
      return [{ ...s, busy, rowError: { ...s.rowError, [m.server]: m.reason } }, unauthorized(m.status)];
    },
    AgentsListed: (s, m) => ({
      ...s, agentsError: undefined, agents: { wanted: m.wanted, of: Object.fromEntries(m.agents.map((a) => [a.server_id, a])) },
    }),
    AgentsFailed: (s, m) => [{ ...s, agentsError: m.reason }, unauthorized(m.status)],
    ShowTests: (s, m, { props }) => [{ ...s, tests: { server: m.server, results: undefined, error: undefined } }, [testsOf(props.session, m.server)]],
    HideTests: (s) => ({ ...s, tests: undefined }),
    // An answer about a server whose tests are no longer open is dropped.
    TestsListed: (s, m) => (s.tests?.server === m.server ? { ...s, tests: { server: m.server, results: m.results, error: undefined } } : s),
    TestsFailed: (s, m) =>
      s.tests?.server === m.server ? [{ ...s, tests: { ...s.tests, error: m.reason } }, unauthorized(m.status)] : s,
  },
  view,
});
