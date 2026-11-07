# Frontend

Four sites, one pnpm workspace in `web/`; the fleet console exists, the other
three are planned. Each builds to static files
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

Rules 2, 3, 5 and 6 come from defects found in the first Open Pool sites.

## The fleet console

`web/apps/fleet-console` builds, with `vite build`, to static files: one page
and its assets. A host serving them must:

- serve `/config.json` naming fleet control, as `{ "api": "https://fleet.example.com" }`;
- serve the page at each of the console's addresses (`/`, `/deployments`,
  `/usage`), so a reload or a link opens the page it names;
- send `Content-Security-Policy: default-src 'self'; script-src 'self';
  style-src 'self'; connect-src 'self' <fleet control's origin>; img-src 'self'
  data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'`
  (`contentSecurityPolicy` in `vite.config.ts` writes it);
- be listed in fleet control's `console_origins`, so its browser may call the
  operator's API (CORS).

Each page is an element of its own (`fleet-servers`, `fleet-deployments`,
`fleet-usage`), in the package `@lfm/fleet-pages` (`web/packages/fleet-pages`),
which the pool's admin site shows too. The shell, `fleet-console`, routes
between them by address and hands each the session: where the Control API is,
and the token to call it with. The operator signs in with an API token, which the console keeps in
the browser's local storage until they sign out, or until fleet control stops
knowing it. In development, `FLEET_API_URL=<fleet control> pnpm -C
web/apps/fleet-console dev` serves `/config.json`, the policy and every
address itself. Its browser tests (`make web-browser`) serve the built console
the same way, with `vite preview`, against a fleet control of their own.

## Acceptance specs

The first Open Pool sites (Lit and Effect, in the go-livepeer fork) are not
ported as code. Their pages and end-to-end tests are the acceptance specs for
the Gyral rebuild; see [carry-over](design-docs/carry-over.md).
