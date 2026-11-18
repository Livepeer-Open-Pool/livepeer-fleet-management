// The console's own errors: each is reported to fleet control, which logs it
// where the operator already reads. Imported first, so that it hears an error
// from any module after it.
import { watchErrors } from '@lfm/error-reports';
import { z } from 'zod';

/** Where fleet control takes reports: read once from /config.json, at the site's root. */
let reportsTo: Promise<string | undefined> | undefined;
const endpoint = (): Promise<string | undefined> =>
  (reportsTo ??= fetch('/config.json')
    .then((res) => res.json())
    .then((config: unknown) => {
      const parsed = z.object({ api: z.url() }).safeParse(config);
      return parsed.success ? `${parsed.data.api.replace(/\/+$/, '')}/v1/client-errors` : undefined;
    }));

watchErrors(window, {
  app: 'fleet-console',
  page: () => location.pathname,
  endpoint,
  // A string is sent as text/plain, which a browser sends to another origin without asking first.
  send: (url, body) => {
    navigator.sendBeacon(url, body);
  },
});
