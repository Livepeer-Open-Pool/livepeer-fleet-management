# Message flow notation

How to draw an integration flow so that every element names its pattern. The book used its own icon set; plain text and Markdown hosts cannot render it, so this skill uses a small convention for mermaid flowcharts and a compact text form. Both are original conventions of this skill, not the book's notation.

A good flow diagram answers, at a glance: which channels are point-to-point and which are publish-subscribe, what each message means, where state lives, where failures go, and what keeps order and identity intact.

## Contents

- [Rules for every diagram](#rules-for-every-diagram)
- [Mermaid conventions](#mermaid-conventions)
- [Text notation](#text-notation)
- [Sequence diagrams for conversations](#sequence-diagrams-for-conversations)
- [Example 1: event fan-out with outbox](#example-1-event-fan-out-with-outbox)
- [Example 2: scatter-gather quote](#example-2-scatter-gather-quote)
- [Example 3: partner intake with normalizer](#example-3-partner-intake-with-normalizer)
- [Diagram review checklist](#diagram-review-checklist)
- [Mermaid pitfalls](#mermaid-pitfalls)

## Rules for every diagram

1. **Label each node with its pattern name first, then its instance name**: `Content-Based Router: by fulfilmentType`, `Aggregator: per orderId`.
2. **Show channel semantics**: point-to-point and publish-subscribe channels use different shapes. Include the partition, group, or session key when order matters.
3. **Label edges with message intent and type**: `Cmd ReserveStock`, `Evt OrderPlaced`, `Doc ProductDocument`, `Req`/`Rep` for request-reply.
4. **Draw failure paths**: dashed edges to Dead Letter Channels and Invalid Message Channels, labelled with the condition (`after 5 deliveries`, `schema invalid`).
5. **Mark state**: stateful components (Aggregator, Resequencer, Process Manager, Dynamic Router rule base) use the stateful shape and name their store.
6. **Mark endpoint guarantees**: note Idempotent Receiver, Transactional Client (outbox), Durable Subscriber, and Competing Consumers on the consuming node.
7. **Keep management traffic visually separate**: dotted edges for Wire Tap copies and Control Bus commands.
8. **One diagram per flow**: split a large estate into flows; do not draw everything at once.

## Mermaid conventions

| Element | Shape | Mermaid syntax |
|---|---|---|
| Application or service (endpoint owner) | Rounded | `A(Orders service)` |
| [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) | Cylinder | `Q[(orders.commands<br/>P2P)]` |
| [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) | Hexagon | `T{{orders.events<br/>Pub-Sub key=orderId}}` |
| Router family ([Content-Based Router](catalog/05-message-routing.md#content-based-router), [Message Filter](catalog/05-message-routing.md#message-filter), [Recipient List](catalog/05-message-routing.md#recipient-list), [Dynamic Router](catalog/05-message-routing.md#dynamic-router)) | Diamond | `R{Content-Based Router<br/>by region}` |
| Stateless filter or transformer ([Message Translator](catalog/02-messaging-systems.md#message-translator), [Content Enricher](catalog/06-message-transformation.md#content-enricher), [Content Filter](catalog/06-message-transformation.md#content-filter), [Splitter](catalog/05-message-routing.md#splitter)) | Parallelogram | `X[/Message Translator<br/>X12 to canonical/]` |
| Stateful component ([Aggregator](catalog/05-message-routing.md#aggregator), [Resequencer](catalog/05-message-routing.md#resequencer), [Process Manager](catalog/05-message-routing.md#process-manager)) | Subroutine | `G[[Aggregator<br/>per orderId, 30 min timeout<br/>store: Postgres]]` |
| Failure channel ([Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel), [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel)) | Cylinder, reached by dashed edge | `Q -. "after 5 deliveries" .-> D[(orders.commands.dlq<br/>Dead Letter Channel)]` |
| External system reached by an adapter | Stadium | `E([Vendor WMS])` |
| Message edge | Solid arrow with intent label | `A -->|"Evt OrderPlaced"| T` |
| Copy or management edge | Dotted arrow | `T -.->|"Wire Tap copy"| S` |

Optional styling with `classDef` helps on hosts that render color, but the shapes and labels must carry the meaning on their own.

```
classDef channel fill:#eef,stroke:#447;
classDef failure fill:#fee,stroke:#a44;
classDef stateful fill:#efe,stroke:#474;
class Q,T channel;
class D channel;
class D failure;
class G stateful;
```

## Text notation

Use the text form in terminals, commit messages, and quick reviews.

| Token | Meaning | Example |
|---|---|---|
| `[Name]` | Application, endpoint, or stateless component | `[Orders svc]` |
| `(ch P2P key)` | Point-to-point channel | `(orders.commands P2P key=orderId)` |
| `{{ch PubSub key}}` | Publish-subscribe channel | `{{orders.events PubSub key=orderId}}` |
| `<Pattern: rule>` | Router family | `<CBR: fulfilmentType>` |
| `[[Pattern: state]]` | Stateful component | `[[Aggregator: orderId, 30m]]` |
| `->` | Message flow; label with `-Evt X->` or `-Cmd X->` | `[Orders] -Evt OrderPlaced-> {{orders.events}}` |
| `!>` | Failure path | `(payments.commands) !>5 (payments.dlq DLC)` |
| `~>` | Copy (Wire Tap, Message Store) | `(payments.commands) ~> [Message Store]` |
| `=>` / `<=` | Request / reply | `[Checkout] =Req Authorize=> (pay.req) ... (checkout.replies) <=Rep corr=msgId= [Payments]` |
| `+IR` `+TC` `+DS` `+CCxN` | Idempotent Receiver, Transactional Client (outbox), Durable Subscriber, Competing Consumers with N instances | `[Billing +DS +CCx4 +IR]` |

Example:

```
[Orders +TC] -Evt OrderPlaced-> {{orders.events PubSub key=orderId}}
  {{orders.events}} -> [Billing +DS +CCx4 +IR]
  {{orders.events}} -> [Shipping +DS +CCx2 +IR] -Cmd CreateLabel-> (carrier.commands P2P)
  (carrier.commands) -> [Carrier Adapter: Channel Adapter +IR] !>5 (carrier.commands.dlq DLC)
  {{orders.events}} ~> [Message Store: headers only]
```

## Sequence diagrams for conversations

Use mermaid `sequenceDiagram` when timing and correlation matter more than topology: [Request-Reply](catalog/04-message-construction.md#request-reply), [Scatter-Gather](catalog/05-message-routing.md#scatter-gather), and [Process Manager](catalog/05-message-routing.md#process-manager) sagas. Put channels as participants when the hop matters; show `msgId`, `correlationId`, and `replyTo` in the message labels; show timeouts as notes.

```mermaid
sequenceDiagram
    participant C as Checkout (Messaging Gateway)
    participant Q as payments.requests (P2P)
    participant P as Payments (Service Activator, Idempotent Receiver)
    participant R as checkout.replies.pod-7 (Return Address)
    C->>Q: Req AuthorizeCard msgId=42 replyTo=R expiresAt=+10s
    Q->>P: deliver
    P->>R: Rep CardAuthorized correlationId=42
    R->>C: match 42 in pending map
    Note over C: timeout 10s -> show "pending", keep reply handler for late arrival
```

## Example 1: event fan-out with outbox

```mermaid
flowchart LR
  O(Orders service<br/>Transactional Client: outbox) -->|"relay via CDC"| T{{orders.events<br/>Publish-Subscribe Channel<br/>key=orderId}}
  T -->|"Evt OrderPlaced"| B(Billing<br/>Durable Subscriber, Competing Consumers x4<br/>Idempotent Receiver)
  T -->|"Evt OrderPlaced"| S(Shipping<br/>Durable Subscriber<br/>Idempotent Receiver)
  T -->|"Evt OrderPlaced"| L(Loyalty<br/>Durable Subscriber<br/>Idempotent Receiver)
  B -. "after 5 deliveries" .-> BD[(billing.orders.dlq<br/>Dead Letter Channel)]
  S -. "after 5 deliveries" .-> SD[(shipping.orders.dlq<br/>Dead Letter Channel)]
  T -.->|"Wire Tap copy"| MS[(Message Store<br/>headers only)]
```

## Example 2: scatter-gather quote

```mermaid
flowchart LR
  C(Booking API<br/>Messaging Gateway) -->|"Req QuoteRequest corr=77 replyTo=quotes.gather"| RL{Recipient List<br/>approved carriers for lane}
  RL -->|"Req"| A[(carrier-a.quotes<br/>P2P)]
  RL -->|"Req"| B[(carrier-b.quotes<br/>P2P)]
  RL -->|"Req"| D[(carrier-d.quotes<br/>P2P)]
  A --> AA([Carrier A adapter])
  B --> BB([Carrier B adapter])
  D --> DD([Carrier D adapter])
  AA -->|"Rep corr=77"| G[[Aggregator<br/>corr=77, all replied or 2 s<br/>keep lowest price]]
  BB -->|"Rep corr=77"| G
  DD -->|"Rep corr=77"| G
  G -->|"Rep BestQuote + who did not reply"| C
```

## Example 3: partner intake with normalizer

```mermaid
flowchart LR
  P1([Partner SFTP drop]) --> CA1[/Channel Adapter<br/>file poller, idempotent on filename/]
  P2([Partner API]) --> CA2[/Channel Adapter<br/>webhook/]
  CA1 --> IN[(po.inbound<br/>P2P)]
  CA2 --> IN
  IN --> NR{Normalizer: format router<br/>by Format Indicator}
  NR -->|"X12 850"| T1[/Message Translator<br/>X12 to PurchaseOrder/]
  NR -->|"CSV v2"| T2[/Message Translator<br/>CSV to PurchaseOrder/]
  NR -.->|"unknown format"| INV[(po.invalid<br/>Invalid Message Channel)]
  T1 --> OUT{{po.canonical<br/>Pub-Sub, Canonical Data Model<br/>key=poNumber}}
  T2 --> OUT
  OUT --> CR(Credit check<br/>Durable Subscriber, Idempotent Receiver)
  OUT --> FF(Fulfillment<br/>Durable Subscriber, Idempotent Receiver)
```

## Diagram review checklist

- [ ] Every node names a pattern (or is clearly an application owning endpoints).
- [ ] Every channel shows P2P or Pub-Sub, and a key where ordering matters.
- [ ] Every edge carrying business data names the intent and message type.
- [ ] Every consuming service shows Idempotent Receiver, or the diagram notes why it is not needed.
- [ ] Every producer that also changes state shows Transactional Client (outbox) or explains its atomicity.
- [ ] Every business channel has a dashed failure edge with its condition.
- [ ] Every stateful component names its store and its timeout.
- [ ] Request-reply shows Return Address and correlation, and the timeout behavior.
- [ ] Copies (Wire Tap, Message Store) show what is copied (headers only, filtered payload).

## Mermaid pitfalls

- Quote edge labels that contain parentheses, colons, or `=`: `-->|"Rep corr=77"|`.
- Use `<br/>` for line breaks inside node text.
- Avoid node IDs that are mermaid keywords (`end`, `graph`, `subgraph`); use `END1` or similar.
- Keep node IDs short and unique; put the readable name in the label.
- Shapes: `[( )]` cylinder, `{{ }}` hexagon, `{ }` diamond, `[/ /]` parallelogram, `[[ ]]` subroutine, `([ ])` stadium, `( )` rounded.
- If the host does not render mermaid, the text notation must stand on its own; include it alongside for important designs.
