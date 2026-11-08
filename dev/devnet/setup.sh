#!/bin/sh
# Makes the devnet ready for a paid node, once, in the shared directory /shared:
# an orchestrator account registered and active, a signer account with a
# TicketBroker deposit and reserve, the environment each one runs with, and
# a payout wallet for the pool.
# The chain service copies the devnet's contract addresses there first.
set -eu

RPC=http://chain:8545
S=/shared
DEPLOYER=0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266 # anvil's first account: it deployed the contracts, and anvil leaves it unlocked

i=0
until cast chain-id --rpc-url "$RPC" >/dev/null 2>&1 && [ -s "$S/addresses.json" ]; do
    i=$((i + 1))
    [ "$i" -lt 300 ] || { echo "the devnet did not answer" >&2; exit 1; }
    sleep 0.2
done
if [ -f "$S/ready" ]; then
    echo "the devnet is set up already"
    exit 0
fi

address_of() { sed -n "s/.*\"$1\": \"\(0x[0-9a-fA-F]*\)\".*/\1/p" "$S/addresses.json"; }
CONTROLLER=$(address_of Controller)
FEED=$(address_of DevnetPriceFeed)
LPT=$(address_of LivepeerToken)
ROUNDS=$(address_of RoundsManager)

printf %s "$RPC" >"$S/rpc-url"
chmod 600 "$S/rpc-url"

chain() {
    livepeer chain --config= --network devnet --chain-id 31337 --controller-address "$CONTROLLER" \
        --rpc-url-file "$S/rpc-url" --data-dir /tmp/chain "$@"
}

# account NAME creates an encrypted account, as an operator would, and
# prints its address.
account() {
    head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n' >"$S/$1.password"
    chmod 600 "$S/$1.password"
    chain account create --keystore-file "$S/$1.keystore.json" --keystore-password-file "$S/$1.password" >/dev/null
    echo "0x$(sed -n 's/.*"address": *"\([0-9a-fA-F]*\)".*/\1/p' "$S/$1.keystore.json")"
}

# as NAME runs a chain command that signs with NAME's account.
as() {
    name=$1
    shift
    chain --keystore-file "$S/$name.keystore.json" --keystore-password-file "$S/$name.password" "$@"
}

ORCHESTRATOR=$(account orchestrator)
SIGNER=$(account signer)
PAYOUT=$(account payout)
echo "orchestrator $ORCHESTRATOR, signer $SIGNER, payout wallet $PAYOUT"

# Ether for gas, the signer's deposit and the pool's payouts, from anvil;
# LPT to bond, from the deployer.
for a in "$ORCHESTRATOR" "$SIGNER" "$PAYOUT"; do
    cast rpc --rpc-url "$RPC" anvil_setBalance "$a" 0x56BC75E2D63100000 >/dev/null # 100 ETH
done
cast send -q --rpc-url "$RPC" --unlocked --from "$DEPLOYER" "$LPT" "transfer(address,uint256)" "$ORCHESTRATOR" 1000ether

as orchestrator orchestrator register --amount 1000 --reward-cut 10 --fee-cut 10 \
    --service-uri https://node-public:8443 --submit --quiet

# A registered orchestrator is active from the next round. The rounds
# manager keeps its own block number: pass a round of it, give the round a
# block hash, which tickets are checked against, and initialize it.
cast send -q --rpc-url "$RPC" --unlocked --from "$DEPLOYER" "$ROUNDS" "mineBlocks(uint256)" 5760
cast send -q --rpc-url "$RPC" --unlocked --from "$DEPLOYER" "$ROUNDS" "setBlockHash(bytes32)" \
    "0x$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
as orchestrator round initialize --submit --quiet

as signer ticketbroker fund --amount 10 --reserve 10 --submit --quiet

cat >"$S/orchestrator.env" <<EOF
export LIVEPEER_ORCHESTRATOR_NETWORK=devnet
export LIVEPEER_ORCHESTRATOR_CHAIN_ID=31337
export LIVEPEER_ORCHESTRATOR_CONTROLLER_ADDRESS=$CONTROLLER
export LIVEPEER_ORCHESTRATOR_ETH_USD_FEED=$FEED
export LIVEPEER_ORCHESTRATOR_RPC_URL_FILE=$S/rpc-url
export LIVEPEER_ORCHESTRATOR_KEYSTORE_FILE=$S/orchestrator.keystore.json
export LIVEPEER_ORCHESTRATOR_KEYSTORE_PASSWORD_FILE=$S/orchestrator.password
export LIVEPEER_ORCHESTRATOR_DATA_DIR=/data/node
export LIVEPEER_ORCHESTRATOR_REDEEMER_DB=/data/payments.sqlite
EOF
cat >"$S/signer.env" <<EOF
export LIVEPEER_SIGNER_NETWORK=devnet
export LIVEPEER_SIGNER_CHAIN_ID=31337
export LIVEPEER_SIGNER_CONTROLLER_ADDRESS=$CONTROLLER
export LIVEPEER_SIGNER_ETH_USD_FEED=$FEED
export LIVEPEER_SIGNER_RPC_URL_FILE=$S/rpc-url
export LIVEPEER_SIGNER_KEYSTORE_FILE=$S/signer.keystore.json
export LIVEPEER_SIGNER_KEYSTORE_PASSWORD_FILE=$S/signer.password
export LIVEPEER_SIGNER_DATA_DIR=/data/signer
EOF
printf '%s\n%s\n%s\n' "$ORCHESTRATOR" "$SIGNER" "$PAYOUT" >"$S/accounts"
touch "$S/ready"
echo "the devnet is set up"
