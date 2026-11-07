// The overview: where the member stands in each region. A member sees their
// standing and servers; anyone else sees their latest application, or a link
// to apply.
import { define, html, type Command, type TemplateResult } from '@gyral/core';
import { ApplicationList, Member, type Application } from '@lfm/contracts';
import { answered, asking, call, failed, regionNote, regionSections, valueIn, type Answers, type Region } from '@lfm/regions';
import { pageProps, type MemberCtx, type PageOut, type PageProps } from './ctx.ts';
import { pages } from './routes.ts';
import { unauthorized } from './session.ts';

export interface State {
  /** Each region's membership; null where the wallet is not a member. */
  readonly member: Answers<Member | null>;
  readonly applications: Answers<readonly Application[]>;
}

export type Msg =
  | { readonly _tag: 'Member'; readonly region: string; readonly member: Member | null }
  | { readonly _tag: 'Applications'; readonly region: string; readonly applications: readonly Application[] }
  | { readonly _tag: 'Failed'; readonly what: keyof State; readonly region: string; readonly reason: string; readonly status: number };

const ask = (ctx: MemberCtx): Command<Msg>[] =>
  ctx.regions.flatMap((r) => [
    call(r, ctx.token, 'GET', '/v1/me/member', {
      schema: Member,
      onSuccess: (member): Msg => ({ _tag: 'Member', region: r.id, member }),
      // 403: the wallet is not a member here, which the applications explain.
      onFailure: (reason, status): Msg =>
        status === 403 ? { _tag: 'Member', region: r.id, member: null } : { _tag: 'Failed', what: 'member', region: r.id, reason, status },
      key: `member:${r.id}`,
    }),
    call(r, ctx.token, 'GET', '/v1/me/applications', {
      schema: ApplicationList,
      onSuccess: (l): Msg => ({ _tag: 'Applications', region: r.id, applications: l.applications }),
      onFailure: (reason, status): Msg => ({ _tag: 'Failed', what: 'applications', region: r.id, reason, status }),
      key: `applications:${r.id}`,
    }),
  ]);

export const MemberOverview = define<State, Msg, PageProps, PageOut>()('member-overview', {
  shadow: false,
  props: pageProps,
  init: (p) => [{ member: asking(p.ctx.regions), applications: asking(p.ctx.regions) }, ask(p.ctx)],
  intent: {},
  update: {
    Member: (s, m) => ({ ...s, member: answered(s.member, m.region, m.member) }),
    Applications: (s, m) => ({ ...s, applications: answered(s.applications, m.region, m.applications) }),
    Failed: (s, m) => [{ ...s, [m.what]: failed(s[m.what] as Answers<unknown>, m.region, m.reason) }, unauthorized(m.status)],
  },
  view: (s, _i, { props }) => html`
    <h1>Your overview</h1>
    ${regionNote(props.ctx.regions, s.member, s.applications)}
    ${regionSections(props.ctx.regions, s.member, (r, member) => standing(r, member, valueIn(s.applications, r.id)))}
  `,
});

const applyLink = (r: Region, again: boolean): TemplateResult =>
  html`<p><a href=${`${pages.href('apply', {})}?region=${r.id}`}>Apply to ${r.name}${again ? ' again' : ''}</a></p>`;

function standing(r: Region, member: Member | null, applications: readonly Application[] | undefined): TemplateResult {
  if (member !== null) {
    const registered = member.servers.filter((x) => x.registration === 'registered').length;
    const servers = member.servers.length === 1 ? '1 server' : `${String(member.servers.length)} servers`;
    return html`
      <p><strong>Member as ${member.display_name}</strong>${member.status === 'banned' ? html` <span class="error">— banned: ${member.reason}</span>` : ''}</p>
      <p>${servers}, ${String(registered)} registered with the pool’s fleet. <a href=${pages.href('servers', {})}>See your servers</a>.</p>
      <p><a href=${pages.href('earnings', {})}>See your earnings</a>.</p>
    `;
  }
  if (applications === undefined) {
    return html`<p class="muted">Asking ${r.name}…</p>`;
  }
  const latest = applications[0];
  if (latest === undefined) {
    return html`<p>You have not applied in ${r.name}.</p>${applyLink(r, false)}`;
  }
  if (latest.status === 'rejected') {
    return html`<p>Your application as ${latest.display_name} was turned down: ${latest.reason}</p>${applyLink(r, true)}`;
  }
  return html`<p>Your application as ${latest.display_name} is waiting for the operator.</p>`;
}
