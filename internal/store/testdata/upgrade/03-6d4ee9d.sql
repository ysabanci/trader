-- 6d4ee9d 2026-08-18 feat: add three-page terminal with live data, drawings and news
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
  ts     INTEGER NOT NULL,
  symbol TEXT NOT NULL,
  side   TEXT NOT NULL,
  qty    REAL NOT NULL,
  price  REAL NOT NULL,
  fee    REAL NOT NULL DEFAULT 0,
  note   TEXT NOT NULL DEFAULT ''
);
CREATE TABLE watchlist (
  symbol   TEXT PRIMARY KEY,
  favorite INTEGER NOT NULL DEFAULT 0,
  rank     INTEGER NOT NULL DEFAULT 0,
  added    INTEGER NOT NULL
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
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL DEFAULT '',
  tool     TEXT NOT NULL,
  data     TEXT NOT NULL,
  updated  INTEGER NOT NULL
);
CREATE TABLE snapshots (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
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
DELETE FROM sqlite_sequence;
CREATE INDEX trades_symbol_ts ON trades (symbol, ts);
CREATE INDEX news_published ON news (published DESC);
CREATE INDEX news_favorite ON news (favorite, published DESC);
CREATE INDEX drawings_symbol ON drawings (symbol, interval);
CREATE INDEX snapshots_created ON snapshots (created DESC);
COMMIT;
