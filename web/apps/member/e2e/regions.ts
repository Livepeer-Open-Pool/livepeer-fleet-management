// The member site's two regions, which Playwright runs as a web server
// (@lfm/test-regions/harness says what it seeds and serves). Beyond Alice,
// a member in both, Bob has applied in both and waits; and a relay has
// tested Alice's server and reported it connected.
import { RELAY_TOKEN, Wallet, api, controlURL } from '@lfm/test-regions';
import { serveRegions } from '@lfm/test-regions/harness';
import { BOB_KEY, STACK } from './stack.ts';

serveRegions(STACK, {
  logs: new URL('../test-results/regions/', import.meta.url).pathname,
  more: async (r, { apply }) => {
    const bob = await apply(r.id, new Wallet(BOB_KEY), 'Bob', [{ label: 'bob-3060', gpus: [{ model: 'NVIDIA RTX 3060', count: 1 }] }]);
    return { bob };
  },
  after: async (r, seeded) => {
    const server = `${seeded['alice']!}-1`;
    const control = controlURL(STACK, r.id);
    await api(control, 'POST', '/v1/relay/test-results', RELAY_TOKEN, {
      results: [
        { id: (r.id === 'us-east' ? 'e1' : 'f1').repeat(16), server_id: server, deployment_id: 'chat', at: new Date().toISOString(), ok: true, latency_ms: 41, detail: '' },
      ],
    });
    // As a relay does, every few seconds for as long as the regions run:
    // fleet control forgets a status no relay has confirmed for twenty
    // seconds, and a test may read it later than that.
    const report = () =>
      api(control, 'POST', '/v1/relay/status', RELAY_TOKEN, {
        relay_id: 'relay-1', revision: 1, servers: [{ server_id: server, sessions: 1, instances: [{ deployment_id: 'chat', sessions: 1 }], agent_image: '' }],
      });
    await report();
    // A stopped region refuses the report; the tests that stop one say what they expect then.
    setInterval(() => void report().catch(() => undefined), 5_000).unref();
  },
});
