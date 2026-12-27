# Put it on Vercel

The live site needs three accounts. All three cost nothing at the traffic of a demo.

```mermaid
flowchart LR
    P[Browser] -->|password| V[Vercel<br/>site and worker]
    V <-->|month ends| T[Temporal Cloud]
    V <-->|the books| N[(Neon Postgres)]
```

Vercel runs a program only while it answers a request. So the connections and the Temporal worker open with the first request and close after the last one. Temporal keeps every month end in between.

## Set it up

1. **Temporal Cloud.** Create a namespace in AWS `us-east-1` that uses API keys, with 90 days of retention. Then create an API key that can write to it.
2. **Vercel.** Import this repository. Add these four settings before you deploy:

   | Setting | Value |
   |---|---|
   | `SITE_PASSWORD` | A password of at least 12 characters |
   | `TEMPORAL_ADDRESS` | The namespace endpoint, such as `books.a1b2c.tmprl.cloud:7233` |
   | `TEMPORAL_NAMESPACE` | The full name, such as `books.a1b2c` |
   | `TEMPORAL_API_KEY` | The key from step 1 |

3. **Neon.** In the Vercel project, open Storage, create a Neon database in `us-east-1`, and connect it. That adds `DATABASE_URL`. Then deploy again.

Every push to `main` deploys by itself. If the site shows an error, the project's Logs page says why.

## Limits

- **Sign-in.** Everyone shares one password and types their own name. That suits a test with invented books, not real financial records.
- **Reminders wait.** Nothing runs between visits, so a reminder that came due is logged at the next one.
- **Old month ends go.** Temporal deletes a closed month end, with its audit trail, when the retention time is over.
- **Vercel's free plan** is for [personal or non-commercial use](https://vercel.com/legal/terms). Showing the site to clients needs the paid plan.
