# Message Transformation

Messaging decouples systems in time and location, but it does nothing to make them agree on what a message *means* or how it is shaped. The transformation patterns are the toolkit for closing that gap: adding the infrastructure wrapping a channel demands, filling in data the sender didn't have, removing data the receiver shouldn't see, keeping bulky payloads out of the pipe, and collapsing many formats into one. All of them specialize the root pattern, [Message Translator](02-messaging-systems.md#message-translator), which is covered in `02-messaging-systems.md`.

The book divides translation into four stacked levels, and it helps to name which one a given transformer works on:

| Level | Concern | Typical examples |
|---|---|---|
| **Transport** | Moving bytes between systems | MQ vs. HTTP vs. Kafka protocol; bridging channels |
| **Data representation** | Encoding and syntax | XML vs. JSON vs. Avro; EBCDIC vs. UTF-8; compression, encryption |
| **Data types** | Field-level domains and semantics | ZIP code as string vs. int; cents vs. decimal dollars; date formats; code tables |
| **Data structures** | Entities, associations, cardinality | One `Customer` with many addresses vs. flattened `ship_to_*` columns |

Good transformation design keeps these layers separable: a channel adapter handles transport, a serializer handles representation, and the domain translator handles types and structures. When one component does all four, it can't be reused and it's hard to test.

**Patterns in this file:**

- [Envelope Wrapper](#envelope-wrapper)
- [Content Enricher](#content-enricher)
- [Content Filter](#content-filter)
- [Claim Check](#claim-check)
- [Normalizer](#normalizer)
- [Canonical Data Model](#canonical-data-model)

Plus two cross-cutting essays: [Schema Evolution and Translation Today](#schema-evolution-and-translation-today) and [Canonical Data Model: The Enterprise Debate](#canonical-data-model-the-enterprise-debate).

---

## Envelope Wrapper

> **Intent:** Let an application message travel through infrastructure that requires its own headers, encoding, or security by wrapping it in a compliant envelope on the way in and unwrapping it on the way out.

### Problem

Messaging infrastructure often makes demands on the message itself. It may need routing headers, a specific encoding, a signature, encryption, or a mandatory metadata schema. The sending and receiving applications shouldn't have to know about those demands. If every application formats its messages to satisfy each hop's rules, infrastructure concerns leak into business code, and a change in the transport ripples into every producer. The tension is between what the channel needs and what the domain message should contain.

### Forces

- Infrastructure needs metadata (routing keys, tenant IDs, trace context, schema IDs, signatures) that has no place in the business payload.
- Some hops require a different representation, such as encrypted or base64-encoded bytes, a SOAP body, or a CloudEvents structure.
- Receivers want the original message back exactly as it was, not a mutated hybrid.
- Wrapping can nest as a message crosses several infrastructure layers, much like the network stack.
- Every layer of wrapping costs bytes, CPU, and debugging clarity.

### Solution

A wrapper takes the application message, places it inside an envelope, and fills in the envelope's headers. The message then travels through the infrastructure, which reads only the envelope. Before the message reaches the receiving application, an unwrapper removes the envelope and hands over the original payload. Wrappers can nest: each layer of infrastructure adds its envelope and peels it off again on the far side, as a postal letter goes into a mailbag and then a shipping container.

```mermaid
flowchart LR
  A[Sender] -->|raw msg| W[Wrapper]
  W -->|envelope + payload| I[(Infrastructure / channel)]
  I --> U[Unwrapper]
  U -->|raw msg| B[Receiver]
```

The envelope may carry the payload untouched, as opaque bytes, or transformed, for example encrypted or compressed. Either way, the payload is restored exactly on the far side.

### Proper Use Cases

- **CloudEvents for event routing:** wrap domain events in a CloudEvents envelope (`id`, `source`, `type`, `subject`, `time`, `datacontenttype`) so routers and brokers can filter on standard attributes without parsing the domain body.
- **Encryption across an untrusted hop:** wrap a payment instruction in a JWE or PGP envelope before it crosses a third-party message broker; only the endpoint holding the key can unwrap it.
- **CDC and transactional outbox:** Debezium emits change records inside an envelope (`before`, `after`, `source`, `op`, `ts_ms`). Consumers that just want the new row state unwrap it with an SMT.
- **Legacy MQ interop:** a modern service publishing to IBM MQ must supply an MQMD descriptor and possibly an MQRFH2 header for JMS properties; a gateway wraps outbound messages and unwraps inbound ones.
- **B2B transport:** AS2 or AS4 wrap EDI documents in S/MIME, signatures, and receipt requests (MDNs). The X12 interchange itself is an envelope too, with ISA/GS/ST segments around the transaction set.
- **Multi-tenant SaaS bus:** wrap each message with a tenant ID, data-residency region, and trace context so shared infrastructure can isolate and route traffic without touching the payload schema.

### When Not to Use / Pitfalls

- **Unexpected double wrapping.** The classic case is SNS fanning out to SQS without raw message delivery, so consumers receive an SNS JSON envelope with the real message string-escaped inside `Message`. EventBridge-to-SQS and Lambda event-source wrappers cause the same confusion.
- **Envelope leakage.** Domain code begins reading envelope fields such as routing keys or tenant headers to make business decisions, and you can no longer change the transport without breaking logic.
- **Using it for real translation.** If the receiver needs a different structure, you need a [Message Translator](02-messaging-systems.md#message-translator), not an envelope.
- **Ballooning overhead.** Base64 inside JSON inside XML can triple the size of a small message. Measure it.

### Design Considerations

- **Binary vs. structured mode.** CloudEvents formalizes this choice. In binary mode the envelope attributes go into transport headers (Kafka headers, HTTP `ce-*` headers) and the payload stays untouched. In structured mode everything is one JSON document. Binary mode is cheaper and keeps the payload's native format. Structured mode survives hops that drop headers.
- **Header preservation across bridges.** Many connectors, older proxies, and some SMTs silently drop headers. If the envelope lives in headers, test every hop.
- **Signing scope.** Sign the payload rather than the whole envelope, or define a canonicalization, because intermediaries legitimately rewrite envelope headers.
- **Observability.** Put correlation and trace IDs (W3C `traceparent`) in the envelope. This is where they belong.
- **Schema identification** is a wrapper concern. Confluent's wire format puts a magic byte and a 4-byte schema ID in front of an Avro or Protobuf payload. That prefix is a minimal envelope acting as a [Format Indicator](04-message-construction.md#format-indicator).

### Modern Implementations

| Platform | Mechanism |
|---|---|
| Kafka Connect | `HoistField$Value` wraps a value into a struct; `InsertHeader` and `HeaderFrom` move data between body and headers; Debezium's `ExtractNewRecordState` unwraps its CDC envelope |
| CloudEvents SDKs | Kafka, HTTP, AMQP, and NATS protocol bindings for binary and structured modes |
| AWS | SNS raw message delivery toggles the envelope on or off; the EventBridge event is itself an envelope (`detail-type`, `source`, `detail`) |
| Azure | Event Grid supports both its native event schema and the CloudEvents 1.0 schema; Service Bus application properties act as an envelope |
| Apache Camel | `.marshal()` / `.unmarshal()` with data formats (SOAP, PGP, crypto, base64); the CloudEvents component |
| Spring Integration | `MessageHeaders` as the envelope; `.enrichHeaders()`; header mappers for AMQP, JMS, and Kafka |
| MuleSoft | `attributes` vs. `payload` separation; DataWeave builds SOAP envelopes |

### Related Patterns

- [Message Translator](02-messaging-systems.md#message-translator): the general pattern; a wrapper is a translator that adds structure without changing meaning.
- [Messaging Bridge](03-messaging-channels.md#messaging-bridge): bridges between messaging systems often have to wrap and unwrap.
- [Format Indicator](04-message-construction.md#format-indicator): usually carried in the envelope.
- [Content Enricher](#content-enricher): adds data to the payload, whereas the wrapper adds data around it.
- [Message History](08-system-management.md#message-history): history entries are commonly appended to envelope headers.

---

## Content Enricher

> **Intent:** Fill in data a message lacks by looking it up in an external source, so the receiver gets everything it needs from one message.

### Problem

The sender knows only what it knows. A web checkout knows a customer ID but not the customer's loyalty tier, and a sensor knows its device ID but not the site it is installed at. The receiver needs the complete picture. Pushing the lookup into the sender couples it to data it doesn't own. Pushing it into the receiver couples the receiver to yet another system and duplicates the logic across every consumer.

### Forces

- The sender may lack access to the data, or it would be inappropriate for it to fetch the data (ownership, security, latency).
- Each receiver doing its own lookups means N copies of the same integration code.
- The external source may be slow, rate-limited, or down.
- The data being looked up changes over time, so *when* you enrich matters.
- Fatter messages are easier for consumers but costlier to move and store.

### Solution

An enricher sits in the flow. It takes a key from the incoming message, queries a resource (a database, service, cache, or reference table), merges the result into the message, and forwards the enriched message. The resource can also be computational, such as a fraud-scoring model, rather than a store.

```
            +--------------------+
            |  Resource (DB/API) |
            +---------^----------+
                      | lookup(customerId)
  {orderId, custId}   |                  {orderId, custId, tier, region}
  ----------------> [ Content Enricher ] ------------------------------->
```

In streaming systems the lookup is often replaced by a **stream–table join**. The reference data is itself consumed as a changelog into local state, so enrichment becomes a local read rather than a network call.

### Proper Use Cases

- **Order routing by customer tier:** enrich orders with tier and SLA so a downstream [Content-Based Router](05-message-routing.md#content-based-router) can send platinum orders to expedited fulfillment.
- **Clickstream geo/device enrichment:** add country, ASN, and device class from GeoIP and user-agent databases held in memory, before landing events in the warehouse.
- **Thin CDC events to full entities:** a "notification" event carrying only `{entity, id}` gets the current entity state fetched and attached for consumers that can't call back into the source.
- **FX normalization:** stamp each payment with the rate valid at the transaction timestamp and the amount in reporting currency.
- **Product catalog join:** SKU-only line items from a POS feed get attributes (category, hazmat flag, weight) from a product master before going to logistics.
- **Fraud or risk scoring:** call a model-serving endpoint and attach the score and reason codes as fields used by later filters.
- **Address standardization:** call a postal validation API and attach normalized address plus geocode.

### When Not to Use / Pitfalls

- **Synchronous remote lookups on a hot path.** A 20 ms call per message caps a single-threaded consumer at roughly 50 msg/s. Use caching, batching, async I/O, or a local table.
- **Temporal incorrectness.** Enriching at processing time with *current* data, when you need data *as of the event time*, is a silent correctness bug. Replays make it worse because reprocessing old events attaches today's values.
- **Over-enrichment.** Bolting every possibly-useful attribute onto an event bloats topics and couples every consumer to the enricher's view. Enrich for the known consumers, and consider letting them do their own lookups.
- **Hiding a dependency.** If the enrichment source goes down, the whole pipeline stalls. Decide explicitly whether to block, pass through un-enriched with a flag, or divert to a [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel).
- **Using enrichment to paper over a bad event design.** If every consumer needs field X, the producer should probably emit it.

### Design Considerations

- **Lookup vs. join.** Request/response lookups suit low volume and fresh data. Stream–table joins (Kafka Streams `KTable`/`GlobalKTable`, Flink temporal joins) suit high volume and give replay-deterministic results when the join is versioned by event time.
- **Caching.** Use read-through caches with TTLs tuned to how quickly the reference data changes, and emit cache hit-rate metrics. Negative caching prevents storms for unknown keys.
- **Ordering.** Async enrichment with unordered completion (Flink `unorderedWait`) can reorder messages. Use ordered variants, or key-partition and parallelize within keys only.
- **Idempotency.** Enrichers should be pure functions of input plus a reference snapshot. If the lookup has side effects, such as a metered API, retries cost money, so cache by message ID.
- **Partial failure.** Attach an `enrichment_status` field or header so consumers can tell "tier unknown" from "tier = none".
- **Header enrichment** is the cheap variant: add metadata to headers rather than the body when it is routing-relevant and not domain data.

### Modern Implementations

- **AWS EventBridge Pipes:** a first-class enrichment step (Lambda, Step Functions Express, API Gateway, or API destination) between filter and target. This is the pattern almost literally.
- **Apache Camel:** `.enrich("http:customer-svc/...", aggregationStrategy)` calls a producer endpoint and merges the result. `.pollEnrich("file:ref?fileName=rates.csv")` pulls from a consumer endpoint. The `AggregationStrategy` decides how the two are merged.
- **Spring Integration:** `.enrich(e -> e.requestChannel("lookup").propertyExpression("tier", "payload.tier"))` and `.enrichHeaders(...)`.
- **Kafka Streams:** `stream.join(globalKTable, keyMapper, joiner)` avoids repartitioning, and `stream.join(kTable, ...)` requires co-partitioning.

  ```java
  GlobalKTable<String, Customer> customers = builder.globalTable("customers");
  builder.<String, Order>stream("orders")
      .join(customers, (k, o) -> o.customerId(), (o, c) -> o.withTier(c.tier()))
      .to("orders-enriched");
  ```

- **Apache Flink:** `FOR SYSTEM_TIME AS OF` lookup or temporal joins in SQL, plus `AsyncDataStream` for async external calls.
- **MuleSoft:** Mule 4 dropped the old enricher scope in favor of `target`/`targetValue` on any operation, which stores the lookup result in a variable, followed by a DataWeave merge.
- **Azure:** Stream Analytics reference-data joins; Logic Apps or Functions for lookup-style enrichment.
- **GCP:** Dataflow side inputs for slowly changing reference data.

### Related Patterns

- [Content Filter](#content-filter): the inverse operation, removing data instead of adding it.
- [Claim Check](#claim-check): the retrieval half of a claim check is a content enricher keyed by the claim token.
- [Content-Based Router](05-message-routing.md#content-based-router): frequently the consumer of enriched fields.
- [Request-Reply](04-message-construction.md#request-reply): the usual mechanism when the resource is a messaging service.
- [Composed Message Processor](05-message-routing.md#composed-message-processor): enrichment at item level inside split/aggregate flows.

---

## Content Filter

> **Intent:** Strip a message down to the fields a receiver actually needs, simplifying its structure along the way.

### Problem

Messages often arrive carrying far more than a consumer needs: a 400-field ERP document when the consumer wants five fields, nested structures built for another system, or sensitive attributes the recipient must not see. Passing everything along wastes bandwidth and storage. It also couples consumers to irrelevant structure and can violate privacy or contractual limits on data sharing.

### Forces

- Large or deeply nested messages are costly to transmit, parse, and store.
- Consumers that see extra fields tend to start depending on them, which makes future changes harder.
- Regulatory regimes (GDPR, HIPAA, PCI DSS) require data minimization at boundaries.
- A field removed upstream can't be recovered downstream, so filtering too early limits future consumers.
- Restructuring (flattening, renaming) is often wanted at the same step as removal.

### Solution

A content filter takes a message and emits a new message containing only a selected subset of its data, often reshaped. Typically that means flattening hierarchy, dropping fields, and sometimes masking values. Do not confuse it with [Message Filter](05-message-routing.md#message-filter), which decides whether a message passes at all. A content filter always emits a message. It just emits a smaller one.

```
{ order:{ id, status, internalCost, marginPct,
          customer:{ id, name, ssn, email, dob },
          lines:[...] } }
                │
         [ Content Filter ]  allowlist: order.id, order.status, customer.id, lines[*].sku/qty
                │
                ▼
{ orderId, status, customerId, lines:[{sku, qty}] }
```

### Proper Use Cases

- **PII redaction for analytics:** before publishing customer events to a data-lake topic, drop SSN and DOB, hash the email, and truncate IPs to /24.
- **Partner egress:** strip internal cost, margin, and supplier fields from order-status messages before they go to a marketplace partner's webhook.
- **ERP simplification:** turn a sprawling SAP IDoc or SOAP response into a flat JSON record with the six fields a microservice cares about, so the service never learns the ERP's structure.
- **Mobile push payloads:** reduce a rich notification event to fit within APNs/FCM payload limits (a few KB).
- **Log and telemetry cost control:** drop high-cardinality or verbose attributes from spans and logs before they reach a per-GB-priced observability backend (OpenTelemetry Collector `attributes`/`transform` processors).
- **Separating a claim check:** remove a large binary attachment from the message body as the first step of a [Claim Check](#claim-check).

### When Not to Use / Pitfalls

- **Denylist filtering for sensitive data.** If you list the fields to remove, every new sensitive field the producer adds leaks by default. For privacy boundaries use an **allowlist**.
- **Filtering on the canonical or shared stream.** If you filter the source topic in place, you've decided for every future consumer. Filter onto a *derived* channel per consumer class.
- **Using it as access control.** A filter reduces exposure, but entitlement belongs at the channel and ACL level too. Defense in depth.
- **Losing correlation keys.** Removing the ID that lets a downstream [Aggregator](05-message-routing.md#aggregator) or support engineer correlate messages is a common foot-gun.

### Design Considerations

- **Declarative over imperative.** Field projections in config (SMT `ReplaceField`, EventBridge input paths, JSONata or JMESPath) are auditable and reviewable by security. Hand-written mapping code isn't, or not as easily.
- **Schema implications.** A filter that emits a new schema should register it. Filtering optional fields is backward-compatible for consumers, while filtering required ones is a breaking change.
- **Masking vs. removing.** Sometimes consumers need to know a field *existed*, or need a join key without the raw value. Use tokenization or keyed hashing (HMAC, not bare SHA-256, for low-entropy values such as phone numbers).
- **Performance.** Filtering early in a pipeline reduces cost for everything downstream. Push projection as close to the source as ownership allows, for example Debezium column filters at capture time.

### Modern Implementations

- **Kafka Connect SMTs:**

  ```properties
  transforms=drop,mask,flat
  transforms.drop.type=org.apache.kafka.connect.transforms.ReplaceField$Value
  transforms.drop.exclude=ssn,dob,internal_cost
  transforms.mask.type=org.apache.kafka.connect.transforms.MaskField$Value
  transforms.mask.fields=email
  transforms.flat.type=org.apache.kafka.connect.transforms.Flatten$Value
  ```

  Use `ReplaceField`'s `include` for allowlisting. `ExtractField` pulls out a single field.
- **AWS EventBridge input transformer:** `InputPathsMap` selects fields and `InputTemplate` emits the reduced shape. EventBridge Pipes has the same transformer on its target.

  ```json
  { "InputPathsMap": { "id": "$.detail.orderId", "st": "$.detail.status" },
    "InputTemplate": "{\"orderId\": <id>, \"status\": <st>}" }
  ```

- **Apache Camel:** `.transform().jsonpath(...)`, `.setBody(...)` with a simple or JQ expression, or a bean. `.marshal()` to the reduced type.
- **Spring Integration:** `.transform(...)`; `.headerFilter("secret*", true)` filters headers.
- **MuleSoft DataWeave:** `payload - "ssn" - "dob"`, `filterObject`, or an explicit projection mapping.
- **GCP Pub/Sub:** single message transforms (JavaScript UDFs) can drop or redact fields at publish or subscription time; Dataflow templates handle larger pipelines.
- **Azure:** Stream Analytics `SELECT` projection; APIM `set-body` policies at the API edge.
- **OpenTelemetry Collector:** `attributes` and `redaction` processors as a content filter for telemetry.

### Related Patterns

- [Content Enricher](#content-enricher): the complementary operation.
- [Message Filter](05-message-routing.md#message-filter): drops whole messages, which this pattern does not.
- [Claim Check](#claim-check): a content filter that keeps a retrieval key.
- [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway): a natural place to filter at a system boundary.
- [Canonical Data Model](#canonical-data-model): filters often derive consumer-specific views from the canonical form.

---

## Claim Check

> **Intent:** Store a message's bulky or sensitive data in a persistent store, send only a reference through the messaging system, and retrieve the data when it's actually needed.

### Problem

Messaging systems are optimized for many small messages. Large payloads (images, PDFs, video, 50 MB batch files, ML feature blobs) hit hard size limits, degrade broker throughput, inflate replication and retention costs, and put pressure on consumer memory. Separately, some data shouldn't flow through every intermediary at all. A routing pipeline may need three header fields while the 2 MB body, possibly full of PHI, rides along through every hop and every log. You want the message's *identity and routing data* to move quickly while the heavy content stays put until the step that needs it.

### Forces

- Brokers impose size limits. SQS caps messages at 1 MiB including attributes (raised from 256 KiB in August 2025; as of October 2026, verify current limits), Kafka's default is ~1 MB, Azure Service Bus Standard allows 256 KB, Pub/Sub 10 MB, and NATS 1 MB by default.
- Even below the limit, large messages hurt latency, batching efficiency, broker memory, and replication.
- Intermediate steps often need only a few fields, not the full body.
- Separating payload from message introduces a second system with its own consistency, security, and lifecycle concerns.
- Stored data must live long enough for all consumers, including retries and replays, but not forever.

### Solution

Split the message into the part that travels and the part that waits.

1. **Check in.** Write the payload to a durable store and get back a unique key (the claim check).
2. **Send** a lightweight message carrying the key, plus whatever fields routing and filtering need.
3. **Check out.** At the step that needs the data, a [Content Enricher](#content-enricher) uses the key to fetch the payload and re-attach it.
4. **Clean up.** Delete the stored payload when no one will need it again, or let a TTL expire it.

```mermaid
sequenceDiagram
  participant P as Producer
  participant S as Blob Store (S3/Blob/GCS)
  participant Q as Broker
  participant C as Consumer
  P->>S: PUT payload (key = sha256 or UUID)
  S-->>P: 200 OK
  P->>Q: publish {claimKey, type, size, routing fields}
  Q->>C: deliver
  C->>S: GET claimKey
  S-->>C: payload
  C->>C: process
  C-->>S: DELETE (or rely on lifecycle TTL)
```

The book also uses this pattern *within* a flow, not just for oversized messages: you check data in before a series of steps that don't need it, and check it out afterward. That keeps intermediate steps lean and keeps them from seeing data they have no business seeing.

### Proper Use Cases

- **Document processing pipelines:** an upload service stores a 40 MB scanned PDF in S3 and publishes `{docId, s3Key, mimeType, tenant}`. OCR, classification, and redaction workers each pull it. The routing and orchestration layers never touch the bytes.
- **Media workflows:** video uploads trigger transcoding. The event carries the object key and probe metadata, and the transcoder streams from object storage.
- **Batch file integration:** a nightly 2 GB partner settlement file lands in blob storage, and one message per file (or per chunk) references it. This is the bridge between [File Transfer](01-integration-styles.md#file-transfer) and messaging.
- **PHI/PCI minimization:** the claim check holds the clinical document in an encrypted store with strict IAM, while the message bus, logs, and monitoring only ever see an opaque ID.
- **ML inference requests:** large feature tensors or images go to object storage; the inference queue carries keys, which lets autoscaled GPU workers pull data directly with high bandwidth.
- **Long-running sagas:** a process manager checks in the original order payload at the start, passes only the order ID through a dozen steps, and checks it out to build the final confirmation.
- **Kafka events with occasional outliers:** 99.9% of events are 2 KB, but some carry 5 MB attachments. A claim-check serializer offloads only the outliers, so you don't have to raise `max.message.bytes` cluster-wide.

### When Not to Use / Pitfalls

- **Small payloads.** An extra PUT plus GET per message adds latency (tens of ms) and per-request cost. Below a few hundred KB, just send the message.
- **Store-then-send ordering mistakes.** Store first, then send. If you send first and the store write fails, consumers get dangling references. Even store-first leaves *orphans* if the send fails, which is why you still need a TTL.
- **Delete-on-consume with pub-sub.** If three subscribers share a claim, the first one to delete it breaks the other two. Delete-on-consume is safe only for single-consumer point-to-point flows.
- **TTL shorter than retention.** If the queue's retention, DLQ redrive window, or Kafka replay horizon outlives the blob's TTL, reprocessing fails with 404s, usually in an incident, which is exactly when you need replay.
- **Treating the key as authorization.** A guessable key or a long-lived presigned URL in the message turns every log line into a data-exfiltration vector.
- **Losing atomicity silently.** The message and payload now live in two systems with no shared transaction. Design for that explicitly.

### Design Considerations

**Key design.** A content hash (SHA-256) gives free deduplication and idempotent check-in, since retrying the PUT is harmless, and it supports integrity verification on checkout. A random UUID avoids correlation leaks and makes deletion unambiguous when identical payloads must have independent lifecycles. Prefix keys by tenant and date (`tenant/2026/10/13/…`) to support lifecycle rules, IAM scoping, and partition-friendly listing.

**What travels with the reference.** Include enough for routing and filtering without a fetch: type, size, content hash, MIME type, and schema version. Many messages can then be routed, filtered, or discarded without ever pulling the payload.

**TTL and cleanup.** Pick one strategy deliberately:

| Strategy | How | Good for | Risk |
|---|---|---|---|
| Delete on consume | Consumer deletes after successful processing | Single-consumer queues | Breaks fan-out, retries after a crash, and DLQ redrive |
| Lifecycle TTL | S3 lifecycle expiration, Azure Blob lifecycle management, GCS Object Lifecycle | Fan-out, replayable streams | Storage cost for the TTL window; expiry is asynchronous and day-granular, not precise |
| Reference counting | Track expected consumers; the last one deletes | Known, fixed fan-out | Complex, fragile when subscribers change |
| Hybrid | Delete on consume, plus a lifecycle TTL as a backstop for orphans | Most production systems | Must size the TTL above max retention |

The sizing rule: **blob TTL ≥ message retention + DLQ retention + max redrive or replay window + safety margin.** For Kafka topics with long or infinite retention, a TTL is wrong. The payload's lifecycle must follow the log's, through compaction-aware tombstones or explicit deletion jobs. Use S3 Object Lock or versioning only if audit needs it, because both work against cleanup.

**Privacy as a feature.** A claim check makes "right to erasure" tractable on immutable logs. Delete the blob, or crypto-shred its per-subject key, and every message referencing it becomes inert without rewriting the log.

**Security.** Encrypt at rest with KMS or CMK and scope IAM so producers can only PUT and consumers can only GET, ideally per-prefix. Prefer IAM-authenticated fetches over presigned URLs in messages; if you must use presigned URLs, keep expiry short. Turn on access logging, because blob reads are now part of your audit trail.

**Consistency.** S3 has offered strong read-after-write consistency since late 2020, as do Azure Blob and GCS, so a consumer that sees the message will see the object. Cross-region replication is still asynchronous. If producer and consumer sit in different regions, fetch from the source region or wait for replication status.

**Observability.** Emit metrics for checkout misses (404s), orphan counts (objects older than TTL minus margin that are still referenced), offload ratio, and blob bytes per message type. A rising 404 rate is the early warning that TTL and retention have drifted apart.

### Modern Implementations

Large-payload offload is where this pattern matters most today, so this section goes deeper than usual.

**AWS: S3 + SQS/SNS Extended Client.** The Amazon SQS Extended Client Library (Java, with a Python port) wraps the SQS client. When a message exceeds a threshold, or always if configured, it writes the body to S3 and sends a small pointer message (an S3 bucket/key JSON pointer plus a size attribute). On receive it transparently fetches the object. By default, deleting the message through the extended client also deletes the S3 object. That is delete-on-consume, so for SNS fan-out (the SNS Extended Client) you must turn it off and rely on S3 lifecycle rules.

```java
var cfg = new ExtendedClientConfiguration()
    .withPayloadSupportEnabled(s3Client, "orders-payloads")
    .withPayloadSizeThreshold(64 * 1024);      // offload anything > 64 KiB
SqsClient sqs = new AmazonSQSExtendedClient(SqsClient.create(), cfg);
```

Pair it with an S3 lifecycle rule expiring the prefix after, say, 14 days plus your DLQ retention. One gotcha: consumers that don't use the extended client (Lambda event-source mappings without the library, EventBridge Pipes) will see the pointer JSON, not the payload.

**Azure.** Service Bus *Premium* supports messages up to 100 MB, but large messages still cost broker throughput, so the claim-check pattern (Blob Storage + Service Bus or Event Grid) remains the recommended approach for big or sensitive payloads. A common variant uses Event Grid `BlobCreated` events as the claim-check message itself: the store write *is* the publish, which removes the store-then-send gap. Blob lifecycle management policies handle the TTL.

**GCP.** The same shape applies with GCS + Pub/Sub. GCS Pub/Sub notifications give the "store write emits the event" variant, and Object Lifecycle Management handles expiry.

**Kafka: tiered storage is not a claim check.** Kafka tiered storage (KIP-405, production-ready in the 3.9 line) offloads *old log segments* to object storage to cut retention cost. Every record still passes through the broker at full size, still counts against `max.message.bytes`, and is still replicated before it tiers. It solves "keep a lot of data cheaply," not "move one big record efficiently." For large records you need a real claim check: a serializer or interceptor that writes the payload to S3/GCS/Azure Blob and puts a reference in the record (open-source large-message SerDes exist, and several Kafka proxies and gateways offer it), or an application-level pointer. Tie blob deletion to the topic's retention and compaction semantics, not to consumption, since Kafka consumers don't "consume away" records.

**NATS.** JetStream's Object Store chunks large objects into a stream and lets you publish a lightweight message referencing the object name, which gives you a claim check inside the same infrastructure.

**Apache Camel.** `.claimCheck(ClaimCheckOperation.Push)`, `Pop`, `Get`, `GetAndRemove`, and `Set` stash and restore message data. Note that Camel's built-in repository is **in-memory and scoped to the exchange**. It's the book's "check in for a few steps" usage, not durable offload. For durable offload, route the body to `aws2-s3` or `azure-storage-blob` and carry the key yourself.

```java
from("direct:in")
  .claimCheck(ClaimCheckOperation.Push)        // stash full body
  .setBody(simple("${header.orderId}"))        // lightweight body for routing
  .to("direct:approval-flow")
  .claimCheck(ClaimCheckOperation.Pop);        // restore original
```

**Spring Integration.** `.claimCheckIn(messageStore)` and `.claimCheckOut(messageStore, removeMessage)` back the pattern with any `MessageStore` (JDBC, Redis, MongoDB), which makes it durable if the store is.

**MuleSoft.** Object Store v2 or an S3 connector paired with VM or Anypoint MQ messages carrying the key. Anypoint MQ's own message size limit makes this routine for large payloads.

### Related Patterns

- [Content Filter](#content-filter): check-in is a content filter that leaves behind a key.
- [Content Enricher](#content-enricher): check-out is a content enricher keyed by the claim.
- [Message Store](08-system-management.md#message-store): conceptually similar persistent storage, used for management rather than flow.
- [Message Expiration](04-message-construction.md#message-expiration): message TTL and blob TTL must be designed together.
- [Process Manager](05-message-routing.md#process-manager): often holds or checks in the full context while steps pass references.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): content-hash keys make retries on check-in and check-out idempotent.

---

## Normalizer

> **Intent:** Turn semantically equivalent messages that arrive in many different formats into a single common format.

### Problem

The same business message often arrives from many sources in many shapes. Partners send purchase orders as X12 850, EDIFACT ORDERS, CSV over SFTP, or JSON via API. IoT devices on three firmware generations report the same telemetry differently. Downstream logic wants one format. Writing that logic against every variant multiplies code and testing, but forcing every external source to conform is usually commercially or technically impossible.

### Forces

- You don't control the external formats, and new variants keep appearing as partners or devices are onboarded.
- Downstream processing should be written once against a single model.
- The format of an incoming message has to be determined somehow, through metadata, the channel it arrived on, or by inspecting content.
- Each source format needs its own translator, but those translators should be isolated from each other.

### Solution

A normalizer is a composite. A router detects each incoming message's format and sends it to the translator for that format. Each translator converts its variant into the common format, and all translators publish to a single output channel.

```mermaid
flowchart LR
  IN[Incoming channel] --> R{Format router}
  R -->|X12 850| T1[X12 translator]
  R -->|EDIFACT ORDERS| T2[EDIFACT translator]
  R -->|CSV v2| T3[CSV translator]
  R -->|JSON API| T4[JSON translator]
  R -->|unknown| INV[Invalid Message Channel]
  T1 & T2 & T3 & T4 --> OUT[Normalized channel]
```

Format detection, in order of preference: an explicit [Format Indicator](04-message-construction.md#format-indicator) such as a header, content type, or schema ID; the source channel or endpoint, as with a [Datatype Channel](03-messaging-channels.md#datatype-channel) per partner; then content sniffing (root element, magic bytes, delimiter, version field).

### Proper Use Cases

- **Multi-channel B2B order intake:** EDI, CSV, portal, and API orders all normalize to one internal `PurchaseOrder` before credit check and fulfillment.
- **Carrier tracking aggregation:** UPS, FedEx, DHL, and regional carriers each have their own status codes and payloads, which get normalized to one shipment-event schema with a mapped status vocabulary.
- **Security telemetry:** firewall, EDR, cloud audit, and identity-provider logs are normalized to a common schema such as OCSF or Elastic ECS so detection rules are written once.
- **Healthcare interfaces:** HL7 v2 ADT messages from several EHR vendors, each with local Z-segment quirks, are normalized into FHIR resources.
- **Payment rails:** SWIFT MT, ISO 20022 pain/pacs, and card network files normalized into one internal payment instruction.
- **IoT fleet with mixed firmware:** v1 binary frames, v2 JSON, and v3 Protobuf telemetry normalized into one reading schema keyed by device ID.

### When Not to Use / Pitfalls

- **Normalizing away meaning.** If the variants differ semantically, not just syntactically (one partner's "ship date" is the promised date, another's the actual one), a normalizer that maps both to `shipDate` corrupts data. Normalize the semantics explicitly or keep the distinction.
- **Lowest common denominator.** If the normalized format can't represent important source-specific data, it gets dropped. Provide an extension bag or keep a reference to the raw original.
- **One giant translator.** A single class with a `switch` over 30 partner formats is a monolith. Keep translators independent and deployable separately.
- **Silent fallthrough.** Unrecognized formats must go to an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel), never to a "best-effort" default translator.

### Design Considerations

- **Keep the raw message.** Archive the original (or claim-check it) with a link from the normalized message. Auditors, partner disputes, and translator bug fixes all require reprocessing from source.
- **Version the translators** independently and tag normalized messages with the translator version for traceability.
- **Code-table mapping** (status codes, units, country codes) is usually the bulk of the work. Externalize it as data rather than code so operations can update it.
- **Test with golden files** per partner or format: input fixtures and expected normalized output, run in CI.
- **Scaling.** Translators for different formats have very different costs (EDI parsing vs. JSON), so separate consumer groups or queues per format let you scale them independently.
- **Observability.** Track per-format throughput, error rate, and unknown-format rate. A spike in unknown formats usually means a partner changed something without telling you.

### Modern Implementations

- **Apache Camel:** `.choice().when(header("format").isEqualTo("X12")).to("direct:x12")...` with per-format routes doing `.unmarshal()` (Smooks or EDI data formats, `bindy-csv`, `jacksonXml`) and a common `.marshal()`. The Camel docs present Normalizer exactly as a content-based router plus translators.
- **Spring Integration:** `.route(...)` to per-format subflows, each with `.transform(...)`, all converging on one channel.
- **MuleSoft:** a `choice` router plus DataWeave per format; the B2B/Partner Manager and X12/EDIFACT connectors handle the parsing.
- **Kafka:** Kafka Connect with per-source connectors and SMTs normalizing into one topic, or a Kafka Streams/Flink job that branches on a header and maps each branch to a common Avro schema.
- **AWS:** B2B Data Interchange for X12 to JSON; EventBridge rules routing on `source`/`detail-type` to per-format Lambdas or Step Functions that publish a normalized event; Amazon Security Lake normalizes to OCSF.
- **Azure:** Logic Apps Integration Account (X12/EDIFACT maps); Data Factory for batch.
- **GCP:** Healthcare API for HL7v2 to FHIR; Application Integration or Dataflow for general cases.
- **Observability stack:** Vector, Fluent Bit, or the OpenTelemetry Collector with per-source parsers normalizing to a common schema.

### Related Patterns

- [Content-Based Router](05-message-routing.md#content-based-router): the dispatch half of the normalizer.
- [Message Translator](02-messaging-systems.md#message-translator): the per-format worker.
- [Canonical Data Model](#canonical-data-model): usually the target format.
- [Format Indicator](04-message-construction.md#format-indicator): the cheapest, most reliable way to detect format.
- [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel): where unrecognized formats belong.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): brings the variant formats onto the bus in the first place.

---

## Canonical Data Model

> **Intent:** Define one application-independent data format that all integrated systems translate to and from, so each system needs translators only to the shared model, not to every other system.

### Problem

As integrations multiply, point-to-point translation becomes unmanageable. Each pair of systems that exchange data needs a translator, so adding a system means writing translators against every existing partner, and changing one system's format breaks every translator that touches it. You want to add, replace, or change applications while touching as few translators as possible.

### Forces

- Translator count grows roughly quadratically with point-to-point integration.
- Each application's internal model is optimized for its own purposes and shouldn't be imposed on others.
- An extra translation hop (source → canonical → target) adds latency and a place for errors.
- Designing a model that serves many systems is hard, political, and slow.
- A shared model becomes a coupling point: changing it affects everyone.

### Solution

Define a canonical format for each shared business entity or message type (Customer, Order, Shipment). Every application gets a translator or [Messaging Mapper](07-messaging-endpoints.md#messaging-mapper) to and from the canonical model. Messages on the bus are always in canonical form. Adding a system means building one inbound and one outbound mapping, regardless of how many systems already exist.

```
 Point-to-point (N=5)              Canonical (N=5)
  A ─── B                            A   B   C
  │╲   ╱│                             ╲  │  ╱
  │ ╲ ╱ │   up to N(N-1)=20             [CDM]
  │  ╳  │   translators                ╱    ╲
  │ ╱ ╲ │                             D      E
  C ─ D ─ E                     2N = 10 translators
```

### Proper Use Cases

- **ERP/CRM/e-commerce hub:** Salesforce, SAP, Shopify, and a WMS share `Customer`, `Product`, and `Order` through an integration layer with canonical schemas, so swapping the WMS vendor touches one mapping pair.
- **Industry-standard exchange:** adopting an existing canonical model (HL7 FHIR in healthcare, ISO 20022 in payments, ACORD in insurance, TM Forum SID in telecom, OAGIS for manufacturing B2B) instead of inventing one.
- **Event backbone for a domain:** a fulfillment domain publishes `OrderPlaced`, `OrderShipped`, and so on in one schema-registry-governed format, which every consumer in and around the domain reads.
- **M&A integration:** two merged companies' billing systems feed a canonical invoice model during a multi-year consolidation, so each legacy system can be retired independently.
- **Normalizer target:** the common format that partner-specific translators produce (see [Normalizer](#normalizer)).

### When Not to Use / Pitfalls

- **Enterprise-wide, top-down "one model to rule them all."** See [the debate below](#canonical-data-model-the-enterprise-debate). This is the most common failure mode.
- **Two or three systems.** With N = 3, point-to-point needs at most 6 translators and canonical needs 6. You've gained nothing but a hop and a governance process.
- **Superset bloat.** A canonical `Customer` with 300 optional fields to cover every system's needs means nobody can tell which fields are reliable.
- **Lock-step versioning.** If changing the model requires coordinating every team's release, the model has become a distributed monolith.
- **Syntactic agreement masking semantic disagreement.** Everyone maps to `customer.status`, but the values mean different things in each system.

### Design Considerations

- **Scope** is the decisive choice: per message type, per bounded context, or enterprise. Narrower scopes succeed far more often.
- **Ownership.** Each canonical schema needs one accountable owner and a published change process. A committee is not an owner.
- **Evolution.** Govern schemas with a registry and compatibility rules (see the next section), and evolve them additively.
- **Identity.** Canonical messages need canonical identifiers, or at least a cross-reference service mapping each system's local IDs. That ID mapping is often harder than the schema.
- **Double translation cost** is real but usually small next to network I/O. Fidelity loss through two mappings is the bigger risk. Round-trip tests catch it.
- **Extension mechanism.** Allow namespaced extensions so a system can carry data that isn't canonical yet without forking the model.

### Modern Implementations

- **Schema registries** (Confluent, Apicurio, AWS Glue, Azure Schema Registry) hold the canonical schemas in Avro, Protobuf, or JSON Schema, with enforced compatibility.
- **AsyncAPI and OpenAPI** documents publish the canonical contracts; tools like EventCatalog make them discoverable.
- **MuleSoft:** API-led connectivity's "process APIs" with shared RAML/OAS fragments and DataWeave mappings to canonical types in Exchange.
- **Kafka:** canonical topics per domain entity with registry-enforced schemas, Connect SMTs or Streams apps acting as per-system mappers.
- **Apache Camel / Spring Integration:** `.marshal()`/`.unmarshal()` to canonical POJOs generated from XSD or Avro, with per-system transformer routes.
- **Industry SDKs:** HAPI FHIR, Prowide ISO 20022, and similar libraries generate canonical types from the standard.

### Related Patterns

- [Message Translator](02-messaging-systems.md#message-translator): the per-system mappings to and from the model.
- [Messaging Mapper](07-messaging-endpoints.md#messaging-mapper): maps domain objects into canonical messages at the endpoint.
- [Normalizer](#normalizer): converges variant formats onto the canonical model.
- [Message Bus](03-messaging-channels.md#message-bus): a bus typically assumes a canonical data model.
- [Datatype Channel](03-messaging-channels.md#datatype-channel): one canonical type per channel keeps consumers simple.

---

## Schema Evolution and Translation Today

The book treats translators as code you write. Today a large share of the translation burden has shifted to **contracts plus compatibility enforcement**, with translators reserved for the gaps that compatibility can't cover.

**Schema registries.** Confluent Schema Registry and Apicurio Registry, along with AWS Glue Schema Registry and Azure Schema Registry, store versioned schemas under a *subject*, usually one per topic value or per record type. Producers register or look up a schema ID and prefix each record with it. Consumers fetch the writer's schema by ID and deserialize. This turns every message into a self-describing document via a tiny envelope, a [Format Indicator](04-message-construction.md#format-indicator) in practice. Apicurio also stores OpenAPI, AsyncAPI, and GraphQL artifacts and applies validity and compatibility *rules* at registration time.

**Compatibility modes** (Confluent naming; Apicurio offers equivalents):

| Mode | Guarantee | Deploy order | Typical safe changes |
|---|---|---|---|
| `BACKWARD` (Confluent default) | New schema can read data written with the previous one | Upgrade consumers first | Delete fields; add fields **with defaults** |
| `FORWARD` | Previous schema can read data written with the new one | Upgrade producers first | Add fields; delete fields that had defaults |
| `FULL` | Both directions | Any order | Add/remove only fields with defaults |
| `*_TRANSITIVE` | Same, checked against **all** prior versions, not just the latest | — | Required if consumers may read old data (replay, long retention) |
| `NONE` | No check | Coordinated | Only for prototypes or new-topic cutovers |

Use transitive modes for any topic you replay. Non-transitive checks let a chain of individually compatible changes drift into incompatibility with version 1.

**Format-specific realities:**

- **Avro** resolves writer vs. reader schema at read time. Defaults are what make additions and removals compatible, renames need `aliases`, and changing a type is mostly off-limits except for defined promotions (int → long → float → double, string ↔ bytes).
- **Protobuf** compatibility revolves around field *numbers*. Never reuse a number. Mark retired numbers and names `reserved`. Proto3's implicit defaults mean "absent" and "zero" look the same unless you use `optional` or wrapper types. Changing a field between `oneof` membership and standalone is subtle.
- **JSON Schema** is the hardest to evolve safely because compatibility depends on whether the content model is *open* (`additionalProperties` allowed) or *closed*. Adding a property is safe for an open reader but breaks a closed one. Registries implement this asymmetrically, so pick a convention and enforce it with linting.

**When compatibility isn't enough.** Breaking changes still happen: a field splits, units change, an entity is restructured. Options, roughly in order of preference: (1) publish a new major version to a new subject or topic and run both during migration, with a translator bridging old to new; (2) use registry-level *data contracts* with migration rules (Confluent supports declarative upgrade/downgrade transforms, for example in JSONata, between compatibility groups), which moves the translator into the deserialization path; (3) do a coordinated cutover, which is rarely worth the risk.

**The anti-corruption layer.** Domain-Driven Design's anti-corruption layer (ACL) is the modern framing of the [Message Translator](02-messaging-systems.md#message-translator) at a model boundary. When your bounded context consumes from a system whose model you don't control (a legacy ERP, a vendor SaaS, another team's events), you put a layer of translators, adapters, and facades at the edge so foreign concepts never leak into your domain model. Three practical consequences:

- The ACL *belongs to the consumer*, not the producer. That is the same ownership the book assigns to endpoint-side translators.
- It is the right home for semantic translation (code tables, unit conversions, concept splitting) that a schema registry can't express.
- Paired with a *published language*, meaning a producer-owned, versioned, documented contract, it gives you most of the benefit of a canonical model without enterprise-wide agreement.

In event-driven architectures, an ACL is often a small stream processor or consumer that reads a foreign topic and republishes into your context's own topic and schema. That is a [Normalizer](#normalizer) with a single input.

---

## Canonical Data Model: The Enterprise Debate

**The math.** With N systems fully interconnected point-to-point, you need up to N(N−1) directional translators: 20 for N=5, 90 for N=10, 380 for N=20. A canonical model needs 2N (one in, one out per system): 10, 20, 40. The break-even sits around N=3, and beyond that the gap widens quadratically. This argument made the CDM a centerpiece of 2000s-era SOA and ESB programs. The math is correct, but it rests on two assumptions that rarely hold: that every system really talks to every other system, and that a single model can faithfully represent each system's view. Real integration graphs are sparse. Most systems exchange data with a handful of neighbors, so the actual point-to-point count is often closer to linear than N².

**Why enterprise-wide CDMs often fail:**

- **Semantic diversity is real, not accidental.** "Customer" in billing (a payer account), in CRM (a person or prospect), in support (whoever opened a ticket), and in logistics (a delivery address) are different concepts that share a name. A single canonical `Customer` either becomes a bloated superset of optional fields or a lowest common denominator that every system has to work around.
- **Governance becomes the bottleneck.** Every change needs cross-team agreement, so the model lags reality, and teams route around it with "extension" blobs that recreate point-to-point coupling inside the canonical envelope.
- **Lock-step coupling.** A canonical model shared by 40 systems makes every breaking change a 40-team migration. The model that was meant to decouple systems couples them through the schema instead.
- **Big-design-up-front.** Enterprise CDM programs try to model the business before integrating it, burn a year or two in committee, and are overtaken by the next reorganization or SaaS adoption.
- **Double-translation fidelity loss.** Each hop through the canonical form can lose precision, enumerations, or nuance that a direct mapping would have kept.

**The pragmatic middle: bounded-context-scoped canonical models.**

- **Canonical within a bounded context, published languages between them.** Inside "Fulfillment," every service shares one `Shipment` model and one event schema family. Across contexts, Fulfillment publishes a versioned *published language* that it owns, and consumers translate it at their own anti-corruption layer. You get 2N math inside the cluster of systems that actually share semantics, and explicit, owned translation at the seams where semantics really differ.
- **Producer-owned event contracts.** In Kafka-style architectures, each domain owns its topics and schemas, which are registry-governed with compatibility enforced. This is the data-mesh "data product" stance: many small canonical models, each with an accountable owner, instead of one model with none.
- **Adopt industry standards where they exist.** FHIR, ISO 20022, ACORD, and TM Forum SID are canonical models that someone else governs, battle-tested across many organizations. Using them at external boundaries is usually a win even if you translate to a leaner internal model.
- **Canonical identifiers before canonical schemas.** A shared identity and cross-reference service (MDM-lite) often delivers more integration value than a shared schema, and it's far easier to agree on.
- **Grow it, don't decree it.** Promote a shape to "canonical" once two or three consumers have converged on it, rather than designing it speculatively.

**Rule of thumb:** if the people who must agree on the model don't share a manager, a roadmap, or a vocabulary, it's not one canonical model. It's several bounded contexts, and you should give each its own model and translate at the boundaries.

---

[← Back to Overview](00-overview.md)
