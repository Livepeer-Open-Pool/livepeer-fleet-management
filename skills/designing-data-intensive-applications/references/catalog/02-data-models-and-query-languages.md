# Data Models and Query Languages

A data model is the most consequential abstraction in a software system. It decides how you think about the problem, which operations are cheap, which are awkward, and which invariants the system can enforce for you. Every layer represents its data in terms of the layer below: application objects become JSON documents, rows, or graph edges, which become bytes on disk, which become electrical charges. This chapter's central question is which representation to choose for the application layer (relational, document, or graph), and how the query language that comes with each model shapes what you can ask efficiently. The answer is mostly decided by the shape of your relationships: one-to-many trees, many-to-one references, or dense many-to-many networks.

**Patterns in this file:**

- [Relational Model](#relational-model)
- [Document Model](#document-model)
- [Property Graph Model](#property-graph-model)
- [Triple Store Model](#triple-store-model)
- [Declarative Queries](#declarative-queries)
- [Schema-on-Read vs Schema-on-Write](#schema-on-read-vs-schema-on-write)
- [Normalization vs Denormalization](#normalization-vs-denormalization)
- Closing: [Choosing a Data Model](#choosing-a-data-model)

---

## Relational Model

> **Intent:** Represent data as relations (unordered sets of tuples) and let a query optimizer, rather than the application, choose how to reach it.

### Problem

Before the relational model, databases exposed their physical structure. IBM's IMS (late 1960s) used the **hierarchical model**: every record had exactly one parent, forming a tree. That fit one-to-many data well but could not express many-to-many relationships without duplicating records or bolting on special-case links.

The **network model**, standardized by the CODASYL committee around 1970, generalized trees to graphs: a record could have many parents, linked by pointers. To reach a record, application code followed an **access path** from a root record along chains of links, maintaining a "current position" cursor as it went:

```
CODASYL-style navigation (imperative, application-owned access paths)

  FIND Customer WHERE name = 'Acme'          -> cursor at Customer
  FIND FIRST Order WITHIN Customer-Orders    -> cursor at Order 1
  loop:
    FIND OWNER WITHIN Product-OrderLines     -> hop to Product
    ...
    FIND NEXT Order WITHIN Customer-Orders
```

Queries were programs. If the data had no link along the path you wanted, you could not ask the question efficiently, and if the schema changed to add a new path, the navigation code had to be rewritten. Programmers had to keep the full topology of the database in their heads.

### How It Works

Edgar Codd's 1970 proposal replaced navigation with a mathematical model:

- **Relations** (tables) are sets of **tuples** (rows) with named, typed **attributes** (columns). Rows have no inherent order and no physical pointers between them.
- Relationships are expressed by **values**: a foreign key column holds the primary key of another row. Any column can be joined against any other compatible column, not only predeclared links.
- Queries are expressed in a **declarative** language (relational algebra, then SQL) that says *what* result is wanted. The **query optimizer** chooses the access path: which index to use, join order, and join algorithm (nested loop, hash, merge).
- **Indexes** are declared separately from queries. Adding an index changes performance, never results, and existing queries benefit automatically.

```
 Application:   SELECT p.name, SUM(l.qty)
                FROM customers c JOIN orders o ON o.customer_id = c.id
                JOIN order_lines l ON l.order_id = o.id
                JOIN products p ON p.id = l.product_id
                WHERE c.name = 'Acme' GROUP BY p.name;
                             |
                             v
 Optimizer:     uses statistics (row counts, histograms, distinct values) to cost
                candidate plans, e.g. index lookup on customers.name -> hash join
                orders -> index nested loop order_lines -> hash join products
                             |
                             v
 Storage:       B-trees, heap pages, buffer pool (invisible to the query author)
```

The key insight is that a general-purpose optimizer, written once by database specialists, beats hand-written navigation code written by every application team, and it keeps adapting as data volumes and indexes change.

### Tradeoffs

- **Strengths:** arbitrary joins; strong integrity (foreign keys, unique and check constraints); mature transactions; one model supports many access patterns, including ones not foreseen at design time.
- **Object-relational impedance mismatch:** application code works with nested objects, while tables are flat. An ORM translates between them, but the translation leaks: N+1 queries, awkward mapping of inheritance and polymorphism, and one-to-many data spread over several tables that must be reassembled with joins or multiple queries.
- **Schema rigidity** is a cost and a benefit (see [Schema-on-Read vs Schema-on-Write](#schema-on-read-vs-schema-on-write)).
- **Horizontal scaling** of arbitrary joins and multi-row transactions is hard, though NewSQL systems narrowed this gap considerably.

### Proper Use Cases

- Order management, billing, and accounting, where many-to-one references (customer, product, currency) and cross-entity invariants dominate.
- Inventory and reservation systems that need multi-row transactions and constraints such as "seats sold never exceed capacity".
- Back-office and admin tools whose reporting needs are unknown up front and benefit from ad hoc joins.
- Multi-tenant SaaS with a well-understood core schema plus a JSONB column for per-tenant custom fields.
- Any system of record where correctness of relationships matters more than read latency on one access pattern.

### When Not to Use / Pitfalls

- **Forcing deeply nested, self-contained aggregates** (a configuration tree, a form submission with arbitrary sections) into a dozen tables purely for normalization's sake.
- **Entity-attribute-value tables** used to fake schemalessness: they defeat the optimizer, constraints, and types. Use a JSON column instead.
- **Treating the ORM as the model.** Design the schema for the data and its queries; let the ORM adapt.
- **Highly connected, variable-depth traversals** (social graphs, network topology) are expressible with recursive CTEs but are clumsy and often slow.

### Real-World Systems

- **PostgreSQL, MySQL/InnoDB, SQLite, SQL Server, Oracle**: the mainstream relational engines.
- **Spanner, CockroachDB, TiDB, YugabyteDB**: distributed relational (NewSQL) with SQL and serializable or snapshot transactions.
- **Snowflake, BigQuery, ClickHouse, DuckDB**: relational analytics engines over columnar storage.
- **IMS** still runs on mainframes; its hierarchical model resurfaces in document databases and XML.

### Related Patterns

- [Declarative Queries](#declarative-queries): the query side of the relational bargain.
- [Normalization vs Denormalization](#normalization-vs-denormalization): how to lay out relations.
- [B-Trees](03-storage-and-retrieval.md#b-trees): the index structure most relational engines rely on.
- [ACID Transactions](07-transactions.md#acid-transactions): the guarantee that historically came bundled with the model.
- EIP: Shared Database (see the `enterprise-integration-patterns` skill): the relational database used as an integration mechanism.

---

## Document Model

> **Intent:** Store each self-contained aggregate as one nested document (JSON/BSON), so that the data's tree structure and its storage layout match the application's objects.

### Problem

Much application data is a tree of one-to-many relationships owned by a single root. A purchase order has line items, each line item has adjustments, and the order has one shipping address and several payment attempts. In a normalized relational schema, that becomes five or six tables. Loading one order means either several queries or one multi-way join that repeats parent columns for every child row, and then reassembly into objects in application code. This is the **object-relational impedance mismatch** at its most visible: the application thinks in one object, the database stores it shredded across tables.

### How It Works

A document stores the whole aggregate together:

```json
{
  "_id": "ord_8812",
  "customer_id": "cus_311",
  "placed_at": "2026-10-02T14:11:09Z",
  "status": "shipped",
  "ship_to": { "line1": "12 Harbor Rd", "city": "Portland", "country": "US" },
  "lines": [
    { "sku": "KB-104", "qty": 1, "unit_price_cents": 12900,
      "adjustments": [ { "type": "coupon", "amount_cents": -1500 } ] },
    { "sku": "CB-USB-C", "qty": 2, "unit_price_cents": 1400 }
  ],
  "payments": [ { "method": "card", "status": "captured", "amount_cents": 14200 } ]
}
```

Three properties follow:

1. **Tree structure is explicit.** One-to-many relationships are nesting, and the document reads like the object it represents.
2. **Storage locality.** The document is stored as one contiguous encoded value (BSON in MongoDB, a JSONB datum in PostgreSQL, compressed out of line once it exceeds roughly 2 KB). Fetching an order is one index lookup and one sequential read, not a join across six B-trees with random I/O. For workloads that almost always need the whole aggregate, this is a large win.
3. **Flexible schema.** Documents in one collection need not share structure, so optional and heterogeneous fields are easy.

**Many-to-one and many-to-many relationships are the weak spot.** `customer_id` and `sku` are references, not nested data: a customer has many orders, and a product appears in many orders. Duplicating the product name into every line item makes renames a mass update; referencing it by ID means a join. Early document databases had weak or no join support, which pushed joins into application code (fetch order, then fetch products by IDs), adding round trips and losing atomicity. This is the same trap the hierarchical model fell into in the 1970s: trees are great until the data stops being a tree.

Locality is not unique to documents. Spanner's interleaved tables store child rows physically next to their parent row, Oracle's multi-table clusters do something similar, and wide-column stores such as Bigtable and Cassandra group data by partition key for the same reason.

### Tradeoffs

| | Document | Relational |
|---|---|---|
| Load whole aggregate | One read, local | Multi-table join |
| Update one nested field | Often rewrites the whole document | Updates one row |
| Many-to-one / many-to-many | Weak; app-side joins or `$lookup` | Native joins |
| Schema flexibility | High (schema-on-read) | Lower (schema-on-write) |
| Cross-document transactions | Supported in modern systems, with costs | Native |
| Deep nesting access | Path expressions; awkward beyond a few levels | Flat |

Large documents carry hidden costs: a small change can rewrite tens of KB, and any document growing without bound (an array of every event ever) eventually hits size limits (16 MB in MongoDB) and degrades performance long before that.

### Proper Use Cases

- Product catalogs where each category has different attributes (shoes have sizes, laptops have CPUs) and pages render one product at a time.
- Content management: articles with nested blocks, embedded media metadata, and per-locale variants, read whole and edited by one author at a time.
- User preferences, feature-flag configurations, and form submissions, all naturally self-contained trees.
- Event payloads and API responses stored as received for later processing.
- Mobile and offline-first apps that sync per-user documents (Couchbase Lite, Firestore), where the document is also the unit of replication and conflict resolution.
- Order history pages where the order is written once, rarely updated, and always read as a whole.

### When Not to Use / Pitfalls

- **Highly interconnected data.** If most screens need to join across entities (social networks, permissions graphs, recommendation data), you will rebuild a relational or graph database in application code.
- **Unbounded arrays.** Comments, followers, or log entries embedded in a parent document grow forever; model them as separate documents with a reference.
- **"Schemaless" as no schema.** There is always an implicit schema in the reading code. Without validation, malformed documents accumulate silently.
- **Denormalized copies without an update path.** Embedding the customer's name in every order is fine only if you decide it is a point-in-time snapshot, or you build a mechanism to update copies.

### Real-World Systems

- **MongoDB**: BSON documents, secondary indexes on nested paths, multi-document ACID transactions since 4.0 (replica sets) and 4.2 (sharded), `$lookup` for joins.
- **PostgreSQL JSONB** and **MySQL JSON**: documents inside a relational engine, with GIN or functional indexes on paths.
- **Couchbase**, **CouchDB**, **Firestore**, **Azure Cosmos DB**, **Amazon DocumentDB**: document stores with varied replication and query models.
- **Elasticsearch**: documents as the unit of indexing and retrieval for search.
- **Spanner interleaving** and **Bigtable/Cassandra** partitions: locality without a document model.

### Related Patterns

- [Relational Model](#relational-model): the counterpart; strong where documents are weak.
- [Normalization vs Denormalization](#normalization-vs-denormalization): embedding is denormalization.
- [Schema-on-Read vs Schema-on-Write](#schema-on-read-vs-schema-on-write): the schema stance most document stores take.
- [Document-Partitioned Secondary Indexes](06-partitioning.md#document-partitioned-secondary-indexes): how document stores index at scale.
- EIP: Document Message (see the `enterprise-integration-patterns` skill): the same self-contained aggregate in transit.

---

## Property Graph Model

> **Intent:** Model data as vertices and directed, labeled edges, each carrying properties, so that variable-length relationship traversals are first-class queries.

### Problem

As many-to-many relationships come to dominate a domain, both documents and tables strain. Questions like "which accounts are within three hops of a known fraudster through shared devices or cards?" or "which services transitively depend on this library?" have no fixed number of joins. In SQL they become recursive CTEs that are verbose and hard for optimizers to plan well, and in a document store they become loops of application-side lookups.

### How It Works

A property graph consists of:

- **Vertices**: unique ID, a set of labels, a map of properties, plus incoming and outgoing edges.
- **Edges**: unique ID, a tail vertex (start), a head vertex (end), a label describing the relationship, and a map of properties.

Any vertex can connect to any other; there is no schema restricting which labels may link. Given a vertex you can efficiently follow edges in either direction, which is the essential operation. A relational encoding makes the structure concrete:

```sql
CREATE TABLE vertices (vertex_id bigint PRIMARY KEY, label text, properties jsonb);
CREATE TABLE edges (
  edge_id bigint PRIMARY KEY,
  tail_vertex bigint REFERENCES vertices, head_vertex bigint REFERENCES vertices,
  label text, properties jsonb);
CREATE INDEX edges_tails ON edges (tail_vertex);
CREATE INDEX edges_heads ON edges (head_vertex);
```

Native graph databases go further with **index-free adjacency**: each vertex record stores direct pointers to its edge records, so a traversal step is a pointer dereference rather than an index probe.

**Cypher example.** A fraud graph with `Account`, `Device`, and `Card` vertices:

```cypher
// Accounts linked to a flagged account within 3 hops via shared devices or cards
MATCH (bad:Account {flagged: true})-[:USED|PAID_WITH*1..6]-(other:Account)
WHERE other <> bad AND NOT other.flagged
RETURN other.id, count(DISTINCT bad) AS flagged_neighbors
ORDER BY flagged_neighbors DESC
LIMIT 50;
```

Each account-to-account hop goes through an intermediate `Device` or `Card` vertex, so three account hops are up to six edges, and `*1..6` expresses that variable length declaratively. A hierarchy query shows the contrast with SQL:

```cypher
// Every component that transitively contains a recalled part
MATCH (c:Component)-[:CONTAINS*1..]->(p:Part {recalled: true})
RETURN DISTINCT c.sku;
```

```sql
WITH RECURSIVE contains_recalled(sku) AS (
  SELECT e.tail_sku FROM bom_edges e
  JOIN parts p ON p.sku = e.head_sku WHERE p.recalled
  UNION
  SELECT e.tail_sku FROM bom_edges e
  JOIN contains_recalled r ON e.head_sku = r.sku
)
SELECT sku FROM contains_recalled;
```

Both compute the same fixpoint. The Cypher version states the pattern; the SQL version spells out the iteration.

Standardization caught up after 2017: **GQL** (ISO/IEC 39075) was published in 2024 as a standalone graph query language heavily influenced by Cypher, and **SQL/PGQ** (part of SQL:2023) lets you define a property graph view over ordinary tables and query it with `GRAPH_TABLE ( ... MATCH ... )` inside SQL.

### Tradeoffs

- **Strengths:** variable-depth traversals, path queries, and heterogeneous relationships are natural; the schema evolves by adding new labels without migrations.
- **Costs:** partitioning a graph across machines is hard because traversals cross partitions constantly. Most graph databases scale up or replicate rather than shard well. Aggregations and scans over the whole dataset are usually slower than in a columnar or relational engine.
- **Index-free adjacency** makes local traversals fast but supernodes (a vertex with millions of edges, such as a popular device fingerprint or a default gateway) slow and memory-hungry.

### Proper Use Cases

- Fraud and anti-money-laundering: rings of accounts sharing devices, addresses, cards, or IPs.
- Identity and access management: "can user U reach resource R through any chain of groups, roles, and grants?"
- Network and infrastructure topology: blast-radius analysis for a failing switch or a vulnerable library across a dependency graph.
- Supply chain and bill-of-materials traversals.
- Knowledge graphs feeding retrieval for search or LLM applications, where entity relationships matter more than text similarity.
- Recommendations from co-purchase or co-follow graphs at moderate scale.

### When Not to Use / Pitfalls

- **Graph-shaped but query-shallow data.** If every query is one hop (a user's direct friends), a relational table with an index is simpler and faster.
- **Analytics over the whole graph** (PageRank, community detection over billions of edges) belongs in a batch graph engine, not an OLTP graph database.
- **Unbounded variable-length patterns** (`*` with no upper bound) over dense graphs can explode combinatorially; always bound depth.
- **Supernodes** need special handling: exclude, sample, or split them.

### Real-World Systems

- **Neo4j** (Cypher, index-free adjacency), **Memgraph**, **TigerGraph** (GSQL), **JanusGraph** and **Amazon Neptune** (Gremlin, openCypher).
- **Apache AGE** adds Cypher to PostgreSQL; **Oracle Database** and DuckDB's community `duckpgq` extension implement SQL/PGQ-style graph queries.
- **Kùzu**: an embedded property graph database with Cypher.
- **Facebook TAO**: a massive, read-optimized social graph store over sharded MySQL, deliberately limited to simple association queries.

### Related Patterns

- [Triple Store Model](#triple-store-model): an equivalent graph model with different conventions.
- [Declarative Queries](#declarative-queries): Cypher is a declarative pattern-matching language.
- [Bulk Synchronous Parallel Graph Processing](10-batch-processing.md#bulk-synchronous-parallel-graph-processing): for whole-graph analytics.
- [Normalization vs Denormalization](#normalization-vs-denormalization): graphs are many-to-many relationships taken to the limit.

---

## Triple Store Model

> **Intent:** Represent all information as (subject, predicate, object) statements, giving a uniform graph that can be merged across sources and queried by pattern matching and logical rules.

### Problem

Property graphs give vertices and edges different structures. Some use cases want something even more uniform: data from many independent sources merged into one graph without agreeing on a schema in advance, with relationships and attributes treated identically, and with the ability to derive new facts from rules. That requires a model where every fact has the same shape and identifiers are globally unique.

### How It Works

Every fact is a **triple** `(subject, predicate, object)`. The object is either a literal value (making the predicate act like a property) or another node (making it act like an edge). In **RDF**, identifiers are URIs so that triples from different publishers can be merged without name collisions. In Turtle syntax:

```turtle
@prefix ex:  <https://example.org/ns#> .
@prefix org: <https://example.org/org/> .

org:alice   ex:worksFor   org:acme ;
            ex:name       "Alice" ;
            ex:manages    org:bob .
org:bob     ex:worksFor   org:acme ;
            ex:manages    org:carol .
org:carol   ex:name       "Carol" .
org:acme    ex:locatedIn  org:berlin .
org:berlin  ex:within     org:germany .
```

**SPARQL** queries by matching triple patterns, with property paths for variable length:

```sparql
PREFIX ex:  <https://example.org/ns#>
PREFIX org: <https://example.org/org/>
# Everyone in Alice's reporting chain, at any depth
SELECT ?name WHERE {
  org:alice ex:manages+ ?report .
  ?report   ex:name     ?name .
}
```

**Datalog** is the older, more general foundation. Facts are predicates like `manages(alice, bob)`, and **rules** derive new facts, including recursive ones, which the engine evaluates to a fixpoint (typically with semi-naive evaluation, which only joins newly derived facts in each round):

```prolog
manages(alice, bob).    manages(bob, carol).    manages(carol, dan).

reports_to(X, Y) :- manages(Y, X).
reports_to(X, Z) :- manages(Y, X), reports_to(Y, Z).

% Query: everyone who ultimately reports to alice
?- reports_to(Who, alice).
% Who = bob ; carol ; dan
```

Rules compose: once `reports_to` exists, other rules can build on it, much like defining views. That makes Datalog powerful for complex, reusable derived relationships, at the cost of a style unfamiliar to most developers.

Physically, triple stores typically keep several sorted indexes over permutations of the triple (SPO, POS, OSP, and so on) so that any pattern with any bound positions resolves to a range scan.

### Tradeoffs

- **Uniformity and mergeability** make RDF strong for integrating data across organizations; the price is verbosity and URIs everywhere.
- **Every attribute is a separate triple**, so reconstructing an entity is a multi-row lookup and storage overhead is high compared with rows or documents.
- **Reasoning** (OWL, RDFS inference) can derive facts automatically but can also make query cost and results hard to predict.
- **Datalog** offers clean recursion and rule composition; tooling and developer familiarity lag far behind SQL.

### Proper Use Cases

- Open knowledge bases merged from many contributors, such as Wikidata's public SPARQL endpoint.
- Life sciences and pharma data integration across ontologies (genes, proteins, compounds, trials).
- Enterprise knowledge graphs unifying product, customer, and regulatory data with shared vocabularies.
- Structured metadata on the web: schema.org markup in JSON-LD is RDF that search engines consume.
- Static program analysis with Datalog: points-to analysis, taint tracking, and code queries.
- Application databases with immutable, time-aware facts, where Datomic-style datoms make history queryable.

### When Not to Use / Pitfalls

- **Plain application CRUD.** A triple store makes simple entity reads verbose and slow compared with a row or document.
- **Semantic-web ambitions without a governance plan.** Vocabularies drift, and merging is only as good as identifier discipline.
- **Unbounded inference** over large ontologies can make queries unpredictable; materialize what you need.
- Do not confuse RDF triple stores with "wide-column" stores; despite some vocabulary overlap they are unrelated.

### Real-World Systems

- **Apache Jena**, **Virtuoso**, **Ontotext GraphDB**, **Stardog**, **RDFox**, **Oxigraph**: RDF stores with SPARQL.
- **Amazon Neptune**: supports both RDF/SPARQL and property graphs.
- **Wikidata Query Service**: a large public SPARQL endpoint.
- **Datomic**: stores immutable datoms (entity, attribute, value, transaction, added/retracted) and queries them with Datalog.
- **Soufflé** and **CodeQL**: Datalog and Datalog-derived languages for program analysis.

### Related Patterns

- [Property Graph Model](#property-graph-model): the more common graph model for application databases.
- [Declarative Queries](#declarative-queries): SPARQL and Datalog are both declarative.
- [Event Sourcing](11-stream-processing.md#event-sourcing): Datomic's immutable fact log has the same spirit.
- EIP: Canonical Data Model (see the `enterprise-integration-patterns` skill): shared vocabularies are RDF's answer to integration.

---

## Declarative Queries

> **Intent:** State what result you want and let the system decide how to compute it, so that execution can be optimized, parallelized, and changed without rewriting queries.

### Problem

Imperative data access ties correctness to a specific execution strategy. A loop that walks records in a given order, filters them, and accumulates results encodes assumptions about storage layout, ordering, and single-threaded execution. The database cannot reorder, parallelize, or switch to an index without risking a change in results, because it cannot tell which aspects of the loop are essential and which are accidental. The CODASYL experience showed where this leads: queries that are programs, tightly coupled to physical layout.

### How It Works

Compare:

```python
# Imperative: one fixed strategy
result = []
for order in orders:                     # full scan, in storage order
    if order.status == "shipped" and order.total_cents > 10_000:
        result.append(order.id)
```

```sql
-- Declarative: a specification
SELECT id FROM orders WHERE status = 'shipped' AND total_cents > 10000;
```

The SQL version leaves the engine free to:

- use an index on `(status, total_cents)` or scan, depending on selectivity statistics;
- split the scan across cores or partitions and merge results;
- push the predicate down into a columnar file reader and skip row groups whose min/max statistics exclude them;
- reorder joins in multi-table queries by estimated cardinality.

A declarative language is also more concise and, because it does not promise ordering unless asked (`ORDER BY`), lets the engine reorganize storage freely.

**MapReduce querying** sits between the two styles. The framework handles distribution, but you supply imperative `map` and `reduce` functions, which must be pure. MongoDB's original map-reduce interface looked like this, counting high-value shipped orders per month:

```javascript
db.orders.mapReduce(
  function () {                                    // map: emit (key, value)
    var d = this.placed_at;
    emit(d.getFullYear() + "-" + (d.getMonth() + 1), 1);
  },
  function (key, values) { return Array.sum(values); },   // reduce
  { query: { status: "shipped", total_cents: { $gt: 10000 } },
    out: "orders_per_month" }
);
```

Writing two carefully coordinated JavaScript functions for a GROUP BY is awkward, and the engine cannot optimize opaque code. MongoDB therefore added the **aggregation pipeline**, a declarative JSON-structured query language, and later deprecated map-reduce (from version 5.0) in its favor:

```javascript
db.orders.aggregate([
  { $match: { status: "shipped", total_cents: { $gt: 10000 } } },
  { $group: {
      _id: { $dateToString: { format: "%Y-%m", date: "$placed_at" } },
      orders: { $sum: 1 } } },
  { $sort: { _id: 1 } }
]);
```

The pipeline is SQL's `WHERE`, `GROUP BY`, and `ORDER BY` in a different syntax, and the server can reorder stages, use indexes for `$match`, and push work to shards. The same arc played out in Hadoop, where Hive and then Spark SQL displaced hand-written MapReduce jobs.

### Tradeoffs

| | Imperative / MapReduce code | Declarative |
|---|---|---|
| Control over execution | Full | Indirect (hints, statistics, indexes) |
| Optimizability | Little; code is opaque | High; plans chosen and rechosen |
| Parallelism | Must be designed in | Automatic |
| Expressiveness | Anything | Bounded by language; UDFs as escape hatch |
| Debuggability | Step through code | Read `EXPLAIN` plans |

The main cost of declarative querying is that performance depends on an optimizer you do not control. Plans can change when statistics change, causing sudden regressions.

### Proper Use Cases

- OLTP and analytics queries in SQL, where the optimizer's choice of indexes and join order is better than hand-coded access.
- Document-store analytics with MongoDB's aggregation pipeline instead of map-reduce or client-side loops.
- Stream processing in Flink SQL or Spark Structured Streaming, where the same declarative query runs over bounded or unbounded inputs.
- Graph pattern queries in Cypher, GQL, or SPARQL rather than hand-written traversals.
- Lazy dataframe APIs (Spark DataFrames, Polars lazy mode) that build a logical plan and optimize it before execution.
- Infrastructure and UI by analogy: Terraform and React apply the same "describe the desired state" principle.

### When Not to Use / Pitfalls

- **Assuming the optimizer is omniscient.** Stale statistics, correlated columns, and parameter-dependent selectivity cause bad plans. Check `EXPLAIN ANALYZE` on critical queries and monitor for plan changes.
- **Hiding imperative logic in UDFs** blocks predicate pushdown and parallelism.
- **Relying on unspecified ordering.** Without `ORDER BY`, result order can change between runs or versions.
- **Pathological algorithms** that are inherently iterative (some ML training loops, complex simulations) are better expressed imperatively and fed by declarative queries.

### Real-World Systems

- **SQL** engines from PostgreSQL to BigQuery; **Cassandra CQL** and **DynamoDB PartiQL** as constrained SQL dialects.
- **MongoDB aggregation pipeline** (map-reduce deprecated since 5.0); **CouchDB** still builds views from map/reduce functions.
- **Spark SQL, Flink SQL, Trino, Hive**: declarative layers that replaced hand-written MapReduce.
- **Cypher/GQL, SPARQL, Datalog**: declarative graph and logic languages.
- **PRQL** and **Malloy**: newer declarative languages compiling to SQL.

### Related Patterns

- [Relational Model](#relational-model): the model that made declarative querying mainstream.
- [MapReduce](10-batch-processing.md#mapreduce): the batch framework behind the map-reduce querying style.
- [Dataflow Engines](10-batch-processing.md#dataflow-engines): optimizers for declarative batch jobs.
- [Secondary and Covering Indexes](03-storage-and-retrieval.md#secondary-and-covering-indexes): what the optimizer chooses among.
- [Maintainability Principles](01-reliability-scalability-maintainability.md#maintainability-principles): declarative languages are a primary simplicity tool.

---

## Schema-on-Read vs Schema-on-Write

> **Intent:** Decide whether data structure is enforced when data is written (the database rejects nonconforming data) or interpreted when data is read (the reading code copes with whatever is there).

### Problem

Data structure always exists somewhere: if the database does not enforce it, every reader assumes it. The question is where the enforcement and the cost of change live. Strict enforcement catches bad data at the door but makes structural change a migration project. Loose enforcement makes change cheap at write time but scatters compatibility logic across every reader, and bad data surfaces months later in a report.

"Schemaless" is a misleading label. The useful analogy is typing: **schema-on-write** is like static type checking, **schema-on-read** is like dynamic typing where types are checked at use.

### How It Works

Suppose an address was stored as one free-text string and now must become structured `{line1, city, postal_code, country}`.

**Schema-on-write (relational):**

```sql
ALTER TABLE customers
  ADD COLUMN city text, ADD COLUMN postal_code text, ADD COLUMN country char(2);
-- backfill in batches using a parser, then make columns NOT NULL when complete
UPDATE customers SET city = ..., postal_code = ..., country = ...
 WHERE id BETWEEN :lo AND :hi AND city IS NULL;
```

The database guarantees every row conforms after the migration. The cost is the migration: in modern PostgreSQL, adding a nullable column (or one with a constant default, from version 11) is a metadata-only change, but backfilling millions of rows generates write load, WAL volume, and replication lag, and MySQL historically rebuilt whole tables for many `ALTER` operations (online DDL and tools such as gh-ost mitigate this).

**Schema-on-read (document):** start writing the new shape and teach readers both:

```javascript
function shippingAddress(customer) {
  if (typeof customer.address === "string") {           // v1 documents
    return parseLegacyAddress(customer.address);
  }
  return customer.address;                               // v2 documents
}
```

Old documents are migrated lazily on next write, or by a background job, or never.

**Hybrid enforcement** is now common in both directions: MongoDB supports `$jsonSchema` validators on collections, PostgreSQL can put `CHECK` constraints on JSONB fields, and Kafka topics are often governed by a schema registry that enforces compatibility on write. In analytics, early data lakes (Hive over raw files) were archetypal schema-on-read; lakehouse table formats such as Iceberg and Delta moved back toward schema-on-write, with tracked schema evolution (Iceberg assigns column IDs so renames and reorders are safe) over files in object storage.

### Tradeoffs

| | Schema-on-write | Schema-on-read |
|---|---|---|
| Data quality | Enforced at ingest | Depends on every reader |
| Structural change | Migration, possibly heavy | Cheap to write, cost moves to readers |
| Heterogeneous data | Awkward (sparse columns, EAV) | Natural |
| Documentation | Schema is the documentation | Must be written separately |
| Query optimization | Types and stats known | Less known; more runtime checks |
| Failure mode | Rejected writes | Silent bad data discovered late |

### Proper Use Cases

- **Schema-on-write:** financial records, inventory, and anything where a bad value causes real harm and must be rejected at the source.
- **Schema-on-read:** ingesting third-party webhooks or partner feeds whose formats you do not control, storing raw payloads and parsing per version.
- **Schema-on-read:** heterogeneous records such as product attributes across many categories, or plugin-defined data.
- **Hybrid:** a relational table with typed core columns plus a validated JSONB `attributes` column for per-tenant custom fields.
- **Hybrid:** an event stream with Avro or Protobuf schemas enforced by a registry (write) while consumers tolerate unknown fields (read).
- **Lakehouse:** landing raw data schema-on-read in a bronze layer, then promoting to schema-enforced Iceberg tables for consumers.

### When Not to Use / Pitfalls

- **Schema-on-read as an excuse to skip design.** Version handling scattered across many services becomes unmaintainable; centralize it in one accessor or migrate.
- **Forgetting old versions exist.** Lazily migrated stores keep v1 documents for years; delete the compatibility code only after a verified full migration.
- **Big-bang migrations on large tables** without batching, causing lock contention and replica lag.
- **Treating JSON columns in Postgres as free.** They lose column statistics, so the planner misestimates predicates on JSON paths unless you add expression indexes or extended statistics.

### Real-World Systems

- **PostgreSQL, MySQL, SQLite (STRICT tables)**: schema-on-write with escape hatches via JSON types.
- **MongoDB**: schema-on-read by default with optional `$jsonSchema` validation.
- **Confluent Schema Registry** with Avro/Protobuf/JSON Schema: schema-on-write for streams.
- **Hive / Spark over raw files**: classic schema-on-read; **Iceberg, Delta Lake, Hudi**: managed schema evolution.
- **Elasticsearch**: dynamic mapping infers schema on first write, then enforces it, which surprises users when a field's type is fixed by its first value.

### Related Patterns

- [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility): the rules that make either approach evolvable.
- [Avro Writer and Reader Schemas](04-encoding-and-evolution.md#avro-writer-and-reader-schemas): a formal schema-on-read resolution mechanism.
- [Document Model](#document-model): where schema-on-read is the default.
- [Maintainability Principles](01-reliability-scalability-maintainability.md#maintainability-principles): expand/contract migrations for schema-on-write systems.
- EIP: Schema Evolution and Translation Today (see the `enterprise-integration-patterns` skill): the same question for messages.

---

## Normalization vs Denormalization

> **Intent:** Decide whether each fact is stored once and referenced by ID (normalized), or copied wherever it is read (denormalized), trading write-time consistency against read-time cost.

### Problem

A many-to-one relationship, such as many customers in one region or many line items for one product, can be stored as a reference (`region_id = 7`) or as a copy (`region = "Pacific Northwest"`). Copies make reads fast and simple, but when the fact changes every copy must be found and updated, and any missed copy is an inconsistency. References keep one source of truth but require a join at read time, which is exactly what document stores and distributed databases find expensive. As applications grow, data tends to gain more many-to-one and many-to-many relationships (tags, organizations, recommendations), and the decision becomes harder to undo.

### How It Works

**Normalization** removes duplication by storing each fact once. The normal forms formalize it:

- **1NF:** atomic column values, no repeating groups.
- **2NF:** no non-key column depends on only part of a composite key.
- **3NF / BCNF:** no non-key column depends on another non-key column; every determinant is a key.

The practical rule: if a value has meaning to humans and could change, store it once and reference it by an ID that has no meaning and never changes.

```
Normalized (many-to-one via ID)          Denormalized (copy per row)
customers                                 customers
+----+--------+-----------+               +----+--------+---------------------+
| id | name   | region_id |               | id | name   | region_name         |
+----+--------+-----------+               +----+--------+---------------------+
| 1  | Kito   | 7         |               | 1  | Kito   | Pacific Northwest   |
| 2  | Ames   | 7         |               | 2  | Ames   | Pacific Northwest   |
+----+--------+-----------+               | 3  | Bell   | Pacific Northwest   |
regions                                   +----+--------+---------------------+
+----+-------------------+
| 7  | Pacific Northwest |                 rename region -> update N rows
+----+-------------------+                 (miss one -> update anomaly)
 rename region -> update 1 row
```

Without normalization you get the classic anomalies: **update anomalies** (some copies changed, others not), **insertion anomalies** (cannot record a region until a customer exists in it), and **deletion anomalies** (deleting the last customer loses the region's data).

**Many-to-many** relationships need a junction table in relational form (`book_authors(book_id, author_id)`); in a document model they need arrays of references on one or both sides, with joins in application code or `$lookup`.

**Denormalization** deliberately reintroduces copies for read performance, and then needs a mechanism to keep them consistent:

1. **Same-transaction updates** when copies live in the same database.
2. **Triggers** or **materialized views** maintained by the database.
3. **Change data capture** streaming changes from the normalized source of truth to derived copies (caches, search indexes, read models).
4. **Point-in-time snapshots by design**: an invoice copies the price and address *as of purchase* because that is the correct business semantics, not a cache.

Worked example: a product catalog shows the brand name on 2 million product listings. Normalized, a brand rename is one row; each listing read joins to `brands`, about 1 extra index lookup. Denormalized into a search index, listing reads need no join, but a rename triggers 2 million document updates. At 5,000 updates/s that is about 7 minutes of visible inconsistency, which is acceptable for a catalog and unacceptable for, say, a sanctions list.

### Tradeoffs

| | Normalized | Denormalized |
|---|---|---|
| Write cost of a change | One row | N copies |
| Read cost | Joins | Single lookup |
| Consistency | Automatic | Must be engineered |
| Storage | Minimal | Duplicated |
| Fit for distributed / partitioned stores | Cross-partition joins hurt | Partition-local reads |
| Typical home | OLTP system of record | Read models, caches, search, analytics |

### Proper Use Cases

- **Normalize** the system of record: customers, accounts, products, organizations, anything users edit and expect to change everywhere at once.
- **Denormalize** into search indexes (Elasticsearch documents with embedded brand and category names) fed by CDC from the normalized database.
- **Denormalize** for fan-out on write: precomputed timelines or inboxes hold copies of post IDs (see [Fan-Out on Write vs Read](01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read)).
- **Snapshot** values into immutable records: invoices, shipping labels, audit entries, which must not change when the source changes.
- **Denormalize** for analytics with star schemas: dimension attributes copied or flattened into wide tables for columnar scans.
- **Denormalize** in DynamoDB single-table designs, where access patterns are known and joins do not exist.

### When Not to Use / Pitfalls

- **Denormalizing without an owner for consistency.** Every copy needs a defined update path or an explicit "this is a snapshot" decision.
- **Over-normalizing** read-heavy aggregates into many tables, paying joins for data that never changes independently.
- **Using human-meaningful values as keys** (email as primary key, names as foreign keys), which forces cascading updates when they change.
- **Assuming CDC-fed copies are instantly consistent.** They lag; reads that need read-your-writes must go to the source.
- **Dual writes** from application code to the database and a cache or index without a log, which inevitably diverge under failures.

### Real-World Systems

- **PostgreSQL, MySQL**: normalized OLTP, with materialized views and triggers for derived copies.
- **Debezium** and other CDC tools: stream normalized changes into denormalized stores (Elasticsearch, Redis, ClickHouse).
- **DynamoDB single-table design** and **Cassandra query-first modeling**: denormalization as the default discipline.
- **Snowflake, BigQuery, ClickHouse**: star schemas and wide denormalized tables for analytics.
- **MongoDB**: embedding versus referencing as the core modeling decision.

### Related Patterns

- [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes): database-maintained denormalization.
- [Change Data Capture](11-stream-processing.md#change-data-capture): the robust way to keep denormalized copies in sync.
- [Derived Data Integration](12-future-of-data-systems.md#derived-data-integration): systems of record versus derived data.
- [Document Model](#document-model): embedding is denormalization.
- EIP: Content Enricher (see the `enterprise-integration-patterns` skill): denormalizing a message by copying referenced data into it.

---

## Choosing a Data Model

The relationships in your data decide the model more than any other factor. Trees of one-to-many data favor documents; many-to-one references and cross-entity invariants favor relational; dense, variable-depth many-to-many networks favor graphs; massive key-oriented write volumes with known access patterns favor wide-column stores.

| Model | Data shape it fits | Strengths | Weaknesses | Choose when | Representative systems |
|---|---|---|---|---|---|
| **Relational** | Entities with many-to-one and many-to-many references | Joins, constraints, transactions, ad hoc queries, mature optimizers | Impedance mismatch, migrations, harder to scale writes horizontally | It is a system of record and future queries are unknown | PostgreSQL, MySQL, SQLite, Spanner, CockroachDB, TiDB |
| **Document** | Self-contained trees loaded as a whole | Locality, flexible schema, natural object mapping | Weak many-to-many, large-document rewrites, implicit schemas | Aggregates are read and written as units, with few cross-aggregate joins | MongoDB, Couchbase, Firestore, Cosmos DB, Postgres JSONB |
| **Graph (property / RDF)** | Dense, heterogeneous, variable-depth relationships | Path queries, traversals, schema-flexible relationships, data merging (RDF) | Hard to partition, weak at bulk aggregation, supernodes | Questions are about connections and paths, not records | Neo4j, Neptune, Memgraph, Jena, Virtuoso, Datomic |
| **Wide-column** | Huge keyed datasets, partition key plus sorted clustering key | Linear write scaling, predictable latency, partition locality | No joins, query-first modeling, denormalization required, limited transactions | Access patterns are known and fixed, write volume is massive (time series, messaging, IoT) | Cassandra, ScyllaDB, HBase, Bigtable, DynamoDB |
| **Multi-model** | Mixed shapes in one application | One operational system, cross-model queries | Each model often less mature than a specialist engine | Operational simplicity outweighs best-in-class performance per model | PostgreSQL (JSONB, AGE, pgvector), ArangoDB, Cosmos DB, SurrealDB, Oracle |

A quick decision path:

```mermaid
flowchart TD
    A[What do the important queries traverse?] --> B{Mostly whole aggregates, few joins?}
    B -- yes --> D[Document]
    B -- no --> C{Variable-depth paths / connections?}
    C -- yes --> G[Graph, or SQL/PGQ over relational]
    C -- no --> E{Massive write volume, fixed access patterns?}
    E -- yes --> W[Wide-column / key-value]
    E -- no --> R[Relational, with JSON columns for flexible parts]
```

Note that "wide-column" is a data model term, not a storage format: Cassandra rows are stored row-wise within a partition, which is unrelated to [Column-Oriented Storage](03-storage-and-retrieval.md#column-oriented-storage) in analytic engines.

**The models are converging.** The sharp document-versus-relational divide of the early NoSQL era has largely dissolved:

- **PostgreSQL JSONB** stores binary JSON with GIN indexes (`jsonb_path_ops`), containment operators (`@>`), and SQL/JSON path queries, making Postgres a capable document store with joins and transactions. MySQL, SQL Server, Oracle, and SQLite all added JSON support too.
- **MongoDB `$lookup`** performs left outer joins inside the aggregation pipeline, `$graphLookup` does recursive traversal, and multi-document ACID transactions arrived in 4.0. Document stores accepted that many-to-one relationships are unavoidable.
- **SQL/PGQ in SQL:2023** defines property graph views over relational tables with `MATCH` patterns inside `GRAPH_TABLE`, while **GQL** (ISO, 2024) standardized a Cypher-like graph language. Graph queries are becoming a feature of relational engines rather than requiring a separate database.
- **Vector search** joined the mix: pgvector in Postgres, vector indexes in MongoDB Atlas, Elasticsearch, and many others. Embeddings tend to arrive as one more column type rather than a reason for a new database.
- **Distributed SQL** (Spanner, CockroachDB, TiDB) weakened the argument that scale requires abandoning the relational model.

The practical default in 2026 is a relational database with JSON columns for flexible parts, adding a specialist (graph, search, wide-column, analytical) only when a measured workload outgrows it, and keeping that specialist as derived data fed from the system of record.

---

[← Back to Overview](00-overview.md)
