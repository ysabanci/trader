# Changelog

Versions follow [Semantic Versioning](https://semver.org) and are given at
milestones only: each milestone is a minor version (a major one for a
breaking change), a tag and a GitHub release. Fixes ship as they are ready,
collect under Unreleased and appear in the next milestone's notes; the
running build is identified by its commit (`/api/health` → `build`).

## Unreleased

### Features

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

- Deployment moved to hestia; drawings on every timeframe; price, line,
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
