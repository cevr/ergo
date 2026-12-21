# Supported backends

Owner, 2026-11-29: "how can we make ergo as as self-contained possible and yet as scalable as possible without kind of locking people in to specific back ends". A backend is supported when the laws that hold for a contract's in-memory provider hold against it, shown by one command. This page lists the contracts, their laws, and the rule for adding a provider.

## The rule

1. A contract is an operation type with member laws, declared by the domain package that needs it (`AGENTS.md`). Each law calls one exported check, a function over the provider's operations. The law and qualification both run that check, so the law text exists once, and no provider has its own copy.
2. `qualify CONTRACT ADDRESS` (examples/qualify, the Api `qualify.Qualifier` of `modules/qualify`, which has the same CLI and MCP from one definition) runs every law of the contract against the provider at ADDRESS. For each law it draws the law's parameters with std `gen` and shrinks the first failing case. It answers each law as `Held` (with its case count), `Failed` (the smallest failing case, why the provider broke the law there, and the seed), or `NotRunnable` (no case could run because the provider did not answer, and the reason). It also reports the measured facts the laws rely on. It exits 0 only when every law held, and otherwise fails `Unqualified` with the whole report.
3. A provider's row below is added only with a qualification receipt, which is that report. The receipt is taken from a command the owner runs. No check here reaches a real cloud, and no check deploys or makes a paid call.
4. A provider address is chosen only in `cmd/qualify/main.ergo` (or in `providers.Open` for in-process ones). An application never imports a provider, so changing backend means changing one context.

## Contracts

### `objstore.Store` (modules/objstore)

This is the bucket that a fleet coordinates through (models/fleet). The contract is `qualify objstore ADDRESS`.

| Law | What must hold |
| --- | --- |
| `CreateIfAbsentRefusesSecond` | a second create of a key is `Exists` and leaves the first's bytes and tag |
| `PutIfMatchRefusesStale` | a put on the current tag writes; a put on a replaced tag, or on a deleted object, is `Stale` |
| `ReadAfterWrite` | a read gives what the last write wrote, under its tag |
| `RangeIsTheBytes` | a ranged read is those bytes, cut at the end |
| `CreateHasOneWinner`, `PutIfMatchHasOneWinner` | of 2 to 6 concurrent creates, or puts on one tag, exactly one wins |
| `ListAfterWrite` | List names exactly the keys written under its prefix and not deleted |
| `ListIsCompletePastAPage` | List names every key, sorted, past the provider's listing page. Qualification writes page+1 keys once: 1001 for an S3-compatible store, or 4 for the fakes, whose page is 3 |

Facts: conditional create honoured, conditional put honoured, read-your-write on one key, list order, and the page that was declared and the keys that were written past it.

The cases run in `objstore-qualify/N/` of the store, which is emptied after each case. A qualification needs that folder to itself.

| Provider | Address | Receipt |
| --- | --- | --- |
| memory | `memory` | examples/qualify case `objstore-memory` |
| file store | `file:DIR` | `qualify objstore file:DIR` (the module's laws: `ergo test modules/objstore/file`) |
| S3 REST answers in memory | `s3-fake` | case `objstore-s3-fake` |
| Cloud Storage answers in memory | `gcs-fake` | case `objstore-gcs-fake` |
| an S3-compatible endpoint over HTTP | `s3+http://HOST:PORT/BUCKET[?page=N]` | case `lists-stale-process` reaches one, the fake as a process of its own |
| S3, R2, GCS buckets | (signed requests) | none: these wait on AWS-CORE's SigV4 and are refused with that reason |

These faults of the fake (`s3-fake:FAULT`, package `s3fake`) must fail qualification, and each names the law it breaks: `ignores-if-match` (`PutIfMatchRefusesStale`), `lists-stale` (`ListAfterWrite`), `drops-acked-write` (`ReadAfterWrite`), and `first-page-only` (`ListIsCompletePastAPage`). The law `providers.EachFaultIsNamed` holds it.

### `infra.Driver[P, A]` (modules/infra)

This is the driver of one kind of infrastructure object. The contract is `qualify infra ADDRESS`, and it runs over each kind the provider has. A driver's props are its own type, so the binding gives their generator.

| Law | What must hold |
| --- | --- |
| `AttrsIsApply` | Apply gives what Attrs says, so a plan's values are an apply's |
| `RetrySafe` | a second Apply of the same props gives the same object |
| `ReadAfterApply` | after an Apply, Read gives the object it gave |
| `DeleteIsIdempotent` | after two Deletes, Read gives None |

A case whose call fails proves nothing. It is rejected and does not count, and a driver none of whose calls succeed is `NotRunnable`.

| Provider | Address | Receipt |
| --- | --- | --- |
| memory (dirs, files) | `memory` | case `infra-memory` |
| infra-local over a file system in memory | `local` | case `infra-local` |
| infra-local on the host | `local:DIR` | case `infra-local-dir` |

## Adding a contract or a provider

- **A contract.** State its laws as member laws over exported checks. Write a suite package in `modules/qualify` that turns each check into a `qualify.Law` over a provider value. Name the contract in `providers.Open`.
- **A provider.** Bind its address in `cmd/qualify/main.ergo`, run `qualify CONTRACT ADDRESS`, and add its row here with the receipt.

A suite never restates a law: a suite law that is not the contract's check is a copy, and a copy is what this rule exists to prevent.

*Prior art:* celld's `diagnose` checks a bucket for conditional create and overwrite, read-after-write and ranged reads before the bucket is used ([celld guarantees](https://celld.dev/docs/guarantees/)). Here those checks are the contract's laws themselves. Jepsen and Hedgehog run model properties against a real implementation, and Terraform's acceptance tests run against a configured provider.
