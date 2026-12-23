-- d878c5d 2026-12-23 Merge #21: close-findings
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
CREATE TABLE migrations (
  name    TEXT PRIMARY KEY,
  applied INTEGER NOT NULL
) WITHOUT ROWID;
INSERT INTO migrations VALUES('activity-from-sign-ins',0);
INSERT INTO migrations VALUES('chartgo-levels-removed',0);
INSERT INTO migrations VALUES('demo-journal-columns',0);
INSERT INTO migrations VALUES('drawings-symbol-index',0);
INSERT INTO migrations VALUES('fxstreet-refuses',0);
INSERT INTO migrations VALUES('gold-is-xauusdt',0);
INSERT INTO migrations VALUES('indices-on-hyperliquid',0);
INSERT INTO migrations VALUES('news-feed-published-index',0);
INSERT INTO migrations VALUES('news-per-owner',0);
INSERT INTO migrations VALUES('yahoo-futures-delay',0);
INSERT INTO migrations VALUES('yahoo-intraday-holes',0);
INSERT INTO migrations VALUES('yahoo-session-bars',0);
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
  feed      TEXT NOT NULL DEFAULT '',
  title     TEXT NOT NULL,
  url       TEXT NOT NULL DEFAULT '',
  summary   TEXT NOT NULL DEFAULT '',
  symbols   TEXT NOT NULL DEFAULT '',
  published INTEGER NOT NULL,
  fetched   INTEGER NOT NULL,
  favorite  INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE news_favorites (
  owner   TEXT NOT NULL,
  news_id TEXT NOT NULL,
  created INTEGER NOT NULL,
  PRIMARY KEY (owner, news_id)
) WITHOUT ROWID;
CREATE TABLE drawings (
  id       TEXT NOT NULL,
  owner    TEXT NOT NULL DEFAULT '',
  space    TEXT NOT NULL DEFAULT '',
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL DEFAULT '',
  tool     TEXT NOT NULL,
  data     TEXT NOT NULL,
  updated  INTEGER NOT NULL,
  PRIMARY KEY (owner, id)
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
  reset_minute          INTEGER NOT NULL DEFAULT 0,
  daily_of_day          INTEGER NOT NULL DEFAULT 0,
  daily_pauses          INTEGER NOT NULL DEFAULT 0,
  reset_zone            TEXT NOT NULL DEFAULT 'UTC',
  max_loss_pct          REAL NOT NULL DEFAULT 0,
  max_loss_mode         TEXT NOT NULL DEFAULT 'static',
  trail_stops_initial   INTEGER NOT NULL DEFAULT 0,
  min_trading_days      INTEGER NOT NULL DEFAULT 0,
  min_profitable_days   INTEGER NOT NULL DEFAULT 0,
  profitable_day_pct    REAL NOT NULL DEFAULT 0,
  best_day_share_pct    REAL NOT NULL DEFAULT 0,
  program               TEXT NOT NULL DEFAULT '',
  phase                 TEXT NOT NULL DEFAULT '',
  created               INTEGER NOT NULL,
  updated               INTEGER NOT NULL,
  UNIQUE (owner, name)
);
CREATE TABLE prop_firms (
  firm      TEXT PRIMARY KEY,
  baseline  TEXT NOT NULL DEFAULT '',
  seen      TEXT NOT NULL DEFAULT '',
  confirmed INTEGER NOT NULL DEFAULT 0,
  checked   INTEGER NOT NULL DEFAULT 0,
  tried     INTEGER NOT NULL DEFAULT 0,
  failing   INTEGER NOT NULL DEFAULT 0,
  told      INTEGER NOT NULL DEFAULT 0,
  error     TEXT NOT NULL DEFAULT ''
);
CREATE TABLE prop_programs (
  firm    TEXT NOT NULL,
  program TEXT NOT NULL,
  data    TEXT NOT NULL,
  updated INTEGER NOT NULL,
  PRIMARY KEY (firm, program)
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
  source       TEXT NOT NULL DEFAULT '',
  account      TEXT NOT NULL DEFAULT '',
  session_tag  TEXT NOT NULL DEFAULT '',
  bias         TEXT NOT NULL DEFAULT '',
  overnight    TEXT NOT NULL DEFAULT '',
  rules_ok     TEXT NOT NULL DEFAULT '',
  emotion      TEXT NOT NULL DEFAULT '',
  lesson       TEXT NOT NULL DEFAULT '',
  shot         TEXT NOT NULL DEFAULT '',
  mfe_price    REAL NOT NULL DEFAULT 0,
  pnl          REAL,
  risk_usd     REAL,
  book         TEXT NOT NULL DEFAULT '',
  rule_version TEXT NOT NULL DEFAULT '',
  sample       TEXT NOT NULL DEFAULT '',
  manual_r     REAL,
  mfe_r        REAL,
  created      INTEGER NOT NULL
);
CREATE TABLE news_sources (
  owner    TEXT NOT NULL,
  name     TEXT NOT NULL,
  url      TEXT NOT NULL,
  category TEXT NOT NULL DEFAULT 'makro',
  tier     TEXT NOT NULL DEFAULT 'ajans',
  kind     TEXT NOT NULL DEFAULT '',
  enabled  INTEGER NOT NULL DEFAULT 1,
  added    INTEGER NOT NULL,
  PRIMARY KEY (owner, name)
);
CREATE TABLE news_seeded (
  owner TEXT PRIMARY KEY,
  at    INTEGER NOT NULL
);
CREATE TABLE users (
  id          INTEGER PRIMARY KEY,
  email       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password    TEXT NOT NULL,
  created     INTEGER NOT NULL,
  pw_changed  INTEGER NOT NULL,
  username    TEXT COLLATE NOCASE,
  first_name  TEXT NOT NULL DEFAULT '',
  last_name   TEXT NOT NULL DEFAULT '',
  role        TEXT NOT NULL DEFAULT 'user'
);
CREATE TABLE sessions (
  hash       TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created    INTEGER NOT NULL,
  last_seen  INTEGER NOT NULL,
  expires    INTEGER NOT NULL,
  ip         TEXT NOT NULL DEFAULT '',
  agent      TEXT NOT NULL DEFAULT ''
);
CREATE TABLE auth_events (
  id       INTEGER PRIMARY KEY,
  ts       INTEGER NOT NULL,
  user_id  INTEGER,
  email    TEXT NOT NULL DEFAULT '',
  kind     TEXT NOT NULL,
  ip       TEXT NOT NULL DEFAULT '',
  agent    TEXT NOT NULL DEFAULT ''
);
CREATE TABLE deleted_accounts (
  id  INTEGER PRIMARY KEY,
  at  INTEGER NOT NULL
);
CREATE TABLE registrations (
  id                  INTEGER PRIMARY KEY,
  username            TEXT NOT NULL COLLATE NOCASE,
  first_name          TEXT NOT NULL,
  last_name           TEXT NOT NULL,
  email               TEXT NOT NULL COLLATE NOCASE,
  password            TEXT NOT NULL,
  created             INTEGER NOT NULL,
  ip                  TEXT NOT NULL DEFAULT '',
  agent               TEXT NOT NULL DEFAULT '',
  status              TEXT NOT NULL DEFAULT 'pending',
  decided             INTEGER,
  activation_hash     TEXT,
  activation_expires  INTEGER
);
CREATE TABLE password_resets (
  hash     TEXT PRIMARY KEY,
  user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created  INTEGER NOT NULL,
  expires  INTEGER NOT NULL,
  used     INTEGER
);
CREATE TABLE alerts (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  owner      TEXT NOT NULL,
  symbol     TEXT NOT NULL,
  kind       TEXT NOT NULL,
  cond       TEXT NOT NULL DEFAULT '',
  price      REAL NOT NULL DEFAULT 0,
  geom       TEXT NOT NULL DEFAULT '',
  drawing_id TEXT NOT NULL DEFAULT '',
  tool       TEXT NOT NULL DEFAULT '',
  mode       TEXT NOT NULL DEFAULT 'once',
  expires    INTEGER NOT NULL DEFAULT 0,
  note       TEXT NOT NULL DEFAULT '',
  active     INTEGER NOT NULL DEFAULT 1,
  fired      INTEGER NOT NULL DEFAULT 0,
  triggered  INTEGER NOT NULL DEFAULT 0,
  created    INTEGER NOT NULL
, close_tf TEXT NOT NULL DEFAULT '', level_key TEXT NOT NULL DEFAULT '');
CREATE TABLE calendar_events (
  id        TEXT PRIMARY KEY,
  time      INTEGER NOT NULL,
  currency  TEXT NOT NULL,
  title     TEXT NOT NULL,
  impact    TEXT NOT NULL,
  forecast  TEXT NOT NULL DEFAULT '',
  previous  TEXT NOT NULL DEFAULT '',
  url       TEXT NOT NULL DEFAULT '',
  all_day   INTEGER NOT NULL DEFAULT 0,
  tentative INTEGER NOT NULL DEFAULT 0,
  updated   INTEGER NOT NULL
);
CREATE TABLE user_prefs (
  owner   TEXT NOT NULL,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL,
  updated INTEGER NOT NULL,
  PRIMARY KEY (owner, key)
);
CREATE TABLE demo_accounts (
  owner         TEXT PRIMARY KEY,
  currency      TEXT NOT NULL DEFAULT 'USD',
  start_balance REAL NOT NULL,
  balance       REAL NOT NULL,
  created       INTEGER NOT NULL,
  fees          TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE TABLE demo_orders (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  owner       TEXT NOT NULL,
  symbol      TEXT NOT NULL,
  side        TEXT NOT NULL,
  type        TEXT NOT NULL,
  lots        REAL NOT NULL,
  price       REAL NOT NULL,
  stop        REAL NOT NULL DEFAULT 0,
  target      REAL NOT NULL DEFAULT 0,
  status      TEXT NOT NULL DEFAULT 'pending',
  created     INTEGER NOT NULL,
  done        INTEGER NOT NULL DEFAULT 0,
  position_id INTEGER NOT NULL DEFAULT 0,
  changed     INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE demo_positions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  owner      TEXT NOT NULL,
  symbol     TEXT NOT NULL,
  side       TEXT NOT NULL,
  lots       REAL NOT NULL,
  entry      REAL NOT NULL,
  entry_ts   INTEGER NOT NULL,
  stop       REAL NOT NULL DEFAULT 0,
  target     REAL NOT NULL DEFAULT 0,
  exit       REAL NOT NULL DEFAULT 0,
  exit_ts    INTEGER NOT NULL DEFAULT 0,
  outcome    TEXT NOT NULL DEFAULT 'open',
  pnl        REAL NOT NULL DEFAULT 0,
  contract   REAL NOT NULL DEFAULT 1,
  rate       REAL NOT NULL DEFAULT 1,
  journal_id INTEGER NOT NULL DEFAULT 0,
  mae        REAL NOT NULL DEFAULT 0,
  mfe        REAL NOT NULL DEFAULT 0,
  closed_lots REAL NOT NULL DEFAULT 0,
  closed_sum REAL NOT NULL DEFAULT 0,
  realized   REAL NOT NULL DEFAULT 0,
  fee        REAL NOT NULL DEFAULT 0,
  changed    INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE notify_outbox (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  chat       TEXT NOT NULL,
  text       TEXT NOT NULL,
  created    INTEGER NOT NULL,
  next_at    INTEGER NOT NULL,
  attempts   INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE telegram_links (
  owner  TEXT PRIMARY KEY,
  chat   TEXT NOT NULL,
  name   TEXT NOT NULL DEFAULT '',
  linked INTEGER NOT NULL
);
CREATE TABLE telegram_codes (
  code    TEXT PRIMARY KEY,
  owner   TEXT NOT NULL,
  expires INTEGER NOT NULL
);
CREATE TABLE push_subs (
  endpoint TEXT PRIMARY KEY,
  owner    TEXT NOT NULL,
  session  TEXT NOT NULL,
  p256dh   BLOB NOT NULL,
  auth     BLOB NOT NULL,
  origin   TEXT NOT NULL DEFAULT '',
  agent    TEXT NOT NULL DEFAULT '',
  created  INTEGER NOT NULL
);
CREATE TABLE push_key (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  pkcs8   BLOB NOT NULL,
  created INTEGER NOT NULL
);
CREATE TABLE activity (
  owner  TEXT NOT NULL,
  day    TEXT NOT NULL,
  PRIMARY KEY (owner, day)
) WITHOUT ROWID;
CREATE TABLE guest_visits (
  day  TEXT PRIMARY KEY,
  n    INTEGER NOT NULL
) WITHOUT ROWID;
DELETE FROM sqlite_sequence;
CREATE INDEX trades_symbol_ts ON trades (symbol, ts);
CREATE INDEX news_published ON news (published DESC);
CREATE INDEX news_favorite ON news (favorite, published DESC);
CREATE INDEX news_favorites_news ON news_favorites (news_id);
CREATE INDEX snapshots_created ON snapshots (created DESC);
CREATE INDEX journal_entry ON journal_trades (entry_ts DESC);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX auth_events_ts ON auth_events (ts DESC);
CREATE UNIQUE INDEX registrations_username ON registrations (username COLLATE NOCASE);
CREATE INDEX registrations_email ON registrations (email COLLATE NOCASE);
CREATE UNIQUE INDEX registrations_activation ON registrations (activation_hash) WHERE activation_hash IS NOT NULL;
CREATE INDEX password_resets_user ON password_resets (user_id);
CREATE INDEX alerts_owner_symbol ON alerts (owner, symbol);
CREATE INDEX alerts_active ON alerts (active);
CREATE INDEX calendar_events_time ON calendar_events (time);
CREATE INDEX demo_orders_owner ON demo_orders (owner, status);
CREATE INDEX demo_positions_owner ON demo_positions (owner, outcome);
CREATE INDEX notify_outbox_due ON notify_outbox (next_at, id);
CREATE INDEX push_subs_owner ON push_subs (owner);
CREATE INDEX trades_owner_ts ON trades (owner, symbol, ts);
CREATE INDEX drawings_owner_symbol ON drawings (owner, symbol, interval);
CREATE INDEX journal_owner_entry ON journal_trades (owner, entry_ts DESC);
CREATE INDEX snapshots_owner_created ON snapshots (owner, created DESC);
CREATE UNIQUE INDEX users_username ON users (username COLLATE NOCASE) WHERE username IS NOT NULL;
CREATE INDEX news_feed_url ON news (feed, url);
CREATE INDEX news_feed_published ON news (feed, published DESC);
COMMIT;
