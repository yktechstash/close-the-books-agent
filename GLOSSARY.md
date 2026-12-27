# Multi-way Reconciliation Engine

Checking a month of books against what Stripe and the bank say happened.

## Language

**Firm**:
The bookkeeping business that uses the engine.
_Avoid_: Customer, user

**Member**:
A person who signs in for a **Firm**.
_Avoid_: User, account

**Preparer**:
A **Member** who works through the **Exceptions** but cannot approve a **Proposed fix**.

**Partner**:
A **Member** who can also approve a **Proposed fix**.
_Avoid_: Admin

**Client**:
A business whose books a **Firm** keeps.
_Avoid_: Tenant, account

**Payout**:
One transfer from Stripe to a **Client**'s bank.
_Avoid_: Settlement

**Expected entry**:
An entry that the books should contain, worked out from what Stripe reports.

**Match**:
Records proven to be the same money, by an exact amount and a second proof.
_Avoid_: Reconciled

**Exception**:
A difference that a person needs to look at.
_Avoid_: Error, alert

**In transit**:
Money that Stripe still holds, or has sent but the bank has not received yet.
_Avoid_: Pending, missing

**Record**:
One line being reconciled, from Stripe, QuickBooks or the bank statement. A matched pair counts as one.
_Avoid_: Item, transaction

**Flow**:
The states and moves a **Firm** has chosen for its **Records** or its month ends.
_Avoid_: Pipeline, process

**State**:
Where a **Record** or a month end stands. The **Firm** names it.
_Avoid_: Status, stage

**Move**:
A step from one **State** to another, made by a person or by the check.
_Avoid_: Transition, event

**Settled**:
In a **State** where nothing more has to happen.
_Avoid_: Resolved, closed

**Proposed fix**:
A change to the books that is waiting for approval.
_Avoid_: Correction

**History**:
Everything that happened to a **Client**'s books, one line at a time. It is never erased, unlike the audit trail of one month end.
_Avoid_: Log
