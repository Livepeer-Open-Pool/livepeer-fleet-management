// The deployments page: every deployment with its price; create, edit and
// delete one, its container spec and its test; and how far each one's
// rollout has got. Fleet control decides what holds: the page sends what the
// operator typed and shows its reasons.
import { define, type Command } from '@gyral/core';
import { every } from '@gyral/time';
import { Deployment, DeploymentList, DeploymentTest, RolloutList, type EnvVar, type Rollout } from '@lfm/contracts';
import { call, type Session } from './api.ts';
import { view } from './deployments-view.ts';
import { emitPage, pageProps, type PageOut, type PageProps } from './page.ts';
import { underWay } from './rollouts.ts';

/** A deployment as its form shows it: text, one argument or variable a line. */
export interface DeploymentForm {
  readonly id: string;
  readonly capability: string;
  readonly image: string;
  readonly command: string; // one argument a line
  readonly env: string; // NAME=value a line
  readonly port: string;
  readonly gpus: string;
  readonly shm_size: string;
  readonly cache_path: string;
  readonly mode: Deployment['mode'];
  readonly capacity: string;
  readonly price_usd: string;
  readonly events_path: string;
  readonly envelope: string; // the live runner standard's, as compact JSON; empty for none
}

/** What a line cannot show (an empty argument, a value over several lines), kept as it was. */
export interface Fixed {
  readonly command?: readonly string[];
  readonly env?: readonly EnvVar[];
}

/** The unit of each mode's price: single requests by the request, sessions by the hour. */
const unitOf = { 'single-shot': 'request', persistent: 'hour' } as const satisfies Record<
  Deployment['mode'],
  Deployment['price_unit']
>;

const lines = (text: string): string[] =>
  text
    .split('\n')
    .map((l) => l.replace(/\r$/, ''))
    .filter((l) => l !== '');

/** The form showing d, and what of d it cannot show. */
export function toForm(d: Deployment): { form: DeploymentForm; fixed: Fixed } {
  const commandFits = d.command.every((a) => a !== '' && !/[\r\n]/.test(a));
  const envFits = d.env.every((v) => !/[\r\n]/.test(v.value));
  return {
    form: {
      id: d.id,
      capability: d.capability,
      image: d.image,
      command: commandFits ? d.command.join('\n') : '',
      env: envFits ? d.env.map((v) => `${v.name}=${v.value}`).join('\n') : '',
      port: String(d.port),
      gpus: d.gpus,
      shm_size: d.shm_size,
      cache_path: d.cache_path,
      mode: d.mode,
      capacity: String(d.capacity),
      price_usd: d.price_usd,
      events_path: d.events_path,
      envelope: d.envelope,
    },
    fixed: { ...(commandFits ? {} : { command: d.command }), ...(envFits ? {} : { env: d.env }) },
  };
}

/** The deployment a form asks for. Fleet control checks it: numbers that are not numbers stay as typed. */
export function fromForm(f: DeploymentForm, fixed: Fixed): Deployment {
  const number = (text: string): number => (/^\s*\d+\s*$/.test(text) ? Number(text) : Number.NaN);
  return {
    id: f.id.trim(),
    capability: f.capability.trim(),
    image: f.image.trim(),
    command: fixed.command === undefined ? lines(f.command) : [...fixed.command],
    env:
      fixed.env === undefined
        ? lines(f.env).map((l) => {
            const at = l.indexOf('=');
            return at < 0 ? { name: l, value: '' } : { name: l.slice(0, at), value: l.slice(at + 1) };
          })
        : [...fixed.env],
    port: number(f.port),
    gpus: f.gpus.trim(),
    shm_size: f.shm_size.trim(),
    cache_path: f.cache_path.trim(),
    mode: f.mode,
    capacity: number(f.capacity),
    price_usd: f.price_usd.trim(),
    price_unit: unitOf[f.mode],
    events_path: f.events_path.trim(),
    envelope: f.envelope.trim(), // registered as written: the standard counts its bytes
  };
}

const emptyForm: DeploymentForm = {
  id: '', capability: '', image: '', command: '', env: '', port: '8000', gpus: 'all', shm_size: '', cache_path: '',
  mode: 'single-shot', capacity: '1', price_usd: '0', events_path: '', envelope: '',
};

/** A test to start from when a deployment has none. */
const exampleTest: DeploymentTest = {
  method: 'GET', path: '/', headers: [], body_kind: 'none', body: '', parts: [], expect_status: 200, expect_content_type: '',
  expect_contains: [], expect_json: [], expect_min_bytes: 0, expect_stream: { min_events: 0, last_contains: '' },
  timeout_ms: 30000,
};

const asText = (t: DeploymentTest): string => JSON.stringify(t, null, 2);

/** A deployment's test, edited as the JSON document fleet control takes. */
export interface TestEditor {
  readonly text: string;
  readonly loaded: boolean;
  readonly exists: boolean;
  readonly busy: boolean;
  readonly error: string | undefined;
}

export interface Editing {
  /** The deployment edited; undefined for a new one, whose id is typed. */
  readonly id: string | undefined;
  readonly form: DeploymentForm;
  readonly fixed: Fixed;
  readonly busy: boolean;
  readonly error: string | undefined;
  readonly confirmDelete: boolean;
  /** Undefined for a new deployment: a test belongs to a deployment fleet control has. */
  readonly test: TestEditor | undefined;
}

export interface State {
  readonly deployments: readonly Deployment[] | undefined; // undefined until loaded
  readonly listError: string | undefined;
  /** How far each deployment's rollout has got; undefined until loaded. */
  readonly rollouts: readonly Rollout[] | undefined;
  readonly rolloutError: string | undefined;
  readonly editing: Editing | undefined;
  /** What the last change did, for the operator to read. */
  readonly notice: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Refresh' }
  | { readonly _tag: 'Listed'; readonly deployments: readonly Deployment[] }
  | { readonly _tag: 'ListFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'RolloutsListed'; readonly rollouts: readonly Rollout[] }
  | { readonly _tag: 'RolloutsFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Watch' }
  | { readonly _tag: 'New' }
  | { readonly _tag: 'Edit'; readonly id: string }
  | { readonly _tag: 'Close' }
  | { readonly _tag: 'Edited'; readonly field: keyof DeploymentForm; readonly value: string }
  | { readonly _tag: 'Save' }
  | { readonly _tag: 'Saved'; readonly deployment: Deployment }
  | { readonly _tag: 'SaveFailed'; readonly id: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'AskDelete' }
  | { readonly _tag: 'KeepIt' }
  | { readonly _tag: 'Delete' }
  | { readonly _tag: 'Deleted'; readonly id: string }
  | { readonly _tag: 'DeleteFailed'; readonly id: string; readonly reason: string; readonly status: number }
  | { readonly _tag: 'TestLoaded'; readonly id: string; readonly test: DeploymentTest }
  | { readonly _tag: 'TestEdited'; readonly value: string }
  | { readonly _tag: 'SaveTest' }
  | { readonly _tag: 'TestSaved'; readonly id: string; readonly test: DeploymentTest }
  | { readonly _tag: 'RemoveTest' }
  | { readonly _tag: 'TestRemoved'; readonly id: string }
  | { readonly _tag: 'TestFailed'; readonly id: string; readonly reason: string; readonly status: number };

const path = (id: string): string => `/v1/deployments/${encodeURIComponent(id)}`;

const rollouts = (session: Session): Command<Msg> =>
  call<RolloutList, Msg>(session, 'GET', '/v1/rollouts', {
    schema: RolloutList,
    onSuccess: (l) => ({ _tag: 'RolloutsListed', rollouts: l.rollouts }),
    onFailure: (reason, status) => ({ _tag: 'RolloutsFailed', reason, status }),
    key: 'rollouts',
  });

/** The deployments, and how far each one's rollout has got. */
const list = (session: Session): Command<Msg>[] => [
  call<DeploymentList, Msg>(session, 'GET', '/v1/deployments', {
    schema: DeploymentList,
    onSuccess: (l) => ({ _tag: 'Listed', deployments: l.deployments }),
    onFailure: (reason, status) => ({ _tag: 'ListFailed', reason, status }),
    key: 'deployments',
  }),
  rollouts(session),
];

/** How often the page asks again while a rollout is under way: fleet control moves one on every 5 s. */
const watchEvery = 5_000;

const testFailed =
  (id: string) =>
  (reason: string, status: number): Msg => ({ _tag: 'TestFailed', id, reason, status });

/** A 401 means fleet control no longer knows the token: the shell signs out. */
const unauthorized = (status: number): Command<Msg>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);

const formFields = Object.keys(emptyForm) as (keyof DeploymentForm)[];
const modes = Object.keys(unitOf) as Deployment['mode'][];

/** The deployment an editor edits: the form's id is fixed while a save is in flight. */
const editedId = (e: Editing): string => e.id ?? e.form.id.trim();

/** The state with the editor changed, when it still edits the deployment id. */
function onEditor(s: State, id: string, change: (e: Editing) => Editing): State {
  return s.editing === undefined || editedId(s.editing) !== id ? s : { ...s, editing: change(s.editing) };
}

function onTest(s: State, id: string, change: (t: TestEditor) => TestEditor): State {
  return onEditor(s, id, (e) => (e.test === undefined ? e : { ...e, test: change(e.test) }));
}

export const FleetDeployments = define<State, Msg, PageProps, PageOut>()('fleet-deployments', {
  shadow: false,
  props: pageProps,
  init: (props) => [
    { deployments: undefined, listError: undefined, rollouts: undefined, rolloutError: undefined, editing: undefined, notice: undefined },
    list(props.session),
  ],
  subscriptions: (s) => (underWay(s.rollouts) ? [every(watchEvery, (): Msg => ({ _tag: 'Watch' }), 'rollouts:watch')] : []),
  intent: {
    Refresh: true,
    New: true,
    Edit: ({ formData }) => {
      const id = formData?.get('id');
      return typeof id === 'string' && id !== '' ? { _tag: 'Edit', id } : undefined;
    },
    Close: true,
    Edited: ({ target, value }) => {
      const name = target.getAttribute('name');
      const field = formFields.find((f) => f === name);
      if (field === undefined || (field === 'mode' && !modes.some((m) => m === value))) {
        return undefined;
      }
      return { _tag: 'Edited', field, value: value ?? '' };
    },
    Save: true,
    AskDelete: true,
    KeepIt: true,
    Delete: true,
    TestEdited: ({ value }) => ({ _tag: 'TestEdited', value: value ?? '' }),
    SaveTest: true,
    RemoveTest: true,
  },
  update: {
    Refresh: (s, _m, { props }) => [s, list(props.session)],
    Listed: (s, m) => ({ ...s, deployments: m.deployments, listError: undefined }),
    ListFailed: (s, m) => [{ ...s, listError: m.reason }, unauthorized(m.status)],
    RolloutsListed: (s, m) => ({ ...s, rollouts: m.rollouts, rolloutError: undefined }),
    RolloutsFailed: (s, m) => [{ ...s, rolloutError: m.reason }, unauthorized(m.status)],
    Watch: (s, _m, { props }) => [s, [rollouts(props.session)]],
    New: (s) => ({
      ...s,
      notice: undefined,
      editing: { id: undefined, form: emptyForm, fixed: {}, busy: false, error: undefined, confirmDelete: false, test: undefined },
    }),
    Edit: (s, m, { props }) => {
      const d = s.deployments?.find((x) => x.id === m.id);
      if (d === undefined) {
        return s;
      }
      const { form, fixed } = toForm(d);
      const test: TestEditor = { text: '', loaded: false, exists: false, busy: true, error: undefined };
      return [
        { ...s, notice: undefined, editing: { id: d.id, form, fixed, busy: false, error: undefined, confirmDelete: false, test } },
        [
          call<DeploymentTest, Msg>(props.session, 'GET', `${path(d.id)}/test`, {
            schema: DeploymentTest,
            onSuccess: (t) => ({ _tag: 'TestLoaded', id: d.id, test: t }),
            onFailure: testFailed(d.id),
            key: 'test',
          }),
        ],
      ];
    },
    Close: (s) => ({ ...s, editing: undefined }),
    Edited: (s, m) =>
      s.editing === undefined
        ? s
        : { ...s, editing: { ...s.editing, form: { ...s.editing.form, [m.field]: m.value }, error: undefined } },
    Save: (s, _m, { props }) => {
      const e = s.editing;
      if (e === undefined || e.busy) {
        return s;
      }
      const d = fromForm(e.form, e.fixed);
      const id = e.id ?? d.id;
      return [
        { ...s, notice: undefined, editing: { ...e, busy: true, error: undefined } },
        [
          call<Deployment, Msg>(props.session, 'PUT', path(id), {
            body: d,
            schema: Deployment,
            onSuccess: (saved) => ({ _tag: 'Saved', deployment: saved }),
            onFailure: (reason, status) => ({ _tag: 'SaveFailed', id, reason, status }),
            key: 'save',
          }),
        ],
      ];
    },
    Saved: (s, m, { props }) => [
      s.editing !== undefined && editedId(s.editing) === m.deployment.id
        ? { ...s, editing: undefined, notice: `Saved ${m.deployment.id}.` }
        : s,
      list(props.session),
    ],
    SaveFailed: (s, m) => {
      const next = onEditor(s, m.id, (e) => ({ ...e, busy: false, error: m.reason }));
      return next === s ? s : [next, unauthorized(m.status)];
    },
    AskDelete: (s) => (s.editing?.id === undefined ? s : { ...s, editing: { ...s.editing, confirmDelete: true } }),
    KeepIt: (s) => (s.editing === undefined ? s : { ...s, editing: { ...s.editing, confirmDelete: false } }),
    Delete: (s, _m, { props }) => {
      const e = s.editing;
      if (e?.id === undefined || !e.confirmDelete || e.busy) {
        return s;
      }
      const id = e.id;
      return [
        { ...s, notice: undefined, editing: { ...e, busy: true, error: undefined } },
        [
          call<unknown, Msg>(props.session, 'DELETE', path(id), {
            onSuccess: () => ({ _tag: 'Deleted', id }),
            onFailure: (reason, status) => ({ _tag: 'DeleteFailed', id, reason, status }),
            key: 'save',
          }),
        ],
      ];
    },
    Deleted: (s, m, { props }) => [
      { ...s, editing: s.editing?.id === m.id ? undefined : s.editing, notice: `Deleted ${m.id}.` },
      list(props.session),
    ],
    DeleteFailed: (s, m) => {
      const next = onEditor(s, m.id, (e) => ({ ...e, busy: false, confirmDelete: false, error: m.reason }));
      return next === s ? s : [next, unauthorized(m.status)];
    },
    TestLoaded: (s, m) =>
      onTest(s, m.id, () => ({ text: asText(m.test), loaded: true, exists: true, busy: false, error: undefined })),
    TestEdited: (s, m) =>
      s.editing?.test === undefined
        ? s
        : { ...s, editing: { ...s.editing, test: { ...s.editing.test, text: m.value, error: undefined } } },
    SaveTest: (s, _m, { props }) => {
      const e = s.editing;
      if (e?.id === undefined || e.test === undefined || e.test.busy) {
        return s;
      }
      const id = e.id;
      let body: unknown;
      try {
        body = JSON.parse(e.test.text);
      } catch (err) {
        const why = err instanceof Error ? err.message : String(err);
        return { ...s, editing: { ...e, test: { ...e.test, error: `The test is not JSON: ${why}` } } };
      }
      return [
        { ...s, notice: undefined, editing: { ...e, test: { ...e.test, busy: true, error: undefined } } },
        [
          call<DeploymentTest, Msg>(props.session, 'PUT', `${path(id)}/test`, {
            body,
            schema: DeploymentTest,
            onSuccess: (t) => ({ _tag: 'TestSaved', id, test: t }),
            onFailure: testFailed(id),
            key: 'test',
          }),
        ],
      ];
    },
    TestSaved: (s, m) => {
      const next = onTest(s, m.id, () => ({ text: asText(m.test), loaded: true, exists: true, busy: false, error: undefined }));
      return next === s ? s : { ...next, notice: `Saved the test of ${m.id}.` };
    },
    RemoveTest: (s, _m, { props }) => {
      const e = s.editing;
      if (e?.id === undefined || e.test === undefined || e.test.busy || !e.test.exists) {
        return s;
      }
      const id = e.id;
      return [
        { ...s, notice: undefined, editing: { ...e, test: { ...e.test, busy: true, error: undefined } } },
        [
          call<unknown, Msg>(props.session, 'DELETE', `${path(id)}/test`, {
            onSuccess: () => ({ _tag: 'TestRemoved', id }),
            onFailure: testFailed(id),
            key: 'test',
          }),
        ],
      ];
    },
    TestRemoved: (s, m) => {
      const next = onTest(s, m.id, (t) => ({ ...t, exists: false, busy: false, error: undefined }));
      return next === s ? s : { ...next, notice: `Removed the test of ${m.id}.` };
    },
    TestFailed: (s, m) => {
      // Loading a test of a deployment that has none: start from an example.
      const next = onTest(s, m.id, (t) =>
        !t.loaded && m.status === 404
          ? { text: asText(exampleTest), loaded: true, exists: false, busy: false, error: undefined }
          : { ...t, loaded: true, busy: false, error: m.reason },
      );
      return next === s ? s : [next, unauthorized(m.status)];
    },
  },
  view,
});
