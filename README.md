# Multi-way Reconciliation Engine

Bookkeepers close each month by proving that the books match what really happened. This engine does the checking for clients who take payments through Stripe. It follows the Stripe money through QuickBooks and the bank statement, lists the differences, and drafts a fix where one is safe. **Nothing in the books changes until a person approves it.**

![The demo page: Fable Print Shop is $674.96 off, with fixes waiting for approval](docs/demo.png)

> **Status:** a working demo on invented books, with a live version you can [put on Vercel](docs/deploy.md). One client can also use [real records](docs/deploy.md#add-a-client-with-real-records) from a Stripe sandbox and a QuickBooks test company.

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

For example, a customer pays $398.58 and Stripe keeps a fee of $11.86. The books show one sale of $386.72, which is what was left. The total looks right, but sales and fees are both too low. The engine spots this and offers to record the full sale and the fee.

## What it will not do

- **Guess.** Two records match only when the amount is exactly the same and a second proof agrees: the same reference, or a date within 3 days when only one record fits.
- **Let AI decide.** Fixed rules find the differences and draft the fixes, so the same books always give the same result. AI only works out what a question means, and code writes the answer from the records.
- **Risk counting money twice.** When the books might already hold the money, it reports the problem without a fix.
- **Take silence as a yes.** An unanswered exception stays open. A reminder is logged every 3 days, but sending it to someone is not built yet.

## An agent keeps watch

On the live site, each month end can have an agent. It looks at the books after every decision and, once [daily visits](docs/deploy.md#let-the-agent-work-every-day) are set up, every day. It works out what probably happened and writes a question for people about each problem. It can start a month end with the default states, but it has no way to approve or dismiss anything.

```mermaid
flowchart LR
    D[Every day] --> L[Look at the books]
    L --> I[Work out what<br/>probably happened]
    I --> A[Write a question<br/>for what is new]
    A --> W[Wait]
    W -->|a person decides| L
    W -->|the next day| L
    L -->|the month is done| E[Stop]
```

- **It gives new problems time.** A record from the last 3 days may still be entered, so the agent waits before it asks.
- **It goes on by itself.** An approval wakes it. It checks that the problem is really gone, and says so in the history.
- **You can ask about the past.** "What happened to the recon in the last 15 days?" gets an answer that code writes from the permanent history. A small open model only sorts the question, and never sees the books.

The agent's questions and the answers are in the site's API and history. The page does not show them yet. The agent can also [send an email](docs/deploy.md#get-an-email-when-the-agent-asks) when it has new questions. See [how the agent works](docs/architecture.md#the-agent).

## Every record has a state

The reconciliation runs on a state machine, so you can always see where each record stands and how it got there. A matched pair, such as a Stripe sale and its QuickBooks entry, counts as one record. Every firm works differently, so a firm lists its own states in a file. This example asks the client about unclear records and has a second person approve each fix. These are its main states:

```mermaid
stateDiagram-v2
    state "To check" as s0
    state "Matched" as s1
    state "Open" as s2
    state "Waiting for client" as s3
    state "Waiting for partner" as s4
    state "Fix applied" as s5
    state "Dismissed" as s6
    [*] --> s0
    s0 --> s1: matched
    s0 --> s2: problem
    s0 --> s3: unclear
    s2 --> s3: ask client
    s3 --> s2: client replied
    s2 --> s4: propose fix
    s4 --> s5: approve, by another person
    s4 --> s2: send back
    s2 --> s6: dismiss
    s5 --> s1: next check confirms it
```

The bank side and the month end have state machines of their own. A file that would remove the approval or the audit trail is refused. See [how to write one](docs/states.md).

## Try it

You need Go. The sample firm has three clients: one clean, one slightly off and one badly off.

```sh
go run ./cmd/closebooks          # print what is wrong with the sample books
go run ./cmd/demo > demo.html    # make the page shown above, then open it in a browser
go run ./cmd/flows flows/partner-review.json    # check a firm's states and draw them
go test ./...
```

### Run it on Temporal

This runs each month end as a workflow that waits for your decision. It uses the default states and needs the [Temporal CLI](https://docs.temporal.io/cli).

```sh
temporal server start-dev   # in one terminal
go run ./cmd/worker         # in another

W=close-harbor-coffee-2026-11
temporal workflow query -w $W --type state
temporal workflow update execute -w $W --name decide \
  --input '{"by": "Your name", "move": "approve", "on": ["duplicate:qb_ch_9_again@a7e6e649", "missing:re_1@59f18b86"]}'
temporal workflow result -w $W
```

The query lists the open exceptions, their IDs and the moves you can make. The sample books live in the worker's memory, but Temporal remembers the decisions. To start over, restart both the worker and the server.

## Read more

- [States](docs/states.md): how a firm writes its own, with an example
- [Architecture](docs/architecture.md): how the code fits together, and what keeps it safe
- [Glossary](GLOSSARY.md): what each term means
- [Decisions](docs/adr): why Temporal, why these three sources, and why amounts are stored in micros
- [Assumptions](docs/assumptions.md): choices that could still change
