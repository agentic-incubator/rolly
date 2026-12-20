# ADR-005: SQLite is the source of truth; vectors are optional and RuVector is tried first

**Status:** Accepted (2026-12-18). The RuVector trial ran on 2026-12-19 and its report is at the end.
The built-in engine is built. RuVector is tried, not wired: the owner has not yet decided how far to
take it.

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
| rolly + RuVector | Yes | Yes | Not yet: tried in step 7, not wired (see the trial report) |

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

## Trial report (2026-12-19)

Everyone in the trial was made up. Nothing was downloaded or installed for it, and the computer's
global toolchain was not changed.

### What was run

- **The people.** rolly's practice rolodex, plus nine made-up notes written for the trial: 56 people
  with something to go on.
- **The questions.** Seven, each worded so it shares no key word with its answer. For example, "who
  can advise me about being laid off from my job" should find the person whose note says
  "employment disputes and redundancy". One note was 1,660 characters long with the telling part in
  its last sentence, to see how much of a long text each model reads.
- **Three set-ups,** each fed the same text through the same rolly code:
  1. RuVector 0.3.28, with its own model (all-MiniLM-L6-v2) and its own runtime.
  2. The built-in engine, asking Ollama for the same model (`all-minilm:22m`).
  3. The built-in engine, asking Ollama for a larger model (`nomic-embed-text`).
- **How RuVector was held.** It ran from the copy already on the computer, with a copy of its model
  in a scratch home folder. The network was blocked for it, and so were writes to the real home
  folder (a macOS sandbox, checked first with a request that failed as it should). Its model files
  were already there, so it had nothing to fetch. rolly reached it through a short helper script,
  kept outside this repo.
- **The computer.** An Apple M4 Max laptop. Times will be slower on older machines.

### What came back

| | RuVector, own model | Built-in, same model | Built-in, larger model |
|---|---|---|---|
| Right person first | 5 of 7 | 5 of 7 | 7 of 7 |
| Right person in the top 3 | 6 of 7 | 6 of 7 | 7 of 7 |
| Found the long note by its last sentence | No | No | Yes |
| Making the index (56 people) | 1.05 s | 0.53 s | 0.69 s |
| One question | 246 ms | 4 ms | 6 ms |

- **A keyword search found nobody** for any of the seven questions. That is the gap meaning-based
  search fills.
- **This is a small test.** Seven questions, written by the builder, on made-up people. It shows
  the direction, not a score to quote.
- **The engine did not change the answers. The model did.** RuVector and the built-in engine, on
  the same model, agreed on all 35 of 35 top-five places, and one text through both gave the same
  vector (alike to 1.0000). The larger model was the only thing that did better.
- **Small models stop reading early.** all-MiniLM-L6-v2 reads about the first 256 word-pieces of a
  text, roughly a thousand characters. It missed the long note in both engines. RuVector's loader
  lists other models that read twice as far, but each would be a download.
- **RuVector's 246 ms is start-up, not thinking.** Each question starts Node and loads the model
  (190 ms). A helper kept running would bring that down. Ollama keeps its model loaded, which is why
  it answers in 4 ms.
- **"Who is like this person" needs no model at all.** The person's vector is already in the index:
  0.1 to 0.2 ms.
- **Search speed is not a problem at this size.** rolly compares the question with every stored
  vector, with no special index. For 5,000 people the comparing alone takes 0.9 ms (reading the
  vectors from the database comes on top and was not timed at that size). RuVector's fast index is built
  for millions of items and adds nothing here.

### What RuVector adds

- **Meaning-based search with no model server.** Node and RuVector are enough. This is its one real
  advantage for rolly: a person who does not want to install Ollama or LM Studio could still search
  by meaning.
- **Not tried:** its clustering, its graph learning, its "self-learning" hooks and its own vector
  store. So this report says nothing about grouping people into themes.

### What it costs

- **Node 20 or newer.** rolly is otherwise one program with nothing to install, which is what build
  step 9 is for.
- **A large package.** 96 MB with ten dependencies, and a 90 MB model beside it. Most of it is for
  things rolly does not need. Some of those talk to servers on the internet (a shared "brain", an
  "edge" network, an example downloader). The one path rolly would use made no network call when
  the network was blocked, and still worked. rolly would have to keep it fenced that way.
- **A first-use download** for anyone who does not already have the model: about 90 MB from
  huggingface.co.
- **Upkeep.** The helper script leans on RuVector's inside parts, which can change between versions.

### The builder's reading

This is a reading of the numbers, not a decision. For the same model the two engines are the same,
and the built-in one is faster and needs no Node. RuVector is worth wiring only if people who use
rolly will not have a model server. Step 9 (packaging) is where that becomes clear. How far to take
it is the owner's call.
