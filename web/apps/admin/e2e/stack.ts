// Where the browser tests' regions, harness and site listen, and the secrets
// the tests' pools and fleet controls know. Test values only: nothing else
// uses them.
export const ADMIN_ORIGIN = 'http://127.0.0.1:18481';
/** The harness: the regions' mail API, and the tests' way to stop and start a region's pool. */
export const HARNESS = 'http://127.0.0.1:18480';

export interface TestRegion {
  readonly id: string;
  readonly name: string;
  readonly control: string; // fleet control's listen address
  readonly pool: string; // the pool's listen address
}

export const REGIONS: readonly TestRegion[] = [
  { id: 'us-east', name: 'US East', control: '127.0.0.1:18482', pool: '127.0.0.1:18483' },
  { id: 'eu-west', name: 'EU West', control: '127.0.0.1:18484', pool: '127.0.0.1:18485' },
];

export const poolURL = (id: string): string => `http://${REGIONS.find((r) => r.id === id)!.pool}`;
export const controlURL = (id: string): string => `http://${REGIONS.find((r) => r.id === id)!.control}`;

export const OPERATOR_EMAIL = 'ops@open-pool.test';
/** The host members' wallets sign in on, as the member site's would be. */
export const MEMBER_HOST = 'member.open-pool.test';
export const CONTROL_TOKEN = 'e2e-control-operator-token';
export const RELAY_TOKEN = 'e2e-relay-token';
export const READER_TOKEN = 'e2e-reader-token';
export const POOL_API_TOKEN = 'e2e-pool-api-token';
/** Every region's pool signs sessions with the same secret, so one sign-in works in all of them. */
export const SESSION_SECRET = 'e2e-session-secret-shared-by-every-region';

/** The keys of the tests' wallets: anvil's public test keys 0 and 1. */
export const ALICE_KEY = 'ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80';
export const DAVE_KEY = '59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d';

/** The Monday, 00:00 UTC, of the week before this one: the week the harness seeds, as YYYY-MM-DD. */
export function lastMonday(now = new Date()): string {
  const thisMonday = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - ((now.getUTCDay() + 6) % 7));
  return new Date(thisMonday - 7 * 86_400_000).toISOString().slice(0, 10);
}
