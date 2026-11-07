// The public site's two regions, which Playwright runs as a web server
// (@lfm/test-regions/harness says what it seeds and serves). Beyond Alice, a
// member in both, EU West has terms of its own, and a relay has tested
// Alice's server, so it serves chat in rotation.
import { RELAY_TOKEN, api, controlURL } from '@lfm/test-regions';
import { serveRegions } from '@lfm/test-regions/harness';
import { STACK } from './stack.ts';

serveRegions(STACK, {
  logs: new URL('../test-results/regions/', import.meta.url).pathname,
  more: async (r, { asOperator }) => {
    if (r.id === 'eu-west') {
      await asOperator(r.id, 'POST', '/v1/terms', { scope: 'regional', body: 'EU West terms.\n\nServers in this region must be located in it.' });
    }
    return {};
  },
  after: async (r, seeded) => {
    await api(controlURL(STACK, r.id), 'POST', '/v1/relay/test-results', RELAY_TOKEN, {
      results: [
        { id: (r.id === 'us-east' ? 'a2' : 'b3').repeat(16), server_id: `${seeded['alice']!}-1`, deployment_id: 'chat', at: new Date().toISOString(),
          ok: true, latency_ms: 40, detail: '' },
      ],
    });
  },
});
