# Changelog

Versions follow [Semantic Versioning](https://semver.org) and are given at
milestones only: each milestone is a minor version (a major one for a
breaking change), a tag and a GitHub release. Fixes ship as they are ready,
collect under Unreleased and appear in the next milestone's notes; the
running build is identified by its commit (`/api/health` → `build`).

## Unreleased

- The panel's scripts and stylesheet are minified when the service starts:
  a first visit downloads 243 KB of page, scripts and styles instead of
  342 (gzipped). TRADER_MINIFY=0 serves them as written, for debugging.
- A deploy costs a returning browser only what changed: every file is
  addressed by its own version instead of one version for the whole panel,
  so an update to one module no longer downloads all 33 again. Modules find
  each other through an import map the page carries.
- Lighter: a cold load is 410 KB instead of 490 (the second typeface file
  carries only the Turkish letters it was loaded for: 3 KB instead of 85),
  the assets are compressed once when the service starts rather than on
  every request, and the chart stops redrawing its overlay and clock while
  another page is open.
- A cold start asks for every module at once: the page lists the whole
  import chain from app.js (eight deep) as modulepreload links, so the
  browser fetches the files side by side instead of discovering them one
  round trip at a time. The guide still loads when it is opened.
- Privacy mode for a shared or watched screen: amounts of money blur
  (balances, P/L and risk in dollars, the prop account's sums, the balance
  chart's dollar scale) while percentages, R and prices stay. ⌥P, ⌘K or the
  account menu turn it on, an eye in the top bar while it is on turns it
  off, and it is remembered.
- Errors read as sentences, with a code behind them: the server's or a data
  provider's own trouble (a database message, a provider's URL) stays in
  the log and the panel says so plainly with a short reference to quote
  (kod 3f9a1c); no connection says "Bağlantı kurulamadı" instead of
  "Failed to fetch"; nginx's page while the app restarts no longer shows
  as HTML in a notice.
- Telegram messages wait in the database until they are sent: a dropped
  connection or a Telegram error is tried again a little later each time, a
  rate limit waits as long as Telegram asks, a restart no longer loses them.
  One that went out late says so (⏱ Gecikmeli · when it happened); one more
  than 12 hours old is not sent; a refusal that will not change is logged.
- The sign-in pages: every box one height again (the form-control pass had
  shrunk the password and e-mail boxes), an eye to show and hide a password,
  a line saying what the app is for, and on a phone the page itself rather
  than a framed box, with 16px boxes so it does not zoom in.
- Form controls match the panel in both themes: selects and suggestion
  boxes wear one caret instead of the browser's, date and time boxes share
  the field frame with a quiet picker icon, number boxes lost their tiny
  spinners (↑/↓ still step), and every box shows hover and disabled states.
- The Journal reads before it asks: İstatistik opens on five figures (net
  K/Z, win rate, profit factor, expectancy, max drawdown), with anything
  that needs attention flagged and the full tables under **Ayrıntılar**;
  BT Analiz opens on a plain verdict for the latest rule set (proven or not,
  with progress to 30 trades) and three facts, the four tables folded.
- Ayarlar saves itself: figures when left, lists as chips to add and
  remove, pair costs as a table; breakeven and the priceless cost sit under
  **Gelişmiş**. No more one-option-per-line text boxes or a Kaydet button.
- On the day page a saved trade reads first; **Düzenle** (or a double
  click) makes it the form, **Bitti** or Esc turns it back.
- Every page, and the places inside it, has a real address: /pano,
  /grafik/BTCUSDT/15m, /journal/istatistik, /journal/2026-11-05,
  /journal/liste/42, /kayitli/12, /kilavuz/demo-hesap. Back and forward
  move between places (a new month, day, timeframe or a trade picked only
  rewrites the address), a reload stays put, a link opens where it points
  — through the sign-in page too, which now returns to it. Old #addresses
  still open and become paths.
- A button whose action takes a moment shows a small spinner and takes no
  second press until it is done.
- Figures that change say so: the demo balance when a position closes, the
  Journal's strip after an edit, a brief green or red glow; the prop pill
  pulses once when it moves to another level.

- No more browser pop-ups: deleting a journal trade or a saved chart is
  immediate with a few seconds to **Geri al**; sessions, the prop account,
  profiles and clearing drawings ask in the panel's own dialog, and the demo
  reset takes its balance there too.
- A Journal card field that saved says so (✓ kaydedildi); one that failed
  shows a red edge.
- The Journal and Backtest lists by keyboard: ↑/↓ pick a row, Enter goes
  into its card, Esc comes back.

- The panel moves: buttons, tabs, rows, cards and pills change colour over
  120 ms instead of snapping, a button gives under the press, menus,
  popovers, dialogs and toasts fade in, and a page settles in when it
  changes (not when its data refreshes). The dashboard and the Journal show
  their shape on a first visit until the data arrives. All of it stays
  still for people whose system asks for less motion.

- The Journal's list and Backtest are tables to read, newest first, with
  the selected trade's card beside them where it is edited: nine columns
  for the journal, net R and MFE for the backtest, no sideways scrolling.
  The workbook's every column stays in the Excel import and export.
- The Journal opens on the account last traded; the balance chart is
  always one account's, from its own start (the dashboard's too), and asks
  for an account when all are shown. Chart labels no longer overlap and
  the axis shows the start; "−0" is gone.

- One place for trades: the old Günlük page and the strategy tester
  (Araştırma) leave the menu. A typed trade's ✎ in the Journal opens it in
  the trade ticket, where its outcome is read off the candles. Prop
  profiles move into the prop panel: add, edit and delete them where the
  account is set up. İstatistik with no trade offers the first one; the
  calendar's footnote is a legend; saved charts name symbols plainly.

- The dashboard opens on the balance chart across its width, and every
  empty card offers the step that fills it: add a journal trade, open the
  demo account or a trade, add a prop account, add a symbol.
- The prop pill in the top bar shows the room left to the nearer limit as
  a short bar, in the pill's own warning colour.
- The dialogs' text boxes (backtest symbol, chart name and tags, setup,
  watchlist search) wear the same input style as the rest.

- A first visit opens in the dark theme, one look across the frame, the
  chart and the pages; a theme already chosen is kept, and the black frame
  around a white chart stays in the theme button's round.

- The prop profile dialog asks for three things: the firm's account, a name
  and the starting balance. Picking a firm fills the rest and shows the
  rules as one line; the thirteen fields fold under "Kuralları düzenle",
  grouped into limits and day rules, and the note waits behind a link.

- The Journal's İstatistik opens on a balance chart: each trading day's
  closing balance against the start and the profit target, what each day
  made against the daily loss limit, and the drawdown from the peak against
  its limit, on one time axis, with the day's figures on hover.

- The watchlist folds into groups by kind — favourites, crypto, forex,
  commodities, indices, shares — each heading with its count and the
  group's average change; folded groups stay folded. The class tabs and
  the venue tag go, rows are denser, and the detail chevron shows on hover.

- Demo account: close half a position (½, rounded down to the lot step) —
  the part's P&L is booked at once, the journal keeps one trade with the
  lot-weighted average exit and the whole P&L; BE moves the stop to the
  entry once price is past it. The server tracks each position's worst and
  best price (MAE / MFE) and writes them to the journal, where the sheet
  shows them in R against the opening stop.

- The Journal and the dashboard on the chart's measure: one scale of
  spacing, row heights, type sizes and 4px corners (style.css tokens);
  dashboard and İstatistik cards wear the chart panels' head strip.
- Direction is never colour alone: a change or a profit wears ▲, a fall or
  a loss ▼ — watchlist, chart header, dashboard, Journal, demo and prop.
- Figures explain themselves: a dotted value shows its formula under the
  pointer, with the numbers that went in — the prop panel's room to its
  floors, equity, the Journal's win rate, profit factor, drawdown.
- Link colours on a multi-chart layout: blue follows the main chart,
  orange and purple charts move together, an empty square stands alone.

- The Journal's head stays on one line: the workbook's import and export
  are one Excel menu, the count shows only on a sheet, and no label wraps.

- The Journal opens on a month: each day what it made in dollars (or R)
  with its trade count, flags for a broken rule, a note and an open trade,
  a red frame on a day past the daily loss limit, the week's total and a
  strip for the month. A day opens its own page, fitted to the screen:
  the day's figures and its trades as cards with every field of the sheet.
  The sheet stays as the list.
- Export to Excel: the Journal, Backtest and Ayarlar sheets in the
  Trade_Journal layout, dates as real Excel dates; the file reads back in
  through the import without doubling a trade.

- Inter throughout, the chart's axis included, served with the app (SIL
  OFL); the terminal reads the same on every machine.
- Candles on the white chart in TradingView's 2026 pair (#089981 /
  #f23645), the same green and red as the rest of the page.
- Numbers in one style everywhere, the chart's: 78,312.50 and 1.23%. The
  Journal, the demo account and the prop rules used to write 78.312,50 and
  %1,23. Dates stay Turkish.
- Number boxes show numbers the same way (0.1, not 0,1): the lot by SAT /
  AL, the Journal's cells, SL and TP, the settings. A comma typed becomes
  the decimal point; ↑ and ↓ still step. The guide's examples and the
  server's messages follow.

- Side panel at the chart's right with an icon rail, as on Selcoin and
  TradingView: the watchlist, the demo account, the alerts and the economic
  calendar each open as a pane beside the chart, one at a time; the same
  icon closes it and the chart takes the width back. The pane is kept
  across reloads; the rail shows open positions and alerts set. The demo
  account's positions, orders and history are cards; on a phone the rail
  is a row under the chart.
- The chart says "Yükleniyor…" while a timeframe's bars are on their way;
  a cold week of minute bars takes seconds, and the old bars sat under the
  new timeframe's name meanwhile.

### Fixes
- The balance chart no longer raises a "ResizeObserver loop" error on
  İstatistik and the dashboard.
- Forex, commodities, indices and shares showed a week's change as the
  day's (NVDA +21.52% for +3.23%): the quote asked Yahoo for five days and
  measured from the close before them. It asks for one day, so the change
  runs from the previous session's close (a future's settlement), and the
  detail's open is the day's own.
- The economic calendar's event names were set in the Journal calendar's
  16px heading (both are .cal-title) and cut to a few letters; they read at
  the row's size again, and in the side pane the forecast and previous go
  under the name so it shows whole. The full name is also on hover.
- Fibonacci rungs above or below the view no longer pile their labels in
  the chart's top-left corner, over the legend; an off-screen rung goes
  unlabelled, like its line.
- The demo account's cards are cards in the markup too, not a table
  restyled; a zero K/Z no longer shows as a red "−0,00 $".
- The range buttons' browser check waits for the new bars instead of five
  seconds; it failed whenever minute bars were not cached.

- Import from Excel in the Journal tab: the Trade_Journal workbook's
  Journal and Backtest rows, with a preview first (new rows, rows already
  recorded, rows that cannot be read and why) and all rows recorded
  together. Columns are found by their heading, the template's example
  row is skipped and the same file can be brought in again without
  doubling a trade; the Ayarlar sheet replaces the settings only when
  asked. Read with the standard library (`internal/xlsx`).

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
