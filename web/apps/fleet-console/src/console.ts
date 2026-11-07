// The fleet console: an operator signs in with an API token and runs the
// fleet's servers through the Control API. Page-level content, so light DOM:
// the document's stylesheet styles it.
import { command, define, type Command } from '@gyral/core';
import { get } from '@gyral/http';
import { makeLocalStorageDriver, type StorageOutput } from '@gyral/core/storage';
import { Instance, Server, ServerCredential, ServerList } from '@lfm/contracts';
import { z } from 'zod';
import { call, type Session } from './api.ts';
import { view } from './view.ts';

/** /config.json, at the site's root: where fleet control is. */
export const Config = z.object({ api: z.url() });

/** What the console keeps in the browser: the operator's token. */
const Kept = z.object({ token: z.string().min(1) });
export const session = makeLocalStorageDriver(Kept, { prefix: 'fleet-console:' });

/** The add-a-server form, bound to state. */
export interface AddForm {
  readonly id: string;
  readonly owner: string;
  readonly deployments: string;
}
const emptyAdd: AddForm = { id: '', owner: 'operator', deployments: '' };

export interface State {
  readonly api: string | undefined; // from /config.json
  readonly configError: string | undefined;
  readonly token: string | undefined; // kept in the browser once fleet control accepted it
  readonly signIn: { readonly token: string; readonly busy: boolean; readonly error: string | undefined };
  readonly servers: readonly Server[] | undefined; // undefined until loaded
  readonly listError: string | undefined;
  readonly add: AddForm & { readonly busy: boolean; readonly error: string | undefined };
  /** A credential fleet control just issued: shown once, until dismissed. */
  readonly issued: ServerCredential | undefined;
  /** Each server's action in flight, and its last refusal: one row never blocks another. */
  readonly busy: Readonly<Record<string, boolean>>;
  readonly rowError: Readonly<Record<string, string>>;
}

/** What a row's action asks of fleet control. */
export type Action =
  | { readonly _tag: 'Hold'; readonly server: string; readonly deployment: string; readonly rotation: Instance['rotation'] }
  | { readonly _tag: 'Release'; readonly server: string; readonly deployment: string }
  | { readonly _tag: 'Retire'; readonly server: string }
  | { readonly _tag: 'NewCredential'; readonly server: string };

export type Msg =
  | { readonly _tag: 'ConfigLoaded'; readonly api: string }
  | { readonly _tag: 'ConfigFailed'; readonly reason: string }
  | { readonly _tag: 'Kept'; readonly result: StorageOutput<z.infer<typeof Kept>> }
  | { readonly _tag: 'TokenEdited'; readonly value: string }
  | { readonly _tag: 'SignIn' }
  | { readonly _tag: 'SignedIn'; readonly token: string; readonly servers: readonly Server[] }
  | { readonly _tag: 'SignInFailed'; readonly reason: string }
  | { readonly _tag: 'SignOut' }
  | { readonly _tag: 'Refresh' }
  | { readonly _tag: 'Listed'; readonly servers: readonly Server[] }
  | { readonly _tag: 'ListFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'AddEdited'; readonly field: keyof AddForm; readonly value: string }
  | { readonly _tag: 'Add' }
  | { readonly _tag: 'Added'; readonly issued: ServerCredential }
  | { readonly _tag: 'AddFailed'; readonly reason: string }
  | { readonly _tag: 'Dismiss' }
  | { readonly _tag: 'Act'; readonly action: Action }
  | { readonly _tag: 'Acted'; readonly server: string; readonly issued: ServerCredential | undefined }
  | { readonly _tag: 'ActFailed'; readonly server: string; readonly reason: string };

const signedOut = (s: State): State => ({ ...s, token: undefined, servers: undefined, issued: undefined, busy: {}, rowError: {} });

const sessionOf = (s: State): Session | undefined =>
  s.api !== undefined && s.token !== undefined ? { api: s.api, token: s.token } : undefined;

const list = (session: Session): Command<Msg> =>
  call<ServerList, Msg>(session, 'GET', '/v1/servers', {
    schema: ServerList,
    onSuccess: (l) => ({ _tag: 'Listed', servers: l.servers }),
    onFailure: (reason, status) => ({ _tag: 'ListFailed', reason, status }),
    key: 'servers',
  });

const keep = (token: string): Command<Msg> =>
  command(session, { _tag: 'Write', key: 'session', value: { token } }, { key: 'session-write' });

/** A row's action, as the Control API request it is. */
function request(s: Session, a: Action): Command<Msg> {
  const done = (issued?: ServerCredential): Msg => ({ _tag: 'Acted', server: a.server, issued });
  const failed = (reason: string): Msg => ({ _tag: 'ActFailed', server: a.server, reason });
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
  }
}

const field = (data: FormData | undefined, name: string): string => {
  const v = data?.get(name);
  return typeof v === 'string' ? v : '';
};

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
  }
  return undefined;
}

const addFields = ['id', 'owner', 'deployments'] as const;

export const FleetConsole = define<State, Msg>()('fleet-console', {
  shadow: false,
  init: () => [
    {
      api: undefined, configError: undefined, token: undefined,
      signIn: { token: '', busy: false, error: undefined },
      servers: undefined, listError: undefined,
      add: { ...emptyAdd, busy: false, error: undefined },
      issued: undefined, busy: {}, rowError: {},
    },
    [
      get('/config.json', {
        schema: Config,
        onSuccess: (c): Msg => ({ _tag: 'ConfigLoaded', api: c.api }),
        onFailure: (): Msg => ({ _tag: 'ConfigFailed', reason: 'The console has no /config.json naming fleet control.' }),
        key: 'config',
      }),
    ],
  ],
  // The kept token, now and whenever another tab signs in or out.
  subscriptions: () => [
    command(session, { _tag: 'Watch', key: 'session' }, {
      key: 'session-watch',
      onSuccess: (result): Msg => ({ _tag: 'Kept', result }),
    }),
  ],
  intent: {
    TokenEdited: ({ value }) => ({ _tag: 'TokenEdited', value: value ?? '' }),
    SignIn: true,
    SignOut: true,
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
  },
  update: {
    ConfigLoaded: (s, m) => {
      const next = { ...s, api: m.api, configError: undefined };
      const session = sessionOf(next);
      return session === undefined ? next : [next, [list(session)]];
    },
    ConfigFailed: (s, m) => ({ ...s, configError: m.reason }),
    Kept: (s, m) => {
      if (m.result._tag !== 'StorageChanged' && m.result._tag !== 'StorageValue') {
        return s;
      }
      const token = m.result.entry.found ? m.result.entry.value.token : undefined;
      if (token === s.token) {
        return s;
      }
      if (token === undefined) {
        return signedOut(s);
      }
      const next = { ...s, token };
      const session = sessionOf(next);
      return session === undefined ? next : [next, [list(session)]];
    },
    TokenEdited: (s, m) => ({ ...s, signIn: { ...s.signIn, token: m.value, error: undefined } }),
    SignIn: (s) => {
      const token = s.signIn.token.trim();
      if (s.api === undefined || token === '' || s.signIn.busy) {
        return s;
      }
      // Fleet control accepts the token when it answers with the servers.
      return [
        { ...s, signIn: { ...s.signIn, busy: true, error: undefined } },
        [
          call<ServerList, Msg>({ api: s.api, token }, 'GET', '/v1/servers', {
            schema: ServerList,
            onSuccess: (l) => ({ _tag: 'SignedIn', token, servers: l.servers }),
            onFailure: (reason) => ({ _tag: 'SignInFailed', reason }),
            key: 'sign-in',
          }),
        ],
      ];
    },
    SignedIn: (s, m) => [
      { ...s, token: m.token, servers: m.servers, listError: undefined, signIn: { token: '', busy: false, error: undefined } },
      [keep(m.token)],
    ],
    SignInFailed: (s, m) => ({ ...s, signIn: { ...s.signIn, busy: false, error: m.reason } }),
    SignOut: (s) => [signedOut(s), [command(session, { _tag: 'Remove', key: 'session' }, { key: 'session-write' })]],
    Refresh: (s) => {
      const session = sessionOf(s);
      return session === undefined ? s : [s, [list(session)]];
    },
    Listed: (s, m) => ({ ...s, servers: m.servers, listError: undefined }),
    // A token fleet control no longer knows signs the operator out.
    ListFailed: (s, m) =>
      m.status === 401
        ? [signedOut(s), [command(session, { _tag: 'Remove', key: 'session' }, { key: 'session-write' })]]
        : { ...s, listError: m.reason },
    AddEdited: (s, m) => ({ ...s, add: { ...s.add, [m.field]: m.value, error: undefined } }),
    Add: (s) => {
      const session = sessionOf(s);
      if (session === undefined || s.add.busy) {
        return s;
      }
      const deployments = s.add.deployments.split(',').map((d) => d.trim()).filter((d) => d !== '');
      return [
        { ...s, add: { ...s.add, busy: true, error: undefined } },
        [
          call<ServerCredential, Msg>(session, 'POST', '/v1/servers', {
            body: { id: s.add.id.trim(), owner_id: s.add.owner.trim(), deployments },
            schema: ServerCredential,
            onSuccess: (issued) => ({ _tag: 'Added', issued }),
            onFailure: (reason) => ({ _tag: 'AddFailed', reason }),
            key: 'add',
          }),
        ],
      ];
    },
    Added: (s, m) => {
      const next = { ...s, issued: m.issued, add: { ...emptyAdd, busy: false, error: undefined } };
      const session = sessionOf(next);
      return session === undefined ? next : [next, [list(session)]];
    },
    AddFailed: (s, m) => ({ ...s, add: { ...s.add, busy: false, error: m.reason } }),
    Dismiss: (s) => ({ ...s, issued: undefined }),
    Act: (s, m) => {
      const session = sessionOf(s);
      if (session === undefined || s.busy[m.action.server] === true) {
        return s;
      }
      const { [m.action.server]: _, ...rowError } = s.rowError;
      return [{ ...s, busy: { ...s.busy, [m.action.server]: true }, rowError }, [request(session, m.action)]];
    },
    Acted: (s, m) => {
      const { [m.server]: _, ...busy } = s.busy;
      const next = { ...s, busy, issued: m.issued ?? s.issued };
      const session = sessionOf(next);
      return session === undefined ? next : [next, [list(session)]];
    },
    ActFailed: (s, m) => {
      const { [m.server]: _, ...busy } = s.busy;
      return { ...s, busy, rowError: { ...s.rowError, [m.server]: m.reason } };
    },
  },
  view,
});
