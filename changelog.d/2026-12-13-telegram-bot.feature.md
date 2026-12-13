- The Telegram bot answers commands as well as sending notifications,
  typed the way traders type them: no slash needed, any case, Turkish
  letters or not, symbol and timeframe in either order. `fc btc 5m` sends
  a picture of the chart in the panel's look (candles, volume, the last
  price on the axis); `f eth` gives the price, the day's change and its
  range. A chat linked to an account can also ask for that account's
  alerts (`alarmlar`), its demo account with live P/L (`poz`) and its
  latest journal trades with R and win rate (`islemler`). `/yardim`
  lists everything, and the commands show in Telegram's menu.
- Each chat has a rate limit; past it the bot says so once and then waits.
