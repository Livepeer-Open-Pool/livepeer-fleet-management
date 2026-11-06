# Enterprise Integration Patterns: Deep-Dive Reference

This is the master index for a deep dive into all **65 patterns** in *Enterprise Integration Patterns: Designing, Building, and Deploying Messaging Solutions*, by Gregor Hohpe and Bobby Woolf (Addison-Wesley, 2003). The book's companion site is [enterpriseintegrationpatterns.com](https://www.enterpriseintegrationpatterns.com/).

Each pattern category has its own file in this folder. This page is the map and the files hold the detail. Every pattern entry has the same shape:

- **Intent**: the pattern in one sentence.
- **Problem**: the situation and what makes it hard.
- **Forces**: the competing concerns.
- **Solution**: how it works, usually with a diagram.
- **Proper Use Cases**: concrete scenarios where it fits.
- **When Not to Use / Pitfalls**: misuse and failure modes.
- **Design Considerations**: variants, tradeoffs, and ordering and idempotency concerns.
- **Modern Implementations**: Kafka, RabbitMQ, the AWS, Azure and GCP services, Camel, Spring Integration, Temporal and others.
- **Related Patterns**: cross-links to patterns that work alongside it.

## Why this book still matters

The book was written for JMS, MSMQ, TIBCO and WebSphere MQ, but its vocabulary outlived those products. A Kafka topic with consumer groups, an SNS→SQS fan-out, an EventBridge rule and a Step Functions Map state are each one or two of these patterns in new packaging. Apache Camel, Spring Integration and MuleSoft implement the catalog almost one-to-one, and the same ideas reappear in microservices (sagas, the outbox, idempotent consumers), event-driven architecture and, more recently, multi-agent AI systems, where agents exchange messages over channels. Once you know the patterns, you can read any messaging architecture in terms of the patterns it combines.

## How the catalog is structured

The book starts with **four integration styles**, argues that **Messaging** is usually the best of them, and then breaks messaging into **six root patterns**. Each root pattern gets a chapter of its own:

```mermaid
flowchart LR
    Styles["Integration Styles<br/>(File, DB, RPC, Messaging)"] --> Root
    subgraph Root["Messaging Systems — root patterns"]
      MC[Message Channel]
      M[Message]
      PF[Pipes and Filters]
      MR[Message Router]
      MT[Message Translator]
      ME[Message Endpoint]
    end
    MC --> CH["Messaging Channels (9)"]
    M --> CON["Message Construction (9)"]
    MR --> RT["Message Routing (12)"]
    MT --> TR["Message Transformation (6)"]
    ME --> EP["Messaging Endpoints (11)"]
    Root --> SM["System Management (8)"]
```

Across the whole catalog, the same message travels through the same kinds of stages:

```
 [App A] → Endpoint → Translator → Channel → Router → Translator → Endpoint → [App B]
             │                        │         │                       │
         (Gateway,               (P2P/PubSub, (CBR, Splitter,      (Competing,
          Txn Client)             DLQ, Bus)    Aggregator…)         Idempotent…)
                     ── all observed and controlled by System Management ──
```

---

## Full Pattern Index

### 1. [Integration Styles](01-integration-styles.md) (4)

The four basic ways to connect applications, ordered from loosest to tightest coupling in time.

| Pattern | In one line |
|---|---|
| [File Transfer](01-integration-styles.md#file-transfer) | Producer writes files and consumer reads them on a schedule. Simple and decoupled, but slow and prone to drift. |
| [Shared Database](01-integration-styles.md#shared-database) | Everyone reads and writes one schema. Consistent, but couples every app to that schema. |
| [Remote Procedure Invocation](01-integration-styles.md#remote-procedure-invocation) | Call another app's function across the network. Immediate, but couples the caller to the callee's availability. |
| [Messaging](01-integration-styles.md#messaging) | Send small, frequent, asynchronous packets through a reliable intermediary. The style the rest of the book builds on. |

### 2. [Messaging Systems: the Root Patterns](02-messaging-systems.md) (6)

| Pattern | In one line |
|---|---|
| [Message Channel](02-messaging-systems.md#message-channel) | A logical pipe that connects a sender and a receiver without either knowing the other. |
| [Message](02-messaging-systems.md#message) | The data packet that travels on a channel, made of a header and a body. |
| [Pipes and Filters](02-messaging-systems.md#pipes-and-filters) | Break processing into independent steps (filters) joined by channels (pipes). |
| [Message Router](02-messaging-systems.md#message-router) | A filter that picks the output channel from a set of conditions, without changing the message. |
| [Message Translator](02-messaging-systems.md#message-translator) | Converts a message from one format or data model to another. |
| [Message Endpoint](02-messaging-systems.md#message-endpoint) | The code that connects an application to the messaging system. |

### 3. [Messaging Channels](03-messaging-channels.md) (9)

| Pattern | In one line |
|---|---|
| [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel) | Each message is consumed by exactly one receiver. This is a queue. |
| [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel) | Each message is copied to every subscriber. This is a topic. |
| [Datatype Channel](03-messaging-channels.md#datatype-channel) | One channel per kind of data, so receivers know what they will get. |
| [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) | Where receivers put messages they cannot make sense of (malformed or wrong schema). |
| [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel) | Where the *messaging system* puts messages it cannot deliver (retries exhausted, expired). |
| [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery) | Store-and-forward persistence, so messages survive crashes. |
| [Channel Adapter](03-messaging-channels.md#channel-adapter) | Connects an app that knows nothing about messaging (DB, files, API) to a channel. |
| [Messaging Bridge](03-messaging-channels.md#messaging-bridge) | Connects channels in two different messaging systems. |
| [Message Bus](03-messaging-channels.md#message-bus) | A shared backbone of common channels, data model and commands that lets apps plug in. |

### 4. [Message Construction](04-message-construction.md) (9)

| Pattern | In one line |
|---|---|
| [Command Message](04-message-construction.md#command-message) | "Do this": invokes a procedure in another app. |
| [Document Message](04-message-construction.md#document-message) | "Here is the data": transfers a data structure, leaving what to do with it to the receiver. |
| [Event Message](04-message-construction.md#event-message) | "This happened": an asynchronous notification of a state change. |
| [Request-Reply](04-message-construction.md#request-reply) | A pair of messages on separate request and reply channels. |
| [Return Address](04-message-construction.md#return-address) | The request names the channel the reply should go to. |
| [Correlation Identifier](04-message-construction.md#correlation-identifier) | The reply carries an ID that ties it back to its request. |
| [Message Sequence](04-message-construction.md#message-sequence) | Large data split into numbered parts, so the receiver can reassemble it. |
| [Message Expiration](04-message-construction.md#message-expiration) | A time-to-live (TTL) after which a stale message should be discarded. |
| [Format Indicator](04-message-construction.md#format-indicator) | A version or format field, so a message format can evolve. |

### 5. [Message Routing](05-message-routing.md) (12)

| Pattern | In one line |
|---|---|
| [Content-Based Router](05-message-routing.md#content-based-router) | Picks one destination based on the message's content. |
| [Message Filter](05-message-routing.md#message-filter) | Drops messages that don't match a predicate. |
| [Dynamic Router](05-message-routing.md#dynamic-router) | A router whose rules are configured at runtime by the destinations themselves. |
| [Recipient List](05-message-routing.md#recipient-list) | Sends the message to a computed list of destinations. |
| [Splitter](05-message-routing.md#splitter) | Breaks a composite message into one message per element. |
| [Aggregator](05-message-routing.md#aggregator) | A stateful filter that combines related messages into one. |
| [Resequencer](05-message-routing.md#resequencer) | Restores order to messages that arrive out of sequence. |
| [Composed Message Processor](05-message-routing.md#composed-message-processor) | Split, then route each part, then aggregate the results. |
| [Scatter-Gather](05-message-routing.md#scatter-gather) | Broadcast to many recipients, then aggregate their replies (e.g., best quote). |
| [Routing Slip](05-message-routing.md#routing-slip) | The message carries its own itinerary of processing steps. |
| [Process Manager](05-message-routing.md#process-manager) | A central, stateful coordinator for multi-step flows (an orchestrator or saga). |
| [Message Broker](05-message-routing.md#message-broker) | A central hub that decouples destinations, giving hub-and-spoke routing. |

### 6. [Message Transformation](06-message-transformation.md) (6)

| Pattern | In one line |
|---|---|
| [Envelope Wrapper](06-message-transformation.md#envelope-wrapper) | Wrap a payload to meet a transport's header or security needs, then unwrap it at the far end. |
| [Content Enricher](06-message-transformation.md#content-enricher) | Add missing data by looking it up in an external source. |
| [Content Filter](06-message-transformation.md#content-filter) | Strip a message down to the fields the receiver needs. |
| [Claim Check](06-message-transformation.md#claim-check) | Store a large payload elsewhere and send a reference to it. |
| [Normalizer](06-message-transformation.md#normalizer) | Turn many incoming formats into one common format. |
| [Canonical Data Model](06-message-transformation.md#canonical-data-model) | A shared, app-independent data model, so N apps need 2N translators instead of N². |

### 7. [Messaging Endpoints](07-messaging-endpoints.md) (11)

| Pattern | In one line |
|---|---|
| [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway) | Hides messaging APIs behind a domain-specific interface. |
| [Messaging Mapper](07-messaging-endpoints.md#messaging-mapper) | Moves data between domain objects and messages, keeping each independent of the other. |
| [Transactional Client](07-messaging-endpoints.md#transactional-client) | Puts send and receive inside a transaction (the root of the outbox pattern). |
| [Polling Consumer](07-messaging-endpoints.md#polling-consumer) | The receiver pulls messages when it is ready. |
| [Event-Driven Consumer](07-messaging-endpoints.md#event-driven-consumer) | The messaging system pushes messages to a callback. |
| [Competing Consumers](07-messaging-endpoints.md#competing-consumers) | Several consumers on one queue, for parallelism and load balancing. |
| [Message Dispatcher](07-messaging-endpoints.md#message-dispatcher) | One consumer hands messages to a pool of performers. |
| [Selective Consumer](07-messaging-endpoints.md#selective-consumer) | The consumer receives only messages that match a selector. |
| [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber) | Messages published while a subscriber is offline are kept for it. |
| [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver) | Duplicate messages are handled safely. |
| [Service Activator](07-messaging-endpoints.md#service-activator) | Lets a plain service be invoked both by messages and directly. |

### 8. [System Management](08-system-management.md) (8)

| Pattern | In one line |
|---|---|
| [Control Bus](08-system-management.md#control-bus) | A separate channel for managing and configuring the integration components themselves. |
| [Detour](08-system-management.md#detour) | A switchable route that sends messages through extra steps (validation, debugging). |
| [Wire Tap](08-system-management.md#wire-tap) | Copies each message to a secondary channel without disturbing the main flow. |
| [Message History](08-system-management.md#message-history) | The message records every component it has passed through. |
| [Message Store](08-system-management.md#message-store) | A central store of message copies, for reporting and auditing. |
| [Smart Proxy](08-system-management.md#smart-proxy) | Intercepts request-reply traffic so it can be tracked even when replies go to a Return Address. |
| [Test Message](08-system-management.md#test-message) | Injects synthetic messages to check a component is healthy. |
| [Channel Purger](08-system-management.md#channel-purger) | Removes leftover messages from a channel (for tests, or to reset after a failure). |

---

## Problem → Pattern Quick-Finder

| If you need to… | Reach for |
|---|---|
| Notify many services that something happened | [Event Message](04-message-construction.md#event-message) on a [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel) |
| Spread work across N workers | [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel) + [Competing Consumers](07-messaging-endpoints.md#competing-consumers) |
| Make an async call that needs an answer | [Request-Reply](04-message-construction.md#request-reply) + [Return Address](04-message-construction.md#return-address) + [Correlation Identifier](04-message-construction.md#correlation-identifier) |
| Survive duplicates from at-least-once delivery | [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver) |
| Update a DB and publish an event without dual-write bugs | [Transactional Client](07-messaging-endpoints.md#transactional-client) (transactional outbox) |
| Deal with poison or undeliverable messages | [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel) / [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) |
| Route by message type, region, tenant or priority | [Content-Based Router](05-message-routing.md#content-based-router) |
| Process a batch item by item, then report on the whole batch | [Splitter](05-message-routing.md#splitter) → … → [Aggregator](05-message-routing.md#aggregator) ([Composed Message Processor](05-message-routing.md#composed-message-processor)) |
| Ask several suppliers for quotes and pick the best | [Scatter-Gather](05-message-routing.md#scatter-gather) |
| Coordinate a long-running multi-step business transaction | [Process Manager](05-message-routing.md#process-manager) (orchestrated saga) |
| Send payloads over the broker's size limit (e.g., 1 MiB on Amazon SQS as of October 2026; verify current limits) | [Claim Check](06-message-transformation.md#claim-check) |
| Integrate partners that each send a different format | [Normalizer](06-message-transformation.md#normalizer) → [Canonical Data Model](06-message-transformation.md#canonical-data-model) |
| Connect a legacy DB, FTP drop or SaaS API to the bus | [Channel Adapter](03-messaging-channels.md#channel-adapter) |
| Keep messaging code out of your domain logic | [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway) + [Service Activator](07-messaging-endpoints.md#service-activator) |
| Evolve message schemas without breaking consumers | [Format Indicator](04-message-construction.md#format-indicator) + [Message Translator](02-messaging-systems.md#message-translator) |
| Restore order after parallel processing | [Resequencer](05-message-routing.md#resequencer) |
| Audit, replay or debug flows in production | [Wire Tap](08-system-management.md#wire-tap), [Message Store](08-system-management.md#message-store), [Message History](08-system-management.md#message-history) |
| Drop stale requests (e.g., price quotes, OTPs) | [Message Expiration](04-message-construction.md#message-expiration) |

## Worked Example: Order Fulfillment as a Pattern Composition

The following shows how the patterns compose in a realistic system:

```
Web shop ──(Messaging Gateway)──▶ [orders: Point-to-Point, Guaranteed Delivery]
   │  OrderPlaced published via Transactional Client (outbox)
   ▼
Content Enricher (customer tier from CRM)
   ▼
Content-Based Router ── international? ──▶ Customs-docs Translator ──┐
   │ domestic                                                         │
   ▼                                                                  ▼
Splitter (one message per line item) ──▶ Recipient List (warehouse(s) holding stock)
   ▼
Competing Consumers in each warehouse (Idempotent Receiver; failures → Dead Letter Channel)
   ▼
Aggregator (correlate by orderId; complete when all lines are reported or after a 30-min timeout)
   ▼
Process Manager (saga: payment capture → shipping label → notify; compensates on failure)
   ▼
OrderShipped Event Message ──▶ Publish-Subscribe Channel ──▶ email, analytics, loyalty (Durable Subscribers)

Throughout: Wire Tap → Message Store for audit; Message History / OTel trace context in headers;
            Control Bus toggles a Detour for extra fraud validation during incidents.
```

## Suggested Reading Paths

- **New to messaging:** read [Integration Styles](01-integration-styles.md), then [Root Patterns](02-messaging-systems.md), then [Channels](03-messaging-channels.md), then [Construction](04-message-construction.md).
- **Building microservices or event-driven systems:** focus on Event Message, Publish-Subscribe Channel, Competing Consumers, Idempotent Receiver, Transactional Client, Dead Letter Channel, Process Manager and Correlation Identifier.
- **Building integration pipelines (ETL, B2B, iPaaS):** focus on Channel Adapter, Normalizer, Canonical Data Model, Content Enricher, Splitter, Aggregator and Claim Check.
- **Running a messaging system in production:** focus on [System Management](08-system-management.md), Dead Letter Channel, Message Expiration and Guaranteed Delivery.

## Beyond the 2003 Catalog

- **Conversation patterns:** Hohpe's planned second volume (*EIP 2*) covers multi-message interactions such as subscribe-notify, renewal, and timeouts with retries. It is partly published as essays on the companion site.
- **Microservices-era additions** that grew out of these patterns: transactional outbox and inbox (from Transactional Client and Idempotent Receiver), the saga (from Process Manager), event sourcing (from Message Store), CQRS, and change data capture (CDC) as a modern [Channel Adapter](03-messaging-channels.md#channel-adapter).
- **Streaming:** log-based brokers such as Kafka, Pulsar and Redpanda add replay, retention and partition-ordered consumption. The book did not anticipate this, but it maps cleanly onto Durable Subscriber, Message Store and Competing Consumers.
