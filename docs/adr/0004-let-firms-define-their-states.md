# Run the reconciliation on state machines that firms define

Every record being reconciled has a state, such as "Matched" or "Waiting for partner", and moves between states by explicit steps. This shows where each record stands and how it got there. Firms work differently, so the states are data, not code. A firm writes them in a file with three state machines: one for records in the books, one for payouts and deposits at the bank, and one for the month end. All run on [looplab/fsm](https://github.com/looplab/fsm).

Two things move a record. The **check** moves it when it finds something new, such as a match. A **person** moves the records behind a problem, such as by approving a fix. The check then confirms the fix by finding the record matched.

A firm can name any states and moves. A file that breaks one of these rules is refused:

- A record settles by itself only when the check has proven it. A problem always waits for a person.
- Only a person can apply a fix. Settling a problem without a fix needs a note.
- Nothing can get stuck. Every problem can be settled, even one without a fix.
- The month cannot finish while a problem is open, and the books are checked again just before it does.
- Every move goes into the audit trail. The first check gets one line with the totals.

## Considered Options

- **States only for problems**: less code, but a matched record would have no history.
- **Fixed states with optional steps**: simpler, but each new way of working would need new code.
- **Any states, with no rules**: most freedom, but a firm could remove the approval or the audit trail by mistake.
- **Our own state machine**: possible, but the library is tested, small and has no dependencies.

## Consequences

- A month end keeps the states it started with. A changed file applies to the next one.
- Month ends that started before this change cannot continue, because the workflow now takes the states as input.
