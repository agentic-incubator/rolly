# Finding colleagues

**Status: built and merged** (pull request 7, December 2026). The owner tried one real search on a
practice rolodex. A search starts from one person's card; ticking several people is in the
[roadmap](../roadmap.md#hunter).

## The idea

Pick one or more people who work at the same company, say which roles you want, and Hunter finds
others there. You choose who to keep.

```text
 1 Pick            2 Who                3 Check               4 Choose
 ──────────────    ─────────────────    ──────────────────    ─────────────────
 one or more       departments          how many at most      tick who to add
 people at one     seniority            most it could cost    already known ones
 company           job titles           what is sent          are marked
                   (free counts)        [ Search ]            [ Add ]
```

## What Hunter offers (read 2026-12-22)

| Lookup | What it gives | Cost |
|---|---|---|
| Email Count | How many people Hunter knows at a web domain, by department and seniority. No names | Free |
| Domain Search | Names, roles and emails at a domain, filtered by department, seniority and job title | Credits for each email returned |

- Hunter's pricing page says one credit for each email found. Its API page says a filtered search
  costs one credit for every ten until 2027-01-12, then one for each. rolly should show the higher.
- On the free plan a search returns ten people at most.
- If your Hunter account saves leads automatically, people found are saved there too.
- Source: [Hunter's API description](https://hunter.io/openapi.json),
  [API reference](https://hunter.io/api-documentation/v2), [pricing](https://hunter.io/pricing).

## What changes from what was decided

- ADR-008 and the first proposal left Domain Search out, because it finds **new** people.
- ADR-008 says Hunter is never a person's base record. A found colleague has no other record, so
  this needs a change to that decision.
- These people never gave you their details. Under EU privacy law you are responsible for keeping
  them. So nobody is added without a tick, and each can be removed.

## Rules it keeps

- Only the owner can search. Agents cannot (ADR-003).
- Personal mail domains (gmail.com and the like) are not a company: rolly asks for the web address.
- Sent to Hunter: the company's web domain and your filters. No names, no notes.
- A person who asked Hunter to stop using their data is not stored.
- Adding can be undone.

## Decisions, one at a time

1. Where do found people go? **Decided 2026-12-22:** only the ones you tick are added, marked as
   found by Hunter.
2. How you pick people. **Decided 2026-12-22:** a button on a person's card first. Ticking several
   people in the list can come later.
3. The most people one search may return. **Decided 2026-12-22:** 5 by default, up to 10.
