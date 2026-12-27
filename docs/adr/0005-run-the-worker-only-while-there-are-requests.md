# Run the worker only while there are requests

The live site runs on Vercel, with Temporal Cloud and Neon Postgres, because all three are free at the traffic of a demo. Vercel pauses a program between requests, but a Temporal worker normally runs all the time. So the first request starts a worker, requests at the same time share it, and it stops after the last one.

## Considered Options

- **One small server for everything**: a normal, always-on worker, but it costs money every month and has to be looked after.
- **A worker on another host**: also always on, but it is one more account to manage.

## Consequences

- Vercel may run several copies of the app. A copy that stops can drop a step it had just picked up for another, so steps have short time limits and are tried again within seconds.
- Nothing happens between visits. Timers, such as reminders, run at the next one.
- The first request spends a moment connecting, which is why everything should be in the same region.
- Moving to an always-on server needs a small change: open the connections and the worker once, when the program starts.
