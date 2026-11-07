// The fleet's pages: servers, deployments and usage, each a component on the
// Control API. The fleet console signs the operator in to fleet control and
// shows them; the pool's admin site shows the same pages through the pool,
// which forwards their calls to fleet control. Either hands each page a
// session: where the Control API is, and the token to call it with.
export { call, reason, type Session } from './api.ts';
export { emitPage, pageProps, SessionProp, type PageOut, type PageProps } from './page.ts';
export { FleetServers } from './servers.ts';
export { FleetDeployments } from './deployments.ts';
export { FleetUsage } from './usage.ts';
export { FleetTestFiles } from './test-files.ts';
