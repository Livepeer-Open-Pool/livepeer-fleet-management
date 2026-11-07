// The site's pages, each at its own address. /apply takes ?region=<region>,
// which the overview's "Apply to <region>" links name.
import { routes, type RouteMatch } from '@gyral/router';

export const pages = routes({
  overview: '/',
  servers: '/servers',
  earnings: '/earnings',
  apply: '/apply',
});

export type Route = RouteMatch<typeof pages.table> | undefined;

const titles: Record<NonNullable<Route>['name'], string> = {
  overview: 'Overview',
  servers: 'Servers',
  earnings: 'Earnings',
  apply: 'Apply',
};

export const titleOf = (route: Route): string => (route === undefined ? 'Page not found' : titles[route.name]);
