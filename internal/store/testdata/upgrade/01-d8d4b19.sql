-- d8d4b19 2026-08-17 feat: add backtest and portfolio service for crypto and forex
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
DELETE FROM sqlite_sequence;
CREATE INDEX trades_symbol_ts ON trades (symbol, ts);
COMMIT;
