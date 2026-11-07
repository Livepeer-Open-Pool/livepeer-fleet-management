// The console's router, provided to the whole page: same-origin links
// navigate in-app instead of loading the page again.
import { provideDrivers } from '@gyral/core';
import { makeRouter } from '@gyral/router';

provideDrivers(document.body, [makeRouter({ captureLinks: true })]);
