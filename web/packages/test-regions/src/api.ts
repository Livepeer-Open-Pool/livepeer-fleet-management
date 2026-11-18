// Calls to the tests' regions, as the harness and the tests make them: the
// operator's with the pool's API token, a wallet's after signing in, fleet
// control's with the operator's token, and usage as a relay delivers it.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { CONTROL_TOKEN, POOL_API_TOKEN, RELAY_TOKEN, controlURL, poolURL, type Stack } from './stack.ts';
import type { Wallet } from './wallet.ts';

/** A call that must succeed; answers the decoded body, or undefined for none. */
export async function api<T = unknown>(base: string, method: string, path: string, token?: string, body?: unknown): Promise<T> {
  const res = await fetch(base + path, {
    method,
    headers: {
      ...(token === undefined ? {} : { Authorization: `Bearer ${token}` }),
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
    },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`${method} ${base}${path}: ${String(res.status)} ${text}`);
  }
  return (text === '' ? undefined : JSON.parse(text)) as T;
}

export interface DeclaredServer {
  readonly label: string;
  readonly gpus: readonly { readonly model: string; readonly count: number }[];
}

/** A deployment as the Control API takes it, pinned to a made-up digest. */
export const deployment = (id: string, gpus = '1') => ({
  id,
  capability: id,
  image: `registry.example.com/${id}@sha256:${'a'.repeat(64)}`,
  command: [],
  env: [],
  port: 8000,
  gpus,
  shm_size: '',
  cache_path: '',
  mode: 'single-shot',
  capacity: 1,
  price_usd: '0.001',
  price_unit: 'request',
  events_path: '',
  envelope: '',
});

/** The calls a stack's tests make to its regions. */
export function regionsClient(stack: Stack) {
  const pool = (region: string): string => poolURL(stack, region);

  /** Signs the wallet in to a region with Sign-In with Ethereum; answers the session's token. */
  async function signIn(region: string, wallet: Wallet): Promise<string> {
    const { nonce, chain_id } = await api<{ nonce: string; chain_id: number }>(pool(region), 'POST', '/v1/sign-in/wallet/nonce');
    const message = [
      `${stack.signInHost} wants you to sign in with your Ethereum account:`,
      wallet.address,
      '',
      'Sign in to Open Pool.',
      '',
      `URI: http://${stack.signInHost}`,
      'Version: 1',
      `Chain ID: ${String(chain_id)}`,
      `Nonce: ${nonce}`,
      `Issued At: ${new Date().toISOString().replace(/\.\d+Z$/, 'Z')}`,
    ].join('\n');
    const session = await api<{ token: string }>(pool(region), 'POST', '/v1/sign-in/wallet', undefined, {
      message,
      signature: wallet.sign(message),
    });
    return session.token;
  }

  return {
    signIn,

    /** The operator's call to a region's pool, with the pool's API token. */
    asOperator: <T = unknown>(region: string, method: string, path: string, body?: unknown): Promise<T> =>
      api<T>(pool(region), method, path, POOL_API_TOKEN, body),

    /** The operator's call to a region's fleet control. */
    toFleet: <T = unknown>(region: string, method: string, path: string, body?: unknown): Promise<T> =>
      api<T>(controlURL(stack, region), method, path, CONTROL_TOKEN, body),

    /** The wallet applies in a region, signing the text the pool gives it; answers the application's id. */
    async apply(region: string, wallet: Wallet, displayName: string, servers: readonly DeclaredServer[]): Promise<string> {
      const token = await signIn(region, wallet);
      const draft = { display_name: displayName, servers };
      const { message } = await api<{ message: string }>(pool(region), 'POST', '/v1/applications/message', token, draft);
      const application = await api<{ id: string }>(pool(region), 'POST', '/v1/applications', token, {
        ...draft,
        signature: wallet.sign(message),
      });
      return application.id;
    },

    /** A member asks a region for another server; answers the request's id. */
    async requestServer(region: string, wallet: Wallet, server: DeclaredServer): Promise<string> {
      const token = await signIn(region, wallet);
      const request = await api<{ id: string }>(pool(region), 'POST', '/v1/me/servers', token, server);
      return request.id;
    },

    /** Usage records, delivered to a region's fleet control as a relay delivers them. */
    deliverUsage: (region: string, records: readonly unknown[]): Promise<unknown> =>
      api(controlURL(stack, region), 'POST', '/v1/relay/usage', RELAY_TOKEN, { records }),

    /** Test results, reported to a region's fleet control as a relay reports them. */
    reportTests: (region: string, results: readonly unknown[]): Promise<unknown> =>
      api(controlURL(stack, region), 'POST', '/v1/relay/test-results', RELAY_TOKEN, { results }),
  };
}

/**
 * The error report with this message in a region's pool's log, which the
 * harness keeps in logs; undefined until the pool has logged it.
 */
export function reportedError(logs: string, region: string, message: string): Record<string, unknown> | undefined {
  return readFileSync(join(logs, `${region}-pool.log`), 'utf8')
    .split('\n')
    .filter((line) => line.includes('"event":"client_error"'))
    .map((line) => JSON.parse(line) as Record<string, unknown>)
    .find((line) => line['message'] === message);
}
