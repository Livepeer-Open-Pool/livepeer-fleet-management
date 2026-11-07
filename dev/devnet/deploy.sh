#!/bin/sh
# Deploys the protocol and the devnet's additions to a fresh anvil, then
# keeps anvil's state and the contracts' addresses in /devnet, which the
# devnet image starts from.
set -eu

anvil --host 127.0.0.1 --port 8545 --chain-id 31337 --dump-state /devnet/state.json >/tmp/anvil.log 2>&1 &
anvil=$!
i=0
until cast chain-id --rpc-url http://127.0.0.1:8545 >/dev/null 2>&1; do
    i=$((i + 1))
    [ "$i" -lt 100 ] || { cat /tmp/anvil.log; exit 1; }
    sleep 0.2
done

# The contracts first; then, once the Controller exists, the stand-in for
# the L2 LPT data cache the Minter reads L1's supply from (without it a round
# cannot be initialized), and the devnet's own additions.
npx hardhat deploy --network localhost --tags Contracts
npx hardhat deploy --network localhost --tags ARBITRUM_LPT_DUMMIES,Devnet

# Anvil writes its state as it exits.
kill -INT "$anvil"
wait "$anvil" || true
test -s /devnet/state.json

node -e '
const fs = require("fs");
const dir = "deployments/localhost";
const out = {};
for (const f of fs.readdirSync(dir)) {
  if (f.endsWith(".json")) out[f.slice(0, -5)] = JSON.parse(fs.readFileSync(dir + "/" + f)).address;
}
fs.writeFileSync("/devnet/addresses.json", JSON.stringify(out, null, 2) + "\n");
console.log(JSON.stringify({Controller: out.Controller, DevnetPriceFeed: out.DevnetPriceFeed}));
'
