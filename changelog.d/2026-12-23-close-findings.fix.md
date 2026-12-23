- Alerts look at every candle they missed. Two closes that arrive together (a
  late source) are each held to the one before, and after a restart the minutes
  the server was away are read, up to an hour of them; the message says which
  minute it was.
- The demo account's stops, targets and pending orders see what the market did
  between two price samples, from the closed one-minute candle, as alerts do.
  After a restart a stop closes at its own level, not at the price found then.
- The live stream dials again at once after a connection that had held; the
  wait used to double with every daily cut, up to half a minute.
- A news feed that answers "too many requests" is left alone for an hour.
  CoinDesk now checks for robots before its feed, and is no longer on by
  default.
- A visitor who opens the site while it restarts gets a page that loads itself
  again instead of a bare 502.
