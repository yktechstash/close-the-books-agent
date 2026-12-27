# Store amounts in micros

Every amount is a whole number of millionths of its currency unit, so $300.00 is 300,000,000. Whole numbers keep matching exact, and micros leave room for fractions of a cent, such as fee calculations and exchange rates. Amounts are converted once, as they arrive from Stripe, the bank file and QuickBooks.

## Considered Options

- **Whole cents**: also exact, but cannot hold a fraction of a cent.
- **Floating-point numbers (`float64`)**: rounding can drift, so two equal amounts may not compare as equal.

## Consequences

- Stripe sends most currencies in their smallest unit, which is not always a cent, so the conversion depends on the currency.
- Anything written to QuickBooks must come to a whole smallest unit of its currency, such as a cent or a yen. The engine raises an exception instead of rounding silently.
