- The live stream holds up with many pages open. A watchlist edit, a demo
  order, a trade, an alert change or a chart switch woke every open page's
  stream, and each re-read its symbols from the database; now only the
  pages of the account (or, for a chart, the session) that changed wake,
  and a chart switch reads nothing. Each stream is sent only its page's
  symbols and its own account's events, and an event is encoded once for
  all streams instead of once per page. Measured with `cmd/livebench`, a
  thousand streams with ten people at work: 6,700 database reads a second
  down to 1, CPU 79% of a core down to 43%, memory 273 MB down to 188 MB.
- After a restart, pages reconnect over a spread of time instead of all at
  the same instant.
- A page left for another closes its live stream. Chrome kept the page
  whole for the back button, stream and all, so every page visited held a
  stream on the server; on a plain HTTP/1.1 line six of them used up the
  browser's connections and the next request (a sign-out, a page) waited.
- `TRADER_LIVE_GZIP_MAX` sets how many streams are compressed at once (64
  unless set); each costs about 0.8 MB.
- The service unit tells Go's garbage collector the memory ceiling
  (`GOMEMLIMIT=240MiB` under the unit's 300 MB), so it collects harder
  before the kernel would kill the service. The deploy does not install the
  unit: set it once on the server, as the README says, along with nginx's
  `worker_connections`.
