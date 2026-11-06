# Tech debt tracker

Debt we chose to take on, written down when we took it. Each row has a bead;
pay it down in small pull requests.

| Debt | Why we took it | Cost while it stays | Bead |
| --- | --- | --- | --- |
| `livepeer/node` pinned to a `main` snapshot, not a release | No release yet includes multi-app registration | Upgrades follow upstream `main` by hand; snapshot images are less tested than releases | `lfm-10z` |
