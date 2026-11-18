# Frontend

Four sites, one pnpm workspace in `web/`, all built. Each builds to static files
that any web server or CDN can host, and calls APIs from the visitor's browser.

| Site | For | Rendering |
| --- | --- | --- |
| Fleet console | Operators managing a fleet, with or without a pool | In the browser |
| Marketing | The public: what Open Pool is, apps and prices, the leaderboard, terms | Prerendered at build time, for search engines; live data loads in place |
| Member | Applicants and members | In the browser |
| Admin | The pool operator; includes the console's fleet pages | In the browser |

## Stack

- **Gyral 0.3.10** for every component and page. Load `skills/gyral`, and use the
  `gyral` MCP server: start from an example or a scaffold, then typecheck.
- **Zod** parses every API answer and every piece of stored data at the
  boundary. The schemas come from `@lfm/contracts`, generated from
  `contracts/schemas`; components never see raw JSON.
- **TypeScript**, strict. No Lit, no Effect.
- **Modern CSS** (`skills/modern-css`): platform features before JavaScript,
  design tokens, both themes, the feature tiers in that skill.
- **Semantic HTML** (`skills/semantic-html`): the right element first; a `div`
  needs a reason.
- **The public site** follows `skills/google-seo-fundamentals`: titles,
  descriptions, canonical URLs, structured data, a sitemap.

## Rules

1. **Pure views and updates.** Side effects are commands that drivers perform;
   timers and listeners are subscriptions (Gyral's rules).
2. **Bind form controls to state** (`value=${…}`, `?checked=${…}` re-rendered
   from state), and reconcile every control with the server's answer after an
   action, success or failure.
3. **One action per row.** A list where each row can act (approve, include,
   remove) gives each row its own in-flight state; a second click never cancels
   another row's request.
4. **Every region, every time.** A view spanning regions asks all of them at
   once and shows each answer under its region's name; a region that did not
   answer is named with the reason, and the rest of the page still works.
5. **Load `config.json` from the site root** (`/config.json`), never relative to
   the current page.
6. **Links the server builds are routes.** Every link the backend puts in an
   email or a response matches a route the site serves, checked by a test.
7. **Bearer tokens** live in browser storage and are sent in `Authorization`.
   Every site sends a Content-Security-Policy that allows only its own scripts
   and the API origins in its config.

8. **Errors are reported.** An app's entry installs `watchErrors`
   (`@lfm/error-reports`, in `web/packages/error-reports`) before anything
   else: every error that reaches the window, the failures Gyral catches in
   a component among them, is sent to the app's own service, which logs it:
   the console to fleet control, a site of the pool's to its first region's
   pool. The public site's live parts load the reporter with the site's
   config, since a page with no live part loads no script.
   A report holds the app, the page's path, the message, the start of the
   stack and the component: never a token or an address's query.

Rules 2, 3, 5 and 6 come from defects found in the first Open Pool sites.

## The fleet console

`web/apps/fleet-console` builds, with `vite build`, to static files: one page
and its assets. A host serving them must:

- serve `/config.json` naming fleet control, as `{ "api": "https://fleet.example.com" }`;
- serve the page at each of the console's addresses (`/`, `/deployments`,
  `/usage`, `/operators`, `/audit`), so a reload or a link opens the page it names;
- send `Content-Security-Policy: default-src 'self'; script-src 'self';
  style-src 'self'; connect-src 'self' <fleet control's origin>; img-src 'self'
  data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'`
  (`contentSecurityPolicy` in `vite.config.ts` writes it);
- be listed in fleet control's `console_origins`, so its browser may call the
  operator's API (CORS).

`dev/console.Dockerfile` builds an image that does all of it but the last:
nginx, as an unprivileged user, on port 8080, serving the built console with
fleet control's origin from `FLEET_API_URL`, such as
`https://fleet.example.com`. It refuses to start when `FLEET_API_URL` is not an
origin, since the policy needs one as it is. Its policy is written out in
`dev/console/default.conf.template`, so a change to `contentSecurityPolicy`
changes that file too; the contract test
`TestTheConsoleImageServesTheConsoleAsFrontendSays` holds the image to the
policy above.

Each page is an element of its own (`fleet-servers`, `fleet-deployments`,
`fleet-usage`), and the deployments page also shows `fleet-test-files`, the
files tests upload. All four are in the package `@lfm/fleet-pages`
(`web/packages/fleet-pages`), which the pool's admin site shows too. The shell, `fleet-console`, routes
between them by address and hands each the session: where the Control API is,
and the token to call it with. The console's own pages are `fleet-operators`, which lists the operators with tokens of their own and lets the
owner add and remove them, and `fleet-audit`, which lists every change made through fleet control with who made it.
The admin site shows neither: the pool calls fleet control as the owner, and has an audit log of its own.
An operator signs in with their API token, which the console keeps in
the browser's local storage until they sign out, or until fleet control stops
knowing it. The console reports its own errors to fleet control
(`POST /v1/client-errors`), which logs each as `client_error`. In development, `FLEET_API_URL=<fleet control> pnpm -C
web/apps/fleet-console dev` serves `/config.json`, the policy and every
address itself. Its browser tests (`make web-browser`) serve the built console
the same way, with `vite preview`, against a fleet control of their own.

## The admin site

`web/apps/admin` builds, with `vite build`, to one page and its assets, for
the pool's operator. It asks every region's pool at once, as rule 4 says,
and shows each region's answer under its name. Its pages:

| Address | Page |
| --- | --- |
| `/` | Each region's health, and what waits for the operator there |
| `/applications`, `/applications/<id>?region=<region>` | Applications, approved with the deployments each server runs or rejected with a reason |
| `/server-requests`, `/server-requests/<id>?region=<region>` | Members' requests for another server, approved or declined the same way |
| `/members`, `/members/<id>?region=<region>` | Members, and one member's servers: what each runs and the sessions it takes, changed through the pool, or the server retired; and their ban and lifted ban |
| `/payouts`, `/payouts/<monday>?region=<region>` | Each region's weeks and payout wallet; a week's payout, its lines included or left out, approved, and its failed payments put back in line |
| `/terms`, `/settings`, `/audit` | Terms in force and publishing them; commission and approval; the audit log |
| `/fleet/servers`, `/fleet/deployments`, `/fleet/usage`, each with `?region=` | The fleet console's pages, for one region's fleet control, through that region's pool |

The pool mails the operator links to the pages for one application, one
request and one week, each naming its region; a browser test follows every
link the pool mails. A host serving the site must:

- serve `/config.json` listing the regions in the order the site asks them,
  as `{ "regions": [{ "id": "us-east", "name": "US East", "api":
  "https://us-east.pool.example.com", "tx_url": "https://arbiscan.io/tx/{tx}"
  }] }`, where `tx_url`, if the region's chain has a block explorer, is where
  it shows a transaction, with `{tx}` for the hash: the member and admin sites
  link each payment there;
- serve the page at each of the addresses above, so a reload or a mailed link
  opens the page it names;
- send the console's Content-Security-Policy, with every region's pool origin
  in `connect-src` (`contentSecurityPolicy` in `vite.config.ts` writes it);
- be listed in every region's pool config, in `sites.origins`, so its browser
  may call the pool, and named in `people.admin_site`, so mailed links lead to
  it.

The operator signs in with a code mailed to them. The site asks the first
region, and the next when one does not answer; the code works only in the
region that mailed it, so the site signs in there. Every region's pool shares
the session secret and the operator's address, so that one session works in
all of them. The site keeps the session in the browser's local storage until
the operator signs out, or a region answers that the session has ended. A
change made in every region, such as the whole pool's terms or settings saved
everywhere, is sent to each region and then says where it was done and where
it was not.

The fleet pages are `@lfm/fleet-pages`, handed a session whose API is one
region's pool at `/fleet` and whose token is the operator's session; the pool
forwards their calls to its fleet control with its own token.

In development, `POOL_REGIONS='[{"id":"us-east","name":"US East","api":"http://127.0.0.1:8090"}]'
pnpm -C web/apps/admin dev` serves `/config.json`, the policy and every
address itself. Its browser tests (`make web-browser`) serve the built site
the same way, with `vite preview`, against two regions of their own: each a
pool and a fleet control built from the checkout, which a harness seeds,
mails for and stops and starts (`@lfm/test-regions`, in
`web/packages/test-regions`). They follow the fork's admin tests that still
apply, and stop one region for the last ones.

## The member site

`web/apps/member` builds the same way, for applicants and members, on the
same regions: it asks every region, as the admin site does, with the same
`@lfm/regions` (`web/packages/regions`). Its pages:

| Address | Page |
| --- | --- |
| `/` | Where the member stands in each region: their membership and servers, or their latest application, or a link to apply |
| `/apply?region=<region>` | The terms in force there, a display name and each server with its GPUs; the wallet signs the text the pool writes from them |
| `/servers` | Each server as the fleet sees it: its tunnel, what it runs and in which rotation, its recent tests; a new credential, shown once with the command that starts the fleet agent; removing a server; asking for another server |
| `/earnings` | Each week: what the member's servers served, their share once the week closes, and where its payment stands |

A member signs in with their wallet: the interface a wallet extension
injects at `window.ethereum` (EIP-1193), as a Gyral driver. Unit tests read
the commands sent to it; the browser tests give the browser a
`window.ethereum` that holds a test key. The first region that answers gives a nonce; the wallet signs a
Sign-In with Ethereum message naming this site's host, which every region's
pool must list in `sign_in.domains`; that region gives the session, which
works in every region, since they share the session secret. The site never
holds a key: applying asks the wallet to sign the pool's own text of the
application. A host serves `/config.json`, every address and the policy as
for the admin site, and every pool lists the site's origin in
`sites.origins`.

`POOL_REGIONS=… pnpm -C web/apps/member dev` runs it as the admin site runs.
Its browser tests give the browser a wallet that holds a test key, against
two regions of their own, and follow the fork's member tests that still
apply.

`web/journey` (`@lfm/journey`, `make journey`) runs the member's journey
through the built member and admin sites together, against two regions and a
dev chain ([the spec](product-specs/member-journey.md)).

## The admin and member sites' image

`dev/site.Dockerfile` builds an image for either site, chosen by its `SITE`
build argument (`admin` or `member`), that does what a host must but the
last, which is each pool's config: nginx, as an unprivileged user, on port
8080, serving the built site with the regions from `POOL_REGIONS`, the same
JSON list `/config.json` holds: `[{"id":"us-east","name":"US East","api":
"https://us-east.pool.example.com","tx_url":"https://arbiscan.io/tx/{tx}"}]`.
It writes `/config.json` from the list and names each region's `api` in the
policy, in the list's order. It refuses to start unless `POOL_REGIONS` is
such a list and every `api` is an origin with no path, since the policy
names it as it is. The policy is written out in
`dev/site/default.conf.template`, so a change to `contentSecurityPolicy`
changes that file too; the contract test
`TestTheSiteImagesServeTheSitesAsFrontendSays` holds both images to it.

## The public site

`web/apps/marketing` is rendered on the server with `@gyral/ssr`, at build
time: `pnpm -C web/apps/marketing build` runs `vite build`, then
`server/prerender.ts` writes every page to `dist/static` as a file
(`/how-it-works/` is `how-it-works/index.html`), with `404.html`,
`config.json`, `sitemap.xml` and `robots.txt` beside them. Every page reads without scripts. Its live parts
are components that, once scripts run, read `/config.json` and ask every
region's pool: its public API (`/v1/public/`), its terms (`/v1/terms`) and,
for the footer, `/healthz`. Before then they say what
they will show. The build gives each component its own module, so a page
loads only the live parts it has.

| Address | Page | Live part |
| --- | --- | --- |
| `/` | What the pool is | Each region's terms of payout |
| `/how-it-works/` | Applying, connecting, serving and a worked payout | The same |
| `/deployments/` | What a deployment and its price are | Each region's deployments, prices and servers in rotation |
| `/leaderboard/` | | Members by what they earned, added up across regions by the address they are paid at, for last week or since the pool began |
| `/connect/` | What a server needs, how to connect it, and questions that open one at a time | |
| `/terms/` | | The whole pool's terms once, and each region's own |
| `/join/` | What applying takes, and a link to the member site's `/apply` | |

Every page's footer says whether each region is answering. For search
engines, every page has its title, description and canonical address, the
home page describes the pool as an Organization in JSON-LD, the sitemap lists
every page, and the 404 page is `noindex`. The build reads its config from
`SITE_CONFIG`, or from `POOL_REGIONS`, `MEMBER_SITE` and `SITE_ORIGIN`, or
else `public/config.json`: `{ "regions": [...], "member_site":
"https://members.example.com", "origin": "https://open-pool.com" }`, where
`origin` is the site's own, which canonical addresses and the sitemap name. A host
serves `dist/static` as files, `404.html` with status 404 for any other
address, and the policy in `dist/content-security-policy.txt` with every
answer; that policy allows the inline stylesheet by its hash and calls to the
regions only. `node server/serve.ts` serves the build that way, on `PORT`,
to this machine alone unless `HOST` says otherwise. Its browser tests serve
it so, against two regions of their own, and read a page with scripts off.

`dev/public-site.Dockerfile` builds an image that does all of it. Because
the pages hold the config, the image holds the client build and renders the
pages when it starts, then serves them, as an unprivileged user, on port
8080. It takes the config from its environment: `POOL_REGIONS`, the same
list the admin and member sites' image takes; `MEMBER_SITE`; and
`SITE_ORIGIN`, the site's own origin. `SITE_CONFIG` gives all three at once,
as `/config.json` holds them. Without a config, or with one that is wrong,
it does not start, and names the setting to fix. The contract test
`TestThePublicSiteImageRendersWithItsConfigAndServesIt` holds the image to
this.

## Acceptance specs

The first Open Pool sites (Lit and Effect, in the go-livepeer fork) are not
ported as code. Their pages and end-to-end tests are the acceptance specs for
the Gyral rebuild; see [carry-over](design-docs/carry-over.md).
