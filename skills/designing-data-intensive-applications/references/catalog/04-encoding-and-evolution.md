# Encoding and Evolution

In-memory objects use pointers, hash tables and language-specific layouts. Once data leaves a process (written to disk, sent over a network, put on a queue), it has to be turned into a self-contained sequence of bytes, and turned back again on the other side, possibly years later and by code that didn't exist when it was written. This chapter's central question is how to choose an encoding that lets old and new code coexist, because in any real system they always do: rolling deploys, mobile clients that never update, and databases holding rows written by five generations of the schema. The choice of format determines how efficient the bytes are and, more importantly, what changes you can make safely. The patterns here cover the formats (language-native, textual, schema-based binary), the compatibility rules, and the three ways data flows between processes: through databases, services and messages.

**Patterns in this file:**

- [Language-Specific Serialization](#language-specific-serialization)
- [Textual Encodings](#textual-encodings)
- [Schema-Based Binary Encoding](#schema-based-binary-encoding)
- [Avro Writer and Reader Schemas](#avro-writer-and-reader-schemas)
- [Forward and Backward Compatibility](#forward-and-backward-compatibility)
- [Dataflow Through Databases](#dataflow-through-databases)
- [Dataflow Through Services](#dataflow-through-services)
- [Message-Passing Dataflow](#message-passing-dataflow)
- [Schema Evolution Rules Cheat Sheet](#schema-evolution-rules-cheat-sheet)

Throughout this file one record serves as a running example:

```json
{"userName":"ada_l","favoriteNumber":1815,"interests":["math","engines"]}
```

---

## Language-Specific Serialization

> **Intent:** Use a language runtime's built-in object serialization (Java `Serializable`, Python `pickle`, Ruby `Marshal`, .NET `BinaryFormatter`) to persist or transmit objects with minimal code.

### Problem

Writing encoders by hand is tedious, and every language offers a one-liner that turns an object graph into bytes and back. The temptation is to use it for caches, queues, RPC and files. The trouble shows up later: when another language needs the data, when the class changes, or when an attacker supplies the bytes.

### How It Works

The runtime walks the object graph, writes class identifiers (often fully qualified class names), field values and back-references for shared or cyclic objects, and reconstructs it by *instantiating arbitrary classes named in the stream*.

```
Java ObjectOutputStream (simplified)
AC ED 00 05            magic + version
73                     TC_OBJECT
72 ... "com.acme.User" TC_CLASSDESC + class name + serialVersionUID (8 bytes)
   ... field descriptors (name, type) ...
78 70                  end block, null superclass
... field values ...
```

Python's pickle is a small stack-machine program. Opcodes such as `GLOBAL` / `STACK_GLOBAL` import any callable by module and name, and `REDUCE` *calls* it with arguments. A class's `__reduce__` method can therefore make unpickling run `os.system("…")`.

### Tradeoffs

| Aspect | Language-native | Neutral format (JSON / Protobuf / Avro) |
|---|---|---|
| Effort | Zero code | Schema or mapping code |
| Cross-language | No | Yes |
| Versioning | Fragile (`serialVersionUID`, renamed classes, moved modules) | Designed for it |
| Security | Deserialization can execute code | Data-only decoding |
| Size and speed | Java serialization is notoriously large and slow | Compact and fast |
| Fidelity | Preserves object identity, cycles, subclasses | Plain data trees |

The one advantage, full object-graph fidelity, is rarely what a persistent or networked format needs.

### Proper Use Cases

- Transient inter-process transfer *within one deployment of one codebase*, such as Python `multiprocessing` sending work items to child processes running identical code.
- Spark serializing closures and task objects to executors in the same job (Java serialization), with Kryo for shuffle data where speed matters and both ends run the same build.
- Short-lived local caches of computed objects (a notebook memoizing a dataframe to disk), deleted on version change.
- Checkpointing an in-progress computation that will be resumed by the exact same binary, such as an ML training loop's optimizer state, ideally with a format that holds only tensors.
- Test fixtures and debugging dumps that never leave a developer's machine.

### When Not to Use / Pitfalls

- **Never deserialize untrusted input.** Java gadget chains (Apache Commons Collections, 2015, weaponized by ysoserial) made remote code execution through `readObject` a whole vulnerability class. .NET's `BinaryFormatter` was deprecated and then removed from .NET 9's default runtime for the same reason. Loading an unknown pickle is equivalent to running unknown code, which is why the ML community moved model weights from pickle-based checkpoints to **safetensors**, and why `torch.load` now defaults to `weights_only=True`.
- **Persisting to databases or long-lived queues.** Renaming a class or moving a module makes years of stored data unreadable.
- **Polyglot systems.** The moment a Go or TypeScript service needs the data, you're writing a parser for another language's internal format.
- **Actor or RPC frameworks defaulting to native serialization.** Akka disabled Java serialization by default in 2.6 for both security and evolution reasons.

### Real-World Systems

- **Java `Serializable` / `Externalizable`**, **Python `pickle`** (and `cloudpickle`, `dill` for closures), **Ruby `Marshal`**, **.NET `BinaryFormatter`** (removed). **Kryo** and **FST** are faster JVM-only alternatives with the same cross-language limits.
- **Spark:** Java serialization for closures, with Kryo optional for data.
- **safetensors:** the deliberate data-only replacement for pickle-based model files.

### Related Patterns

- [Textual Encodings](#textual-encodings): the minimal step up to language independence.
- [Schema-Based Binary Encoding](#schema-based-binary-encoding): compact *and* evolvable.
- [Forward and Backward Compatibility](#forward-and-backward-compatibility): what native formats fail to provide.
- [Message-Passing Dataflow](#message-passing-dataflow): actor frameworks hit this problem during rolling upgrades.

---

## Textual Encodings

> **Intent:** Encode data as human-readable, language-neutral text (JSON, XML, CSV), or as their schemaless binary cousins (MessagePack, CBOR, BSON), so that any system can produce and consume it without prior agreement on a schema.

### Problem

Different organizations, languages and tools need a lowest common denominator. Text is debuggable with `curl` and `less`, works in browsers, and needs no code generation. Text formats have sharp edges, though: number precision, binary data, the lack of an enforced schema, and verbosity, because every record repeats its field names.

### How It Works

**JSON (73 bytes minified, 99 pretty-printed):**

```
{"userName":"ada_l","favoriteNumber":1815,"interests":["math","engines"]}
 ^^^^^^^^^^           ^^^^^^^^^^^^^^^^      ^^^^^^^^^^^
 field names plus their quotes take 37 of the 73 bytes; 1815 costs 4 ASCII bytes
```

**MessagePack (58 bytes),** a binary encoding of the same JSON data model:

```
83                                  fixmap, 3 entries
a8 75 73 65 72 4e 61 6d 65          fixstr(8)  "userName"
a5 61 64 61 5f 6c                   fixstr(5)  "ada_l"
ae 66 61 76 6f 72 69 74 65 4e 75 6d 62 65 72   fixstr(14) "favoriteNumber"
cd 07 17                            uint16     1815
a9 69 6e 74 65 72 65 73 74 73       fixstr(9)  "interests"
92                                  fixarray, 2 elements
a4 6d 61 74 68                      fixstr(4)  "math"
a7 65 6e 67 69 6e 65 73             fixstr(7)  "engines"
```

It saves only about 20%, because the field names are still embedded in every record. Binary JSON formats speed up parsing and add types (binary blobs, distinct int and float), but don't change the size problem. That only goes away once a schema removes field names from the wire.

**Known sharp edges:**

- **Numbers.** JSON doesn't distinguish integers from floats and doesn't specify precision. JavaScript parses every number as an IEEE-754 double, so integers above 2⁵³ (9,007,199,254,740,992) silently lose precision. 64-bit IDs such as Snowflake-style IDs must travel as strings, which is why APIs publish both `id` and `id_str`.
- **Binary data.** Neither JSON nor XML has a byte-string type. Base64 inflates the data by 33% and needs out-of-band knowledge that a field is encoded.
- **Schemas are optional.** JSON Schema and XSD exist but are rarely enforced end to end, so the interpretation of a field ("is `price` in cents or dollars?") lives in application code.
- **CSV** has no schema, no types and no standard escaping in practice (RFC 4180 is widely ignored), and there is no way to tell an empty string from null.
- **Dates and times** have no native type. Agree on RFC 3339 with an explicit offset, or expect bugs.

### Tradeoffs

| Format | Size (our record) | Schema | Human-readable | Typical role |
|---|---|---|---|---|
| JSON | 73 B | Optional (JSON Schema) | Yes | Web APIs, config, logs |
| XML | ~150 B+ | Optional (XSD) | Yes, verbosely | Enterprise and document formats, SOAP |
| CSV | ~25 B (header amortized) | None | Yes | Bulk export and import, spreadsheets |
| MessagePack | 58 B | None | No | Faster, compact JSON-like payloads |
| CBOR | ~58 B | Optional (CDDL) | No | IETF protocols, constrained devices |
| BSON | 88 B | None | No | MongoDB storage and wire |

BSON is larger than JSON for small documents because it adds length prefixes and fixed-width integers to make traversal fast.

### Proper Use Cases

- Public HTTP APIs consumed by unknown clients in any language, where readability and tooling (OpenAPI, Postman, browser devtools) dominate.
- Configuration files and infrastructure manifests (JSON, YAML, TOML) edited by humans and checked into Git.
- Structured logs as newline-delimited JSON, where grep-ability matters and the log pipeline adds compression.
- Data exchange between organizations, such as a partner's nightly CSV drop, where agreeing on a binary schema toolchain isn't realistic.
- CBOR in WebAuthn/COSE and IoT (CoAP), and DAG-CBOR for content-addressed records in IPFS and AT Protocol repositories, where a deterministic binary encoding is needed to hash and sign data.
- MessagePack for compact, schemaless RPC payloads, such as Neovim's RPC API or Fluentd's forward protocol.

### When Not to Use / Pitfalls

- **High-volume internal pipelines** (billions of events per day), where field names repeated in every record waste storage and network, and parsing costs CPU. Use Avro or Protobuf.
- **64-bit integers, decimals and money** passed as JSON numbers. Use strings or integer minor units.
- **Assuming a JSON Schema document guarantees compatibility.** Validation and evolution are different problems (see the [cheat sheet](#schema-evolution-rules-cheat-sheet)).
- **Signing or hashing JSON** without a canonical form (RFC 8785 JCS), since key order and whitespace vary across serializers.

### Real-World Systems

- **PostgreSQL `jsonb`** and **MySQL `JSON`** store a parsed binary form for fast field access. **MongoDB** uses BSON. **Elasticsearch** stores `_source` as JSON (or Smile/CBOR).
- **Redis** uses MessagePack inside Lua scripting (`cmsgpack`), and **AT Protocol** and **IPFS** use DAG-CBOR.
- **NDJSON** pipelines (Vector, Fluent Bit) and **CSV** in every warehouse `COPY` command.

### Related Patterns

- [Schema-Based Binary Encoding](#schema-based-binary-encoding): removes field names from the wire.
- [Schema-on-Read vs Schema-on-Write](02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write): JSON documents are schema-on-read.
- [Dataflow Through Services](#dataflow-through-services): REST APIs usually speak JSON.
- EIP: Format Indicator (see the `enterprise-integration-patterns` skill): tagging which format or version a message uses.

---

## Schema-Based Binary Encoding

> **Intent:** Describe records in an interface definition language, assign each field a stable numeric tag, and encode only tags, types and values (not names), producing compact bytes and well-defined rules for evolution.

### Problem

Textual encodings waste space, parse slowly and leave compatibility to convention. Inside a company you control both ends and can agree on a schema. The schema then doubles as documentation, as a source for generated types in every language, and as something a CI check can diff for breaking changes.

### How It Works

**Thrift IDL and Protocol Buffers definitions:**

```thrift
struct Person {
  1: required string       userName,
  2: optional i64          favoriteNumber,
  3: optional list<string> interests
}
```

```protobuf
message Person {
  string          user_name       = 1;
  int64           favorite_number = 2;
  repeated string interests       = 3;
}
```

The number after each field is its **field tag**. The tag, not the name, identifies the field on the wire, so names can change freely in the binary format. Tags can never be changed or reused.

**Thrift BinaryProtocol (51 bytes):** each field is a 1-byte type, a 2-byte tag and a fixed-width value.

```
0b 00 01 00 00 00 05 61 64 61 5f 6c          type=string tag=1 len=5 "ada_l"
0a 00 02 00 00 00 00 00 00 07 17             type=i64    tag=2 1815 (8 bytes)
0f 00 03 0b 00 00 00 02                      type=list   tag=3 elem=string count=2
   00 00 00 04 6d 61 74 68                   len=4 "math"
   00 00 00 07 65 6e 67 69 6e 65 73          len=7 "engines"
00                                           STOP
```

**Thrift CompactProtocol (26 bytes):** packs the tag *delta* and type into one byte and uses variable-length integers.

```
18 05 61 64 61 5f 6c       0x18 = delta 1 | type 8 (binary); varint len 5; "ada_l"
16 ae 1c                   delta 1 | type 6 (i64); zigzag varint(1815) = ae 1c
19 28                      delta 1 | type 9 (list); 0x28 = 2 elems of type 8
   04 6d 61 74 68          varint len 4 "math"
   07 65 6e 67 69 6e 65 73 varint len 7 "engines"
00                         STOP
```

**Protocol Buffers (25 bytes):** each field starts with a key, `(tag << 3) | wire_type`, encoded as a varint.

```
0a 05 61 64 61 5f 6c       key 0x0a = tag 1, wire type 2 (length-delimited); len 5
10 97 0e                   key 0x10 = tag 2, wire type 0 (varint); 1815 = 97 0e
1a 04 6d 61 74 68          key 0x1a = tag 3, type 2; "math"
1a 07 65 6e 67 69 6e 65 73 key 0x1a = tag 3, type 2; "engines" (repeated = field repeated)
```

**Varints:** 7 payload bits per byte, high bit = "more bytes follow." 1815 = `0b111_0001_0111` → low 7 bits `0010111` | 0x80 = `0x97`, then `0001110` = `0x0e`. **Zigzag** maps signed to unsigned (0→0, −1→1, 1→2, −2→3…) so that small negative numbers stay short. Protobuf uses it only for `sint32`/`sint64`; plain `int64` encodes −1 as 10 bytes.

**Size comparison for the same record:**

| Encoding | Bytes | What's on the wire per field |
|---|---|---|
| JSON (minified) | 73 | Quoted names + text values |
| MessagePack | 58 | Length-prefixed names + typed values |
| Thrift BinaryProtocol | 51 | 1 B type + 2 B tag + fixed-width value |
| Thrift CompactProtocol | 26 | 1 B delta/type + varint value |
| Protocol Buffers | 25 | 1 B key (tag + wire type) + varint value |
| Avro | 23 | Values only, in schema order ([next pattern](#avro-writer-and-reader-schemas)) |

**Required, optional and repeated.** `required` is checked only at runtime during encoding and parsing, and the wire format is identical either way. Proto3 dropped `required` because removing a required field later is impossible without breaking old readers. Proto3 initially also dropped field presence for scalars and restored it with `optional` in 3.15. Protobuf Editions (from 2023) replace the proto2/proto3 split with per-feature settings. Protobuf has no list type: a `repeated` field just appears multiple times, so changing a non-packed scalar from singular to `repeated` is wire-compatible (old readers keep the last value). Thrift's `list<>` is a distinct type with no such upgrade path.

**Unknown fields.** A parser that encounters a tag it doesn't know can skip it, because the wire type says how long the value is. Whether the parser *keeps* the bytes for re-serialization is a separate question. Proto3 discarded unknown fields until 3.5, then restored preserving them, and that choice matters a great deal in [Dataflow Through Databases](#dataflow-through-databases).

**Zero-copy variants.** FlatBuffers and Cap'n Proto lay data out so it can be read in place, without a decode step, at some cost in size. That suits game assets, mmapped files and very hot IPC.

### Tradeoffs

- About 3× smaller than JSON and 5 to 20× faster to parse, plus generated, type-checked bindings in every major language.
- Requires a schema toolchain (`protoc`/`buf`, the Thrift compiler) and a process for sharing `.proto` files across repositories.
- Not human-readable on the wire, so debugging needs `protoc --decode` or `grpcurl`.
- The tag discipline is permanent: a tag that has been used is consumed forever.

### Proper Use Cases

- Internal service-to-service RPC (gRPC) between polyglot microservices, with `.proto` files in a shared repository or the Buf Schema Registry.
- Event payloads on Kafka topics with millions of messages per second, where 3× smaller means 3× less broker disk and network.
- Mobile clients talking to backends over constrained networks, where payload size affects battery and latency.
- On-disk record formats for internal storage systems, as in Google's original use of Protobuf for Bigtable and MapReduce records.
- Configuration distributed to large fleets, such as Envoy xDS, which is Protobuf over gRPC.
- Cross-team contracts enforced in CI with `buf breaking`, which fails the build on tag reuse or type changes.

### When Not to Use / Pitfalls

- **Public APIs for unknown third parties,** who expect JSON. Offer Protobuf's canonical JSON mapping or gRPC-Gateway/Connect alongside it.
- **Reusing a deleted field's tag.** Old data reinterprets the bytes as the new field. Always mark retired fields `reserved 4; reserved "old_name";`.
- **Changing `int32` to `int64` and assuming safety.** It is wire-compatible, but old readers silently truncate values above 2³¹.
- **Protobuf's JSON mapping uses field *names*.** Renaming a field is safe on the binary wire but breaks JSON consumers.
- **Proto3 default values are invisible.** Without `optional`, you can't tell 0 or "" from "not set."

### Real-World Systems

- **Protocol Buffers:** gRPC, Envoy, Kubernetes (its API objects have a protobuf encoding), Google internally. **Thrift:** Meta services and older Cassandra/HBase client APIs. **Cap'n Proto** (Cloudflare Workers internals) and **FlatBuffers** (Android, games).
- **Buf:** schema linting, breaking-change detection and registry. **Confluent Schema Registry:** supports Protobuf alongside Avro and JSON Schema.

### Related Patterns

- [Avro Writer and Reader Schemas](#avro-writer-and-reader-schemas): drops tags entirely in favor of schema resolution.
- [Forward and Backward Compatibility](#forward-and-backward-compatibility): the rules that tags make possible.
- [Dataflow Through Services](#dataflow-through-services): gRPC is the main transport.
- EIP: Canonical Data Model (see the `enterprise-integration-patterns` skill): shared IDL files often become one.

---

## Avro Writer and Reader Schemas

> **Intent:** Encode values with no tags or names at all, and decode by resolving the *writer's schema* (exactly as encoded) against the *reader's schema* (what the application expects), matching fields by name, so schemas can evolve and even be generated dynamically.

### Problem

Tag-based formats need humans to assign and remember tag numbers, which is fine for hand-written IDLs and awkward when schemas are *generated*, for example from a relational table definition that changes over time. You also want the smallest possible encoding for bulk data files and high-volume streams.

### How It Works

**Schema (Avro IDL or JSON):**

```json
{"type":"record","name":"Person","fields":[
  {"name":"userName","type":"string"},
  {"name":"favoriteNumber","type":"long"},
  {"name":"interests","type":{"type":"array","items":"string"}}
]}
```

**Encoding (23 bytes):** values only, concatenated in schema field order.

```
0a 61 64 61 5f 6c          string: zigzag varint len (5 -> 0x0a), "ada_l"
ae 1c                      long: zigzag varint(1815) -> 3630 -> ae 1c
04                         array block: count 2 (zigzag -> 0x04)
   08 6d 61 74 68          len 4 -> 0x08, "math"
   0e 65 6e 67 69 6e 65 73 len 7 -> 0x0e, "engines"
00                         end of array blocks
```

Nothing in the bytes says which field is which, or even that `0a` is a length. Decoding is only possible with the **exact writer's schema**. A nullable field is a union `["null","long"]`, which adds a one-byte branch index per value.

**Schema resolution.** The decoder walks the writer's schema to parse the bytes and maps each field to the reader's schema *by name*:

```mermaid
flowchart LR
  B[bytes] --> W[Writer schema v1<br/>userName, favoriteNumber, interests]
  W -->|match by name| R[Reader schema v2<br/>userName, interests, email default null]
  W -. "favoriteNumber: not in reader -> skip" .-> X((ignored))
  R -. "email: not in writer -> use default" .-> D((null))
```

- A field in the writer's schema but not the reader's is skipped.
- A field in the reader's schema but not the writer's is filled from the reader's **default**. With no default, resolution fails.
- Field order can differ. Types may be *promoted* (int→long→float→double, string↔bytes).
- Renames work through `aliases` in the reader's schema. Enums can declare a `default` symbol for unknown values (Avro 1.9+).

**How the reader finds the writer's schema:**

1. **Object container files** (`.avro`) put the schema once in the file header, followed by millions of records. Hadoop- and Spark-era data lakes rely on this.
2. **Databases with per-record versioning** prefix each record with a schema version number and keep a version-to-schema table.
3. **Network connections** negotiate the schema once at connection setup (Avro RPC).
4. **A schema registry,** the dominant pattern for streams. With Confluent's wire format, each Kafka message is `0x00` (magic byte) + a 4-byte schema ID + the Avro body. The producer registers the schema (if new) and caches the ID; consumers fetch the schema by ID and cache it. The registry *enforces a compatibility mode* (BACKWARD, FORWARD, FULL, their `_TRANSITIVE` forms, or NONE) on each new version of a subject, so an incompatible schema is rejected at registration, before any producer can publish with it.

**Dynamic schemas.** Because there are no tags, you can generate an Avro schema from a database table (one record per table, one field per column), dump the table, and regenerate the schema after an `ALTER TABLE`. Name-based resolution handles the change. Kafka Connect source connectors and Debezium (with the Avro converter) do exactly this.

### Tradeoffs

| | Avro | Protobuf/Thrift |
|---|---|---|
| Size | Smallest (no tags) | Slightly larger (1 B key per field) |
| Decode without writer schema | Impossible | Possible, with unknown fields skipped |
| Generated schemas | Natural | Tag assignment is a manual burden |
| Code generation | Optional (GenericRecord works) | Typical, and required for ergonomic use |
| Infrastructure | Needs schema distribution (registry or file header) | `.proto` files in repo |
| Rename | Aliases (reader side) | Free on binary wire |

### Proper Use Cases

- Kafka topics with Confluent or Apicurio Schema Registry, enforcing `BACKWARD_TRANSITIVE` so that new consumers can read the topic's entire retained history.
- CDC pipelines: Debezium emits Avro whose schemas are derived from source tables, so a DDL change automatically produces a new registered version.
- Data-lake ingest landing `.avro` container files, which are self-describing, splittable and compressed per block, before conversion to Parquet.
- Hadoop and Spark jobs exchanging intermediate datasets in which schemas are produced by code rather than humans.
- Iceberg's metadata (manifest files are Avro). Iceberg also assigns stable **field IDs** to table columns, borrowing the tag idea so that renames and reorders are safe in Parquet data files.

### When Not to Use / Pitfalls

- **Messages without a schema reference.** Raw Avro bytes on a topic with no ID or header can't be decoded once the producer's schema changes, or if you guess wrong.
- **Adding fields without defaults,** which silently breaks backward compatibility. Registries catch this only if compatibility checking is enabled.
- **Non-transitive compatibility.** Each step v1→v2→v3 is compatible but v1→v3 isn't, so long-retention topics need the `_TRANSITIVE` modes.
- **Schema registry as a single point of failure.** Producers and consumers cache IDs, but a cold-start consumer can't decode anything while the registry is down.
- **Unions with records** produce awkward generated code and JSON encodings.

### Real-World Systems

- **Apache Avro:** container files and schema resolution. **Confluent Schema Registry**, **Apicurio**, **AWS Glue Schema Registry** and **Karapace:** registries with compatibility enforcement.
- **Kafka Connect, Debezium, Flink and Spark** Avro formats, and **Iceberg** manifests.
- **Parquet** can be written from Avro schemas (`parquet-avro`).

### Related Patterns

- [Schema-Based Binary Encoding](#schema-based-binary-encoding): the tag-based alternative.
- [Forward and Backward Compatibility](#forward-and-backward-compatibility): registry modes formalize it.
- [Change Data Capture](11-stream-processing.md#change-data-capture): a major producer of dynamically generated schemas.
- [Message-Passing Dataflow](#message-passing-dataflow): registries sit beside brokers.
- EIP: Format Indicator (see the `enterprise-integration-patterns` skill): the 5-byte registry header is one.

---

## Forward and Backward Compatibility

> **Intent:** Evolve data formats so that new code can read data written by old code (backward compatibility) *and* old code can read data written by new code (forward compatibility), allowing old and new versions to run side by side.

### Problem

You cannot upgrade everything at once. Server-side code ships through **rolling upgrades**, one node at a time, to avoid downtime. Client-side code updates whenever users choose, and some never do. Stored data stays in whatever version wrote it. Throughout any of these transitions, both directions of data flow happen at once.

### How It Works

**Definitions:**

- **Backward compatible:** newer code can read data written by older code. This is usually easy, because the new code knows about the old format.
- **Forward compatible:** older code can read data written by newer code. This is harder, because old code must tolerate things it has never seen, ignoring unknown fields and handling unknown enum values.

**A rolling upgrade, step by step** (3 nodes, v1 → v2, where v2 adds a field `email`):

```
t0  [A:v1] [B:v1] [C:v1]   all write v1 records
t1  [A:v2] [B:v1] [C:v1]   A writes {.., email}. B, C read it: need FORWARD compat
t2  [A:v2] [B:v2] [C:v1]   C still reads v2 writes. A, B read old v1 rows: need BACKWARD compat
t3  [A:v2] [B:v2] [C:v2]   done, but v1-written data persists on disk indefinitely
    (roll back B at t2.5?  then v1 code reads v2 data again: FORWARD compat)
```

Any rollback requires forward compatibility, so "full" compatibility (both directions) is what makes a deploy safely reversible.

**What each format needs:**

- **Tags (Protobuf/Thrift):** add fields with new tags. Old code skips unknown tags, which gives forward compatibility; new code sees missing fields as default or unset, which gives backward compatibility. Never reuse or renumber tags. A new field can't be `required`, and you can only remove fields that are optional, reserving their tag afterwards.
- **Avro:** add or remove only fields that have defaults. Resolution by name handles the rest.
- **JSON (with or without a schema):** readers must ignore unknown properties (the "tolerant reader," or Postel's law applied to data). Closed schemas (`additionalProperties: false`) break forward compatibility.

**Breaking changes with expand/contract (parallel change).** Suppose you want to rename `userName` to `handle`:

1. *Expand:* add `handle` (new tag or field with a default). Writers write both; readers prefer `handle` and fall back to `userName`.
2. *Migrate:* backfill old records, and wait until no running code or retained data depends on `userName` alone.
3. *Contract:* stop writing `userName`, then remove it and reserve its tag and name.

Each step is individually compatible, so the change spans at least two or three deploys. That isn't a mistake; it is the cost of zero-downtime evolution.

**Registry compatibility modes** (Confluent terminology):

| Mode | New schema can read… | Upgrade order |
|---|---|---|
| BACKWARD | data written with the previous schema | Consumers first |
| FORWARD | (old schema can read data from new) | Producers first |
| FULL | both | Any order |
| *_TRANSITIVE | …against *all* earlier versions, not just the latest | Needed for long retention / replay |

### Tradeoffs

- Discipline costs velocity: multi-step migrations, reserved tags, defaults everywhere, and fields you can never make required.
- Full transitive compatibility is the safest mode and the most restrictive. Teams often settle on BACKWARD for event streams, because consumers upgrade first, and FULL for shared databases.
- A versioned endpoint or topic (`/v2`, `orders.v2`) avoids evolution constraints by forking, at the price of running both versions and migrating consumers.

### Proper Use Cases

- Zero-downtime Kubernetes rolling deployments of services that share a database or topic.
- Mobile apps with a long tail of old versions calling the same API, where forward compatibility of responses is non-negotiable.
- Event-sourced systems that replay years of events through current code. These need backward compatibility against every historical version (transitive).
- Canary releases and fast rollback, which require forward compatibility so that the rolled-back version can read what the canary wrote.
- Multi-region deployments that upgrade one region at a time while replicating data between them.

### When Not to Use / Pitfalls

- **Forgetting the rollback case.** A migration that adds a column and immediately writes data old code can't parse makes rollback impossible.
- **Enums.** Adding a value is backward compatible but breaks old readers that exhaustively `switch` or (with Avro, without an enum default) fail to decode. Always handle "unknown."
- **Semantic changes with identical syntax,** such as changing `price` from dollars to cents. No schema checker will catch it, so use a new field.
- **Testing only new↔new.** Add consumer-driven contract tests (Pact) or registry checks that exercise old↔new combinations.

### Real-World Systems

- **Confluent, Apicurio and AWS Glue registries:** compatibility enforcement per subject. **Buf:** `buf breaking` against the main branch.
- **Kubernetes API versioning:** multiple served versions with conversion webhooks and a storage version. **Stripe:** date-based API versions with request/response transformers per version.
- **Pact:** contract testing between consumer and provider versions.

### Related Patterns

- [Dataflow Through Databases](#dataflow-through-databases): data outlives code, so backward compatibility is permanent.
- [Dataflow Through Services](#dataflow-through-services): servers upgrade first; clients lag.
- [Avro Writer and Reader Schemas](#avro-writer-and-reader-schemas): resolution is compatibility made explicit.
- [Maintainability Principles](01-reliability-scalability-maintainability.md#maintainability-principles): evolvability is one of them.
- [Event Sourcing](11-stream-processing.md#event-sourcing): replay demands transitive backward compatibility.

---

## Dataflow Through Databases

> **Intent:** Treat writing to a database as sending a message to your future self (and to other processes), and design encodings and migration practices on the assumption that every stored record may be read by older and newer code than wrote it.

### Problem

In a database, *data outlives code*. A row written five years ago by a since-deleted service version is still there. During a rolling upgrade, a value written by v2 may be read *and rewritten* by v1. Because v1 doesn't know about v2's new fields, it can silently destroy them.

### How It Works

**The lost-field problem:**

```mermaid
sequenceDiagram
  participant N as App v2 (new)
  participant DB as Database
  participant O as App v1 (old)
  N->>DB: write {id:7, name:"Ada", email:"ada@x.io"}
  O->>DB: read id=7
  DB-->>O: {name, email, ...}
  Note over O: decodes into User model (no email field) <br/>email discarded
  O->>DB: write {id:7, name:"Ada L."}  (full-record overwrite)
  Note over DB: email is gone
```

The encoding format may preserve unknown fields (Protobuf ≥3.5, Avro generic records), but the application usually decodes into a typed model object and re-encodes from it, so the unknown data is lost *at the application layer*. Mitigations:

- **Partial updates.** Write only the fields you changed (`UPDATE … SET name=?`, MongoDB `$set`, JSON Merge Patch, DynamoDB `UpdateExpression`) rather than read-modify-write of the whole object.
- **Preserve unknowns.** Keep an "extra fields" bag in the model (Jackson `@JsonAnySetter`, Protobuf's retained unknown fields) and write it back.
- **Optimistic concurrency** with version columns, which at least detects that someone else wrote a newer record.
- **Deploy order.** Make sure no v1 writer remains before v2 starts populating the new field (expand/contract, with a feature flag gating writes).

**Schema migrations.** Relational databases do let you change the schema, but rewriting a large table is expensive. Most engines make common changes metadata-only and resolve old rows lazily at read time, much as an Avro reader fills in defaults:

- PostgreSQL 11+ adds a column with a constant default instantly, with the default applied to existing rows on read. MySQL 8.0 has `ALGORITHM=INSTANT` for adding columns. Dropping a column is likewise metadata-only in PostgreSQL and in MySQL 8.0.29+.
- Changing a type or adding `NOT NULL` usually still rewrites or scans the table. Online schema change tools (gh-ost, pt-online-schema-change, pgroll and Reshape's expand/contract views) do it incrementally.

**Archival and snapshots.** A backup or warehouse export is written in one go, so encode it consistently with the *latest* schema (for example, as an Avro container file or Parquet) rather than preserving the mix of historical versions.

### Tradeoffs

- Lazy migration (defaults on read) is cheap and instant, but the database permanently carries multiple physical row formats and the read path must handle them.
- Eager migration (rewrite the table) gives clean data at a cost in I/O, locks or replication lag, and needs online tooling.
- Partial-update APIs avoid lost fields but complicate application code and caches that hold whole objects.

### Proper Use Cases

- Adding a nullable column to a 2B-row PostgreSQL table during business hours with `ALTER TABLE … ADD COLUMN … DEFAULT …`, which is metadata-only.
- Document stores (MongoDB, DynamoDB) holding several schema versions at once, with a `schemaVersion` field and read-time upcasting in the repository layer.
- Storing Protobuf blobs in a key-value store, where unknown-field retention lets older services pass newer data through intact.
- Renaming a column with zero downtime by expand/contract: add the new column, dual-write, backfill, switch reads, then drop the old one.
- Exporting nightly snapshots to Parquet on S3, normalized to the current schema for analysts.

### When Not to Use / Pitfalls

- **ORMs that save whole entities** while old and new versions coexist cause the lost-field bug.
- **Shared databases as an integration point between teams.** Every schema change becomes a cross-team compatibility negotiation. This is the Shared Database (see the `enterprise-integration-patterns` skill) anti-pattern.
- **Blocking DDL.** Some `ALTER`s take an exclusive lock and stall all traffic behind them. Always check what lock a migration takes and set `lock_timeout`.
- **Assuming "the migration ran, so all data is new."** Replicas, backups, caches and CDC streams still contain old-format data.

### Real-World Systems

- **PostgreSQL** and **MySQL 8** instant column addition. **gh-ost**, **pt-osc**, **pgroll**, **Liquibase/Flyway** migrations. **Vitess**/**PlanetScale** online DDL with deploy requests.
- **MongoDB** schema-versioning pattern. **DynamoDB** and **Cassandra** additive schemas.
- **Protobuf in Spanner** columns (`PROTO` type) and in Bigtable cells.

### Related Patterns

- [Forward and Backward Compatibility](#forward-and-backward-compatibility): the rules this applies over a long time horizon.
- [Schema-on-Read vs Schema-on-Write](02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write): lazy migration is schema-on-read.
- [Change Data Capture](11-stream-processing.md#change-data-capture): turns database writes into a stream that carries the same evolution problem.
- [Preventing Lost Updates](07-transactions.md#preventing-lost-updates): the concurrency cousin of the lost-field problem.

---

## Dataflow Through Services

> **Intent:** Exchange encoded requests and responses over the network between clients and services (REST or RPC), evolving each API so that independently deployed services remain compatible, without pretending that a remote call is a local one.

### Problem

Service-oriented and microservice architectures exist to let teams deploy independently, which means old and new versions of clients and servers are always talking to each other. RPC frameworks have long tried to make remote calls look like local function calls, and that abstraction leaks in ways that cause outages.

### How It Works

**Two styles:**

| | REST (resource-oriented HTTP) | RPC (gRPC, Thrift, Connect, JSON-RPC) |
|---|---|---|
| Model | Resources + uniform verbs (GET/PUT/POST/DELETE) | Named procedures with typed messages |
| Encoding | Usually JSON; content negotiation | Protobuf/Thrift (binary), JSON optional |
| Contract | OpenAPI (optional) | IDL required, codegen |
| Tooling | curl, browsers, caches, proxies | grpcurl, generated stubs, reflection |
| Strengths | Public APIs, cacheability, discoverability | Internal performance, streaming, strong typing |
| Evolution | Add fields; version in URL, header or date | Tag rules; add RPCs and fields |

SOAP/WSDL was the earlier XML-based RPC stack. It was heavily standardized and painful across vendors, and it has largely been replaced by the above.

**Why remote calls aren't local calls** (the fallacies of location transparency):

1. **Outcomes can be unknown.** A local call returns or throws. A network call can time out with *no information* about whether the server executed it.
2. **Retries cause duplicates.** Retrying a timed-out "charge card" may charge twice unless the operation is **idempotent**, for example through a client-generated idempotency key the server deduplicates on.
3. **Latency is variable and large.** Nanoseconds locally, milliseconds remotely, and unbounded under congestion or GC pauses on the far side. Chatty APIs that are harmless in-process become N+1 disasters.
4. **Pass by value only.** You can't pass pointers or large in-memory objects; everything is encoded, which costs CPU and bandwidth for big payloads.
5. **Type systems differ across languages.** JavaScript's 2⁵³ integer limit, nullable versus optional, enum handling.
6. Plus the classic **fallacies of distributed computing**: the network is reliable, latency is zero, bandwidth is infinite, the network is secure, topology doesn't change, there is one administrator, transport cost is zero, the network is homogeneous.

Good RPC frameworks embrace the difference: explicit deadlines propagated across hops (gRPC deadlines), status codes that distinguish retryable failures, futures and streams, and retry budgets with jitter.

**Evolution rule of thumb.** Assume servers are upgraded before clients. Then *requests* need backward compatibility (new server reads old client requests) and *responses* need forward compatibility (old client reads new server responses). For public APIs you don't control the clients at all, so breaking changes need a new version maintained in parallel, often for years:

- URL versioning (`/v2/orders`), an `Accept`/custom header, or date-pinned versions per account (Stripe's model, where the server transforms responses back to each client's pinned version).

**Service discovery and middleboxes.** Load balancers, service meshes (Envoy, Linkerd) and API gateways add retries, timeouts, mTLS and routing, which is further evidence that the call is not local.

### Tradeoffs

- RPC with binary IDL is faster and type-safe, but harder to debug and less accessible to arbitrary clients. REST/JSON is the reverse.
- Synchronous request/response couples availability: if the callee is down, so is the caller, and deep call graphs multiply the tail latencies (see [Percentile Latency](01-reliability-scalability-maintainability.md#percentile-latency)).
- Running API versions side by side costs ongoing maintenance in exchange for freedom to evolve.

### Proper Use Cases

- Internal microservices on gRPC with Protobuf, deadlines and generated clients, with `buf breaking` gating changes.
- A public REST/JSON API described by OpenAPI, with additive changes only within a major version and SDKs generated per language.
- Payments and order-placement endpoints that require an `Idempotency-Key` header, so client retries after timeouts are safe.
- Browser-to-backend calls with Connect or gRPC-Web where typed contracts are wanted without a proxy translation layer.
- Backend-for-frontend aggregation over GraphQL, where clients request only the fields they need and deprecations are tracked per field.

### When Not to Use / Pitfalls

- **Long synchronous call chains** for work that can be asynchronous. Use messaging instead.
- **Retries without idempotency or backoff,** which cause duplicate side effects and retry storms that turn a blip into an outage.
- **No deadlines.** One slow dependency exhausts every upstream thread pool.
- **Distributed transactions over RPC** (two-phase commit across services). Prefer sagas or log-based coordination.
- **Treating gRPC's generated stub as a local method,** with loops of tiny calls. Batch or stream instead.

### Real-World Systems

- **gRPC** (HTTP/2, Protobuf, streaming, deadlines), **Connect RPC**, **Apache Thrift**, **Finagle**, **Twirp**.
- **OpenAPI/Swagger** REST ecosystems, **GraphQL** (Apollo, federation), and **Stripe** (idempotency keys plus date-based versioning).
- **Envoy**, **Istio** and **Linkerd** service meshes.

### Related Patterns

- [Timeouts and Failure Detection](08-trouble-with-distributed-systems.md#timeouts-and-failure-detection): why a timeout gives you no answer.
- [Partial Failure](08-trouble-with-distributed-systems.md#partial-failure): the root of the location-transparency problem.
- [End-to-End Argument](12-future-of-data-systems.md#end-to-end-argument): idempotency must be end to end.
- EIP: Remote Procedure Invocation (see the `enterprise-integration-patterns` skill): the integration-style view.
- EIP: Request-Reply (see the `enterprise-integration-patterns` skill): RPC semantics over messaging.

---

## Message-Passing Dataflow

> **Intent:** Send encoded messages asynchronously through an intermediary (a message broker) or directly between actors, decoupling sender from receiver in time, location and deployment, while still evolving message formats compatibly.

### Problem

Synchronous RPC ties the sender's availability and latency to the receiver's. You often want the sender to fire a message and move on, with the system buffering when consumers are slow or down, redelivering after crashes, and fanning out to several consumers. All of this has to keep working while producers and consumers are upgraded on different schedules.

### How It Works

**Message brokers:**

```
producer v2 --(Avro, schemaId=17)--> [ topic: orders, partitions 0..11 ] --> consumer group "billing" v1
                                            |                            --> consumer group "search"  v2
                                     schema registry: id 17 = Order v2
```

- **Buffering:** absorbs load spikes and consumer outages.
- **Redelivery:** a consumer that crashes before acknowledging gets the message again (at-least-once delivery), so consumers must be idempotent.
- **Decoupling:** the producer doesn't need the consumer's address or even its existence (publish/subscribe), and new consumers can be added without touching the producer.
- **One-way:** replies, when needed, go over a separate channel identified by a correlation ID.

Brokers generally don't impose an encoding. A message is bytes plus headers, so compatibility depends on the [format](#schema-based-binary-encoding) and the [registry](#avro-writer-and-reader-schemas) you choose. **Republishing pitfall:** a consumer that reads a message, transforms it and publishes to another topic must carry through fields it doesn't recognize. Otherwise it is the [lost-field problem](#dataflow-through-databases) again, at pipeline scale.

**Distributed actor frameworks.** The actor model handles concurrency with isolated actors that own private state and communicate only through asynchronous messages, so no locks are needed. A distributed actor framework spreads actors across nodes and routes messages transparently. Location transparency works *better* here than in RPC, because the model already assumes messages can be lost or delayed and actors already handle that. The encoding issue remains: during a rolling upgrade of the cluster, a v2 node sends messages to a v1 node, so message formats need forward and backward compatibility exactly as with RPC.

- **Akka / Apache Pekko** (JVM): Java serialization by default in old versions, which was disabled by default from Akka 2.6 in favor of Jackson, Protobuf or other explicit serializers. Akka moved to a source-available (BSL) license in 2022, and the Apache Pekko fork continues under Apache 2.0.
- **Microsoft Orleans** (.NET): "virtual actors" (grains) activated on demand. Its serializer supports version-tolerant types, and it can host multiple grain interface versions during upgrades.
- **Erlang/OTP and Elixir:** processes send Erlang terms (External Term Format). Hot code loading lets two versions of a module run at once, but changing the shape of a record or tuple across a cluster upgrade still takes careful staging.

**Durable execution.** Engines such as Temporal and Restate persist a workflow's event history and replay it through workflow code after a crash. A code change that alters the sequence of steps breaks replay of in-flight workflows, so they provide explicit versioning APIs (`GetVersion`/patching). This is the same evolution problem in a new form.

### Tradeoffs

| | Broker messaging | Actors | RPC |
|---|---|---|---|
| Coupling in time | None (buffered) | Low (mailbox) | Full |
| Delivery | At-least-once typical | At-most-once by default | Caller retries |
| Ordering | Per partition/queue | Per sender–receiver pair | Per call |
| Operational cost | Broker cluster + registry | Cluster membership, serialization config | Discovery, LB |
| Debuggability | Harder (async, many hops) | Harder | Easiest |

### Proper Use Cases

- Order-placed events on Kafka feeding billing, inventory, search indexing and analytics independently, with Avro and a BACKWARD-compatible registry subject.
- Work queues on RabbitMQ or SQS for email sending, image resizing or report generation, with idempotent consumers and dead-letter queues.
- An Orleans-based game backend in which each player and match is a grain that holds state in memory, with message contracts versioned across rolling deploys.
- Akka/Pekko cluster sharding for per-device IoT state, with Protobuf-serialized messages so mixed-version clusters keep working.
- Durable order-fulfilment workflows in Temporal that span days, with versioned workflow code.
- Cross-service integration via the transactional outbox: write the event to an outbox table in the same DB transaction, and relay it to the broker with CDC.

### When Not to Use / Pitfalls

- **When the caller needs an immediate answer** to proceed (authorization checks, price quotes). Messaging adds latency and complexity, so use RPC.
- **Assuming exactly-once delivery.** Design for duplicates and reordering. See [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing).
- **Default native serialization in actor systems,** which breaks the first rolling upgrade and opens deserialization exploits.
- **Schema-less JSON on shared topics,** where any producer can break every consumer at any time.
- **Dual writes** (DB commit, then broker publish) without an outbox, which leave the two out of sync after crashes.

### Real-World Systems

- **Brokers:** Kafka (KRaft mode; ZooKeeper removed in 4.0), Redpanda, Pulsar, RabbitMQ, ActiveMQ/Artemis, NATS JetStream, Amazon SQS/SNS, Google Pub/Sub.
- **Registries:** Confluent Schema Registry, Apicurio, AWS Glue Schema Registry.
- **Actors:** Akka, Apache Pekko, Microsoft Orleans, Erlang/OTP, Elixir, Proto.Actor, Ray actors.
- **Durable execution:** Temporal, Restate, AWS Step Functions.

### Related Patterns

- [Log-Based Message Brokers](11-stream-processing.md#log-based-message-brokers): Kafka-style brokers in depth.
- [Change Data Capture](11-stream-processing.md#change-data-capture): the outbox relay.
- [Avro Writer and Reader Schemas](#avro-writer-and-reader-schemas): registries make broker messages evolvable.
- EIP: Messaging (see the `enterprise-integration-patterns` skill): the integration-style view.
- EIP: Idempotent Receiver (see the `enterprise-integration-patterns` skill): required for at-least-once delivery.

---

## Schema Evolution Rules Cheat Sheet

"Backward" means new readers can read old data. "Forward" means old readers can read new data. "Full" means both. JSON Schema compatibility depends on the **content model**: *open* (additional properties allowed, the default) or *closed* (`additionalProperties: false`).

| Change | Protobuf | Avro | JSON Schema |
|---|---|---|---|
| Add optional field | **Full.** Use a new tag; old readers skip it | **Full** *only with a default*; without one it is forward only | Open: **Full**. Closed: backward only (old readers reject the new property) |
| Add required field | Proto2 `required`: **Forward only** (new readers reject old data that lacks it); avoid. Proto3 has no `required` | Field without default: **Forward only** (new reader can't read old data) | **Forward only.** Old data fails the new `required` |
| Remove optional field | **Full**, if you `reserved` the tag *and* name | **Full** if the removed field had a default; otherwise backward only | Open: **Full**. Closed new schema: **Forward only** (new readers reject old data that still contains the property) |
| Remove required field | Proto2: **Backward only** (old readers reject new data that lacks it) | Field without default: **Backward only** | **Backward only.** Old readers still require it |
| Rename field | Binary: **Full** (names aren't on the wire). JSON mapping and text format: **Unsafe** | Reader `aliases`: **Backward only**. Without aliases: **Unsafe** | **Unsafe.** Use expand/contract |
| Change tag number / field ID | **Unsafe**, always | N/A (no tags) | N/A |
| Reuse a retired tag or name | **Unsafe.** Old bytes are misread | **Unsafe** if types or semantics differ | **Unsafe** semantically |
| Reorder fields | **Full** | **Full** (resolved by name) | **Full** |
| Widen int (32→64) | `int32`→`int64`: wire-compatible, but old readers **truncate**. `sint`↔`int`: **Unsafe** (zigzag) | `int`→`long`/`float`/`double`: **Backward only** (promotion is reader-side) | `integer`→`number`: **Backward only** |
| Narrow type | **Unsafe** (truncation) | **Unsafe** | **Unsafe** |
| `string` ↔ `bytes` | Wire-compatible if the bytes are valid UTF-8 | **Full** (promotion both ways) | N/A (JSON has no bytes; base64 strings) |
| Single value → list | Non-packed scalars/messages: **mostly safe** (old reader keeps the last element). Packed: risky | **Unsafe** (`T` → `array<T>` isn't a promotion) | **Unsafe** unless `oneOf [T, array<T>]` |
| Make field nullable | Use `optional`/wrapper types: **Full** for presence | `T` → `["null", T]`: **Backward** (the reader union contains the writer type). Old readers break on nulls | `type: [T, "null"]`: **Backward only** |
| Add enum value | Proto3 open enums: **Full** (unknown values preserved as ints). Proto2 closed enums: unknown values go to the unknown-field set | **Backward only**, unless the enum declares a `default` symbol (then Full) | **Backward only.** Old `enum` lists reject it |
| Remove enum value | **Unsafe** for old data; `reserved` the number | **Forward only** (new readers fail on old data using the symbol), unless the reader's enum has a `default` | **Forward only** |
| Add a union / `oneof` branch | Adding a new field to a `oneof`: forward-risky (old code sees "none set"). Moving existing fields into a `oneof`: **Unsafe** | **Backward only** (new reader union is a superset) | `oneOf`/`anyOf` widening: **Backward only** |
| Change default value | Proto2: **Unsafe** (defaults aren't on the wire, so readers disagree). Proto3: fixed zero defaults | **Full** syntactically, but old and new readers fill different values for missing data | Annotation only; no compatibility effect |

**Practical rules that cover about 90% of cases:**

1. Only *add* optional fields that have defaults, and never make a new field required.
2. Never reuse or renumber tags. `reserved` every removed tag and name (Protobuf), and keep field IDs stable (Iceberg).
3. Readers must ignore unknown fields and handle unknown enum values. Avoid closed JSON Schemas on anything that crosses a deploy boundary.
4. Rename and retype through expand/contract, never in place.
5. Enforce the rules mechanically with `buf breaking`, schema registry compatibility modes (`*_TRANSITIVE` for replayable logs) or contract tests, because code review alone misses these changes.

---
[← Back to Overview](00-overview.md)
