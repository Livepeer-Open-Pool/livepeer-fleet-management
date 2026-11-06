# Messaging Endpoints

Endpoints are the code at the edge of the messaging system, the part of an application that talks to channels so the rest of it doesn't have to. The first patterns here deal with the producer side and the boundary (hiding the messaging API, mapping domain objects to messages, controlling transactions), and the rest cover how consumers receive, scale, filter, survive downtime, and tolerate duplicates. Most production incidents in message-driven systems trace back to an endpoint decision, such as acking too early, trusting the broker to deduplicate, or scaling consumers past the ordering guarantee, which makes this the most operationally loaded chapter of the catalog.

**Patterns in this file:**

- [Messaging Gateway](#messaging-gateway)
- [Messaging Mapper](#messaging-mapper)
- [Transactional Client](#transactional-client)
- [Polling Consumer](#polling-consumer)
- [Event-Driven Consumer](#event-driven-consumer)
- [Competing Consumers](#competing-consumers)
- [Message Dispatcher](#message-dispatcher)
- [Selective Consumer](#selective-consumer)
- [Durable Subscriber](#durable-subscriber)
- [Idempotent Receiver](#idempotent-receiver)
- [Service Activator](#service-activator)
- [Delivery Semantics in Practice](#delivery-semantics-in-practice)
- [Consumer Scaling Cheat Sheet](#consumer-scaling-cheat-sheet)

---

## Messaging Gateway

> **Intent:** Hide all messaging-specific code behind a domain-oriented interface so application code calls ordinary methods and never touches channels, sessions, or message headers directly.

### Problem

Messaging APIs are low-level and leaky. To send one business request with JMS, AMQP, or the Kafka client, you set up connections, sessions, and producers, build a message, set headers such as correlation ID, reply-to, and content type, serialize the payload, handle broker exceptions, and for request-reply, create a temporary queue and wait on it with a timeout. If that code ends up in your domain services, every business class depends on a broker library. Unit tests then need a broker or heavy mocks, and switching from RabbitMQ to SQS turns into a rewrite. The difficulty is keeping the benefits of asynchronous messaging without letting its mechanics leak into the rest of the codebase.

### Forces

- Domain code should express intent (`placeOrder(order)`), not transport mechanics (`session.createProducer(dest).send(msg)`).
- Messaging is asynchronous, but many callers want a synchronous-looking API. Faking synchrony hides latency and failure modes.
- Testability: you want to swap in an in-memory fake for the gateway.
- Broker portability is nice, but it is rarely free. Different brokers have different semantics, and a gateway can't fully hide those differences.
- Exceptions: broker failures need to be turned into domain-meaningful errors, or into explicit "accepted but not yet confirmed" results.

### Solution

Define an interface in the application's own vocabulary and implement it with a class that owns all the messaging details. The gateway builds messages (often by delegating to a [Messaging Mapper](#messaging-mapper)), sends them, and for request-reply, correlates and awaits responses. There are two flavors:

- **Synchronous gateway**: blocks until the reply arrives or a timeout expires. It is simple for callers, but it ties up a thread and hides the asynchrony.
- **Asynchronous gateway**: returns a future, promise, or callback handle. It is more honest about latency and lets callers compose.

```
 ┌────────────────────┐   placeOrder(o)   ┌──────────────────────┐   msg    ┌─────────┐
 │  Domain service     │ ───────────────▶ │  OrderGateway (impl) │ ───────▶ │ Channel │
 │  (no broker deps)   │ ◀─────────────── │  - map, headers      │ ◀─────── │ (reply) │
 └────────────────────┘  Future<Receipt>  │  - correlate, timeout│          └─────────┘
                                          └──────────────────────┘
```

Gateways can be chained. A thin domain gateway can sit on top of a generic messaging-template gateway, which keeps the domain-specific part tiny.

### Proper Use Cases

- **Order submission from a web tier**: `OrderService.submit(order)` returns `CompletableFuture<OrderAck>`. The gateway publishes a Command Message to `orders.commands` and waits for the ack on a reply queue, so the web layer never imports a JMS or AMQP type.
- **Wrapping a legacy mainframe reached over MQ**: an `AccountLookup.getBalance(acct)` interface hides MQ request-reply with correlation IDs, EBCDIC conversion, and a 5-second timeout.
- **Publishing domain events from an aggregate**: an `EventPublisher.publish(OrderShipped)` port, in hexagonal style, has a Kafka adapter in production and an in-memory list in tests.
- **Multi-cloud or migration seams**: during a move from RabbitMQ to Amazon SQS, both adapters implement the same gateway interface, and a feature flag picks one.
- **SDK-style client libraries**: an internal "payments client" jar exposes `charge(request)`. Behind it is a request-reply exchange over Kafka with schema-registry serialization, and consumers of the library never learn that.
- **Notification fan-out**: `Notifier.send(userId, template, vars)` hides the fact that it publishes to an SNS topic with message attributes used for downstream filtering.

### When Not to Use / Pitfalls

- **Pretending messaging is RPC.** A synchronous gateway over a queue that sometimes takes 40 seconds is a distributed-systems trap. Callers assume low latency, threads pile up, and timeouts produce orphaned replies. If the interaction is really request-reply with tight latency needs, plain RPC may be the honest choice.
- **Leaky abstractions.** If callers have to understand redelivery, ordering keys, or partitioning to use the gateway correctly, put those concepts into the interface explicitly (for example, `publish(event, partitionKey)`) instead of hiding them badly.
- **Swallowing failures.** A `void send()` that logs and drops broker exceptions turns outages into silent data loss.
- **A gateway per message type, exploding into dozens of classes.** Group by bounded context or use case, not by message.
- **Generic "MessageGateway.send(Object)"**: this gives up the main benefit, which is a domain-typed contract.

### Design Considerations

- **Timeouts and late replies**: decide what happens to a reply that arrives after the timeout. It usually goes to an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) or gets logged and discarded. Make the operation idempotent so callers can retry.
- **Correlation**: the gateway owns [Correlation Identifier](04-message-construction.md#correlation-identifier) generation and matching. For many concurrent requests, use one shared reply queue with a correlation map rather than a temporary queue per request.
- **Transactions**: if the send must be atomic with a database write, the gateway should write to an outbox table instead of the broker (see [Delivery Semantics in Practice](#delivery-semantics-in-practice)).
- **Observability**: the gateway is the natural place to inject trace context (W3C `traceparent` headers), emit send-latency metrics, and tag messages with tenant or user IDs.
- **Backpressure**: when the broker is slow or unavailable, an asynchronous gateway should bound its in-flight requests and fail fast. Buffering without limit just moves the outage into your heap.

### Modern Implementations

- **Spring Integration**: `@MessagingGateway` on an interface generates a proxy. Methods map to channels, return types of `Future`/`Mono` produce async gateways, and `@Gateway(requestTimeout=…, replyTimeout=…)` controls waits.
  ```java
  @MessagingGateway(defaultRequestChannel = "orders.out")
  public interface OrderGateway {
      @Gateway(replyTimeout = 5000)
      CompletableFuture<OrderAck> submit(Order order);
  }
  ```
- **Spring Cloud Stream**: `StreamBridge.send("orders-out-0", order)` is a thin generic gateway that you wrap in your own domain interface.
- **Apache Camel**: `ProducerTemplate` (`requestBody`, `asyncRequestBody`) and `@Produce`-injected interface proxies (bean integration) play the gateway role.
- **Kafka**: `KafkaTemplate`, and `ReplyingKafkaTemplate` for request-reply over topics with correlation headers.
- **.NET**: MassTransit `IRequestClient<T>` and NServiceBus `IMessageSession` are gateways by design.
- **AWS/Azure/GCP SDKs**: SDK clients (`SqsClient`, `ServiceBusSender`, `Publisher`) are generic gateways. Wrap them in domain ports.
- **MuleSoft**: flows exposed as APIs act as gateways for external callers. The Anypoint MQ connector is hidden behind the flow.

### Related Patterns

- [Messaging Mapper](#messaging-mapper): the gateway usually delegates object↔message conversion to a mapper.
- [Request-Reply](04-message-construction.md#request-reply): the interaction a synchronous gateway hides.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): how the gateway matches replies to requests.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): the mirror image. It connects an existing app to messaging without modifying the app, while a gateway is something the app is coded against.
- [Service Activator](#service-activator): the receiver-side counterpart that turns messages back into method calls.
- [Message Endpoint](02-messaging-systems.md#message-endpoint): the general concept the gateway specializes.

---

## Messaging Mapper

> **Intent:** Move data between domain objects and messages in a dedicated mapping layer, so that neither the domain model nor the messaging infrastructure depends on the other.

### Problem

Domain objects are graphs. They have references, lazy collections, behavior, and invariants. Messages are flat, serializable documents with headers. Turning one into the other involves choices about which fields to include, how to represent references (embed, ID-only, or URI), how to version the schema, and which values belong in headers versus the body. If domain classes serialize themselves (`order.toJson()`), the domain picks up transport concerns. If the messaging layer reflects over domain classes, every internal refactor becomes a breaking wire change. You want the domain to evolve freely while the wire contract stays stable.

### Forces

- The wire contract is public and versioned. The domain model is private and should be refactorable.
- Reflective auto-serialization is convenient, but it couples the two models implicitly.
- Object graphs can be cyclic or huge, so mapping has to decide where the message boundary falls.
- Header versus body: routing metadata belongs in headers that routers can read without deserializing the body.
- Performance: mapping costs CPU and allocations on hot paths.

### Solution

Introduce a mapper component that knows both the domain types and the message API, and that neither side knows about. It converts outbound domain objects into messages (choosing a schema, populating headers, serializing the body) and inbound messages into domain objects (validating, upcasting old versions, resolving references). It is the messaging analog of a data mapper or ORM.

```
 Domain model            Mapper                         Message
 ┌──────────┐   toMessage()   ┌─────────────┐    ┌───────────────────────────┐
 │  Order   │ ──────────────▶ │ OrderMapper │──▶ │ headers: type=OrderPlaced  │
 │  Lines[] │ ◀────────────── │  (schema v3)│◀── │   schemaVersion=3, key=id  │
 └──────────┘   fromMessage() └─────────────┘    │ body: {orderId, lines...}  │
                                                 └───────────────────────────┘
```

The mapper often produces an explicit DTO or a generated schema class (Avro/Protobuf) as an intermediate step. That makes the wire contract a first-class artifact instead of an accident of the domain classes' shape.

### Proper Use Cases

- **Publishing domain events with a schema registry**: map `Order` (a rich aggregate) to a generated Avro `OrderPlacedV3` record, put the order ID in the Kafka key and `ce_type` in headers, and let the registry enforce compatibility.
- **Anti-corruption on inbound integration**: a partner sends XML with its own customer IDs. The mapper resolves them to internal IDs and builds domain objects, so partner vocabulary never enters the core.
- **Schema evolution / upcasting**: consumers receive v1, v2, and v3 events. The mapper upcasts older versions to the current domain shape in one place.
- **Reference flattening**: instead of embedding a 2 MB customer profile, the mapper sends `customerId` plus a URI. This is often combined with [Claim Check](06-message-transformation.md#claim-check).
- **CloudEvents envelope mapping**: domain events are mapped to CloudEvents (binary mode), with `type`, `source`, and `subject` as headers and the domain payload as data.
- **Legacy fixed-width or EBCDIC formats**: a COBOL copybook record maps to a Java object for an MQ-integrated mainframe.

### When Not to Use / Pitfalls

- **Mapping for its own sake**: for a tiny internal service whose message *is* its DTO, a separate mapper class adds ceremony with no benefit. A generated schema class can serve as both.
- **Serializing JPA entities directly**: lazy-loading exceptions, accidental cycles, and leaked internal fields. This is the classic reason the pattern exists.
- **Java/.NET native serialization on the wire**: brittle, insecure (deserialization gadgets), and language-locked.
- **Mappers with business logic**: the mapper converts and nothing more. Enrichment that needs lookups belongs in a [Content Enricher](06-message-transformation.md#content-enricher).
- **Two-way drift**: maintaining hand-written to/from methods without round-trip tests. Property-based round-trip tests catch this cheaply.

### Design Considerations

- **Contract-first versus code-first**: contract-first (Avro/Protobuf/JSON Schema, then generated classes, then a mapper to the domain) scales better across teams. Code-first is faster for a single team.
- **Compatibility rules**: be explicit about BACKWARD/FORWARD/FULL compatibility, and enforce it in CI against the registry.
- **Headers**: put routing-relevant fields (type, version, tenant, partition key) in headers so [Content-Based Router](05-message-routing.md#content-based-router)s and [Selective Consumer](#selective-consumer)s don't need to parse bodies.
- **Unknown fields**: tolerant readers ignore unknown fields. Strict readers reject them. Choose deliberately.
- **Relation to [Message Translator](02-messaging-systems.md#message-translator)**: a translator converts message to message *inside* the messaging system. A mapper converts between domain objects and messages *at the edge*.

### Modern Implementations

- **Kafka + Schema Registry** (Confluent/Apicurio): `KafkaAvroSerializer`, `KafkaProtobufSerializer`, and generated classes, with a hand-written or MapStruct mapper to domain types.
- **Spring**: the `MessageConverter` SPI (Spring Messaging, Spring AMQP `Jackson2JsonMessageConverter`, JMS `MappingJackson2MessageConverter`). Spring Cloud Stream picks converters by `contentType`.
- **Apache Camel**: data formats via `.marshal().json()` / `.unmarshal(new JacksonDataFormat(Order.class))`, the `TypeConverter` registry, and `.convertBodyTo(Order.class)`.
- **CloudEvents SDKs**: `CloudEventBuilder` plus protocol bindings for Kafka/AMQP/HTTP map events into protocol-specific headers.
- **.NET**: MassTransit/NServiceBus serializers. `System.Text.Json` source generators for hot paths.
- **MuleSoft**: DataWeave is a mapper/translator language. Use it at the flow edge to map between payloads and domain JSON.

### Related Patterns

- [Messaging Gateway](#messaging-gateway): the usual caller of the mapper on the send side.
- [Message Translator](02-messaging-systems.md#message-translator): message-to-message conversion within the integration layer.
- [Canonical Data Model](06-message-transformation.md#canonical-data-model): the shared wire model the mapper targets.
- [Format Indicator](04-message-construction.md#format-indicator): the version or type header the mapper writes and reads.
- [Envelope Wrapper](06-message-transformation.md#envelope-wrapper): mappers frequently populate envelope headers.

---

## Transactional Client

> **Intent:** Let a client control the transaction boundary around its messaging operations, so that sends, receives, and possibly database work commit or roll back as one unit.

### Problem

By default, a send is visible as soon as it is sent, and a receive is gone as soon as it is acked. Real work is rarely one operation. A consumer receives a message, updates a database, and sends a follow-up. If it crashes between steps, you get lost messages (acked before the DB write), duplicates (DB written, ack lost), or phantom events (event sent, DB rolled back). The client needs a way to say "these operations succeed or fail together." Distributed transactions across a broker and a database are expensive, fragile, and often unavailable in cloud services.

### Forces

- Atomicity across receive → process → send is what correctness needs.
- Two-phase commit (XA) across broker and DB gives atomicity, but costs latency, adds coordinator failure modes and in-doubt transactions, and is unsupported by most cloud-native brokers (SQS, Pub/Sub, Kafka).
- Local broker transactions are cheap but cover only the broker.
- Long-held transactions hold locks and in-flight messages, which hurts throughput and causes redelivery storms on timeout.
- Batching inside a transaction improves throughput but enlarges the blast radius of a rollback.

### Solution

Make the messaging session transactional and give the client explicit `commit()`/`rollback()` control. There are three common scopes:

1. **Broker-local transaction**: group multiple sends, or a receive plus sends, on one session. Commit makes the sends visible and removes the consumed message together. Rollback redelivers the input and discards the outputs.
2. **Distributed (XA) transaction**: enlist the broker session and the database in a JTA transaction coordinated with two-phase commit.
3. **Local DB transaction plus outbox/inbox**: the modern default. Write business state *and* the outbound message into the same database transaction (outbox), and record processed message IDs in the same transaction as the state change (inbox). A relay publishes the outbox afterwards.

```mermaid
sequenceDiagram
    participant Q as Input Queue
    participant C as Transactional Client
    participant DB as Database
    participant O as Output Queue
    C->>Q: receive (in tx)
    C->>DB: update state
    C->>O: send follow-up (in tx)
    alt success
        C->>Q: commit (ack input + publish output)
    else failure
        C->>Q: rollback (input redelivered, output discarded)
    end
```

Note that the DB step in this diagram is only atomic with the broker under XA. Otherwise it needs outbox/inbox.

### Proper Use Cases

- **Receive-transform-forward pipelines on one broker**: an ActiveMQ/Artemis consumer that reads from `in`, writes to `out.a` and `out.b`, and commits once, so no partial fan-out is visible.
- **Kafka read-process-write**: a stream processor consumes from `payments`, produces to `ledger-entries`, and commits consumer offsets inside the same Kafka transaction (`sendOffsetsToTransaction`).
- **Order service persisting and publishing**: insert `orders` row plus `outbox` row in one Postgres transaction. Debezium streams the outbox to Kafka. No XA.
- **Legacy JEE with an XA-capable broker and DB**: an MDB under container-managed transactions updates Oracle and sends to IBM MQ atomically. This is still legitimate where both resources support XA and throughput is modest.
- **Batch publish of a multi-message logical unit**: send all 50 line-item messages of an invoice in one broker transaction so consumers never see half an invoice.
- **Azure Service Bus "send via" transactions**: receive from queue A and send to queue B atomically within one namespace.

### When Not to Use / Pitfalls

- **Assuming broker transactions cover your database.** They don't. A Kafka or JMS local transaction plus a JDBC commit is two transactions, and a crash between them gives duplicates or loss. This is the most common misunderstanding.
- **Request-reply inside a single transaction**: the request isn't sent until commit, so waiting for the reply inside the same transaction deadlocks until timeout.
- **XA in cloud-native stacks**: SQS, Pub/Sub, and Kafka don't participate in XA. Don't try to force it.
- **Long transactions** that call slow external APIs while holding the message lock. Visibility timeouts and lock durations expire and you get duplicate processing anyway.
- **"Best-effort 1PC" chained transaction managers** (Spring's deprecated `ChainedTransactionManager`): they narrow the failure window but don't close it. If you use them, document that idempotency is still required.

### Design Considerations

- **Poison messages**: a message that always fails causes an infinite rollback/redeliver loop. Pair the client with max-delivery counts and a [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel).
- **Idempotency is still mandatory**: transactions shrink duplicate windows but do not remove them at system boundaries. Pair with [Idempotent Receiver](#idempotent-receiver).
- **Batch size**: larger transactional batches mean higher throughput and costlier rollback. Tune with redelivery rate in mind.
- **Isolation for readers**: Kafka consumers must use `isolation.level=read_committed` to hide aborted transactional writes. Otherwise transactions only protect the producer's view.
- **Observability**: track rollback rate, redelivery count distribution, transaction duration, and in-doubt XA transactions.

### Modern Implementations

- **JMS/Jakarta Messaging**: `connection.createSession(true, Session.SESSION_TRANSACTED)` then `session.commit()`/`rollback()`. MDBs with CMT and XA via JTA.
- **Spring**: `@Transactional` with `JmsTransactionManager`, `RabbitTransactionManager`, `KafkaTransactionManager`. Listener containers can be configured with a transaction manager so the receive is enlisted.
- **Apache Camel**: `.transacted()` in a route (backed by a Spring `PlatformTransactionManager`), with `.markRollbackOnly()` for explicit rollback.
- **Kafka**: `transactional.id`, `initTransactions()`, `beginTransaction()`, `sendOffsetsToTransaction()`, `commitTransaction()`. Kafka Streams `processing.guarantee=exactly_once_v2`.
- **RabbitMQ**: AMQP 0-9-1 `tx.select/tx.commit` exist but are slow. Publisher confirms plus manual acks plus idempotency is the recommended approach.
- **Azure Service Bus**: transactions scoped to one namespace, including send-via. Receive-settle and send are atomic.
- **AWS/GCP**: no client transactions in SQS or Pub/Sub. SQS FIFO dedup plus visibility timeout, and Pub/Sub's exactly-once subscription feature, are the substitutes, so outbox/inbox carries the weight.
- **Outbox tooling**: Debezium Outbox Event Router SMT, Spring Modulith event publication registry, MassTransit/NServiceBus transactional outbox, Eventuate Tram.

### Related Patterns

- [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery): persistence is what makes commit meaningful.
- [Idempotent Receiver](#idempotent-receiver): covers the duplicates transactions can't prevent across boundaries.
- [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel): where repeatedly rolled-back messages go.
- [Polling Consumer](#polling-consumer) / [Event-Driven Consumer](#event-driven-consumer): either can be transactional, and the receive is what gets enlisted.
- [Process Manager](05-message-routing.md#process-manager): sagas replace distributed transactions for long-running, multi-service work.

---

## Polling Consumer

> **Intent:** Let the consumer decide when to fetch the next message by explicitly asking the channel for it, so the consumer controls its own pace.

### Problem

A receiver that gets messages pushed to it as fast as the broker can deliver may be overwhelmed. It may also be busy with something else, or only allowed to work during certain windows. Some consumers are batch-oriented by nature: they want to pick up a thousand messages at 02:00, process them, and stop. Others have downstream limits, such as a rate-limited API or a database at capacity, and should only take work when they can finish it. Push delivery makes the broker the pacemaker. The consumer needs to be the pacemaker instead.

### Forces

- Flow control: the consumer knows its own capacity better than the broker does.
- Latency: polling adds up to one polling interval of delay unless you use long polling.
- Cost: empty polls burn CPU, network, and on pay-per-request services, money.
- Simplicity: a polling loop is easy to reason about, test, and run under a scheduler.
- Threads: a blocking `receive()` ties up a thread per consumer.

### Solution

The consumer calls a `receive()` operation on the channel. It may block with a timeout, return immediately when empty, or long-poll, meaning it waits server-side until a message arrives or a timer expires. The consumer processes what it gets, acknowledges, and polls again when ready. Batched receives amortize round-trips.

```
  loop:
    msgs = channel.receive(max=10, wait=20s)   ← consumer decides when
    for m in msgs: process(m); ack(m)
    if overloaded: sleep / pause
```

The key point is that the consumer controls the tempo. Backpressure is natural: if the consumer is slow, it just polls less often, and messages wait safely in the channel.

### Proper Use Cases

- **SQS workers on ECS/Kubernetes**: `ReceiveMessage` with `WaitTimeSeconds=20` and `MaxNumberOfMessages=10`. Long polling eliminates empty-receive cost, and the worker naturally throttles itself to its own throughput.
- **Kafka consumers in general**: the Kafka protocol is pull-based. `poll()` returns a batch, and `max.poll.records` and processing speed set the pace.
- **Calling a rate-limited third-party API**: a worker pulls one message only when its token bucket has a token, so it never exceeds 100 req/min to the vendor.
- **Scheduled batch drains**: a nightly job drains a reconciliation queue between 01:00 and 03:00, then exits. Business hours are left to OLTP load.
- **GPU or ML inference workers**: a worker pulls a new job only when a GPU slot frees up, which avoids queuing work in process memory where a crash would lose it.
- **Edge/IoT devices with intermittent connectivity**: the device polls a cloud queue when it comes online, at its own convenience.

### When Not to Use / Pitfalls

- **Short polling in a tight loop**: hammering `receive()` with zero wait time wastes money (SQS bills per request) and CPU. Always prefer long polling.
- **Low-latency requirements with naive intervals**: polling every 30 s gives average latency of about 15 s. Use long polling or event-driven delivery.
- **Exceeding processing deadlines**: in Kafka, taking longer than `max.poll.interval.ms` between polls gets the consumer kicked from the group and causes a rebalance. In SQS, exceeding the visibility timeout makes the message visible to another worker. Size batches to your processing time.
- **Holding fetched messages in memory while "pausing"**: you have taken ownership but not processed them. Leases still tick.
- **One polling thread per tiny queue across hundreds of queues**: the thread count explodes. Use a multiplexing client or event-driven consumers instead.

### Design Considerations

- **Long versus short polling**: long polling gives near push latency with pull flow control. It is the default for SQS, Pub/Sub pull, and JetStream pull consumers.
- **Batch size versus lease time**: batch × per-message time must fit within the visibility timeout or ack deadline, with margin. Extend leases (`ChangeMessageVisibility`, `modifyAckDeadline`) for slow items.
- **Adaptive polling**: back off exponentially on empty receives and reset on success.
- **Graceful shutdown**: stop polling, finish in-flight work, ack, then close. Release unprocessed messages explicitly (set visibility to 0, nack) instead of letting leases expire.
- **Observability**: track empty-receive ratio, poll-to-ack latency, lease extensions, and queue depth or age of oldest message. The last one is the most useful autoscaling signal.
- **Polling at the framework level**: many "event-driven" APIs are polling consumers inside, such as Lambda's SQS event source mapping, Spring's listener containers, and Kafka listeners. You still have to tune their poll parameters.

### Modern Implementations

- **JMS**: `MessageConsumer.receive(timeout)` / `receiveNoWait()`.
- **Kafka**: `consumer.poll(Duration)`, with `max.poll.records`, `fetch.min.bytes`, `fetch.max.wait.ms`, `max.poll.interval.ms`, and `pause()`/`resume()` per partition for fine-grained backpressure.
- **AWS SQS**: `ReceiveMessage` with `WaitTimeSeconds` (≤ 20) and `MaxNumberOfMessages` (≤ 10). Lambda event source mappings poll on your behalf.
- **GCP Pub/Sub**: pull subscriptions. Unary `Pull` or `StreamingPull`, with flow-control settings (max outstanding messages/bytes) in client libraries.
- **NATS JetStream**: pull consumers (`Fetch`, `Consume` with `MaxAckPending`). Pull is the recommended mode for scalable work queues.
- **RabbitMQ**: `basic.get` exists but is inefficient. Prefer `basic.consume` with prefetch, which is push with flow control.
- **Apache Camel**: `ConsumerTemplate.receive("activemq:queue:x", 5000)`, `.pollEnrich()`, and polling components (`file:`, `ftp:`, `sql:`) with `delay`/`initialDelay` options. `PollingConsumer` API.
- **Spring Integration**: `PollableChannel` (`QueueChannel`) plus `@Poller(fixedDelay=…, maxMessagesPerPoll=…)` on endpoints. `@InboundChannelAdapter` for polling sources.
- **MuleSoft**: Scheduler source and connector "on new or updated" polling sources.

### Related Patterns

- [Event-Driven Consumer](#event-driven-consumer): the push alternative. The two are often layered.
- [Competing Consumers](#competing-consumers): multiple pollers on one channel to scale out.
- [Transactional Client](#transactional-client): poll-receive-process-commit is the classic transactional loop.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): polling adapters pull from files, DBs, or FTP into channels.
- [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel): the usual channel being polled.

---

## Event-Driven Consumer

> **Intent:** Have the messaging system call the application automatically when a message arrives, so the consumer reacts to messages instead of looping to look for them.

### Problem

A polling loop is boilerplate. It costs a thread while it waits and adds latency or waste depending on the interval. Most application code just wants "when an `OrderPlaced` arrives, do this." The receiver should be idle and cheap when there's no traffic and react immediately when there is, without the application writing threading and loop code.

### Forces

- Latency: push delivery minimizes the delay between arrival and processing.
- Resource efficiency: no idle polling threads in application code.
- Flow control: if the broker pushes faster than you process, you need a throttle (prefetch, max in-flight).
- Threading model: callbacks run on threads owned by the client library or framework, and your code must be safe on them.
- Error handling: exceptions thrown in a callback need clear semantics. Do they mean nack, redeliver, or crash?

### Solution

The application registers a handler (listener, callback, subscription function) with the channel. The messaging client, or a framework container, receives messages and invokes the handler for each one. Returning normally acks the message. Throwing nacks it or triggers redelivery, depending on configuration.

```
           register(handler)
  App ─────────────────────────▶ Client/Container
                                     │  message arrives
                                     ▼
                              handler.onMessage(m)  ──▶ return → ack
                                                    └─▶ throw  → nack / redeliver
```

Under the hood, many event-driven consumers are polling loops run by the framework. What matters is the programming model: the application doesn't own the receive loop.

### Proper Use Cases

- **Microservice reacting to domain events**: `@KafkaListener(topics = "orders")` updates a read model as soon as each event arrives.
- **Serverless processing**: an AWS Lambda triggered by SQS, SNS, EventBridge, or DynamoDB Streams. There are no servers to poll from, and scaling to zero is free.
- **Azure Functions with a Service Bus trigger**: `[ServiceBusTrigger("invoices")]` processes each invoice with automatic lock renewal and completion.
- **Low-latency notifications**: a WebSocket fan-out service subscribes to a NATS subject and pushes to browsers within milliseconds.
- **Pub/Sub push subscriptions to Cloud Run**: Google POSTs each message to an HTTPS endpoint, and a 2xx response acks it.
- **JEE message-driven beans**: an MDB `onMessage()` with container-managed concurrency and transactions.

### When Not to Use / Pitfalls

- **No flow control**: a RabbitMQ consumer without `basic.qos` prefetch gets its whole queue pushed into memory, which leads to OOM and huge redelivery on crash. Always set prefetch or max in-flight.
- **Blocking the callback thread**: a slow synchronous HTTP call inside a listener starves the client's dispatch thread and can trigger heartbeat or session timeouts.
- **Async-in-callback ack bugs**: returning from `onMessage` before your async work finishes means the framework acks early. A crash then loses the message.
- **Push endpoints that can't absorb bursts**: Pub/Sub push or SNS→HTTP into an under-provisioned service causes retries and storms. Use pull or a queue in front.
- **Batch-window work**: if you only want to process at night, an always-on listener is the wrong shape. Use a [Polling Consumer](#polling-consumer).

### Design Considerations

- **Prefetch / max in-flight is your backpressure knob**: too low starves throughput on high-latency links, and too high hurts fairness across competing consumers and increases crash redelivery.
- **Ack modes**: auto-ack-on-receive gives at-most-once. Ack-after-handler gives at-least-once. Prefer the latter plus idempotency.
- **Concurrency**: frameworks offer `concurrency` settings (Spring), `MaxConcurrentCalls` (Service Bus), and reserved concurrency (Lambda). Bound them to downstream capacity, not just CPU.
- **Ordering**: concurrency within a partition, session, or group breaks ordering. Parallelize *across* keys, not within.
- **Error policy**: retries with backoff, then dead-letter. Separate transient errors (retry) from permanent ones (DLQ immediately).
- **Observability**: handler duration, error rate, redelivery count, consumer lag, and trace continuation from message headers.

### Modern Implementations

- **JMS**: `MessageConsumer.setMessageListener(listener)`. MDBs in Jakarta EE.
- **Spring**: `@JmsListener`, `@RabbitListener`, `@KafkaListener`, `@SqsListener` (Spring Cloud AWS). Spring Cloud Stream functional beans (`Consumer<Order>`) bound via bindings.
- **Spring Integration**: `SubscribableChannel` (`DirectChannel`, `PublishSubscribeChannel`), and message-driven channel adapters.
- **Apache Camel**: every route `from("kafka:orders")`, `from("jms:queue:x")` is an event-driven consumer by default.
- **RabbitMQ**: `basic.consume` with `basic.qos(prefetch)`.
- **AWS**: Lambda event source mappings (SQS, Kinesis, DynamoDB Streams, MSK), SNS/EventBridge targets.
- **Azure**: `ServiceBusProcessor` with `ProcessMessageAsync`, and Functions triggers (Service Bus, Event Hubs, Event Grid).
- **GCP**: Pub/Sub push subscriptions, Eventarc triggers, and client-library `subscriber.subscribe(callback)` (StreamingPull under the hood).
- **NATS**: core `Subscribe(subject, handler)`, and JetStream push consumers or `Consume()` callbacks.
- **MuleSoft**: connector listener sources (`<jms:listener>`, `<anypoint-mq:subscriber>`).

### Related Patterns

- [Polling Consumer](#polling-consumer): the pull alternative, and often the engine underneath.
- [Service Activator](#service-activator): typically the handler an event-driven consumer invokes.
- [Competing Consumers](#competing-consumers): scale event-driven consumers horizontally.
- [Message Dispatcher](#message-dispatcher): one event-driven receiver handing off to a pool of performers.
- [Transactional Client](#transactional-client): listener containers can enlist the receive in a transaction.

---

## Competing Consumers

> **Intent:** Attach several consumers to one point-to-point channel so that messages are processed concurrently, with each message handled by exactly one of them.

### Problem

One consumer processes messages one at a time, or at best with bounded internal concurrency. When arrival rate exceeds processing rate, the queue grows without bound. You need horizontal scale, but you also need each message handled once, not once per instance. Adding instances must not change the semantics of the channel.

### Forces

- Throughput scales roughly linearly with consumers until a shared resource (DB, downstream API) saturates.
- Ordering: concurrent consumers process in nondeterministic order. Global FIFO and parallelism are fundamentally at odds.
- Load balancing: fast and slow consumers should each get work in proportion to capacity.
- Failure isolation: a crashed consumer's in-flight messages must go back to the others.
- Elasticity: consumers should be added and removed without coordination or message loss.

### Solution

Run N consumers against the same [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel). The channel guarantees each message goes to only one consumer, typically through a lease, lock, or visibility timeout plus explicit ack. Unacked messages from a dead consumer become available again.

```
                         ┌──▶ Consumer A ──┐
 Producers ──▶ [ Queue ] ├──▶ Consumer B ──┼──▶ side effects
                         └──▶ Consumer C ──┘
   each message → exactly one consumer (until lease expires or nack)
```

Log-based brokers implement this differently. Kafka assigns *partitions*, not messages, to members of a consumer group, so parallelism is capped by partition count and ordering holds per partition. Queue-based brokers (RabbitMQ, SQS, Service Bus) distribute individual messages.

### Proper Use Cases

- **Image/video transcoding farm**: 50 workers on an SQS queue, autoscaled on `ApproximateAgeOfOldestMessage`. Each job is independent, so ordering doesn't matter.
- **Email/SMS sending workers**: a RabbitMQ queue with prefetch=10 per worker. Workers scale with campaign volume.
- **Kafka order-processing service**: 24 partitions keyed by `customerId` and 12 pods in one consumer group. Each customer's events stay ordered, and customers are processed in parallel.
- **Webhook delivery**: an outbound webhook queue consumed by a pool, with per-tenant rate limiting inside the worker.
- **Kubernetes autoscaling with KEDA**: scale a deployment from 0 to 100 replicas on queue length or Kafka lag.
- **Document ingestion/OCR pipelines**: Pub/Sub pull subscription shared by many workers, with flow control limiting outstanding messages per worker.

### When Not to Use / Pitfalls

- **Strict global ordering required**: competing consumers break it. Use per-key ordering (partitions, message groups, sessions) or a single consumer.
- **Scaling past partitions**: in a classic Kafka consumer group, consumer number 25 on a 24-partition topic sits idle. (Kafka share groups, KIP-932, relax this for queue-style workloads.)
- **Shared downstream bottleneck**: 100 consumers hammering one Postgres primary makes things slower, not faster. Scale consumers to the bottleneck's capacity.
- **Non-idempotent handlers**: lease expiry and rebalances cause duplicate delivery. With N consumers, the chance that two process the same message at once is real.
- **High prefetch with uneven work**: one consumer hoards 1000 messages while others idle. Lower prefetch for long-running jobs.

### Design Considerations

- **Ordering scope**: choose the unit of order (partition key, `MessageGroupId`, `SessionId`, ordering key). Parallelism equals the number of distinct active keys.
- **Hot keys**: one huge tenant pins one partition or group and becomes the tail latency. Consider key salting when strict per-key order isn't needed.
- **Lease sizing**: visibility timeout / ack deadline must exceed p99 processing time. Extend for long work.
- **Rebalance cost**: Kafka eager rebalances stop the world. Use cooperative-sticky assignment or the KIP-848 consumer protocol, and static membership for rolling restarts.
- **Autoscaling signal**: age of oldest message or consumer lag in time beats raw depth.
- **Poison messages**: one bad message retried by every consumer in turn. Set a max delivery count and a DLQ.

### Modern Implementations

- **Kafka**: consumer groups (`group.id`). Parallelism ≤ partitions. Confluent Parallel Consumer gives per-key concurrency within a partition. Share groups (KIP-932) add queue semantics with per-record acknowledgment.
- **RabbitMQ**: multiple consumers on a queue with round-robin delivery and prefetch for fairness. Quorum queues for durability. *Single Active Consumer* when you need failover rather than competition.
- **AWS SQS**: any number of pollers. FIFO queues serialize per `MessageGroupId`. Lambda scales concurrency automatically, with max concurrency on the event source mapping.
- **Azure Service Bus**: multiple receivers on a queue or subscription. Sessions bind each session to one receiver at a time.
- **GCP Pub/Sub**: multiple subscribers on the *same subscription* compete. Ordering keys serialize per key.
- **NATS**: core queue groups, and JetStream pull consumers shared by many workers.
- **JMS**: multiple `MessageConsumer`s on a queue. Spring `DefaultMessageListenerContainer` `concurrency="5-20"`.
- **Apache Camel**: `concurrentConsumers` / `maxConcurrentConsumers` on JMS/SEDA endpoints.
- **Spring Cloud Stream**: `spring.cloud.stream.bindings.<in>.group=orders-svc` puts instances into one competing group.

### Related Patterns

- [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel): the channel semantics that make competition safe.
- [Message Dispatcher](#message-dispatcher): in-process alternative for distributing work to performers.
- [Idempotent Receiver](#idempotent-receiver): required because leases and rebalances cause duplicates.
- [Resequencer](05-message-routing.md#resequencer): restores order after parallel processing when necessary.
- [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel): stops poison messages circulating among consumers.

---

## Message Dispatcher

> **Intent:** Use a single consumer on a channel that hands each message to one of several performers, so the application controls how work is distributed instead of leaving it to the broker.

### Problem

[Competing Consumers](#competing-consumers) leave distribution to the messaging system, which may not support it well. The broker may not support multiple consumers on a channel at all, or you may want distribution logic it can't express. Examples include routing by message type to specialized handlers, per-key serialization with cross-key parallelism, or priority lanes. You may also want one network connection and one consumer registration, with parallelism inside the process. The broker sees one consumer while the application fans out internally.

### Forces

- Control: the application can implement any distribution policy (type, key affinity, priority, least-loaded).
- Efficiency: one connection and subscription, with cheap in-process handoff to a thread pool.
- Risk: messages handed to performers and not yet processed live in memory. A crash loses them unless ack is deferred until the performer finishes.
- Ordering: the dispatcher can guarantee per-key order (hash key to a fixed performer) while parallelizing across keys, something brokers often can't do within a partition.

### Solution

A single dispatcher receives from the channel (via a polling or event-driven consumer) and delegates each message to a performer, typically a worker thread or handler object. The dispatcher picks the performer by policy, and the performer processes the message and reports completion so the dispatcher can ack.

```
                          ┌──▶ Performer 1 (key hash 0)
 [Channel] ──▶ Dispatcher ├──▶ Performer 2 (key hash 1)
              (1 consumer) └──▶ Performer 3 (key hash 2)
                ack only after performer completes ◀───┘
```

Two variants matter. **Type-based dispatch** sends message type X to handler X; it is essentially an in-process [Content-Based Router](05-message-routing.md#content-based-router) feeding [Service Activator](#service-activator)s. **Load-based dispatch** sends to any free worker; it is in-process competing consumers.

### Proper Use Cases

- **Kafka partition with key-level parallelism**: one consumer reads a partition and dispatches records to 64 worker lanes by hash of key. Each key stays ordered, and a slow key no longer blocks the whole partition (this is the Confluent Parallel Consumer approach).
- **Command handler registry**: a single queue carries 40 command types. The dispatcher looks up the handler by `type` header, as in MediatR/NServiceBus-style handler dispatch.
- **Bounded worker pool in front of a fragile dependency**: one SQS poller feeds an 8-thread pool that matches the downstream DB connection pool, which is tighter than running many pods.
- **Priority lanes**: the dispatcher reads from one channel but routes `priority=high` messages to a dedicated reserved pool so they're never stuck behind bulk work.
- **Legacy JMS application servers**: the JMS `ConnectionConsumer` / `ServerSessionPool` facility, which is the textbook example, where one connection consumer dispatches to pooled sessions.
- **Actor systems**: a mailbox dispatcher assigns messages to actors, giving per-actor serialization with system-wide parallelism.

### When Not to Use / Pitfalls

- **Acking on dispatch rather than completion**: a crash loses everything in the pool's queue. Defer acks, and for Kafka, commit offsets only up to the lowest contiguous completed offset.
- **Unbounded handoff queues**: an executor with an unbounded queue absorbs the whole backlog into memory. Use bounded queues and block or pause the source when full.
- **Reinventing what the broker does well**: if the broker supports competing consumers with prefetch, a homemade dispatcher is often unnecessary complexity.
- **Single point of failure**: one dispatcher process failing stops all work. Run several dispatchers as competing consumers, each with its own pool.

### Design Considerations

- **Offset/ack tracking**: out-of-order completion within a partition means tracking completed offsets and committing the watermark. Duplicates on restart are inevitable, so handlers must be idempotent.
- **Backpressure**: tie the source's pause/resume (Kafka `pause()`, Rabbit prefetch, SQS poll cadence) to pool saturation.
- **Key affinity versus work stealing**: hashing preserves order but risks skew. Work stealing balances load but loses ordering.
- **Observability**: per-performer queue depth, utilization, handoff latency, and in-flight count. The dispatcher is where you'll see skew first.

### Modern Implementations

- **Spring Integration**: `ExecutorChannel` (dispatches to a `TaskExecutor`), `UnicastingDispatcher` with round-robin or failover load balancing, and `PublishSubscribeChannel` with an executor for broadcast dispatch.
- **Apache Camel**: `.threads(poolSize, maxPoolSize)` to hand off to a pool, `.loadBalance().roundRobin()`, and `.recipientList()`/`.choice()` for type-based dispatch.
- **Kafka**: Confluent Parallel Consumer (ordering modes: partition, key, unordered). Hand-rolled consumer + `ExecutorService` with pause/resume.
- **JMS**: `ConnectionConsumer` + `ServerSessionPool` (application-server facility). MDB pools are the container's dispatcher.
- **.NET**: MediatR (in-process type dispatch), NServiceBus/MassTransit handler pipelines, `System.Threading.Channels` for bounded handoff.
- **Akka/Pekko**: dispatchers and routers (round-robin, consistent-hashing pools).

### Related Patterns

- [Competing Consumers](#competing-consumers): broker-level distribution, the alternative or complement.
- [Service Activator](#service-activator): performers typically are service activators.
- [Content-Based Router](05-message-routing.md#content-based-router): type-based dispatch is routing done in-process.
- [Event-Driven Consumer](#event-driven-consumer) / [Polling Consumer](#polling-consumer): how the dispatcher itself receives.
- [Resequencer](05-message-routing.md#resequencer): when performers finish out of order and downstream needs order.

---

## Selective Consumer

> **Intent:** Let a consumer declare criteria so that it receives only the messages on a channel that match, leaving the rest for other consumers.

### Problem

Sometimes several kinds of messages share one channel because creating a channel per variant is impractical. Channels may be administratively expensive, or the variants may be too dynamic (per tenant, per region, per priority). Each consumer only cares about a subset. If every consumer receives everything and discards what it doesn't want, then on a point-to-point channel the discarded messages are *gone* for the consumers who did want them. On a pub-sub channel, bandwidth and CPU are wasted. The consumer needs the filter applied before delivery.

### Forces

- Channel count versus filtering cost: more channels means simpler consumers and more operational overhead.
- Broker capabilities vary widely. JMS selectors, Service Bus SQL filters, SNS filter policies, and Pub/Sub filters exist, while Kafka has no broker-side filtering.
- Filters on point-to-point channels can strand messages that no consumer selects.
- Selector evaluation costs broker CPU and can hurt throughput on high-volume queues.
- Filters belong on headers or properties, not body content, to stay cheap and schema-independent.

### Solution

The consumer registers a selector, a predicate over message headers or properties, when subscribing. The broker evaluates the predicate and delivers only matching messages to that consumer. Producers have to put the selection criteria in headers.

```
                       selector: region = 'EU'
 [Channel: orders] ───────────────────────────▶ EU Consumer
   (mixed EU/US)  ───────────────────────────▶ US Consumer
                       selector: region = 'US'
```

On a pub-sub channel, a selective subscription is a per-subscriber filter. On a point-to-point channel, selectors partition the queue among specialized consumers. That works, but it is easy to get wrong.

### Proper Use Cases

- **SNS fan-out with subscription filter policies**: one `order-events` topic, where the fraud queue subscribes with `{"amount":[{"numeric":[">",1000]}]}` and the EU warehouse queue with `{"region":["EU"]}`.
- **Azure Service Bus topic subscriptions**: SQL filter `priority = 'high' AND tenant = 'acme'`, or cheaper correlation filters on `Subject`/custom properties.
- **GCP Pub/Sub subscription filters**: `attributes.eventType = "PaymentFailed"` so the dunning service never even receives successes. Filtered-out messages are auto-acked and not billed for delivery.
- **JMS request-reply over a shared reply queue**: each requester selects `JMSCorrelationID = 'abc-123'`. This is the classic use, though it is better replaced by per-instance reply queues at scale.
- **NATS/JetStream subject filtering**: consumers filter on hierarchical subjects (`orders.eu.>`) instead of properties. That is selection built into the addressing.
- **Multi-version rollout**: v2 consumers select `schemaVersion = 2` while v1 consumers handle the rest during migration.

### When Not to Use / Pitfalls

- **Stranded messages on queues**: if no consumer's selector matches a message on a point-to-point queue, it sits forever (or until expiry). Always have a catch-all or route unmatched messages to an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel).
- **Selector performance on deep queues**: JMS brokers may scan many messages to find a match, so throughput collapses on large backlogs. Prefer separate destinations.
- **Kafka "selective consumers"**: Kafka has no broker filter. Client-side filtering means every consumer still reads and pays for every record. If the volume differs by orders of magnitude, split topics.
- **Business logic in selectors**: complex SQL expressions become hidden routing logic nobody tests. Keep selectors simple, and put rich routing in a [Content-Based Router](05-message-routing.md#content-based-router).
- **When a [Datatype Channel](03-messaging-channels.md#datatype-channel) would do**: if the subsets are stable and few, separate channels are clearer and cheaper.

### Design Considerations

- **Selective Consumer versus Message Filter versus Content-Based Router**: a selective consumer filters at subscription (receiver-owned). A [Message Filter](05-message-routing.md#message-filter) is an intermediary that drops messages. A router directs messages to different channels (sender or intermediary owned). Choose by who should own the decision.
- **Header discipline**: the producer (or a [Messaging Mapper](#messaging-mapper)) must set filterable attributes consistently. Missing attributes are the top cause of "why didn't I get my messages."
- **Filter immutability**: Pub/Sub filters can't be changed after subscription creation. Service Bus rules can be edited, and SNS policies can be updated. Plan migrations.
- **Exhaustiveness**: for queues, make selectors cover the space (mutually exclusive and collectively exhaustive) or add a default consumer.
- **Observability**: per-subscription delivered versus filtered counts, and age of oldest unmatched message on queues.

### Modern Implementations

- **JMS**: `session.createConsumer(dest, "region = 'EU' AND priority > 5")`, using a SQL-92 subset over properties.
- **Azure Service Bus**: subscription rules with `SqlRuleFilter`, `CorrelationRuleFilter`, and optional `SqlRuleAction` to modify properties.
- **AWS SNS**: subscription filter policies (on message attributes or, with `FilterPolicyScope=MessageBody`, on payload). EventBridge rules are richer content-based selection.
- **GCP Pub/Sub**: subscription `filter` over attributes.
- **RabbitMQ**: no selectors. Selection is done via bindings (topic exchange routing-key patterns, headers exchange), so the choice happens at bind time.
- **Kafka**: client-side only (Kafka Streams `filter()`, Spring Kafka `RecordFilterStrategy`). Split topics for large disparities.
- **NATS**: subject wildcards (`*`, `>`), and JetStream consumer `FilterSubjects`.
- **Apache Camel**: JMS endpoint `?selector=...`. Otherwise `.filter()` (which is a Message Filter, not broker-side).
- **Spring**: `@JmsListener(selector = "...")`. Spring Integration `MessageSelector` on endpoints.

### Related Patterns

- [Message Filter](05-message-routing.md#message-filter): intermediary-side filtering that drops unwanted messages.
- [Content-Based Router](05-message-routing.md#content-based-router): sender- or broker-side routing to distinct channels.
- [Datatype Channel](03-messaging-channels.md#datatype-channel): separate channels instead of selection.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): the classic selector key for shared reply queues.
- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): where selective subscriptions are most natural.

---

## Durable Subscriber

> **Intent:** Have the messaging system retain messages published to a pub-sub channel while a subscriber is offline, and deliver them when it reconnects.

### Problem

In a classic publish-subscribe channel, a subscriber receives only what is published while it is connected. That's fine for stock tickers, and unacceptable for "order placed" events that a billing service must see even if it was down for a 10-minute deploy. You need the broadcast semantics of pub-sub with the no-loss semantics of a queue, without the publisher knowing who is listening or who is offline.

### Forces

- Reliability: subscribers restart, deploy, and crash, and they shouldn't lose events because of it.
- Storage: the broker must keep messages for every offline durable subscriber, and abandoned subscriptions accumulate data forever.
- Identity: the broker must recognize the reconnecting subscriber as the *same* logical subscriber.
- Throughput: retaining per-subscriber state costs more than fire-and-forget broadcast.
- Some subscribers (dashboards, caches) genuinely prefer non-durable subscriptions so they don't receive a stale backlog.

### Solution

The subscriber registers a named, persistent subscription. The broker stores messages for that subscription, independent of connection state, until the subscriber acknowledges them. On reconnect with the same identity, delivery resumes from where it left off. Unsubscribing explicitly deletes the stored state.

```
 Publisher ──▶ [Topic] ──┬──▶ sub "billing"   (durable)  ── offline → messages retained
                         ├──▶ sub "analytics" (durable)  ── online  → delivered
                         └──▶ dashboard       (non-durable) ── offline → missed
```

In log-based systems, durability works differently. The log retains *all* messages for a retention period regardless of subscribers, and each subscriber group stores only a cursor (offset). "Durable" then means the consumer group has committed offsets that outlive its members.

### Proper Use Cases

- **Domain events to multiple bounded contexts**: `OrderPlaced` on a Kafka topic, consumed by billing, shipping, and analytics consumer groups. Each one resumes from its committed offset after deploys.
- **SNS → SQS fan-out**: each subscribing service owns an SQS queue subscribed to the SNS topic. The queue is the durable subscription, buffering while the service is down.
- **Azure Service Bus topics**: each downstream system gets a subscription that retains messages (up to TTL) while the system is offline.
- **Mobile/edge sync**: an MQTT persistent session (`cleanSession=false` / `Clean Start=0` with session expiry) queues QoS 1 messages for a device while it's offline.
- **Audit/compliance subscriber**: a durable subscription feeding an archiver that must never miss an event, even during week-long outages of the archive store.
- **Read-model projections**: a projection rebuilds from offset 0 of a compacted or long-retention topic. Durability plus replay lets you add new subscribers after the fact.

### When Not to Use / Pitfalls

- **Abandoned durable subscriptions**: a decommissioned service's subscription keeps accumulating messages until the broker fills its disk. This is a classic ActiveMQ and Service Bus quota incident. Inventory subscriptions and alert on their growth.
- **Ephemeral consumers made durable**: live dashboards or cache invalidators replaying an hour of stale events on reconnect cause harm. Use non-durable or "latest" positioning.
- **Assuming durability equals infinite**: Kafka retention, Service Bus TTL, Pub/Sub's 7-day default retention, and SQS's 14-day maximum all expire. A subscriber down longer than retention silently loses data.
- **Identity collisions**: two instances using the same JMS `clientID` + subscription name conflict, because classic JMS allows only one active connection per durable subscription. Use JMS 2.0 shared durable subscriptions for scale-out.
- **Unique group IDs per pod in Kafka**: random `group.id`s make every instance a separate durable subscriber, so each processes every message, and orphaned offsets pile up.

### Design Considerations

- **Durable + competing**: you usually want *both*: one durable subscription per logical service, and many instances competing within it. Kafka consumer groups, Service Bus subscriptions with multiple receivers, Pub/Sub subscriptions with multiple subscribers, and JMS 2.0 shared durable consumers all give you this.
- **Starting position for new subscriptions**: earliest versus latest (`auto.offset.reset`). Pub/Sub and Service Bus subscriptions start at creation time. Decide deliberately whether a new service needs history.
- **Retention budgeting**: retention ≥ max tolerated outage + recovery time. Monitor lag-in-time versus retention.
- **Replay**: log-based systems allow seek or reset of offsets. Pub/Sub supports seek to timestamp or snapshot. Queue-based subscriptions generally can't replay acked messages.
- **Observability**: per-subscription backlog, oldest unacked age, and subscriptions with no active consumers.

### Modern Implementations

- **JMS**: `session.createDurableSubscriber(topic, name)` (JMS 1.1, with a unique `clientID`). JMS 2.0 `createSharedDurableConsumer` for scaled-out durable subscriptions.
- **Kafka**: a consumer group with committed offsets *is* a durable subscription. Log retention and compaction govern how long it can be offline.
- **RabbitMQ**: a durable queue bound to an exchange per subscriber. RabbitMQ Streams with named consumer offsets for log-style durability.
- **AWS**: SNS topic → SQS queue per subscriber, or EventBridge rule → SQS. SNS alone has no durable buffer for offline HTTP endpoints, only a retry policy.
- **Azure Service Bus**: topic subscriptions are durable by default, with `AutoDeleteOnIdle` to clean up abandoned ones.
- **GCP Pub/Sub**: every subscription is durable. Unacked messages are retained for 7 days by default, and topic-level retention (up to 31 days) plus seek allows replay into new or existing subscriptions.
- **NATS JetStream**: durable consumers (`Durable` name) on a stream. Core NATS subscriptions are non-durable.
- **Apache Camel**: `jms:topic:orders?clientId=billing&durableSubscriptionName=billing`.
- **Spring Cloud Stream**: setting a `group` on a binding makes the subscription durable (anonymous groups are non-durable).

### Related Patterns

- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): what durable subscriptions are made on.
- [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery): persistence of the stored messages.
- [Competing Consumers](#competing-consumers): scaling within a durable subscription.
- [Message Expiration](04-message-construction.md#message-expiration): bounds how long retained messages matter.
- [Event Message](04-message-construction.md#event-message): the typical payload durable subscribers must not miss.

---

## Idempotent Receiver

> **Intent:** Make a receiver safe to receive the same message more than once, so that processing a duplicate has no additional effect.

### Problem

Every reliable messaging system delivers duplicates. A consumer processes a message and crashes before acking, so it's redelivered. A producer times out waiting for a confirm and resends a message the broker had actually stored. A visibility timeout expires while processing is slow. A Kafka rebalance hands a partition to another consumer before offsets were committed. Upstream systems replay. Guaranteed delivery and no duplicates can't both be achieved by the transport alone, because the acknowledgment that would prevent the duplicate can itself be lost. So correctness has to come from the receiver: applying a message twice must leave the system in the same state as applying it once.

### Forces

- At-least-once delivery is the only practical reliable mode, so duplicates are a matter of when, not if.
- Some operations are naturally idempotent (set status = SHIPPED). Others aren't (balance += 100, send email).
- Dedup state costs storage and a lookup per message, and it has to be consistent with the business state change.
- Dedup windows are finite. A duplicate arriving after the window passes through.
- Identity: you need a stable key that's identical across duplicates and different across distinct messages, which is harder than it sounds when producers retry by *rebuilding* messages.

### Solution

There are two complementary strategies.

**1. Idempotent by design.** Shape the operation so repeats are harmless:
- Absolute state instead of deltas: `SET qty = 7` rather than `qty = qty + 2`.
- Upserts keyed by a business ID: `INSERT … ON CONFLICT (order_id) DO NOTHING/UPDATE`.
- Conditional writes with versions: `UPDATE … WHERE version = 4` (optimistic concurrency). A replay finds version 5 and becomes a no-op.
- State-machine guards: ignore `ShipOrder` when the order is already `SHIPPED`.
- Pass idempotency keys downstream: Stripe-style `Idempotency-Key` headers on outbound API calls, so the *external* side deduplicates too.

**2. Explicit deduplication.** Record which message keys have been processed and skip repeats:

```mermaid
flowchart LR
    M[Message key K] --> C{K in dedup store?}
    C -- yes --> A[Ack and skip]
    C -- no --> T[Begin DB tx]
    T --> P[Apply business change]
    P --> R[Insert K into processed_messages]
    R --> X[Commit tx]
    X --> K2[Ack message]
```

The crucial detail is that the dedup record and the business change must commit **atomically**, in the same database transaction. If they're separate, a crash between them gives either a lost update or a duplicate effect. This "inbox table" approach turns at-least-once delivery into effectively-once processing.

**Dedup stores** come in several kinds:
- *Same relational DB as the business data*: a `processed_messages(consumer, message_id, processed_at)` table with a unique constraint. This is the strongest option, because it shares the transaction.
- *Redis/Memcached with TTL* (`SET key NX EX 86400`): fast, but not transactional with your DB. Use it as a first-line filter or where effects are themselves idempotent.
- *DynamoDB conditional put* (`attribute_not_exists(pk)`) with TTL: the standard serverless choice. AWS Lambda Powertools' idempotency utility implements this, including an "in progress" state to handle concurrent duplicates.
- *Broker-side dedup*: SQS FIFO (5-minute window), Service Bus duplicate detection (configurable window), JetStream `Nats-Msg-Id` (duplicate window), Kafka idempotent producer (per producer session and partition). These suppress *producer* retries within a window. They do not remove the consumer's need for idempotency.

**Natural versus synthetic keys:**
- *Natural keys* come from the business: `orderId + eventType`, `paymentId`, `(accountId, statementMonth)`. They survive producer rebuilds and replays from upstream systems and catch *semantic* duplicates (the same order submitted twice with different message IDs). Prefer them when they exist.
- *Synthetic keys* are message IDs (UUIDs) assigned by the producer. They are simple and universal, but a producer that crashes and *regenerates* a message mints a new UUID, which defeats dedup. Generate the ID once, persist it with the outbox row, and reuse it on every retry. A UUIDv7 or ULID gives time-ordering, which helps index locality and window pruning.
- *Content hashes* (hash of canonical payload) work when there's no ID, but two legitimately distinct identical messages ("add 1 item" twice on purpose) collide.

**Dedup windows** are another lever. Keeping keys forever is safest but grows unbounded. Most systems keep keys for a window longer than the maximum plausible redelivery delay: max retry backoff + DLQ redrive time + outage tolerance. Days are typical, and minutes are rarely enough. Prune with TTL or time-partitioned tables. Combine with sequence numbers for ordered streams: store the high-water mark per key (`last_seq` per aggregate) and drop anything ≤ it. That is a constant-size dedup state that never expires.

### Proper Use Cases

- **Payment capture consumer**: key = `paymentId`. The inbox row and ledger entry are inserted in the same Postgres transaction, and the outbound call to the PSP carries `Idempotency-Key: paymentId`.
- **Lambda processing SQS standard queue**: Powertools `@idempotent` with DynamoDB, keyed on a JMESPath to `body.orderId`, with a 24 h TTL.
- **Kafka projection into a read model**: upsert keyed by entity ID with `WHERE event_version > current_version`. Replaying the entire topic is harmless.
- **Email/notification sender**: key = `(userId, notificationType, triggeringEventId)` in Redis with a 7-day TTL, so customers never get the same "your order shipped" twice despite rebalances.
- **Inventory reservation**: `ReserveStock(orderId, sku)` is stored as a reservation row unique on `(orderId, sku)`. Duplicates hit the unique constraint and are acked as success.
- **Bank/ERP file ingestion**: each record's natural key (`transactionRef`) is checked, so re-delivered files or overlapping batches don't double-post.

### When Not to Use / Pitfalls

- **Dedup store outside the business transaction**: check Redis, process, write Redis. A crash after processing but before the write yields a duplicate effect. Two concurrent duplicates both pass the check (TOCTOU). Use atomic insert-first (`SET NX`, unique constraint) and, ideally, the same transaction.
- **Marking processed before processing succeeds**: a failure then permanently skips the message. Use an "in progress" state with an expiry, or the same transaction.
- **Relying on broker dedup alone**: SQS FIFO dedup protects against duplicate *sends* within 5 minutes. It doesn't protect against your consumer crashing after a side effect.
- **Treating idempotency as "ignore all errors on duplicate"**: a duplicate should return the *original* result where a reply is expected (cache the response with the key), not a generic success that hides divergence.
- **Non-idempotent external side effects**: an email sent then a crash before commit gets sent again. Either the external API accepts an idempotency key, or you accept the duplicate, or you put the side effect behind its own outbox.

### Design Considerations

- **Scope keys per consumer**: the same event processed by billing and shipping needs separate dedup records (`consumer_name, message_id`).
- **Ordering interplay**: dedup doesn't fix reordering. Use version or sequence checks if stale updates matter.
- **Hot-path cost**: one indexed insert per message is usually fine. At very high volume, use per-partition sequence watermarks instead of per-message keys.
- **Observability**: count duplicates detected per consumer. A spike signals rebalancing storms, lease misconfiguration, or a producer retry bug.
- **Testing**: deliver every message twice in integration tests (or randomly in staging). It is the cheapest way to prove the property.

### Modern Implementations

- **Apache Camel**: `.idempotentConsumer(header("orderId"), repo)` with `MemoryIdempotentRepository`, `JdbcMessageIdRepository`, `RedisIdempotentRepository`, `KafkaIdempotentRepository`, and options like `eager(false)` and `skipDuplicate`.
- **Spring Integration**: `@IdempotentReceiver` / `IdempotentReceiverInterceptor` with `MetadataStoreSelector` over a `ConcurrentMetadataStore` (JDBC, Redis, Mongo).
- **AWS**: Lambda Powertools Idempotency (Python/TypeScript/Java/.NET) on DynamoDB. SQS FIFO `MessageDeduplicationId` / content-based deduplication (5-min window).
- **Azure Service Bus**: `RequiresDuplicateDetection` with `DuplicateDetectionHistoryTimeWindow` on `MessageId`.
- **NATS JetStream**: `Nats-Msg-Id` header plus stream `Duplicates` window. Double-ack (`AckSync`) on the consumer side.
- **Kafka**: idempotent producer (`enable.idempotence=true`, default since 3.0) for producer retries. Consumer-side dedup remains your job.
- **MuleSoft**: Idempotent Message Validator backed by an Object Store.
- **Frameworks**: NServiceBus/MassTransit outbox (inbox-style dedup), Eventuate Tram, Spring Modulith event registry.

### Related Patterns

- [Transactional Client](#transactional-client): the dedup record should share the business transaction.
- [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery): the source of the duplicates this pattern absorbs.
- [Competing Consumers](#competing-consumers): rebalances and lease expiries multiply duplicates.
- [Message Store](08-system-management.md#message-store): a store of processed IDs is a specialized message store.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): often doubles as or derives the idempotency key.

---

## Service Activator

> **Intent:** Connect a service that knows nothing about messaging to a channel, so that arriving messages invoke the service and its results can be sent back as messages.

### Problem

Most business logic is written as ordinary synchronous services: `InvoiceService.generate(orderId)`. You want that logic reachable through messaging, but you don't want the service to depend on a broker API. You also want the same service callable via HTTP, tests, or batch jobs. Something has to receive the message, extract parameters, call the method, take the return value (or exception), and translate it into a reply, an error message, or an ack/nack.

### Forces

- Reuse: the same service should serve both synchronous and messaging clients.
- Separation: transport concerns (acks, retries, headers) stay out of business code.
- Error mapping: exceptions must become a retry, a DLQ, or an error reply, and the choice is a policy, not business logic.
- Reply handling: request-reply needs return-address and correlation handling around the invocation.
- Transactions: the invocation often must be inside the receive transaction.

### Solution

A service activator is a receiver-side adapter. It consumes messages (usually as an [Event-Driven Consumer](#event-driven-consumer)), maps them into method arguments (often via a [Messaging Mapper](#messaging-mapper)), invokes the service, and if a reply is expected, maps the result into a reply message sent to the [Return Address](04-message-construction.md#return-address) with the [Correlation Identifier](04-message-construction.md#correlation-identifier) copied over.

```
 [Request Channel] ──▶ Service Activator ──▶ InvoiceService.generate(orderId)
                         │   map msg→args            │ return Invoice
                         │   ◀────────────────────────┘
                         └──▶ map result→reply ──▶ [Reply-To channel] (corr-id preserved)
          exception ──▶ retry / DLQ / error reply (policy)
```

It is the inverse of a [Messaging Gateway](#messaging-gateway). A gateway turns method calls into messages, and an activator turns messages into method calls. Together they let two plain services communicate over messaging without either knowing.

### Proper Use Cases

- **Exposing a domain service to async clients**: `@ServiceActivator(inputChannel="invoice.requests")` calls `InvoiceService.generate()`, and the same service is also behind a REST controller.
- **Serverless functions**: a Lambda handler or Azure Function is effectively a service activator. The platform receives, invokes your function, and acks on success. Keep the handler thin and delegate to a plain service class.
- **Kafka command processing**: a listener maps `CreateShipment` to `shippingService.create(cmd)` and publishes `ShipmentCreated` as the result.
- **Legacy system enablement**: an activator wraps a stored procedure or EJB so it can be triggered from a queue without modifying it.
- **Request-reply over RabbitMQ**: an RPC-style worker computes a price quote and replies to `reply_to` with `correlation_id`.
- **Workflow task workers**: an activity worker (Step Functions activity, Camunda external task, Temporal activity) pulls a task and calls a domain service. These are the same pattern in workflow engines.

### When Not to Use / Pitfalls

- **Fat handlers**: business logic written directly in `onMessage`/the Lambda handler. It can't be reused or unit-tested without the messaging scaffolding, which is exactly what the pattern exists to avoid.
- **Long-running synchronous services**: a 15-minute report generation inside an activator blows visibility timeouts and locks. Ack early into a job table, or use a workflow engine.
- **Blind exception mapping**: retrying a validation error 10 times wastes capacity. Classify exceptions (transient → retry, permanent → DLQ or error reply).
- **Replies nobody reads**: activators that always publish a reply, even for fire-and-forget commands, add noise and cost.
- **Non-idempotent services behind at-least-once delivery**: the activator will invoke them twice. Wrap with [Idempotent Receiver](#idempotent-receiver).

### Design Considerations

- **Argument binding**: payload-to-parameter conversion, header injection (`@Header("tenantId")`), and validation at the boundary.
- **Reply semantics**: a void return means no reply. An `Optional` or empty result means no reply. Errors may produce an error reply with the same correlation ID.
- **Transactions**: run the invocation inside the receive transaction if possible (see [Transactional Client](#transactional-client)). Otherwise use an outbox for result messages.
- **Concurrency**: the activator inherits the consumer's concurrency. Ensure the service is thread-safe and the downstream can cope.
- **Observability**: span per invocation linked to the message's trace context, duration histograms, and outcome counters (success/retry/DLQ).

### Modern Implementations

- **Spring Integration**: `@ServiceActivator(inputChannel = "in", outputChannel = "out")`. The output is used only when no `replyChannel` header is present.
  ```java
  @ServiceActivator(inputChannel = "invoice.requests")
  public Invoice handle(@Payload InvoiceRequest req, @Header("tenantId") String tenant) {
      return invoiceService.generate(tenant, req.orderId());
  }
  ```
- **Spring Cloud Stream**: `Function<In, Out>` beans. Input and output bindings make any function a service activator.
- **Apache Camel**: `.bean(InvoiceService.class, "generate")` or `.to("bean:invoiceService?method=generate")`. With `InOut` exchange pattern, the return becomes the reply.
- **JMS/Jakarta EE**: message-driven beans delegating to session beans. Spring `@JmsListener` methods returning a value auto-reply to `JMSReplyTo`.
- **AWS Lambda / Azure Functions / Cloud Run functions**: the platform is the activator, and your handler is the service binding.
- **.NET**: MassTransit `IConsumer<T>` (with `context.RespondAsync`), NServiceBus `IHandleMessages<T>`.
- **MuleSoft**: a flow with a listener source invoking a Java/Flow-ref component and returning a response.
- **Dapr**: pub/sub subscriptions route messages to plain HTTP/gRPC endpoints of the app.

### Related Patterns

- [Messaging Gateway](#messaging-gateway): the sender-side inverse.
- [Event-Driven Consumer](#event-driven-consumer): how the activator usually receives.
- [Request-Reply](04-message-construction.md#request-reply) / [Return Address](04-message-construction.md#return-address): the reply contract an activator honors.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): adapts whole applications, whereas an activator adapts a single service interface.
- [Message Dispatcher](#message-dispatcher): dispatchers often hand messages to activators.

---

## Delivery Semantics in Practice

The endpoint patterns above are what turn a broker's delivery guarantee into a correctness guarantee for your system. The vocabulary is often misused, so it's worth being precise.

### The three guarantees

| Guarantee | Mechanism | Failure behavior | Typical use |
|---|---|---|---|
| **At-most-once** | Ack (or commit offset) *before* processing. Fire-and-forget sends with no retry. | A crash after ack but before processing loses the message. Never duplicates. | Metrics, telemetry samples, cache invalidations where loss is cheap and duplicates are not. |
| **At-least-once** | Process *then* ack. Producer retries until confirmed. | A crash after processing but before ack redelivers. Never loses (within retention). | The default for almost everything that matters. |
| **Effectively-once** | At-least-once delivery + idempotent or transactional processing. | Duplicates are delivered but have no additional effect. | Payments, inventory, ledgers, anything with business consequences. |

### Why "exactly-once delivery" is a myth across boundaries

Delivery is a message crossing a network to a process that then does something. Whatever the receiver does, it has to tell the sender "done," and that acknowledgment can be lost. The sender then can't tell "processed, ack lost" apart from "never processed" (this is the Two Generals problem). Its only choices are to resend (risking a duplicate) or not resend (risking loss). No protocol removes that ambiguity between two independent failure domains. What you *can* achieve is **exactly-once effect**: the receiver arranges that applying a message twice is the same as applying it once, either because the operation is idempotent or because the dedup record and the state change commit atomically. When a vendor says "exactly-once," always ask: *exactly-once between which two points, and what happens at the edges?*

### Outbox and inbox: the modern Transactional Client + Idempotent Receiver

Most cloud-native brokers don't do XA, and you shouldn't want them to. The pragmatic replacement is to make the **database** the transactional anchor on both sides:

```mermaid
flowchart LR
    subgraph Producer service
      A[Business tx] -->|same commit| B[(orders + outbox)]
      B --> R[Relay: CDC or poller]
    end
    R -->|at-least-once| K[[Broker]]
    subgraph Consumer service
      K --> H[Handler]
      H -->|same commit| D[(state + inbox/processed_ids)]
    end
```

- **Transactional outbox (producer side)**: write the state change and an outbox row in one local transaction. A relay publishes outbox rows to the broker, either by tailing the WAL/binlog via CDC (Debezium's Outbox Event Router) or by polling the table. The relay is at-least-once, so it can republish after a crash, which is fine because each row carries a stable message ID generated *once*. This removes the dual-write problem: there is never committed state without an eventual event, and never an event for rolled-back state.
- **Transactional inbox (consumer side)**: in one local transaction, insert `(consumer, message_id)` into an inbox/processed table (unique constraint) and apply the state change. A duplicate violates the constraint, so you roll back and ack. Some implementations persist the raw message into the inbox first and process it asynchronously, which also decouples acking from processing.
- **Together**: at-least-once on the wire, exactly-once *effects* in each database. Ordering is per-aggregate if the outbox relay preserves insertion order per key and the broker partitions by aggregate ID.
- **Costs**: an extra table and relay per service, relay lag (CDC typically sub-second), outbox cleanup, and the requirement that the outbox lives in the *same* database as the business data.

Frameworks that package this include NServiceBus and MassTransit (built-in outbox/inbox), Spring Modulith (event publication registry), Eventuate Tram, Wolverine (.NET), and Debezium for CDC relay. Temporal/Restate-style durable execution solves a similar problem differently, by journaling side effects.

### Kafka exactly-once semantics (EOS): what it does and doesn't cover

Kafka's EOS has two parts:

1. **Idempotent producer** (`enable.idempotence=true`, on by default since Kafka 3.0): each producer gets a producer ID, and each batch carries a per-partition sequence number. The broker discards duplicate batches caused by producer retries. Scope: one producer session, per partition. A restarted producer without a `transactional.id` gets a new ID, so its resends are not deduplicated.
2. **Transactions** (`transactional.id`): a producer atomically writes to multiple partitions *and* commits consumer offsets (`sendOffsetsToTransaction`). Readers with `isolation.level=read_committed` see all or none. The `transactional.id` gives epoch-based **zombie fencing**: a stale instance of the same producer is blocked after a newer one initializes. Kafka Streams wraps this as `processing.guarantee=exactly_once_v2`.

**Scope limits that bite people:**

- EOS covers **Kafka → process → Kafka** within one cluster. The moment you write to Postgres, call an HTTP API, or send an email, you're outside the transaction. Those side effects need idempotency, or you store offsets in the sink's own transaction (for example, offsets in the same Postgres tx as the data, and seek on startup).
- Consumers that read with the default `read_uncommitted` will see aborted records.
- Cross-cluster replication (MirrorMaker 2, Cluster Linking) is not part of the source transaction. Treat the replica side as at-least-once.
- Kafka Connect supports EOS for source connectors (KIP-618) and many sink connectors achieve it through idempotent upserts. It is per-connector, so check rather than assume.
- Transactions add latency (commit markers, coordinator round-trips) and have timeouts. Very long transactions block `read_committed` consumers at the last stable offset.
- Kafka EOS does not dedupe *semantic* duplicates, such as a user clicking "Pay" twice. That's the job of natural idempotency keys.

**Rule of thumb:** design for at-least-once everywhere, make every handler idempotent, use the outbox for every state-plus-event write, and treat broker-level "exactly-once" features as optimizations that reduce duplicate *volume*, not as a correctness substitute.

---

## Consumer Scaling Cheat Sheet

How the three consumer-shaping patterns map onto today's major platforms. "Unit of parallelism" is the thing you scale by; "ordering scope" is the largest scope within which order is preserved under concurrency.

| Platform | Competing Consumers | Durable Subscriber | Selective Consumer | Unit of parallelism / ordering scope | Backpressure knob |
|---|---|---|---|---|---|
| **Apache Kafka** | Members of one consumer group (`group.id`) split partitions. Share groups (KIP-932) add per-record queue semantics. | The consumer group itself. Committed offsets persist and the log retains data regardless of consumers. | None broker-side. Filter client-side or split topics. | Partition. Max active consumers per group = partition count (classic groups). Order is per partition, so key by entity. | `max.poll.records`, `pause()`/`resume()`, `max.poll.interval.ms`. |
| **RabbitMQ** | Multiple consumers on one queue, round-robin. Single Active Consumer for failover-only. | A durable queue per subscriber bound to an exchange (or a named consumer on a Stream). | Binding-time selection: topic exchange patterns, headers exchange. No per-consumer selectors. | Queue. Order holds per queue with one consumer. With many consumers order is lost; use consistent-hash exchange to shard by key. | `basic.qos` prefetch per consumer/channel. Quorum queue `delivery-limit` for poison messages. |
| **AWS SQS (Standard)** | Any number of pollers or Lambda concurrency. Visibility timeout is the lease. | Fan-out via SNS → one SQS queue per subscriber (or EventBridge → SQS). | SNS subscription filter policies (attributes or body). EventBridge rule patterns. | Message. Best-effort order only, with occasional duplicates. | Poll cadence, `MaxNumberOfMessages`, Lambda ESM max concurrency, visibility timeout. |
| **AWS SQS (FIFO)** | Pollers compete, but only one in-flight batch per `MessageGroupId` at a time. | SNS FIFO → SQS FIFO per subscriber. | SNS FIFO filter policies. | Message group. Parallelism = number of active groups. Strict order per group, with 5-minute dedup on `MessageDeduplicationId`. | Same as Standard. Hot groups serialize, so spread keys. |
| **Azure Service Bus** | Multiple receivers on a queue or on one subscription (PeekLock lease). | Topic subscriptions (durable, with TTL, `AutoDeleteOnIdle` cleanup). | Subscription rules: SQL filters, correlation filters, rule actions. | Session (`SessionId`). One receiver holds a session lock, so order is per session; scale by sessions. Without sessions, per-message. | `PrefetchCount`, `MaxConcurrentCalls` / `MaxConcurrentSessions`, lock renewal. |
| **GCP Pub/Sub** | Multiple subscribers attached to the *same* subscription share its messages. | Each subscription is durable (unacked retention, default 7 days; seek/snapshots for replay). | Subscription `filter` on attributes (immutable after creation). | Ordering key (with `enable_message_ordering` on the subscription). Order is per key; otherwise unordered. | Client flow control (max outstanding messages/bytes), ack deadline extension. |
| **NATS JetStream** (bonus) | Many workers pulling from one durable pull consumer. Core NATS queue groups. | Durable consumer (named) on a stream. | Subject filters (`orders.eu.>`), `FilterSubjects`. | Consumer. Order per stream subject when `MaxAckPending=1`; otherwise parallel. | `MaxAckPending`, fetch batch size, `AckWait`. |
| **JMS 2.0 / ActiveMQ Artemis** (bonus) | Multiple consumers on a queue. Shared (durable) subscriptions for topics. | `createDurableSubscriber` / `createSharedDurableConsumer`. | SQL-92 message selectors. | Queue. Message groups (`JMSXGroupID`) pin a group to one consumer for per-group order. | Consumer window size / prefetch, listener container concurrency. |

**Reading the table:**

- **"I want N instances of one service to share work and survive restarts"**: Durable Subscriber *plus* Competing Consumers. Use a Kafka consumer group, a Service Bus subscription with multiple receivers, a Pub/Sub subscription with multiple subscribers, SNS→SQS with many pollers, or a JMS shared durable consumer.
- **"I need per-entity ordering and parallelism"**: pick the platform's keyed unit: Kafka partition key, SQS FIFO `MessageGroupId`, Service Bus `SessionId`, Pub/Sub ordering key, or JMS `JMSXGroupID`. Parallelism is bounded by distinct active keys, so watch for hot keys.
- **"Only some consumers want some messages"**: use broker-side filters where they exist (SNS, Service Bus, Pub/Sub, JMS, NATS subjects). On Kafka and RabbitMQ, decide at topology time with separate topics or bindings rather than at consume time.
- **Duplicates happen on every row of this table.** Every platform redelivers on lease expiry, rebalance, or crash, so pair all of them with an [Idempotent Receiver](#idempotent-receiver).

---

[← Back to Overview](00-overview.md)
