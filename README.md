# Close-the-books agent

A tool to check a month of books across Stripe, the bank and QuickBooks. It will list what is missing, duplicated or wrong, and draft a fix for each problem. A person will approve every change.

## How it will work

1. Work out what the books should say, from what Stripe reports.
2. Compare that with QuickBooks and the bank statement, using fixed rules.
3. Explain each difference and draft a fix.
4. Wait for a person to approve. Silence is never approval.

The same books always give the same result, because AI never decides whether two records match.

## Status

Early development. It runs from end to end on invented sample books. It does not connect to Stripe, a bank or QuickBooks yet, and explanations use fixed wording rather than AI. [Assumptions](docs/assumptions.md) lists what is not settled yet, [GLOSSARY.md](GLOSSARY.md) defines the terms, and [docs/adr](docs/adr) records the main decisions.

## Try it

Check the sample books and print what is wrong:

```sh
go run ./cmd/closebooks
```

Run a month end on Temporal, using the [Temporal CLI](https://docs.temporal.io/cli):

```sh
temporal server start-dev   # in one terminal
go run ./cmd/worker         # in another

W=close-harbor-coffee-2026-11
temporal workflow query -w $W --type state
temporal workflow update execute -w $W --name decide \
  --input '{"by": "Your name", "approve": ["duplicate:qb_ch_9_again@a7e6e649", "missing:re_1@59f18b86"]}'
temporal workflow result -w $W
```

The query lists the open exceptions and their IDs. An ID changes when the details behind it change, so an approval never applies to something you have not seen.

The sample books live in the worker's memory, but Temporal remembers the decisions. To start over, restart both the worker and the server.

## Develop

```sh
go test ./...
```
