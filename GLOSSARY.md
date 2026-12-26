# Close-the-books agent

Checking a month of books against what Stripe and the bank say happened.

## Language

**Firm**:
The bookkeeping business that uses the agent.
_Avoid_: Customer, user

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

**Proposed fix**:
A change to the books that is waiting for approval.
_Avoid_: Correction
