- Turning notifications on takes one tap again. Chrome's push service
  sometimes refused the subscription it had just made: the test answered
  410, the subscription was dropped and the tap had to be repeated (twice in
  a row on 2026-12-12). It now makes one fresh subscription after two
  seconds and tries again before reporting a failure.
