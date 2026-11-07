// The admin site's two regions, which Playwright runs as a web server
// (@lfm/test-regions/harness says what it seeds and serves).
import { serveRegions } from '@lfm/test-regions/harness';
import { STACK } from './stack.ts';

serveRegions(STACK, { logs: new URL('../test-results/regions/', import.meta.url).pathname });
