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

## Let people sign in

Until this is set up, everyone shares one password. Afterwards the password no longer works.

1. In [Google Cloud](https://console.cloud.google.com/auth/clients), create an OAuth client for a web application. Add `https://<your site>/signin/callback` as an authorized redirect URI. Ask for no extra permissions, and publish the app so that it leaves testing.
2. Add these settings in Vercel, then deploy again:

   | Setting | Value |
   |---|---|
   | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | From step 1 |
   | `SITE_URL` | The address of the site, such as `https://books.example.com`. People need to use this address, because signing in from another one fails the first time |
   | `SESSION_SECRET` | At least 32 random characters, such as the output of `openssl rand -hex 32` |
   | `MEMBERS` | Who may sign in, such as `ada@gmail.com=partner, bo@gmail.com=preparer` |

Once sign-in is on, start over any month end that is under way, because its decisions carry typed names.

Approving a fix and starting a month end over need a partner. A preparer can do everything else. Each address must be Gmail or managed by a company on Google. To remove someone, take them off the list and deploy again. Changing `SESSION_SECRET` signs everyone out.

## Add a client with real records

One client can use a Stripe sandbox and a QuickBooks test company in Singapore dollars. Set up sign-in first, then add these settings and deploy again:

| Setting | Value |
|---|---|
| `LIVE_CLIENT` | The name to show, such as `Test shop` |
| `STRIPE_KEY` | A restricted test key that can only read balance transactions, charges, disputes, payouts and refunds |
| `QUICKBOOKS_CLIENT_ID`, `QUICKBOOKS_CLIENT_SECRET` | The development keys of an [Intuit app](https://developer.intuit.com) that has `<SITE_URL>/quickbooks/callback` as a redirect URI |
| `CONNECTION_SECRET` | At least 32 random characters. Changing it means connecting QuickBooks again |
| `QUICKBOOKS_ACCOUNTS` | The ID of the account that holds Stripe money, and the names of three others: `{"stripe":"99","fees":"Stripe fees","bank":"DBS","disputes":"Disputes"}` |
| `LIVE_MONTH` | The month to check, such as `2026-12`. Move it on when the month end before it is closed |

A partner then opens `/quickbooks` on the site once to connect the company, and uploads the bank statement. Approved fixes for this client do not change QuickBooks yet.

To have something to check, the site can make two to four invented sales in the Stripe sandbox every morning. That needs `CRON_SECRET` from below, and one more setting:

| Setting | Value |
|---|---|
| `STRIPE_SALES_KEY` | A second restricted test key, which can write payment intents, charges and refunds |

## Let the agent work every day

Vercel visits the site once a day, between 7 and 8 in the morning in Dubai. The agents then look at their books again, bring up new problems, and follow up on old ones. Corner Bakery, an invented client that gets new sales and mistakes every day, has an agent from the start. Other clients get one when a person starts their month end.

| Setting | Value |
|---|---|
| `CRON_SECRET` | At least 32 random letters and numbers. Vercel sends it with each visit. Without it, the daily visits are off |

## Get an email when the agent asks

The agent can email one address when it has new questions, with the client's name, each problem and its amount. [Resend](https://resend.com) has a free plan, and without a domain of your own it only sends to the address you signed up with.

| Setting | Value |
|---|---|
| `RESEND_API_KEY` | A Resend key that can only send |
| `ALERT_EMAIL` | The address you signed up with |
| `SITE_URL` | Optional: the address of the site, so that the email links to it |

## Answer questions

`/api/ask` answers questions about a client. A small open AI model sorts each question, and code writes the answer from the records. Only the question goes to the model. If the model is away or refuses the token, questions that name a time or a record still work.

Cloudflare runs open models with a [free daily allowance](https://developers.cloudflare.com/workers-ai/platform/pricing/). On its free plan, it refuses more questions that day instead of charging. Add these settings in Vercel, then deploy again:

| Setting | Value |
|---|---|
| `CLOUDFLARE_ACCOUNT` | The account ID from Workers AI, under "Use REST API" |
| `MODEL_KEY` | A Workers AI token from the same page |
| `MODEL_NAME` | Another model, if you want one. It is `@cf/qwen/qwen3-30b-a3b-fp8` by default |

To use a model on your own computer instead, set `MODEL_URL` to its address, such as `http://127.0.0.1:8080/v1` for llama.cpp. A site on the internet can't reach that address, so this suits a site that runs on the same computer.

To test a model, set the same values and run `go run ./cmd/evals`. With `CLOUDFLARE_ACCOUNT` and `MODEL_KEY` as GitHub secrets, the evals workflow on the Actions tab does it too.

## Limits

- **Shared password.** Without sign-in, people type their own name on a decision, and nothing proves it. That suits a test with invented books, not real financial records.
- **Reminders wait.** Nothing runs between visits, so a reminder that came due is logged at the next one.
- **Corner Bakery moves on.** Last month's bakery leaves the list on the 11th. If nobody finished it, its month end stays open in Temporal.
- **Old month ends go.** Temporal deletes a closed month end, with its audit trail, when the retention time is over.
- **Vercel's free plan** is for [personal or non-commercial use](https://vercel.com/legal/terms). Showing the site to clients needs the paid plan.
