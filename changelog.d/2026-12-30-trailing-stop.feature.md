- A demo position's stop can move by itself. "Trailing stop" has it follow the
  price at the distance it stands when it is turned on, never back; moved by
  hand it goes on from the new distance. "Breakeven at 1R" takes it to where
  the trade loses nothing, commission included, once the profit equals what
  the first stop risked. Both run on the server, with the page closed too, and
  read the one-minute candles for what happened between two prices.
- A level moved on the page is sent alone, so changing the target no longer
  sends an older stop with it.
