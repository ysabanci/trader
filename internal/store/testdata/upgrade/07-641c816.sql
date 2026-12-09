-- 641c816 2026-08-19 feat(store): scope personal tables to the signed-in account
PRAGMA foreign_keys=OFF;
BEGIN TRANSACTION;
CREATE TABLE candles (
  provider TEXT NOT NULL,
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL,
  ts       INTEGER NOT NULL,
  o REAL NOT NULL, h REAL NOT NULL, l REAL NOT NULL, c REAL NOT NULL, v REAL NOT NULL,
  PRIMARY KEY (provider, symbol, interval, ts)
) WITHOUT ROWID;
CREATE TABLE candle_ranges (
  provider TEXT NOT NULL,
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL,
  start_ts INTEGER NOT NULL,
  end_ts   INTEGER NOT NULL,
  PRIMARY KEY (provider, symbol, interval, start_ts)
) WITHOUT ROWID;
CREATE TABLE trades (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  owner  TEXT NOT NULL DEFAULT '',
  ts     INTEGER NOT NULL,
  symbol TEXT NOT NULL,
  side   TEXT NOT NULL,
  qty    REAL NOT NULL,
  price  REAL NOT NULL,
  fee    REAL NOT NULL DEFAULT 0,
  note   TEXT NOT NULL DEFAULT ''
);
CREATE TABLE watchlist (
  owner    TEXT NOT NULL DEFAULT '',
  symbol   TEXT NOT NULL,
  favorite INTEGER NOT NULL DEFAULT 0,
  rank     INTEGER NOT NULL DEFAULT 0,
  added    INTEGER NOT NULL,
  PRIMARY KEY (owner, symbol)
);
CREATE TABLE news (
  id        TEXT PRIMARY KEY,
  source    TEXT NOT NULL,
  title     TEXT NOT NULL,
  url       TEXT NOT NULL DEFAULT '',
  summary   TEXT NOT NULL DEFAULT '',
  symbols   TEXT NOT NULL DEFAULT '',
  published INTEGER NOT NULL,
  fetched   INTEGER NOT NULL,
  favorite  INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE drawings (
  id       TEXT PRIMARY KEY,
  owner    TEXT NOT NULL DEFAULT '',
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL DEFAULT '',
  tool     TEXT NOT NULL,
  data     TEXT NOT NULL,
  updated  INTEGER NOT NULL
);
CREATE TABLE snapshots (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  owner    TEXT NOT NULL DEFAULT '',
  name     TEXT NOT NULL,
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL,
  note     TEXT NOT NULL DEFAULT '',
  tags     TEXT NOT NULL DEFAULT '',
  from_ts  INTEGER NOT NULL DEFAULT 0,
  to_ts    INTEGER NOT NULL DEFAULT 0,
  drawings TEXT NOT NULL DEFAULT '[]',
  image    BLOB,
  created  INTEGER NOT NULL
);
CREATE TABLE prop_profiles (
  id                    INTEGER PRIMARY KEY AUTOINCREMENT,
  owner                 TEXT NOT NULL DEFAULT '',
  name                  TEXT NOT NULL,
  firm                  TEXT NOT NULL DEFAULT '',
  note                  TEXT NOT NULL DEFAULT '',
  initial_balance       REAL NOT NULL,
  currency              TEXT NOT NULL DEFAULT 'USD',
  profit_target_pct     REAL NOT NULL DEFAULT 0,
  daily_loss_pct        REAL NOT NULL DEFAULT 0,
  reset_hour            INTEGER NOT NULL DEFAULT 0,
  reset_zone            TEXT NOT NULL DEFAULT 'UTC',
  max_loss_pct          REAL NOT NULL DEFAULT 0,
  max_loss_mode         TEXT NOT NULL DEFAULT 'static',
  trail_stops_initial   INTEGER NOT NULL DEFAULT 0,
  min_trading_days      INTEGER NOT NULL DEFAULT 0,
  min_profitable_days   INTEGER NOT NULL DEFAULT 0,
  profitable_day_pct    REAL NOT NULL DEFAULT 0,
  best_day_share_pct    REAL NOT NULL DEFAULT 0,
  created               INTEGER NOT NULL,
  updated               INTEGER NOT NULL,
  UNIQUE (owner, name)
);
CREATE TABLE journal_trades (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  owner        TEXT NOT NULL DEFAULT '',
  symbol       TEXT NOT NULL,
  interval     TEXT NOT NULL DEFAULT '',
  side         TEXT NOT NULL,
  entry_ts     INTEGER NOT NULL,
  entry_price  REAL NOT NULL,
  stop_price   REAL NOT NULL,
  target_price REAL NOT NULL DEFAULT 0,
  exit_ts      INTEGER NOT NULL DEFAULT 0,
  exit_price   REAL NOT NULL DEFAULT 0,
  outcome      TEXT NOT NULL DEFAULT 'open',
  mae_price    REAL NOT NULL DEFAULT 0,
  risk_pct     REAL NOT NULL DEFAULT 0,
  lots         REAL NOT NULL DEFAULT 0,
  setup        TEXT NOT NULL DEFAULT '',
  note         TEXT NOT NULL DEFAULT '',
  created      INTEGER NOT NULL
);
DELETE FROM sqlite_sequence;
CREATE INDEX trades_owner_ts ON trades (owner, symbol, ts);
CREATE INDEX news_published ON news (published DESC);
CREATE INDEX news_favorite ON news (favorite, published DESC);
CREATE INDEX drawings_symbol ON drawings (symbol, interval);
CREATE INDEX snapshots_created ON snapshots (created DESC);
CREATE INDEX journal_entry ON journal_trades (entry_ts DESC);
COMMIT;
