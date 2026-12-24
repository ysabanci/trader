# Changelog

Versions follow [Semantic Versioning](https://semver.org) and are given at
milestones only: each milestone is a minor version (a major one for a
breaking change), a tag and a GitHub release. Fixes ship as they are ready,
collect in changelog.d/ and appear in the next milestone's notes
(`./changelog.sh release`); the running build is identified by its commit
(`/api/health` → `build`).

## Unreleased

Collected in [changelog.d/](changelog.d/), one file per change, until the
next milestone: `./changelog.sh show` prints them as they will read here.

## v1.17.0 — Try it first (2026-12-20)

- A **price strip** along the bottom of every page: the favourites (the
  whole watchlist while none are starred) with live price and the day's
  change, a click opening the symbol on the chart. On by default on a
  desktop, off on a phone; the account menu and ⌘K toggle it.
- Beside the chart's symbol, **☆** makes it a favourite (adding it to the
  watchlist first) and **▾** lists the last eight symbols opened on the
  device; ⌘K opened empty offers them first, so ⌘K ↵ goes back.
- **Trade arrows** on the chart: each journal trade on the symbol, the demo
  account's closed ones among them, as an arrow at its entry and its exit
  on the bar the time falls in, joined by a dashed line green for a win and
  red for a loss. The pointer on either names the trade: side, lots,
  account, prices, P&L, R and outcome. A layer of its own, on by default;
  the backtest book's replayed trades are left off.
- **%** beside log: the price scale as change from the first bar on screen.
  Plain, log and percent now apply to every chart of a multi-chart layout.
- **One-click trading** for the demo account: ⚡ beside SAT/AL makes them
  deal at market with the lots between them, no ticket. Off by default and
  asked about the first time; while on, the lots' worth in dollars shows
  under the box, in the warning colour past the balance.
- **Sistem**, for the administrator, in the account menu: every part of the
  server on one table — the build and uptime, the last day's 5xx answers,
  the local and off-site backups, disk and database size, the Binance
  streams, the price poller, the calendar, Telegram, mail, push, each news
  source, pending sign-ups and alerts — each with its state, last success
  and last error. The parts report as they work; one that stops reporting
  success (a backup not taken for 36 hours) shows as failing. The off-site
  backup job leaves its result beside the database for the page to read.
  Until now a source refused for weeks or a push service that kept failing
  was only in the log. A line that keeps failing for ten minutes is told on
  Telegram (the server's messages) once, and again when it recovers; a
  warning stays on the page.
- Notifications on a device, without Telegram. **Bu cihaza bildirim aç** in
  the alerts pane turns on Web Push for that browser: alerts, ICT events,
  demo fills and calendar warnings then arrive as notifications with the
  page closed — on an iPhone in the home-screen app (iOS 16.4+), on Android
  and desktop browsers as they are. The server encrypts each message to the
  browser (RFC 8291) and signs it with its own VAPID key (RFC 8292), made
  once and kept in the database; it posts only to the known push services
  (Google, Mozilla, Apple, Microsoft). A device stays on when its session
  merely runs out, and is dropped when it is signed out of, when the account
  signs out elsewhere or changes its password, or when its push service says
  it is gone — the browser then lets go of it too, so turning on again makes
  a new one; an account keeps ten. With notifications on here, the open
  page no longer shows a second notification of its own. Checked end to end
  against Google's push service: a test message from the server came back
  to Chrome and was shown.
- A phone held sideways gives the chart most of the screen. The bottom bar
  becomes a rail down the left, the top bar slims to 40 px and the chart's
  head is one row (it wrapped to two), so on an iPhone's 390 px the chart
  goes from 182 px to 308 px. Panes — Pozisyon, Alarm — open from the right
  with the chart beside them, and the notch is kept clear on either side.
  Held upright, nothing changes.
- On an iPhone, a finger held still on the chart for half a second opens
  the menu a right click opens: Alarm kur · fiyat and the demo orders on the
  empty plot, the drawing's menu on a drawing. Safari sends no contextmenu
  for a long press, so an alert at a price on the chart could not be set
  there at all. Android, which sends its own, still opens the menu once.
- Alerts are handled on the chart, as on TradingView. Each armed alert has
  a label by the price axis saying what it waits for, and a price alert
  also has its line and its price on the axis. Drag the line or the label
  to move the alert. Click to open it and edit its price, condition,
  trigger, repeat, expiry and note. Right-click for edit, stop and remove,
  or use the label's ✕, which deletes with a few seconds to undo. A row of
  the alerts list opens the same editor, and saving a stopped alert sets it
  going again.
- The condition is chosen as on TradingView. Crossing comes first and is
  the default: it fires whichever way the price comes. Crossing up and
  crossing down are in the same list. A zone can now also wait for the
  price to leave it (exiting), on a touch, on a minute's wick or on a
  candle's close.
- Drawings look closer to TradingView's. Lines are whole pixels wide (1–4,
  new ones start at 2) and level lines sit on the pixel grid, so they are
  sharp instead of soft. Labels use the chart's own font and write prices
  the way the axis does (89,920.11). A selected drawing shows round
  anchors, and the drawing under the pointer shows them faintly.
- Fibonacci levels each take TradingView's colour, with the band between
  two levels washed in it, and read "0.618 (90,028.25)". Choosing a colour
  of your own still draws every level in it.
- Measure, price range, date range and date + price range draw the box
  between the two points, an arrow along what is measured and a solid
  badge with the change, its percentage, the bars and the time it covers
  (37 bar, 9sa 15dk). A fall is shown in red. The info line shows the
  same readout and the line's angle.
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
- The alert form names its field "Fiyat" and no longer opens at the price
  now, where an alert left unchanged went off at once: it opens at the level
  last clicked on the chart (or under the pointer for ⌥A), or empty with the
  price now as a hint. Under the field, "şu andan ▲ 1.2%" follows the price.
- Koşul and Tetik sit under "Gelişmiş"; the way a crossing goes is read from
  the price. Above Kur, one sentence says the alert as it will be set:
  "BTCUSDT 48,000.00 seviyesini yukarı keserse · bir kez · süresiz · yalnız
  bu sayfa".
- Opened from the alarm list (+ Fiyat alarmı, the pencil), the form sits on
  top of the list instead of covering it.
- An alert's tag on the chart says its price (▲ 48,175.70 · 15 dk) instead of
  "Kesişme", and leaves the price axis to its own prices.
- The alarm pane has three tabs: Alarmlar, Otomatik (sweeps, level and ICT
  alerts) and Bildirimler (this device, Telegram, the test message); the last
  one used opens.
- The list puts armed alerts first and folds the rest under Geçmiş. Each row
  says its state in words (aktif, çaldı · 13/12 08:01, durdu) and how far its
  level is from the price (▲ 2.7%), live. A fired alert's dot is grey, not
  the green of a rise.
- A row's note opens whole on a tap; the pencil edits. On a phone the row's
  buttons are always shown, and larger.
- Level switches carry two lines (PDH, then "dünün yükseği · 89,485.60"), and
  each automatic section has a "?" that explains its terms on a tap.
- When an alert would reach no one but an open page, a yellow strip on top
  says so, with "İzin ver" to turn this device's notifications on.
- The candles' colours are yours to pick: Grafik ayarları (the gear in the
  axes' corner, or … → Grafik ayarları) has a swatch for rising and one
  for falling candles, dressing body, outline and wick on either theme, and
  "Temanın renkleri" to go back. The choice stays on the device, like the
  other chart settings.
- On a phone, a pane's sheet has two heights. It opens at half the screen;
  pulled up by its handle it takes the screen between the top bar and the
  bottom bar, pulled down it goes back to half, and from half it closes. A
  flick takes the next stop its way. The alert form opens the sheet at full
  height, and a full sheet keeps the chart's legend under it.
- After the handle was dragged, the next tap on it was swallowed; it is not.
- The instrument's name above the chart opens a symbol search, as on
  TradingView, and so does typing a letter or a digit on the chart (the
  tools' letters, W and J keep their keys). A pick opens the symbol on the
  chart without adding it to the watchlist.
- Grafik ayarları carries the theme and the time zone as well, the same
  switches as the account menu's and the status bar's.
- An account can be deleted: Profil → Hesabı sil, with the password. The
  account and everything in it go at once and for good — watchlist, alerts,
  drawings, saved charts, the demo account, the Journal, settings, sign-in
  records, linked chat and devices — and copies in backups within about 30
  days. The only administrator cannot delete their account.
- **İlk adımlar**: for an account's first two weeks a small card on the
  chart names three steps — open a symbol of your own, set an alert, link
  Telegram or turn this device's notifications on. A press opens the place
  each is done in, what is done is ticked wherever it was done, and the card
  goes when all three are, or on ×. On a phone it is one line until touched.
- **Look around without an account**: *Hesap açmadan dene* on the sign-in
  page, or the address `/demo`, opens a sample account with a journal, an
  open demo position, drawings, alerts and a prop account in it. Its trades
  are worked out by two plain rules on real candles and built again every
  day. Nothing in it can be changed, only the starting watchlist's symbols
  open, and nothing about the visitor is stored. `--guest=false` turns it
  off; Sistem says how many are in.
- **Kullanıcılar**, for the administrator, in the account menu: a line per
  account with its last visit, whether it came back in its second week, the
  last 28 days as a strip, and how many alerts and trades it has. Only the
  day of a visit is kept, for 180 days. The page also counts how often the
  sample account was opened.

### Fixes

- The live stream costs a seventh of the data. With a watchlist of fifteen
  and a chart open it carried about 6 MB an hour, most of it quotes
  repeating the same keys; it now goes gzipped over the whole stream,
  flushed after each event, so every event still arrives at once: 0.9 MB an
  hour, measured on a two-minute recording. A stream's compressor holds
  about 800 KB, so at most 64 streams are compressed at once and the rest go
  as before; `TRADER_LIVE_GZIP=0` turns it off.
- Every schema master has ever written (23 since 2026-08-17, in
  `internal/store/testdata/upgrade`) is upgraded in the tests and has to come
  out exactly like a new database, rows and all. The first run found the
  drawings index depending on a file's age: a file from August held a second
  copy of the owner index, a newer one an index no query used. Both go, once.
- The chart opens sooner, most of all on a phone's line. A live bar that
  arrived before the chart's first page went into the empty chart, the
  history pager took that lone bar for the left edge and fetched a second,
  identical page, which then raced the real one for the line. The first page
  is now asked for alongside the watchlist and the symbol's timeframes, not
  after each of them in turn, and identical reads asked at the same moment
  (the watchlist, the demo, the prop account and the alerts at start) go out
  once. Measured on Lighthouse's phone profile (150 ms, 1.6 Mbps, CPU ×4),
  median of five: chart ready from a cold cache 3.3 s → 3.0 s, warm 1.8 s →
  1.4 s, Pano 2.2 s → 2.1 s; 137 KB less on most opens.
- A failed off-site backup reaches Telegram once. The backup job sent its
  own message and the Sistem page sent another ten minutes later; the job
  now writes only to the Sistem page, and messages itself only when the
  service is down and cannot.
- A release that fails its checks after install puts the previous one back
  by itself (the database too, if the previous binary cannot open it), so a
  bad deploy no longer leaves the site down until someone types the
  rollback command.
- Turning notifications on takes one tap again. Chrome's push service
  sometimes refused the subscription it had just made: the test answered
  410, the subscription was dropped and the tap had to be repeated (twice in
  a row on 2026-12-12). It now makes one fresh subscription after two
  seconds and tries again before reporting a failure.
- Searching a symbol or the news for an ordinary word like "dump" or
  "backup" works, and so does the chart of an instrument with such a word in
  its name. The server's filter for attack scans looked for these words in
  the whole address and silently closed the request, so the page never got
  an answer. It now looks at the path only, and a test checks every address
  the panel uses against it.
- Backups are readable by their owner only (0600). Each holds every
  account's password hash and sessions, and was readable by everyone on the
  server.
- Journal statistics agree with each other. A journal of demo trades runs
  from the demo account's own start whether or not Demo is picked; under
  Tüm hesaplar it ran from the settings' 10,000 $, for a 200% return and a
  −113.9% drawdown beside a 0% win rate.
- With several accounts shown together, the return, the drawdown and the
  daily limit ask for one to be picked instead of adding up balances that
  do not add up.
- The R figures say how many trades they leave out: a trade closed without
  a stop or a Risk ($) is counted "R'siz" ("R'li 1 / 7 işlem") and no
  longer shows as open (●) in the calendar.
- A balance that falls below zero shows no drawdown but a note that the
  start balance is too small for these trades.
- Journal settings say whom their rules hold for: every account from this
  start, the demo account from its own.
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
- On a phone a pinch on the chart zooms the chart's bars. The chart area
  handed the pinch to the browser, and iOS Safari zoomed the whole page
  like a picture instead, the app shrinking into a corner.
- On a phone, dragging an alert, a demo stop or target or a pending order
  moves that line alone: the chart no longer pans under the finger as well,
  and the line lands where the finger lifts. A finger also takes a line
  from 12 px away (a mouse keeps its 4 px).
- A long press on an alert's line opens its menu and leaves it open: lifting
  the finger no longer opens the alert's edit box on top of it.
- A demo line's drag that the system cancels (iOS's own gestures do) puts
  the line back; before, the next tap anywhere sent the stop or target to
  where the finger had last been.
- Every price is written one way. A Binance symbol whose chart has not been
  opened takes its places from its live prices (XAGUSDT 57.30, not
  57.30000), and Pano's watchlist and latest alerts use the chart's format
  (48,672.73, not 48672.73; GBPUSD 1.28900, not 1.289).
- Nothing on screen is written smaller than 11 px any more: watchlist and
  menu headings, badges, the session table, the phone's bottom bar, the
  Journal's charts and the counts on icons were 8–10.5 px. Chips a hand picks
  are 12 px.
- Secondary grey text is darker in the light theme and lighter in the dark
  one, so it reads at 4.5:1 or better on every ground (it was 3.2–4.2:1).
- The live connection dot says its state by shape as well as colour (filled
  when live, a ring otherwise), and its tip names the state where the word is
  hidden.
- A chart on a phone opens on some 60 candles 4.5 px or more apart; it
  showed 190 squeezed into a line. A narrower desktop pane keeps the same
  proportions.
- Countdowns write hours as "sa" (19sa 56dk, 1g 2sa), and the calendar
  spells out "Beklenti" and "Önceki" instead of T and Ö.
- The positions panel says it is the demo account.
- Pano opens at once on the last figures this account saw on this device
  and refreshes them in place (cleared on signing out); its cards sit in at
  most three columns, and "Son çalan alarmlar" says what the card lists.
- The Journal's calendar on a phone writes each day short (+846, −1.9K)
  instead of cutting it, its figures sit in two columns with none hidden
  off the edge, and the last week no longer runs under the legend.
- Menu descriptions say what an indicator does without naming other
  products.
- The Haberler list says "yükleniyor…" and shows grey rows until it is in,
  instead of an empty space under the pinned strip that read as "only six
  headlines".
- It comes 100 headlines at a time, the next 100 as its end scrolls into
  view, instead of 500 at once. A new batch arriving keeps as many as are
  shown, and another filter starts again at the top.
- A page of headlines reads the feeds by time through a new index
  (news_feed_published) instead of sorting all of their 60 days: on 120,000
  headlines a page went from 67 ms to 11 ms and the trending count from
  90 ms to 18 ms on a laptop.
- A source that is switched off says "kapalı", and one that turns automated
  readers away says "⚠ erişim yok", where a bare 0 stood.
- ↻ no longer ends in "Cannot set properties of null" with the button left
  disabled.
- On Android, after the browser had been in the background, everything drawn
  over the candles (drawings, the open position, alerts, the bar countdown,
  calendar flags) could shrink to about a third of its size in the chart's
  top left corner and leave pieces behind as the chart moved. Chrome gives a
  backgrounded tab's canvas back reset, and the layer only set its scale when
  its size changed. It now sets the scale and clears the whole canvas on every
  frame, and redraws as soon as the canvas is given back.
- On a phone, the demo account's lines, the alerts and the drawings move with
  the candles when the chart is dragged up or down. Nothing repainted them
  during the drag there, so they stayed behind until the next price came.
- A finger that takes a line right after a flick stops the chart; before, it
  glided on under the line for up to a second.
- A finger takes a line from 20 px away (it was 12), the nearer one where two
  are close, and the line moves as far as the finger instead of jumping
  under it.
- Holding a finger on the chart to read a price brings the crosshair even if
  the finger wavers a little; before, 5 px in the first quarter second moved
  the chart instead. Reading up and down no longer switches the price scale
  off auto, and the price menu opens when the finger lifts, not over the
  crosshair.

## v1.16.0 — Alerts for everyone (2026-12-06)

- Every account can link its own Telegram: Alerts → Telegram'ı bağla opens
  the bot with a one-time code, good for ten minutes, and pressing Start
  there sends that account's alerts, demo fills and calendar warnings to
  that chat. Before, only the administrator's alerts reached Telegram;
  anyone else's stayed on the page. Ayır in the pane, or /stop in the chat,
  unlinks it. The administrator's messages still follow the service's chats
  and the private/group table.
- ICT alerts are each account's own: in the alerts pane, ICT alarmları picks
  up to ten symbols from the watchlist, the timeframes (15m, 1h, 4h), the
  events (MSS, CISD, SMT, CRT) and optionally the killzones they may come
  in, and they go to that account's Telegram. A symbol and timeframe
  several accounts watch is read once per close. Before, BTC on 1h and 4h
  went to the administrator alone; an administrator who has not chosen
  still gets exactly that.
- One-click level alerts: the alerts pane has a switch for each of the
  symbol's levels — PDH, PDL, PWH, PWL, the Asian and London ranges' high
  and low, the New York midnight open — set to fire on a touch or on a
  sweep (traded through and closed back on 15-minute candles). The alert
  follows the level: when the day or the week turns it moves to the new
  one, and it reports each level once, so it is set once rather than every
  morning. The London range is new to the level detector; the older
  "swept" switch keeps to the levels it names.
- Alerts read candles as well as live prices. A touch alert also looks at
  every one-minute candle that closes: a spike to the level between two
  samples (fifteen seconds apart on a polled market, a second on a stream)
  went unnoticed and now fires, at most about a minute late, naming the
  candle's time. A new Tetik choice in the alert dialog makes an alert wait
  for a candle close instead, from one minute to daily: it fires when a
  candle of that timeframe closes beyond the level after the one before
  closed short of it (inside a zone, for a zone), and touches do not count.
- US500 and NAS100 trade around the clock and in real time: they are
  Hyperliquid's S&P 500 and Nasdaq 100 perpetuals, at the cash index's
  level, read on the broker's 17:00 New York day like gold and forex. A
  watchlist's cash S&P 500 and Nasdaq 100 rows move to them where they
  stood; the cash indices stay searchable as SPX and NDX, and alerts and
  drawings set on them stay there.
- Lighter on a phone. The live stream sends a page only the prices it can
  show (the account's watchlist, demo orders and positions, open journal
  trades, the session's charts) and only its charts' candles; before, every
  page got every symbol anyone streamed. On a phone or tablet the stream
  closes once the page has been in the background for 30 seconds and
  reopens on return, catching up as after a sleep; a desktop keeps it for
  the alert's notification. The watchlist is painted once a frame, its
  flash without forcing a layout per quote.
- Added to a home screen, the app has its own icon and opens without the
  browser's bars (a web app manifest). A phone held sideways gets one chart,
  as its shell already treated it as a phone; the sign-in page and the
  Journal's panels follow the browser's bar as it comes and goes; asked for
  less transparency, the frosted bars are solid.
- Ready for more accounts: each account's requests are paced (market data
  2 a second, writes 1, any request 5, each after a burst well above real
  use; a news refresh or a test alert 1 in 30 seconds), and a watchlist holds
  up to 100 symbols and the news up to 50 sources. Past a limit the answer
  says how many seconds to wait. Every account shares the server's address
  with the price sources and its Telegram bot, so one account asking too fast
  would have them throttled for all; the admin is not limited.
- Profil has an About panel: the version, where prices come from, the chart
  library's notice and link, and that nothing shown is investment advice;
  the sign-in and sign-up pages say the same in a line.
- The server says on Telegram when its database passes 500 MB or its disk
  80 % (a new kind, Sunucu, to the owner's own chat); nothing is deleted.

### Fixes

- Gold, silver, oil and the other futures move live again: Binance serves
  their tickers and candles only at a new address, and the old one had gone
  quiet, so their prices, alerts and demo stops stood still.
- Switching pairs is quick again. A pair not opened for a while has a gap
  to fetch first, and the fetch was cancelled whenever the reader moved on
  or clicked again, so it started over each time and never finished (seen:
  ten seconds and nine starts for BTCUSDT 5m). Now a fetch is finished and
  kept even if nobody waits for it, a click on what is already loading
  waits for that load, and Binance's long gaps come four pages at once
  (sixteen days of 5-minute bars: 1.8 s to 0.6 s).
- Coming back after minutes away no longer leaves the chart without live
  candles: the page tells the server its charts again on every resync.
- A page left open overnight catches up when the machine wakes or the tab
  is looked at again: the live stream is reopened, and the demo positions,
  alerts, prop guard, home, sheet and news reread what changed meanwhile;
  the chart fills the bars it missed. A demo position the server had
  already closed (its stop filled at dawn) showed at noon and refused five
  closes; now a close that finds it gone rereads the list.
- Forex charts from Yahoo have no gaps between candles: Yahoo samples them
  (EURUSD, GBPUSD, AUDUSD and NZDUSD once a minute), so each bar opened
  apart from the one before and the one-minute chart was a row of flat
  dashes. Each bar now opens where the one before closed, as the market
  that traded between the samples did; the weekend's gap stays. The chart's
  flat-bar flag, for any source still sending flat bars, says so and moves
  the chart to fifteen minutes.
- A polled instrument's day (open, previous close, change) turns with the
  day itself instead of up to an hour later.
- A watchlist's gold row, PAXG since v1.15.0, is XAUUSD again where it
  stood; alerts and drawings set on PAXG stay on it.
- The database no longer answers "database is locked" when two writes meet
  (seen twice on the chart cache, and on a demo reset): transactions take
  the write lock when they begin and wait their turn for it.
- News: EIA's energy feed is read again (a stray Windows quote mark had
  dropped it); FXStreet, which refuses automated readers, is switched off,
  and a feed that answers 401 or 403 is left alone for six hours.

## v1.15.0 — What the broker shows (2026-12-04)

- Gold is spot gold, live: XAUUSD comes from Binance's XAUUSDT perpetual,
  a dollar from the spot index, where PAXG had been 22 $ under it and the
  COMEX future 14 $ over and ten minutes late (measured 2026-12-04).
  Silver, oil, natural gas, copper and platinum come the same way; PAXG and
  the Yahoo futures (GC·vadeli, …) keep names that say what they are, and
  /grafik/XAUUSDT.P opens as TradingView writes it.
- Gold and forex are drawn on the broker's day: their daily, weekly and
  4-hour candles run from 17:00 New York, as at an MT5 broker and on OANDA's
  TradingView chart, and the weekend has no bars. The previous day's and
  week's high, low and open now sit exactly on the candles under them —
  before, PAXG's previous daily candle read 3685/3569 under a PDH/PDL of
  3768/3630. Gold's daily chart stays as live as its 15-minute one.
- The change column measures crypto from the day's open at 00:00 UTC, as
  its daily candle and TradingView do, not over a rolling 24 hours; gold
  from the broker day's open, Friday's over the weekend.
- Yahoo's bar still forming keeps its range: it had been flattened to the
  latest reading, the day's open lost with it.
- Daily and weekly bars are named by their trading date in every time
  zone, and the broker week's countdown ends on Friday.

## v1.14.0 — On the phone (2026-12-04)

- On a phone the panel is an app: the page's name large at the top, a
  frosted bar at the bottom with the pages and the two panes used most
  (Pozisyon, Alarm), and the chart filling the screen between them, its head
  the instrument (a tap lists the others), the price, a change pill and the
  timeframes as chips. It pans and pinches by thumb.
- The chart's panes are sheets over a dimmed chart, pulled down or tapped
  away; with the positions up, SAT / AL stay in view to trade. A demo order
  and a new alert open as sheets of their own, with choices a thumb can hit.
- Alarmlar has a **+ Fiyat alarmı**, at the price now, on a phone and on the
  desktop alike: the way to set an alert without a drawing or a key.
- The Journal on a phone lists trades as cards, a tapped trade opens full
  screen, and + İşlem is a floating button.
- Boxes take 16px text (no zoom on focus), notices sit above the bar, a
  phone held sideways keeps the shell, and added to the home screen the panel
  opens without the browser's bar.

## v1.13.0 — Ready for others (2026-12-04)

- Every page and the places inside it have a real address (/pano,
  /grafik/BTCUSDT/15m, /journal/2026-11-05, /kilavuz/demo-hesap): back,
  forward and reload work, and a link opens where it points, through the
  sign-in page too.
- The Journal, redesigned: a month calendar with each day's result; a day
  page whose trades read first and open into the form; the list and
  Backtest as tables to read beside the picked trade; İstatistik on five
  figures and a balance-and-drawdown chart; BT Analiz on a plain verdict;
  Ayarlar that saves itself, with chips and a cost table; the Trade_Journal
  workbook imported from and exported to Excel.
- One place for trades: the Günlük page and the strategy tester left the
  menu, and the Journal opens on the account last traded.
- Dashboard: the balance chart across its width, a next step on every empty
  card, and the prop account's room to its limits as a bar in the top bar.
- Demo account: close half a position, move the stop to breakeven, and the
  worst and best excursion (MAE/MFE) measured by the server.
- Chart: a side panel with an icon rail (watchlist grouped by kind, demo,
  alerts, calendar), TradingView's 2026 candle colours, Inter throughout,
  numbers in one style (78,312.50 and 1.23%), ▲/▼ beside every colour,
  formulas under dotted figures, and link colours across a layout.
- The panel feels it: motion on every change, placeholders while loading,
  busy buttons, figures that light up when they change, undo instead of
  confirm dialogs, saved cues on fields, the lists by keyboard, the app's
  own form controls in both themes, and the dark theme on a first visit.
- Privacy mode (⌥P): amounts of money blur for a shared or watched screen;
  percentages, R and prices stay.
- Sign-in pages in the app's look, with a password eye and a phone layout.
- Telegram messages are kept until they are sent: retried, rate limits
  respected, late ones marked, none lost to a restart.
- Errors read as sentences with a code; the server's own trouble stays in
  the log under a short reference.
- Faster: a first visit downloads about 300 KB instead of 490 (a Turkish
  subset of the typeface, minified scripts and styles, every module asked
  for at once), and after a deploy a browser fetches only what changed.

### Fixes
- Forex, commodities, indices and shares showed a week's change as the
  day's.
- Fibonacci labels piled up at the edge of the view; the calendar's event
  names took the Journal's title size; the balance chart raised a
  "ResizeObserver loop" error.
- Old #addresses still open, and become paths.

## v1.12.0 — Backtest and analysis (2026-11-26)

- Backtest page in the Journal tab: replay trades apart from the journal,
  with rule version, sample (development or blind test), MFE and a manual
  R for rows without prices; net R after per-symbol costs, running R and
  drawdown, a check column and a challenge simulation. Trades recorded in
  replay go there on their own.
- BT Analiz page: reliability by group (t and the 95% lower bound, with a
  decision), a take-profit replay from MFE, the challenge summary and what
  costs take from the edge.
- Daily encrypted off-server backup of the database to Oracle Object
  Storage, with a restore script.
- Browser suites in the repository (`e2e/run.sh`) and CI for formatting,
  vet, the Go tests and the web unit tests.
- The running commit is shown next to the version.

### Fixes
- An address that names no file opens the app instead of a bare
  "404 page not found"; missing files are now logged.
- Editing a trade in the Günlük dialog no longer clears the Journal page's
  columns it does not show.

## v1.11.0 — Three tabs and dashboard (2026-11-24)

- Three tabs: Grafik (live chart, ChartGo, saved charts), Journal
  (journal, replay log, research) and Pano (dashboard, news); the pages
  inside each are in its menu and in the command palette.
- Dashboard: the next releases, the demo account, the prop account's room
  to its floors, the watchlist, the last alerts and the latest news.
- Profile, the guide and the theme moved to the account menu.

### Fixes
- Go 1.26.11, fixing GO-2026-6859 in `net/http`.

## v1.10.0 — Simpler chart (2026-11-24)

- Layers menu for key levels, the session table, session boxes, news flags
  and indicators; the chart starts with candles and drawings only.
- Favourite timeframes on the toolbar, the rest under a caret.
- Overflow menu for layouts, focus mode, screenshot, trade record and
  chart settings.
- Command palette (Cmd/Ctrl+K) for symbols, tabs, layers, timeframes and
  demo orders.
- Hover tips for every control and for objects drawn on the chart.
- Fix: the Journal no longer fails on a trade with a P&L of zero.

## v1.9.0 — Journal (2026-11-07)

- Journal tab modelled on the trading workbook: 32 columns, computed
  R, balance, drawdown and streaks, statistics and settings.
- Demo trades arrive with account, risk and P&L filled in.

## v1.8.0 — Demo account (2026-11-06)

- Play-money account trading at the live bid and ask; market, limit and
  stop orders; stops and targets fill on the server.
- Positions and orders on the chart, dragged to move; an account panel.

## v1.7.0 — Telegram alerts (2026-11-05)

- One-line Telegram messages; BTC ICT events (MSS, CISD, SMT, CRT) and
  estimated liquidation zones.

## v1.6.0 — TradingView parity (2026-10-29)

- Simpler toolbar and legend; TradingView precision, time axis, colours,
  session colours and news flags.

## v1.5.0 — ICT ChartGo (2026-10-27)

- ICT reading on the chart: MSS, liquidity, FVG, order blocks, OTE, CRT
  and SMT; pre-registered blind tests of the setups.

## v1.4.0 — TradingView look (2026-10-24)

- TradingView-style colours, navigation and toolbars; key levels and the
  session table on the chart.

## v1.3.0 — Prop guard (2026-10-24)

- Economic calendar with countdowns, news windows and warnings; a live
  daily loss panel against the firm's limits.

## v1.2.0 — Charting core (2026-10-24)

- Deployment moved to its own server; drawings on every timeframe; price, line,
  zone and sweep alerts; indicators in panes; 2, 3 and 4 chart layouts;
  history paging; an in-app guide; versioned asset URLs.

## v1.1.0 — Accounts (2026-10-09)

- Own sign-in with server-side sessions, sign-up with admin approval,
  password reset and a profile tab; stops, targets and risk sizing in the
  backtest.

## v1.0.0 — Terminal (2026-09-29)

- Live terminal with charts, drawings, a watchlist and tiered news; prop
  firm profiles, a replay journal and an order ticket; ChartGo levels;
  security hardening and automatic backups.
