# Assumptions

Working choices that have not been confirmed. Any of them can change.

- AI only sorts questions about the past. Rules decide matches, and code writes the explanations, the fixes and the answers.
- A person approves every change. Similar fixes can be approved together, and each one keeps its own record.
- A firm chooses its states in a JSON file. The safety rules in [ADR 4](adr/0004-let-firms-define-their-states.md) always hold.
- "Another person" means someone other than whoever made the last move on that exception, or on the month. With sign-in, the email address counts. With the shared password, this relies on people typing their own name.
- An unanswered exception stays open, and a reminder is logged.
- A second proof is a shared reference, such as an invoice number, or a date within 3 days when only one record fits.
- The books being checked are the entries in one QuickBooks account that holds Stripe money, so cash sales are not part of the check.
- Version 1 handles one currency per client, and automatic Stripe payouts only.
- The sample firm has three clients: one clean, one slightly off and one badly off.
- In QuickBooks, every sale, fee, refund, dispute and payout has an entry of its own. A payout's memo holds its Stripe ID.
