// Where the admin site's browser tests run their regions, harness and site.
// The member site's tests use ports of their own.
import { poolURL as poolOf, regionsClient, type Stack } from '@lfm/test-regions';

export { ALICE_KEY, DAVE_KEY, OPERATOR_EMAIL, lastMonday } from '@lfm/test-regions';

export const ADMIN_ORIGIN = 'http://127.0.0.1:18481';

export const STACK: Stack = {
  harness: 'http://127.0.0.1:18480',
  regions: [
    { id: 'us-east', name: 'US East', control: '127.0.0.1:18482', pool: '127.0.0.1:18483' },
    { id: 'eu-west', name: 'EU West', control: '127.0.0.1:18484', pool: '127.0.0.1:18485' },
  ],
  site: ADMIN_ORIGIN,
  signInHost: 'member.open-pool.test',
};

export const HARNESS = STACK.harness;
export const REGIONS = STACK.regions;
export const poolURL = (id: string): string => poolOf(STACK, id);
export const { apply, asOperator, reportTests, requestServer, toFleet } = regionsClient(STACK);
