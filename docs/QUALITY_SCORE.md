# Quality score

A grade per area, so gaps are visible and get paid down. Update the row in the
pull request that changes it.

| Grade | Means |
| --- | --- |
| A | Tested at every level that applies, documented, enforced by lints or structure tests, observable |
| B | Tested and documented; some enforcement or observability missing |
| C | Works, with gaps in tests or docs that are written down |
| D | Exists; untested or undocumented |
| — | Not started |

| Area | Grade | Gaps | Updated |
| --- | --- | --- | --- |
| Knowledge base (`AGENTS.md`, `ARCHITECTURE.md`, `docs/`) | B | Links, indexes, statuses, plans and the map are checked; nothing yet flags a doc that no longer matches the code | 2026-11-06 |
| Enforcement and CI | B | Every rule has tests and runs on each PR; no web lints until the web workspace exists | 2026-11-06 |
| Contracts | B | Both sides generated and held to the same examples; the Control API has only its usage feed so far, and optional fields are not supported yet | 2026-11-06 |
| Per-worktree boot and observability | B | Two worktrees run at once; logs, metrics and traces are queryable. CI boots part of the stack for the contract test, not the observability services; no service of ours sends metrics or traces yet | 2026-11-06 |
| Relay | C | Registers deployments at the capacity of connected servers, accepts servers' tunnels, binds sessions and forwards over tunnels; unit-tested, and contract-tested against the pinned node through an agent's tunnel. Releases sessions no server can serve with the node's stop callback; no metrics or traces | 2026-11-06 |
| Live-video sessions | B | Media straight to the node and through the tunnel, and session events for apps, are contract-tested with a fake live app; no real live runner tested yet, and session events are delivered once, without retry, though each session's in order | 2026-11-07 |
| Fleet control | C | Deployments, servers and credentials are kept and served through the Control API; relays follow them, contract-tested with revocation. Relays test the instances connected to them, and fleet control moves each instance's rotation by the fork's rules or as the operator holds it; relays count only instances in rotation. A retired server finishes its sessions before it is removed. Agents verify, keep and run the desired state fleet control signs for them, and a new spec reaches servers through rollouts. The stack's first two servers still serve the apps their config names, and tests cannot upload files yet (`lfm-6sx`) | 2026-11-06 |
| Fleet agent and tunnel | B | QUIC and the TCP 443 fallback, the relay's tunnel endpoints and the agent are unit-tested and contract-tested through the node, with the app on a network only the agent reaches. Stateless resets are proven in unit tests but did not reach young tunnels reliably under Docker, so the contract test relies on QUIC's 15 s idle timeout; no metrics or traces; the agent's apps come from its config until fleet control | 2026-11-06 |
| Fleet console and CLI | B | Every page and CLI command is tested, and the console in a browser against a real fleet control. Sign-in is the operator's API token, with no accounts; the console shows no test results or rollout progress; nothing reports the console's own errors | 2026-11-07 |
| Pool: people, trust policy | C | Members sign in with their wallet and the operator with a mailed code; the operator publishes versioned terms; wallets apply with the terms signed, and approval registers the member's servers with fleet control; members see their servers as fleet control does, take each credential once, and ask for more. The trust policy is fleet control's rules plus the pool's bans. Every operator decision is audited in its own transaction. Contract-tested against a fleet control built from the checkout, and ported with the fork's tests. Gaps: nothing yet gives the command that starts the fleet agent (`lfm-03u`); a server removed in fleet control stays registered in the pool (`lfm-lc8`); `openpool` has no commands for terms, applications or members (`lfm-xnk.14`) | 2026-11-07 |
| Pool: ledger and payouts | C | The redemption reader reads settled tickets read-only, refuses migrations it was not tested against, and delivers them to the pool's ledger, contract-tested from the pinned node's own database. The ledger books usage and redemptions, each once and in its window, from the first day the pool counts, and closes each window into the batch the settlement rule gives, once, at the commission in force then, which the operator changes through the API. The operator reads every week and its batch through the pool's API and `openpool`. The ledger's reading of fleet control's usage log is tested against a fleet control built from the checkout. Each closed week becomes a payout, which the operator approves line by line, with bans checked at approval, the payout wallet pays each line once, and members read their earnings week by week: tested on go-ethereum's simulated chain across restarts before and after the broadcast, a lagging receipt index, a stuck transaction, an unfunded wallet, a refused transfer and the wrong chain, and by hand on anvil. No test in `make contract` pays on a dev chain node yet (`lfm-g1u`), and the pool does not run in `make up` (`lfm-clp`) | 2026-11-07 |
| Pool sites | — | Roadmap step 7 | 2026-11-06 |
