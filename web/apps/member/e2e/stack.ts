// Where the member site's browser tests run their regions, harness and site.
// The admin site's tests use ports of their own.
import { poolURL as poolOf, regionsClient, type Stack } from '@lfm/test-regions';

export { ALICE_KEY, BOB_KEY, CAROL_KEY, lastMonday } from '@lfm/test-regions';

export const MEMBER_ORIGIN = 'http://127.0.0.1:18491';

export const STACK: Stack = {
  harness: 'http://127.0.0.1:18490',
  regions: [
    { id: 'us-east', name: 'US East', control: '127.0.0.1:18492', pool: '127.0.0.1:18493' },
    { id: 'eu-west', name: 'EU West', control: '127.0.0.1:18494', pool: '127.0.0.1:18495' },
  ],
  site: MEMBER_ORIGIN,
  // Wallets sign in on the member site itself.
  signInHost: new URL(MEMBER_ORIGIN).host,
};

export const HARNESS = STACK.harness;
export const REGIONS = STACK.regions;
export const poolURL = (id: string): string => poolOf(STACK, id);
export const { apply, asOperator, toFleet } = regionsClient(STACK);
