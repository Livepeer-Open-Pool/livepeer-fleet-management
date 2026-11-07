// Where the member journey runs: two regions, the harness, a dev chain, and
// both sites the journey goes through, on ports of their own beside the
// sites' tests'.
import { poolURL as poolOf, regionsClient, type Stack } from '@lfm/test-regions';

export { ALICE_KEY, OPERATOR_EMAIL, READER_TOKEN, lastMonday } from '@lfm/test-regions';

export const MEMBER_ORIGIN = 'http://127.0.0.1:18511';
export const ADMIN_ORIGIN = 'http://127.0.0.1:18512';

/** The dev chain US East's payout wallet pays on: anvil, mining only when told to. */
export const ANVIL = 'http://127.0.0.1:18517';
/** Foundry's anvil 1.5.1, pinned by digest as pool/contracttest pins it. */
export const ANVIL_IMAGE = 'ghcr.io/foundry-rs/foundry@sha256:3a70bfa9bd2c732a767bb60d12c8770b40e8f9b6cca28efc4b12b1be81c7f28e';
export const CHAIN_ID = 31337;
/** Where the sites link US East's payments: a block explorer's transaction page, with {tx} for the hash. */
export const TX_URL = 'https://explorer.example/tx/{tx}';
/** US East's payout wallet: anvil's public test key 4, funded with test ether. Alice is key 0. */
export const PAYOUT_KEY = '47e179ec197488593b187f80a00eb0da91f1b9d0b13f8733639f19c30a34926a';

export const STACK: Stack = {
  harness: 'http://127.0.0.1:18510',
  regions: [
    { id: 'us-east', name: 'US East', control: '127.0.0.1:18513', pool: '127.0.0.1:18514' },
    { id: 'eu-west', name: 'EU West', control: '127.0.0.1:18515', pool: '127.0.0.1:18516' },
  ],
  // The pools mail the operator links to the admin site; wallets sign in on the member site.
  site: ADMIN_ORIGIN,
  signInHost: new URL(MEMBER_ORIGIN).host,
};

export const HARNESS = STACK.harness;
export const REGIONS = STACK.regions;
export const poolURL = (id: string): string => poolOf(STACK, id);
export const { asOperator, deliverUsage, toFleet } = regionsClient(STACK);
