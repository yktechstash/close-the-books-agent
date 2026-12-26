# Close-the-books agent

A tool to check a month of books across Stripe, the bank and QuickBooks. It will list what is missing, duplicated or wrong, and draft a fix for each problem. A person will approve every change.

## How it will work

1. Work out what the books should say, from what Stripe reports.
2. Compare that with QuickBooks and the bank statement, using fixed rules.
3. Explain each difference and draft a fix.
4. Wait for a person to approve. Silence is never approval.

The same books always give the same result, because AI never decides whether two records match.

## Status

Early development. Nothing runs from end to end yet. [Assumptions](docs/assumptions.md) lists what is not settled yet, [GLOSSARY.md](GLOSSARY.md) defines the terms, and [docs/adr](docs/adr) records the main decisions.

## Develop

```sh
go test ./...
```
