# A pool member, start to finish

Status: built. `make journey` runs it through the member and admin sites
against a pool and fleet control built from the checkout, paying on a dev
chain; `make contract` runs the agent, the node and rotation against the
pinned node. The session cap in step 2 (`lfm-a41`) and the link in step 6
(`lfm-43p`) are still to come.

Alice has a server with two RTX 4090s and wants to earn from it through Open
Pool's `us-east` region.

## Journey

1. **Apply.** On the member site, Alice signs in with her Ethereum wallet, picks
   `us-east`, lists her server and its GPUs, and signs a second message that
   accepts the terms in force. Her wallet is also where she will be paid.
2. **Approval.** The operator receives an email, reviews the application on the
   admin site, approves it, and assigns her server the `chat` deployment with a
   cap of four sessions. The pool registers the server with fleet control, with
   Alice as its owner.
3. **Install.** Alice's server page shows its credential once, with the command
   that starts the fleet agent. She runs it.
4. **Online.** The agent dials the region's relay, receives its desired state,
   and starts the app. Fleet control tests the instance and, once it passes,
   moves it from probation into rotation.
5. **Earning.** Customers use it. Each session's value at the operator's price
   becomes a usage record credited to Alice; her earnings page shows them.
6. **Payday.** The 7-day window closes. The node redeemed 0.5 ETH in it, and
   Alice's server served 20% of all usage value. Her payment is
   0.5 × 85% × 20% = 0.085 ETH. The operator approves the batch, the region's
   payout wallet sends it, and Alice's payouts page links the transaction.
7. **Change.** The operator later moves her server to another deployment. The
   instance leaves rotation, finishes its sessions, and the agent switches
   containers without Alice doing anything.

## Acceptance criteria

- Alice never opens a port, sets a price, or talks to the node.
- Her application records the terms version she signed, with her signature.
- An instance on probation receives no customer sessions.
- Her payment for a window equals the rule in
  [settlement](../design-docs/settlement.md) applied to that window's pot and
  usage, rounded down to the wei, and she is paid it exactly once, even across a
  restart of the pool mid-send.
- A test request is indistinguishable, to her server, from a customer's request.
  (For live-video apps this holds once paid test sessions through the node
  exist; until then their tests cover HTTP only.)
- When her credential is revoked, her server is disconnected at once.
