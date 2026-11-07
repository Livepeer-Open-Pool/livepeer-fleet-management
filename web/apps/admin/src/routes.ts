// The site's pages, each at its own address. The pool's mail links to
// /applications/<id>, /server-requests/<id> and /payouts/<monday>, each with
// ?region=<region>; a browser test follows each link (docs/FRONTEND.md, rule 6).
import { routes, type RouteMatch } from '@gyral/router';

export const pages = routes({
  overview: '/',
  applications: '/applications',
  application: '/applications/:id',
  requests: '/server-requests',
  request: '/server-requests/:id',
  members: '/members',
  member: '/members/:id',
  payouts: '/payouts',
  payout: '/payouts/:monday',
  terms: '/terms',
  settings: '/settings',
  audit: '/audit',
  servers: '/fleet/servers',
  deployments: '/fleet/deployments',
  usage: '/fleet/usage',
});

export type Route = RouteMatch<typeof pages.table> | undefined;

const titles: Record<NonNullable<Route>['name'], string> = {
  overview: 'Overview',
  applications: 'Applications',
  application: 'Application',
  requests: 'Server requests',
  request: 'Server request',
  members: 'Members',
  member: 'Member',
  payouts: 'Payouts',
  payout: 'Payout',
  terms: 'Terms',
  settings: 'Settings',
  audit: 'Audit',
  servers: 'Servers',
  deployments: 'Deployments',
  usage: 'Usage',
};

export const titleOf = (route: Route): string => (route === undefined ? 'No such page' : titles[route.name]);
