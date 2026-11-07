// What a site's browser tests run against: two regions, each a pool and its
// own fleet control built from the checkout, and a harness beside them. Each
// site's tests choose their own ports and name their own origin; the secrets
// below are test values only, which nothing else uses.

export interface TestRegion {
  readonly id: string;
  readonly name: string;
  readonly control: string; // fleet control's listen address
  readonly pool: string; // the pool's listen address
}

export interface Stack {
  /** The harness: the regions' mail API, and the tests' way to stop and start a region's pool. */
  readonly harness: string;
  readonly regions: readonly TestRegion[];
  /** The origin of the site under test: the pools let its browser call them, and mail links to it. */
  readonly site: string;
  /** The host wallets sign in on, as the member site's would be. */
  readonly signInHost: string;
}

export const OPERATOR_EMAIL = 'ops@open-pool.test';
export const CONTROL_TOKEN = 'e2e-control-operator-token';
export const RELAY_TOKEN = 'e2e-relay-token';
export const READER_TOKEN = 'e2e-reader-token';
export const POOL_API_TOKEN = 'e2e-pool-api-token';
/** Every region's pool signs sessions with the same secret, so one sign-in works in all of them. */
export const SESSION_SECRET = 'e2e-session-secret-shared-by-every-region';

/** The keys of the tests' wallets: anvil's public test keys 0 to 3. */
export const ALICE_KEY = 'ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80';
export const DAVE_KEY = '59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d';
export const BOB_KEY = '5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a';
export const CAROL_KEY = '7c852118294e51e653712a81e05800f419141751be58f605c371e15141b007a6';

/** The Monday, 00:00 UTC, of the week before this one: the week the harness seeds, as YYYY-MM-DD. */
export function lastMonday(now = new Date()): string {
  const thisMonday = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - ((now.getUTCDay() + 6) % 7));
  return new Date(thisMonday - 7 * 86_400_000).toISOString().slice(0, 10);
}

export const poolURL = (stack: Stack, id: string): string => `http://${stack.regions.find((r) => r.id === id)!.pool}`;
export const controlURL = (stack: Stack, id: string): string => `http://${stack.regions.find((r) => r.id === id)!.control}`;
