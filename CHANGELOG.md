# Changelog

Versions follow [Semantic Versioning](https://semver.org) and are given at
milestones only: each milestone is a minor version (a major one for a
breaking change), a tag and a GitHub release. Fixes ship as they are ready,
collect under Unreleased and appear in the next milestone's notes; the
running build is identified by its commit (`/api/health` → `build`).

## Unreleased

### Fixes
- An address that names no file opens the app instead of a bare
  "404 page not found"; missing files are now logged.
- The running commit is shown next to the version.
- Daily encrypted off-server backup of the database to Oracle Object
  Storage, with a restore script.
- Browser suites in the repository (`e2e/run.sh`) and CI for formatting,
  vet, the Go tests and the web unit tests.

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
