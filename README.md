# Close-the-books agent

Bookkeepers close each month by proving that the books match what really happened. This agent does the checking for clients who take payments through Stripe. It follows the Stripe money through QuickBooks and the bank statement, lists the differences, and drafts a fix where one is safe. **Nothing in the books changes until a person approves it.**

![The demo page: Fable Print Shop is $674.96 off, with fixes waiting for approval](docs/demo.png)

> **Status:** a working demo on invented books. It does not connect to Stripe, a bank or QuickBooks yet.

## How it works

```mermaid
flowchart LR
    S[Stripe] --> E[Work out what the<br/>books should say]
    E --> C{Compare by<br/>fixed rules}
    Q[QuickBooks] --> C
    B[Bank statement] --> C
    C -->|proven| M[Match]
    C -->|not due yet| T[In transit]
    C -->|not proven| X[Exception, with a<br/>fix if one is safe]
    X --> P[A person approves<br/>or dismisses]
    P -->|check again| C
```

For example, a customer pays $398.58 and Stripe keeps a fee of $11.86. The books show one sale of $386.72, which is what was left. The total looks right, but sales and fees are both too low. The agent spots this and offers to record the full sale and the fee.

## What it will not do

- **Guess.** Two records match only when the amount is exactly the same and a second proof agrees: the same reference, or a date within 3 days when only one record fits.
- **Let AI decide.** Fixed rules find the differences and draft the fixes, so the same books always give the same result. No AI is used today. The plan is to use it only to word the explanations.
- **Risk counting money twice.** When the books might already hold the money, it reports the problem without a fix.
- **Take silence as a yes.** An unanswered exception stays open. A reminder is logged every 3 days, but sending it to someone is not built yet.

## Try it

You need Go. The sample firm has three clients: one clean, one slightly off and one badly off.

```sh
go run ./cmd/closebooks          # print what is wrong with the sample books
go run ./cmd/demo > demo.html    # make the page shown above, then open it in a browser
go test ./...
```

### Run it on Temporal

This runs each month end as a workflow that waits for your decision. It needs the [Temporal CLI](https://docs.temporal.io/cli).

```sh
temporal server start-dev   # in one terminal
go run ./cmd/worker         # in another

W=close-harbor-coffee-2026-11
temporal workflow query -w $W --type state
temporal workflow update execute -w $W --name decide \
  --input '{"by": "Your name", "move": "approve", "on": ["duplicate:qb_ch_9_again@a7e6e649", "missing:re_1@59f18b86"]}'
temporal workflow result -w $W
```

The query lists the open exceptions and their IDs. The sample books live in the worker's memory, but Temporal remembers the decisions. To start over, restart both the worker and the server.

## Read more

- [Architecture](docs/architecture.md): how the code fits together, and what keeps it safe
- [Glossary](GLOSSARY.md): what each term means
- [Decisions](docs/adr): why Temporal, why these three sources, and why amounts are stored in micros
- [Assumptions](docs/assumptions.md): choices that could still change
