# Keep Temporal in version 1

A check of one month's books can wait days for a person to approve fixes. We run it on Temporal, which holds those waits safely through restarts and shows buyers how the approval process works. The cost is one more server to host.

## Considered Options

- **Approvals as rows in Postgres, without Temporal**: simpler to host and explain, but it hides the engineering that technical buyers look for.
