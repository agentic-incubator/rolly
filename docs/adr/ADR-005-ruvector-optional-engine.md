# ADR-005: SQLite is the source of truth; vectors are optional and RuVector is tried first

**Status:** Accepted (2026-12-18). The RuVector trial in build step 7 will add its results here.

## Context

The owner wants to learn from the contact list: who is going cold, who is like whom, and how they
tend to connect with people.

Two kinds of question hide in that:

- **Counting and dates.** "Who did I rate Warm but have not spoken to in 90 days?" "Which channel do
  I use most with this person?" Plain SQL answers these.
- **Meaning.** "People who do bookkeeping for property firms." "Who is like this person?" These need
  *embeddings*: a model turns text into a list of numbers (a vector), and near vectors mean similar
  text.

[RuVector](https://github.com/ruvnet/RuVector) is a vector database with its own local embedding
model, fast search, clustering and graph learning. It ships for Node and Rust, not Go (ADR-001). Its
README says the first semantic command downloads a model, and that without its native part there is
no lasting vector storage. Version 0.3.28 was on the owner's computer when this was written.

sully already has a Go vector search, but it asks a local model server (such as Ollama or LM Studio)
for the embeddings.

## Decision

1. **SQLite is the one source of truth.** Every vector index is a copy that can be thrown away and
   rebuilt.
2. **Pattern reports come from SQL** and always work, with nothing else installed.
3. **Meaning-based features sit behind one small interface** with two engines:
   - **Built-in:** Go vector search stored in SQLite, adapted from sully. It needs a local model
     server for embeddings.
   - **RuVector:** a helper program rolly calls. It brings its own local model.
4. **Try before wiring.** Step 7 runs RuVector on made-up contacts and reports what it adds
   (search quality, clustering, speed, set-up pain). The owner decides from that report how far to
   take it.
5. **No silent fallback.** If no engine is set up, the meaning-based features say what is missing and
   how to turn it on. They do not quietly return keyword results instead.

What works with what installed:

| Installed | Keyword search | Pattern reports | Meaning search, "people like this" |
|---|---|---|---|
| rolly alone | Yes | Yes | No, and it says why |
| rolly + a local model server | Yes | Yes | Yes (built-in engine) |
| rolly + RuVector | Yes | Yes | Yes (RuVector engine) |

## Consequences

**Good**

- rolly is useful on day one with no extra installs.
- RuVector can be adopted, swapped or dropped without touching the data.

**Costs**

- Two engines to keep working behind one interface.
- RuVector's first use downloads a model. That is a one-time network call the owner must agree to;
  rolly will not trigger it on its own.
- RuVector is installed per project, never by changing the computer's global toolchain.

## Alternatives considered

- **RuVector required.** Rejected: every user would need Node and RuVector, and rolly's smart
  features would break whenever RuVector changed.
- **No vectors in version 1.** Lowest cost. Not chosen: the owner wants to explore what can be
  learned beyond counts and dates.
