// The members: every region's, and one member's page, with their servers,
// where the operator changes what a server runs or retires it, and bans the
// member with a reason or lifts the ban. A ban holds the member's servers out
// of rotation in fleet control, which the pool does shortly after; the page
// says whether it has yet.
import { define, html, intentsOf, nothing, prop, type Command, type TemplateResult } from '@gyral/core';
import { DeploymentList, Member, MemberList, MemberServer, type Deployment } from '@lfm/contracts';
import { z } from 'zod';
import { pages } from './routes.ts';
import { alert, choices, reasonDialog } from './decide.ts';
import {
  answered, asking, call, failed, pageProps, regionNote, regionSections, unauthorized, when, type Answers, type Ctx, type PageOut,
  type PageProps, type Region,
} from '@lfm/regions';

const memberLink = (region: string, id: string): string => `${pages.href('member', { id })}?region=${region}`;

type ListState = { readonly lists: Answers<readonly Member[]> };
type ListMsg =
  | { readonly _tag: 'Listed'; readonly region: string; readonly members: readonly Member[] }
  | { readonly _tag: 'ListFailed'; readonly region: string; readonly reason: string; readonly status: number };

const listAll = (ctx: Ctx): Command<ListMsg>[] =>
  ctx.regions.map((r) =>
    call(r, ctx.token, 'GET', '/v1/members', {
      schema: MemberList,
      onSuccess: (l): ListMsg => ({ _tag: 'Listed', region: r.id, members: l.members }),
      onFailure: (reason, status): ListMsg => ({ _tag: 'ListFailed', region: r.id, reason, status }),
      key: `list:${r.id}`,
    }),
  );

export const PoolMembers = define<ListState, ListMsg, PageProps, PageOut>()('pool-members', {
  shadow: false,
  props: pageProps,
  init: (p) => [{ lists: asking(p.ctx.regions) }, listAll(p.ctx)],
  intent: {},
  update: {
    Listed: (s, m) => ({ lists: answered(s.lists, m.region, m.members) }),
    ListFailed: (s, m) => [{ lists: failed(s.lists, m.region, m.reason) }, unauthorized(m.status)],
  },
  view: (s, _i, { props }) => html`
    <h1>Members</h1>
    ${regionNote(props.ctx.regions, s.lists)}
    ${regionSections(props.ctx.regions, s.lists, (r, members) =>
      members.length === 0 ? html`<p class="muted">No members yet.</p>` : table(r, members),
    )}
  `,
});

function table(r: Region, members: readonly Member[]): TemplateResult {
  return html`<div class="scroll"><table>
    <thead><tr><th scope="col">Name</th><th scope="col">Wallet</th><th scope="col">Status</th><th scope="col" class="number">Servers</th><th scope="col">Joined</th></tr></thead>
    <tbody>
      ${members.map(
        (m) => html`<tr>
          <th scope="row"><a href=${memberLink(r.id, m.id)}>${m.display_name}</a></th>
          <td><code>${m.address}</code></td>
          <td>${m.status}</td>
          <td class="number">${m.servers.length}</td>
          <td>${when(m.created_at)}</td>
        </tr>`,
      )}
    </tbody>
  </table></div>`;
}

/** One member in one region: what the address names. */
export const At = z.object({ region: z.string(), id: z.string() });
export type At = z.infer<typeof At>;

interface OneProps {
  readonly ctx: Ctx;
  readonly at: At;
}

export interface OneState {
  readonly member: Answers<Member>;
  readonly banning: string | undefined; // the reason being written
  readonly retiring: MemberServer | undefined; // the server the operator is about to retire
  /**
   * The server whose deployments the operator is choosing, what they have
   * chosen so far, and the sessions each capped instance takes.
   */
  readonly moving:
    | { readonly server: MemberServer; readonly chosen: readonly string[]; readonly caps: Readonly<Record<string, number>> }
    | undefined;
  /** The region's deployments, once asked for: what a server may run. */
  readonly deployments: readonly Deployment[] | undefined;
  readonly busy: boolean;
  readonly error: string | undefined;
}

export type OneMsg =
  | { readonly _tag: 'Got'; readonly member: Member }
  | { readonly _tag: 'GetFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'StartBan' }
  | { readonly _tag: 'ReasonEdited'; readonly value: string }
  | { readonly _tag: 'CancelBan' }
  | { readonly _tag: 'Ban' }
  | { readonly _tag: 'Unban' }
  | { readonly _tag: 'StartRetire'; readonly server: string }
  | { readonly _tag: 'CancelRetire' }
  | { readonly _tag: 'Retire' }
  | { readonly _tag: 'Retired' }
  | { readonly _tag: 'StartMove'; readonly server: string }
  | { readonly _tag: 'DeploymentsListed'; readonly deployments: readonly Deployment[] }
  | { readonly _tag: 'Choose'; readonly deployment: string; readonly checked: boolean }
  | { readonly _tag: 'CapEdited'; readonly deployment: string; readonly value: string }
  | { readonly _tag: 'CancelMove' }
  | { readonly _tag: 'Move' }
  | { readonly _tag: 'Moved' }
  | { readonly _tag: 'MoveFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Changed'; readonly member: Member }
  | { readonly _tag: 'ChangeFailed'; readonly reason: string; readonly status: number };

const regionAt = (p: OneProps): Region => p.ctx.regions.find((r) => r.id === p.at.region)!;
const path = (p: OneProps, more = ''): string => `/v1/members/${encodeURIComponent(p.at.id)}${more}`;

const change = (p: OneProps, more: string, body: unknown): Command<OneMsg> =>
  call(regionAt(p), p.ctx.token, 'POST', path(p, more), {
    body,
    schema: Member,
    onSuccess: (member): OneMsg => ({ _tag: 'Changed', member }),
    onFailure: (reason, status): OneMsg => ({ _tag: 'ChangeFailed', reason, status }),
    key: 'change',
  });

/** The region's deployments, through its pool: what a member's server may run. */
const listDeployments = (p: OneProps): Command<OneMsg> =>
  call(regionAt(p), p.ctx.token, 'GET', '/fleet/v1/deployments', {
    schema: DeploymentList,
    onSuccess: (l): OneMsg => ({ _tag: 'DeploymentsListed', deployments: l.deployments }),
    onFailure: (reason, status): OneMsg => ({ _tag: 'MoveFailed', reason, status }),
    key: 'deployments',
  });

const get = (p: OneProps): Command<OneMsg> =>
  call(regionAt(p), p.ctx.token, 'GET', path(p), {
    schema: Member,
    onSuccess: (member): OneMsg => ({ _tag: 'Got', member }),
    onFailure: (reason, status): OneMsg => ({ _tag: 'GetFailed', reason, status }),
    key: 'member',
  });

export const PoolMember = define<OneState, OneMsg, OneProps, PageOut>()('pool-member', {
  shadow: false,
  props: { ...pageProps, at: prop.value(At, { required: true }) },
  init: (p) => [
    { member: asking([regionAt(p)]), banning: undefined, retiring: undefined, moving: undefined, deployments: undefined, busy: false, error: undefined },
    [get(p)],
  ],
  intent: {
    StartBan: true,
    ReasonEdited: ({ value }) => ({ _tag: 'ReasonEdited', value: value ?? '' }),
    CancelBan: true,
    Ban: true,
    Unban: true,
    StartRetire: ({ target }) => {
      const server = target.getAttribute('data-server');
      return server === null ? undefined : { _tag: 'StartRetire', server };
    },
    CancelRetire: true,
    Retire: true,
    StartMove: ({ target }) => {
      const server = target.getAttribute('data-server');
      return server === null ? undefined : { _tag: 'StartMove', server };
    },
    Choose: ({ target, checked }) => {
      const deployment = target.getAttribute('data-deployment');
      return deployment === null || checked === undefined ? undefined : { _tag: 'Choose', deployment, checked };
    },
    CapEdited: ({ target, value }) => {
      const deployment = target.getAttribute('data-deployment');
      return deployment === null ? undefined : { _tag: 'CapEdited', deployment, value: value ?? '' };
    },
    CancelMove: true,
    Move: true,
  },
  update: {
    Got: (s, m, { props: p }) => ({ ...s, busy: false, member: answered(s.member, p.at.region, m.member) }),
    GetFailed: (s, m, { props: p }) => [{ ...s, member: failed(s.member, p.at.region, m.reason) }, unauthorized(m.status)],
    StartBan: (s) => ({ ...s, banning: '', error: undefined }),
    ReasonEdited: (s, m) => (s.banning === undefined ? s : { ...s, banning: m.value }),
    CancelBan: (s) => ({ ...s, banning: undefined }),
    Ban: (s, _m, { props: p }) =>
      s.busy || s.banning === undefined || s.banning.trim() === ''
        ? s
        : [{ ...s, busy: true, error: undefined }, [change(p, '/ban', { reason: s.banning.trim() })]],
    Unban: (s, _m, { props: p }) => (s.busy ? s : [{ ...s, busy: true, error: undefined }, [change(p, '/unban', {})]]),
    StartRetire: (s, m, { props: p }) => {
      const a = s.member[p.at.region];
      const server = a?._tag === 'Answered' ? a.value.servers.find((x) => x.id === m.server) : undefined;
      return server === undefined ? s : { ...s, retiring: server, error: undefined };
    },
    CancelRetire: (s) => ({ ...s, retiring: undefined }),
    StartMove: (s, m, { props: p }) => {
      const a = s.member[p.at.region];
      const server = a?._tag === 'Answered' ? a.value.servers.find((x) => x.id === m.server) : undefined;
      return server === undefined
        ? s
        : [
            {
              ...s,
              moving: { server, chosen: server.deployments, caps: Object.fromEntries(server.capacities.map((c) => [c.deployment_id, c.capacity])) },
              error: undefined,
            },
            s.deployments === undefined ? [listDeployments(p)] : [],
          ];
    },
    DeploymentsListed: (s, m) => ({ ...s, deployments: m.deployments }),
    Choose: (s, m) => {
      if (s.moving === undefined) {
        return s;
      }
      const others = s.moving.chosen.filter((d) => d !== m.deployment);
      return { ...s, moving: { ...s.moving, chosen: m.checked ? [...others, m.deployment] : others } };
    },
    CapEdited: (s, m) => {
      if (s.moving === undefined) {
        return s;
      }
      // Blank, or not a number of sessions, leaves the instance its deployment's capacity.
      const { [m.deployment]: _, ...others } = s.moving.caps;
      const sessions = Number(m.value.trim());
      const caps = m.value.trim() !== '' && Number.isInteger(sessions) && sessions > 0 ? { ...others, [m.deployment]: sessions } : others;
      return { ...s, moving: { ...s.moving, caps } };
    },
    CancelMove: (s) => ({ ...s, moving: undefined }),
    Move: (s, _m, { props: p }) =>
      s.busy || s.moving === undefined
        ? s
        : [
            { ...s, busy: true, error: undefined },
            [
              call(regionAt(p), p.ctx.token, 'PUT', path(p, `/servers/${encodeURIComponent(s.moving.server.id)}/deployments`), {
                body: {
                  deployments: s.moving.chosen,
                  capacities: s.moving.chosen.flatMap((d) => {
                    const capacity = s.moving?.caps[d];
                    return capacity === undefined ? [] : [{ deployment_id: d, capacity }];
                  }),
                },
                schema: MemberServer,
                onSuccess: (): OneMsg => ({ _tag: 'Moved' }),
                onFailure: (reason, status): OneMsg => ({ _tag: 'MoveFailed', reason, status }),
                key: 'change',
              }),
            ],
          ],
    // The member as the pool now holds them, with the server's new deployments.
    Moved: (s, _m, { props: p }) => [{ ...s, moving: undefined }, [get(p)]],
    MoveFailed: (s, m) => [{ ...s, busy: false, error: m.reason }, unauthorized(m.status)],
    Retire: (s, _m, { props: p }) =>
      s.busy || s.retiring === undefined
        ? s
        : [
            { ...s, busy: true, error: undefined },
            [
              call(regionAt(p), p.ctx.token, 'POST', path(p, `/servers/${encodeURIComponent(s.retiring.id)}/retire`), {
                body: {},
                schema: MemberServer,
                onSuccess: (): OneMsg => ({ _tag: 'Retired' }),
                onFailure: (reason, status): OneMsg => ({ _tag: 'ChangeFailed', reason, status }),
                key: 'change',
              }),
            ],
          ],
    // The member as the pool now holds them, with the server retired.
    Retired: (s, _m, { props: p }) => [{ ...s, retiring: undefined }, [get(p)]],
    Changed: (s, m, { props: p }) => ({ ...s, busy: false, banning: undefined, member: answered(s.member, p.at.region, m.member) }),
    ChangeFailed: (s, m) => [{ ...s, busy: false, retiring: undefined, error: m.reason }, unauthorized(m.status)],
  },
  view: (s, _i, { props }) => {
    const r = regionAt(props);
    const a = s.member[r.id];
    return html`
      <p><a href=${pages.href('members', {})}>All members</a></p>
      ${a?._tag === 'Answered' ? html`<h1>${a.value.display_name}</h1>` : html`<h1>Member</h1>`}
      ${regionNote([r], s.member)}
      ${a?._tag === 'Answered' ? member(r, a.value, s) : a?._tag === 'Asking' ? html`<p class="muted">Asking ${r.name}…</p>` : nothing}
    `;
  },
});

const one = intentsOf<typeof PoolMember>();

function member(r: Region, m: Member, s: OneState): TemplateResult {
  const standing =
    m.status === 'banned'
      ? html`<p class="error">Banned in ${r.name}: ${m.reason}</p>`
      : html`<p>Active in ${r.name}.</p>`;
  return html`
    <dl>
      <dt>Wallet</dt>
      <dd><code>${m.address}</code></dd>
      <dt>Joined</dt>
      <dd>${when(m.created_at)}</dd>
    </dl>
    ${standing}
    <p class="muted">
      ${m.standing_applied
        ? m.status === 'banned' ? 'Fleet control holds their servers out of rotation.' : 'Their servers rotate as their tests say.'
        : 'The pool is telling fleet control; this takes up to a minute.'}
    </p>
    <div class="scroll"><table>
      <caption>Servers</caption>
      <thead><tr><th scope="col">Server</th><th scope="col">GPUs</th><th scope="col">Runs</th><th scope="col">In fleet control</th><th scope="col"><span class="visually-hidden">Actions</span></th></tr></thead>
      <tbody>
        ${m.servers.map(
          (x) => html`<tr>
            <th scope="row">${x.label} <code class="badge">${x.id}</code></th>
            <td>${x.gpus.map((g) => `${String(g.count)} × ${g.model}`).join(', ')}</td>
            <td>${x.deployments.length === 0 ? html`<span class="muted">nothing</span>` : runs(x)}</td>
            <td>${x.registration === 'retired' ? 'retired: it finishes its sessions, then leaves the fleet' : x.registration}${x.problem === '' ? '' : `: ${x.problem}`}</td>
            <td>${x.registration === 'retired'
              ? nothing
              : html`<div class="buttons">
                  <button type="button" data-intent=${one.StartMove} data-server=${x.id} ?disabled=${s.busy}>Change what ${x.label} runs</button>
                  <button type="button" class="danger" data-intent=${one.StartRetire} data-server=${x.id} ?disabled=${s.busy}>Retire ${x.label}</button>
                </div>`}</td>
          </tr>`,
        )}
      </tbody>
    </table></div>
    <div class="buttons">
      ${m.status === 'banned'
        ? html`<button type="button" data-intent=${one.Unban} aria-busy=${s.busy} ?disabled=${s.busy}>Lift the ban</button>`
        : html`<button type="button" class="danger" data-intent=${one.StartBan} ?disabled=${s.busy}>Ban this member</button>`}
    </div>
    ${alert(s.error)}
    ${s.banning === undefined
      ? nothing
      : reasonDialog(`Ban ${m.display_name}`, s.banning, s.busy, { edited: one.ReasonEdited, confirm: one.Ban, cancel: one.CancelBan }, 'Ban member')}
    ${s.retiring === undefined ? nothing : retireDialog(m, s.retiring, s.busy)}
    ${s.moving === undefined ? nothing : moveDialog(s.moving.server, s.moving.chosen, s.moving.caps, s.deployments, s.busy)}
  `;
}

/** What a server runs, with the sessions each capped instance takes. */
const runs = (x: MemberServer): string =>
  x.deployments
    .map((d) => {
      const cap = x.capacities.find((c) => c.deployment_id === d);
      return cap === undefined ? d : `${d}, at most ${String(cap.capacity)} sessions`;
    })
    .join('; ');

function moveDialog(
  x: MemberServer,
  chosen: readonly string[],
  caps: Readonly<Record<string, number>>,
  deployments: readonly Deployment[] | undefined,
  busy: boolean,
): TemplateResult {
  return html`<dialog open aria-labelledby="move-title">
    <h3 id="move-title">Change what ${x.label} runs</h3>
    ${choices(one.Choose, 'move', 0, x, deployments, chosen, busy)}
    ${chosen.length === 0
      ? nothing
      : html`<fieldset>
          <legend>The most sessions each takes on ${x.label}; blank for its deployment’s capacity</legend>
          ${chosen.map(
            (d) => html`<label>
              ${d}
              <input type="number" min="1" max="10000" placeholder="its deployment’s" data-intent=${one.CapEdited} data-deployment=${d}
                aria-label=${`Sessions ${x.label}’s ${d} takes`} value=${caps[d] === undefined ? '' : String(caps[d])} ?disabled=${busy} />
            </label>`,
          )}
        </fieldset>`}
    <p class="muted">What it newly runs starts on probation, and enters rotation once its tests pass.</p>
    <div class="buttons">
      <button type="button" data-intent=${one.Move} aria-busy=${busy} ?disabled=${busy || deployments === undefined}>Save what it runs</button>
      <button type="button" data-intent=${one.CancelMove}>Cancel</button>
    </div>
  </dialog>`;
}

function retireDialog(m: Member, x: MemberServer, busy: boolean): TemplateResult {
  return html`<dialog open aria-labelledby="retire-title">
    <h3 id="retire-title">Retire ${x.label}, ${m.display_name}’s server?</h3>
    <p>It finishes its sessions, then leaves the fleet. It takes no new credential, and the member cannot bring it back; they would ask for a server again.</p>
    <div class="buttons">
      <button type="button" class="danger" data-intent=${one.Retire} aria-busy=${busy} ?disabled=${busy}>Retire the server</button>
      <button type="button" data-intent=${one.CancelRetire}>Cancel</button>
    </div>
  </dialog>`;
}
