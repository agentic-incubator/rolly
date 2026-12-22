# Hunter, Exa and Parallel: which lookup service

Status: **decided 2026-12-21: Hunter only for now.** Exa and Parallel are kept here as research.
No code has changed.
Written on 2026-12-21 from each company's own pages, read that day (links at the end).
The design for how lookups fit into rolly is in [the Hunter proposal](hunter-enrichment.md).

## In one minute

- **Situation.** You asked whether Exa or Parallel could fill the gaps as well as, or better than,
  Hunter.
- **Opportunity.** Both search the public web and can answer with job title, company and location,
  with links to where they read it.
- **Impact.** Better answers for some people, perhaps. But both use what you send them to train their
  models, on the plans a single person would buy. And each has a rule that gets in the way of a
  rolodex.

**Decision: stick with Hunter.** Nobody's details go to Exa or Parallel.

## The two rules that get in the way

**Exa.** Its [privacy policy](https://exa.ai/privacy-policy) (last updated 2026-06-29) says of search
queries: "you should not input personal information in these fields". It also says query data is used
to train its models. A lookup is a query with a person's name in it.

The policy treats business customers under their own agreement differently. Zero data retention (the
company keeps nothing) and a data processing agreement come with a larger plan, paid a year ahead.
That does not suit one person's rolodex.

**Parallel.** Its [customer terms](https://www.parallel.ai/customer-terms) say two things:

- Before you process any personal data, you "shall separately execute Parallel’s Data Processing
  Addendum" (a signed contract about that data).
- You may not use its answers to "create databases, data brokerage, data selling/reselling
  businesses". The clause reads as aimed at data businesses, but a rolodex is a database. Only
  Parallel can say.

This is a plain reading, not legal advice.

## What each one can do

| | Hunter | Exa | Parallel |
|---|---|---|---|
| Look up by LinkedIn link | Yes, documented | Not documented | Not documented |
| Look up by email | Yes, documented | Through an add-on partner (Fiber) | Not documented |
| Role, company, location | Yes | Yes | Yes |
| Find an email or phone | Yes, with a score | Yes, no accuracy stated | Not documented |
| Shows its proof | Score, and found or guessed | Links | Links, reasoning, and high, medium or low confidence |
| Trains on what you send | Not checked | Yes | Yes, unless on an enterprise plan |
| Server-side spending cap | None found | Yes, per run | None: limits only warn |
| Free to try | Monthly free credits | Sign-up credits | None documented |
| Go library | None | None | None |

"Not documented" means the pages read do not say. It might still work if the link or email is typed
into a free-text question.

Parallel's Task API (one question per person, answered in minutes) is the strongest on proof. Its
quick people search returns only a name, a link and a description, so it does not fill fields.

## If a second service is ever added

The design in the Hunter proposal still works, with these differences:

- **One layer per service.** Each keeps its own receipts and can be removed alone. The tag names the
  service.
- **One settings section, one row per service**, each with its own key and its own off switch.
- **Answers arrive later.** Exa's agent and Parallel's tasks are started, then checked until ready.
  rolly has no public web address, so it checks. It has to remember each request, or a restart pays
  twice.
- **Review every answer.** These are written by an AI from web pages. It can pick a namesake, and a
  web page can carry text meant to steer it. Nothing fills a box by itself.
- **rolly keeps its own spending cap**, because Parallel has none that stops.

None of this is worth building for a service that has not been approved.

## If this is looked at again

Re-read both companies' terms first, since they change. Then:

- Exa: would an agreement for one person drop the privacy policy's warning and the training?
- Parallel: does a private rolodex count as a "database" under its terms, and can its data
  processing addendum be signed by one person?

## Not checked

- No call was made to Exa or Parallel. Hit rates are unknown for both, and for Hunter.
- Exa's terms of service and data processing agreement (PDF files) could not be read.
- Parallel's data processing addendum and acceptable use policy were not found or not read.
- Neither was found to state how long it keeps a lookup on the plans a single person would use.

## Sources

- Exa: [docs index](https://exa.ai/docs/llms.txt), [pricing](https://exa.ai/docs/admin/pricing.md),
  [errors](https://exa.ai/docs/admin/error-codes.md),
  [zero data retention](https://exa.ai/docs/admin/security/zero-data-retention.md),
  [privacy policy](https://exa.ai/privacy-policy)
- Parallel: [docs index](https://docs.parallel.ai/llms.txt),
  [Task API](https://docs.parallel.ai/task-api/task-quickstart.md),
  [proof per field](https://docs.parallel.ai/task-api/guides/access-research-basis.md),
  [pricing](https://docs.parallel.ai/getting-started/pricing.md),
  [FAQ](https://docs.parallel.ai/resources/faqs.md),
  [customer terms](https://www.parallel.ai/customer-terms)
- "parallels.ai" is a parked domain for sale. The service meant is taken to be parallel.ai.
