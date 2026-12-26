# Choose your own states

Every record in the reconciliation has a state, and a matched pair counts as one record. A firm's file describes three state machines: `books` for each record compared between Stripe and QuickBooks, `bank` for each payout and deposit, and `month` for the month end. [partner-review.json](../flows/partner-review.json) is a full example. Without a file, the agent uses [default.json](../flows/default.json):

```mermaid
stateDiagram-v2
    [*] --> ToCheck
    ToCheck: To check
    NeedsReview: Needs review
    FixApplied: Fix applied
    ToCheck --> Matched: check finds a match
    ToCheck --> NeedsReview: check finds a problem
    NeedsReview --> FixApplied: a person approves
    NeedsReview --> Dismissed: a person dismisses, with a note
    FixApplied --> Matched: next check confirms it
    FixApplied --> Removed: next check finds the entry gone
```

The check can move a record from any state, but only when it finds something new. If someone edits a matched entry in QuickBooks, for example, it goes back to "Needs review".

```sh
go run ./cmd/flows my-firm.json     # check the file and draw it
go run ./cmd/worker my-firm.json    # run month ends with it
```

## The file

| Setting | Where | What it means |
|---|---|---|
| `start` | flow | The first state |
| `states` | flow | Names in your own words. `"done": true` means settled. |
| `on_check` | books, bank | The state each result leads to. `matched`, `removed` and `exception` are required, and `in_transit` too for the bank. Add a [type of exception](architecture.md#one-check), such as `duplicate`, to give it its own state. |
| `moves` | flow | Each has a `name`, the states it can start `from`, and the state it leads `to` |
| `needs` | move | `note` for a written reason, `fix` for a problem that has a proposed fix, `another_person` for someone other than whoever made the last move. If the month has only moved by itself, that is whoever settled the last problem. |
| `does` | books move | `apply_fix` changes the books |
| `auto` | month move | The move happens by itself once every problem is settled |

## What is always refused

- A problem that settles by itself, or a fix applied automatically.
- Settling a problem without a fix and without a note.
- A state that nothing leads to, or where work could get stuck.
- Leaving the month after it has finished, or an automatic move that could repeat forever.
- A setting the agent does not know, so a spelling mistake cannot pass unnoticed.

Some rules apply while the month end runs. Every move is recorded with a name, and the month cannot finish while a problem is open.

## Making a move

Send the move's name, and the IDs of the exceptions it is about. All the records behind an exception move together. Leave out `on` to move the month itself.

```sh
temporal workflow update execute -w $W --name decide \
  --input '{"by": "Omar", "move": "sign off"}'
```
