# Check Stripe, the bank and QuickBooks, with the bank side uploaded

The engine follows money from Stripe to the bank to QuickBooks, because the clearest buyers ask for bank lines to be matched. The bank side comes from an uploaded statement file, because QuickBooks does not give other apps the bank lines that are still waiting for review.

## Considered Options

- **Stripe against QuickBooks only**: quicker to build, but it misses the bank matching that buyers ask for.
- **Copying Stripe records into QuickBooks**: QuickBooks' own Stripe connector already does this.
