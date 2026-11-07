// Each region's deployments, live: what each does, what it costs, the GPUs
// a server gives it, and how many servers serve it now. Without scripts it
// says what it would show.
import { define, html } from '@gyral/core';
import { PublicDeploymentList, type PublicDeployment } from '@lfm/contracts';
import { answered, asking, call, failed, regionNote, regionSections, usd, type Answers, type Region } from '@lfm/regions';
import { loadConfig, noConfig } from './site-config.ts';

export interface State {
  readonly regions: readonly Region[] | undefined;
  readonly deployments: Answers<readonly PublicDeployment[]>;
  readonly error: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Config'; readonly regions: readonly Region[] }
  | { readonly _tag: 'NoConfig' }
  | { readonly _tag: 'Listed'; readonly region: string; readonly deployments: readonly PublicDeployment[] }
  | { readonly _tag: 'Failed'; readonly region: string; readonly reason: string };

const gpus = (g: string): string => (g === 'all' ? 'every GPU' : g === 'none' ? 'no GPU' : g === '1' ? '1 GPU' : `${g} GPUs`);
const servers = (n: number): string => (n === 1 ? '1 server' : `${String(n)} servers`);

export const PoolDeployments = define<State, Msg>()('pool-deployments', {
  shadow: false,
  init: () => [
    { regions: undefined, deployments: {}, error: undefined },
    [loadConfig<Msg>((regions) => ({ _tag: 'Config', regions }), () => ({ _tag: 'NoConfig' }))],
  ],
  intent: {},
  update: {
    Config: (s, m) => [
      { ...s, regions: m.regions, deployments: asking(m.regions) },
      m.regions.map((r) =>
        call(r, undefined, 'GET', '/v1/public/deployments', {
          schema: PublicDeploymentList,
          onSuccess: (l): Msg => ({ _tag: 'Listed', region: r.id, deployments: l.deployments }),
          onFailure: (reason): Msg => ({ _tag: 'Failed', region: r.id, reason }),
          key: `deployments:${r.id}`,
        }),
      ),
    ],
    NoConfig: (s) => ({ ...s, error: noConfig }),
    Listed: (s, m) => ({ ...s, deployments: answered(s.deployments, m.region, m.deployments) }),
    Failed: (s, m) => ({ ...s, deployments: failed(s.deployments, m.region, m.reason) }),
  },
  view: (s) => {
    if (s.regions === undefined) {
      return html`<p class="muted">${s.error ?? 'Each region’s deployments and prices load here.'}</p>`;
    }
    return html`
      ${regionNote(s.regions, s.deployments)}
      ${regionSections(s.regions, s.deployments, (r, ds) =>
        ds.length === 0
          ? html`<p class="muted">${r.name} serves no deployments yet.</p>`
          : html`<div class="scroll"><table>
              <caption>Deployments served in ${r.name}</caption>
              <thead><tr><th scope="col">Deployment</th><th scope="col">Serves</th><th scope="col">Price</th><th scope="col">Each server gives it</th><th scope="col" class="number">Serving now</th></tr></thead>
              <tbody>
                ${ds.map(
                  (d) => html`<tr>
                    <th scope="row">${d.id}</th>
                    <td>${d.capability}${d.mode === 'persistent' ? ', in sessions' : ''}</td>
                    <td>${usd(d.price_usd)} per ${d.price_unit}</td>
                    <td>${gpus(d.gpus)}</td>
                    <td class="number">${servers(d.servers)}</td>
                  </tr>`,
                )}
              </tbody>
            </table></div>`,
      )}
    `;
  },
});
