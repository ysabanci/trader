- Searching a symbol or the news for an ordinary word like "dump" or
  "backup" works, and so does the chart of an instrument with such a word in
  its name. The server's filter for attack scans looked for these words in
  the whole address and silently closed the request, so the page never got
  an answer. It now looks at the path only, and a test checks every address
  the panel uses against it.
- Backups are readable by their owner only (0600). Each holds every
  account's password hash and sessions, and was readable by everyone on the
  server.
