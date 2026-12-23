# Help test rolly

Some parts of rolly are built but **need testers**. You can help in about 15 minutes. You do not
need to know how to program.

## Contents

1. [Stay safe](#1-stay-safe)
2. [Set up a practice rolodex](#2-set-up-a-practice-rolodex)
3. [Pick something to try](#3-pick-something-to-try)
4. [Tell us what happened](#4-tell-us-what-happened)

## 1. Stay safe

- **Use made-up people.** The practice rolodex below has them.
- **Never post real names, emails, photos or screenshots of your own contacts.** The reports page is
  public.
- **Never post a key, a token or a sign-in link.**

## 2. Set up a practice rolodex

First build rolly, as in [Getting started](user-guide.md#1-getting-started). Then:

```bash
./rolly demo ~/rolly-practice
```

```bash
./rolly serve --data-dir ~/rolly-practice
```

Open the link it prints.

## 3. Pick something to try

Pick one. The **ID** matches the [roadmap](roadmap.md).

| ID | You need | Try this |
|---|---|---|
| S1 | A Windows computer | Follow the [user guide](user-guide.md) from the start |
| S2 | Firefox or Safari | Merge a few practice cards, then unmerge one |
| S3 | Excel or Numbers | Press **Export to Excel**, then open the file |
| S4 | Any computer | Drag a file onto the import box in set-up; rename and reorder a list |
| A1 | An AI agent listed [here](roadmap.md#agents-that-need-testers) | Connect it, ask it to look someone up, then undo its change |
| C1 | ChatGPT or Claude's phone app, and a tunnel | Connect through the [remote door](../README.md#connecting-a-chat-app-on-the-web), then press **End** |
| M1 | [LM Studio](https://lmstudio.ai) or another model server | Turn on Find by meaning |

C1 gives your computer a public web address for a while. Try it only if you are comfortable with
that, and only with the practice rolodex.

## 4. Tell us what happened

[Send a tester report](https://github.com/agentic-incubator/rolly/issues/new?template=tester-report.yml).
You need a free GitHub account.

**"It worked" is just as useful as "it broke".**
