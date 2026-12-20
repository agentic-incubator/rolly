# ADR-005: SQLite is the source of truth; vectors are optional; RuVector was tried and left out

**Status:** Accepted (2026-12-18). The RuVector trial ran on 2026-12-19 and its report is at the end.
The owner read it and asked for a second trial, of RuVector's grouping features. That ran the same
day and follows the first.

**Decided by the owner (2026-12-19), after both trials:** leave RuVector out. rolly has one engine,
the built-in one. Grouping people into themes is parked as a later idea, and is not tied to
RuVector. The decision below is kept as it was written, so the reasoning can be followed. Points 3
and 4 are where it changed: there is one engine, not two, and the trial is done.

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
| rolly + RuVector | Yes | Yes | No: tried in step 7 and left out by the owner (see the trial reports) |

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

- **RuVector as a second engine.** The first plan. Left out on 2026-12-19: on the same model it
  gave the same answers as the built-in engine, more slowly, and it needs Node.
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
- **Not tried here:** its graph learning, its "self-learning" hooks and its own vector store. Its
  clustering was tried afterwards: see the second trial below.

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

## Second trial: grouping people into themes (2026-12-19)

The owner chose this after reading the first report. The question: can RuVector sort people into
themes, such as "the people in health care" and "the people in publishing", without being told the
themes?

Again everyone was made up, nothing was downloaded or installed, and RuVector ran with the network
blocked.

### What was run

- **The people.** 54 made-up people, each with a one-line note. 48 belong to six themes of eight
  (money, health, books, software, music, food). Six fit none, as some people in a real list would.
- **RuVector's grouping.** Its clustering part is called e-means. It is a faster relative of
  k-means, the textbook way to split points into a set number of groups. It ships inside the copy of
  RuVector already on the computer, and needs no model and no download.
- **Two plain methods, written in Go for the trial.** Textbook k-means, and "joining": start with
  everyone alone, and keep joining the two groups that are most alike.
- **Three sets of vectors.** The larger model's vectors as rolly keeps them for search. The same
  model asked "for grouping", a label its makers suggest. And RuVector's own small model.
- **The score.** "Match" compares the groups found with the six real themes: 1.00 is a perfect
  match and 0.00 is what chance gives. Methods that depend on a lucky start were run 20 times each.
  The table shows the average, with the worst and best run in brackets.

### What came back

Six groups asked for. Before grouping, the part every vector has in common was taken away (a
one-line fix that helps every method):

| How the vectors were made | RuVector e-means, 50 passes | Plain k-means, best of 10 | Plain joining |
|---|---|---|---|
| Larger model, as kept for search | 0.24 (0.04 to 0.46) | 0.31 (0.21 to 0.44) | 0.36 |
| Larger model, asked for grouping | 0.68 (0.34 to 1.00) | 0.56 (0.43 to 0.69) | 0.75 |
| RuVector's small model | 0.60 (0.35 to 0.95) | 0.56 (0.40 to 0.77) | 0.71 |

- **How the vectors are made matters most.** Vectors made for search group badly, whatever the
  method. The same model asked for grouping does roughly twice as well, or better.
- **RuVector's method is a good k-means.** Without the one-line fix it came first in every row
  (0.64 against 0.50 and 0.44 on the grouping vectors). It beats textbook k-means on average. That
  is with 50 passes over the people. With its settings as they come (3 passes) it scored lower:
  0.43 and 0.48 in the last two rows of the table.
- **But it depends on luck.** The same people came out anywhere from 0.34 to a perfect 1.00,
  depending on the start. With a fixed start it always gives the same answer for the same people,
  but there is no way to know whether that answer is one of the good ones.
- **A plain method with no luck in it did as well or better.** Joining scored 0.71 to 0.75 on the
  last two rows, and put between eight and nine people in ten into a group mostly of their own
  theme. It is about forty lines of Go.
- **Speed does not matter here.** Every method took under 20 ms.
- **Asking for eight groups instead of six** gave much the same picture.

### What no method gives

- **Names.** The methods return "group 3", not "health care". Something has to name each group.
- **The number of groups.** It has to be chosen first. Nothing here chooses it.
- **People who belong in two themes,** or in none. Everyone is put in exactly one group.

### Limits of this trial

54 made-up people with tidy one-line notes and six clean themes. Real notes are longer, patchier
and overlap. Expect real results to be worse than these, for every method.

### The builder's reading

Again a reading, not a decision. RuVector's grouping works, and it is a little better than the
textbook method. It is not needed: a plain method matched or beat it here, with no Node and no
luck. If the owner wants themes in rolly, the work is the same with or without RuVector. rolly would
need vectors made for grouping, a way to choose how many groups, and names for them, and it should
be tried on real notes before anyone trusts it.
