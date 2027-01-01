package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"trader/internal/bot"
	"trader/internal/chartimg"
	"trader/internal/instrument"
	"trader/internal/journal"
	"trader/internal/lang"
	"trader/internal/market"
	"trader/internal/notify"
	"trader/internal/store"
)

// The service's bot answers commands as well as sending notifications. The
// language — parsing, help, the rate limit — is internal/bot; here are the
// commands themselves and how a chat is matched to an account.
//
// Anyone can ask for a price or a chart. What belongs to an account — its
// alerts, its demo positions, its journal — needs the chat linked to that
// account first ("Telegram'ı bağla" in the panel), and is only ever read for
// the account the chat is linked to.

// botZone is the clock the bot writes times in: Turkey's, the panel's
// default, which keeps no summer time.
var botZone = time.FixedZone("UTC+3", 3*3600)

const botLinkHint = "Bağlamak için panelde Alarmlar → Telegram'ı bağla."

// newBot builds the command set.
func (s *Server) newBot() *bot.Bot {
	b := bot.New()
	b.LinkHint = botLinkHint
	b.Add(bot.Command{Name: "start", Hidden: true, Run: s.botStart})
	b.Add(bot.Command{Name: "grafik", English: "chart", Aliases: []string{"fc", "g", "c"}, Usage: "<sembol> [periyot]",
		Help: "Grafik resmi; periyot yazılmazsa 15m", Example: "fc btc 5m", Cost: 2, Run: s.botChart})
	b.Add(bot.Command{Name: "fiyat", English: "price", Aliases: []string{"f", "p"}, Usage: "<sembol> [periyot]",
		Help: "Son fiyat ve günün değişimi; periyot yazılırsa o periyodun son mumu", Example: "f eth 4h", Run: s.botPrice})
	b.Add(bot.Command{Name: "alarmlar", English: "alerts", Aliases: []string{"a", "alarm"}, Help: "Kurulu alarmların", Account: true, Run: s.botAlerts})
	b.Add(bot.Command{Name: "pozisyonlar", English: "positions", Aliases: []string{"poz", "demo"}, Help: "Demo hesabın: bakiye ve açık pozisyonlar", Account: true, Run: s.botPositions})
	b.Add(bot.Command{Name: "islemler", English: "trades", Aliases: []string{"i", "gunluk", "journal"}, Help: "Günlüğündeki son işlemler", Account: true, Run: s.botTrades})
	b.Add(bot.Command{Name: "durum", English: "account", Aliases: []string{"hesap", "ben"}, Help: "Bu sohbet hangi hesaba bağlı, bildirimler nereye gidiyor", Run: s.botStatus})
	b.Add(bot.Command{Name: "yardim", English: "help", Aliases: []string{"h", "komutlar", "?"}, Help: "Komutların listesi",
		Run: func(_ context.Context, c bot.Call) (bot.Reply, error) {
			return bot.Reply{Text: b.Help(c.Owner != "", c.Lang)}, nil
		}})
	b.Add(bot.Command{Name: "stop", English: "disconnect", Aliases: []string{"ayir"}, Help: "Bu sohbetin hesapla bağlantısını kaldırır", Run: s.botStop})
	return b
}

// BotMessage answers one message written to the bot.
func (s *Server) BotMessage(ctx context.Context, m notify.Message) notify.Reply {
	if s.bot == nil {
		return notify.Reply{}
	}
	own := s.chatOwner(m.Chat)
	r := s.bot.Handle(ctx, bot.Msg{Chat: m.Chat, Name: m.Name, Owner: own, Text: m.Text, Lang: s.chatLang(own, m.Lang)})
	return notify.Reply{Text: r.Text, Photo: r.Photo}
}

// ListenTelegram publishes the command menu and reads the bot's messages
// until ctx ends.
func (s *Server) ListenTelegram(ctx context.Context) {
	if s.tg == nil || s.bot == nil {
		return
	}
	// The menu is English, and Turkish in an app set to Turkish.
	mctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	for code, in := range map[string]string{lang.English: "", lang.Turkish: lang.Turkish} {
		var menu []notify.MenuCommand
		for _, m := range s.bot.Menu(code) {
			menu = append(menu, notify.MenuCommand{Command: m.Command, Description: m.Description})
		}
		if err := s.tg.SetMenu(mctx, menu, in); err != nil {
			log.Printf("telegram: komut menüsü kurulamadı: %v", err)
		}
	}
	cancel()
	s.tg.Listen(ctx, s.BotMessage)
}

// chatLang is the language a chat is answered in: its account's, or without one
// the language its Telegram is in.
func (s *Server) chatLang(own, app string) string {
	switch {
	case own != "":
		return s.accountLang(own)
	case app == "" || strings.HasPrefix(app, "tr"):
		return lang.Turkish
	}
	return lang.English
}

// chatOwner is the account a chat speaks for: the one it was linked to, or —
// for the service's own private chat, which is set up rather than linked —
// the administrator.
func (s *Server) chatOwner(chat string) string {
	if o, ok, err := s.store.TelegramOwnerOfChat(chat); err != nil {
		log.Printf("telegram: sohbetin hesabı okunamadı: %v", err)
	} else if ok {
		return o
	}
	if !s.tg.IsServiceChat(chat) {
		return ""
	}
	if s.soleOwner != "" {
		return s.soleOwner
	}
	users, err := s.store.Users()
	if err != nil {
		return ""
	}
	for _, u := range users {
		if u.IsAdmin() {
			return u.Owner()
		}
	}
	return ""
}

/* ── linking ───────────────────────────────────────────────────────────── */

// botStart greets, or — with a code from "Telegram'ı bağla" — links the chat
// to the account that asked for the code.
func (s *Server) botStart(_ context.Context, c bot.Call) (bot.Reply, error) {
	if len(c.Args) == 0 {
		return bot.Reply{Text: "Merhaba! Ben panelin botuyum: alarmların, demo işlemlerin ve takvim uyarıların buraya gelir; fiyat ve grafik de sorabilirsin.\n\n" + s.bot.Help(c.Owner != "", c.Lang)}, nil
	}
	now := time.Now()
	owner, ok, err := s.store.TakeTelegramCode(c.Args[0], now)
	if err != nil {
		return bot.Reply{}, fmt.Errorf("bağlama kodu okunamadı: %w", err)
	}
	if !ok {
		return bot.Reply{Text: "Bu bağlantının süresi dolmuş ya da kullanılmış. Panelde Alarmlar → Telegram'ı bağla'ya yeniden basın."}, nil
	}
	if err := s.store.LinkTelegram(owner, c.Chat, c.Name, now); err != nil {
		return bot.Reply{}, fmt.Errorf("%s bağlanamadı: %w", owner, err)
	}
	log.Printf("telegram: %s bir sohbet bağladı", owner)
	s.publishTelegram(owner, true, c.Name)
	return bot.Reply{Text: "✅ Bağlandı. Alarmların, demo işlemlerin ve takvim uyarıların artık buraya gelecek. Neler sorabileceğin için /yardim, ayırmak için /stop."}, nil
}

func (s *Server) botStop(_ context.Context, c bot.Call) (bot.Reply, error) {
	owners, err := s.store.UnlinkTelegramChat(c.Chat)
	if err != nil {
		return bot.Reply{}, fmt.Errorf("bağlantı kaldırılamadı: %w", err)
	}
	for _, o := range owners {
		s.publishTelegram(o, false, "")
	}
	if len(owners) == 0 {
		return bot.Reply{Text: "Bu sohbet bir hesaba bağlı değil."}, nil
	}
	return bot.Reply{Text: "Bağlantı kaldırıldı; bu sohbete artık bildirim gelmeyecek."}, nil
}

func (s *Server) botStatus(_ context.Context, c bot.Call) (bot.Reply, error) {
	if c.Owner == "" {
		return bot.Reply{Text: "Bu sohbet bir hesaba bağlı değil: fiyat ve grafik sorabilirsin, alarm ve işlemler için bağlaman gerekir. " + botLinkHint}, nil
	}
	var b strings.Builder
	name := c.Owner
	if u, err := s.store.UserByOwner(c.Owner); err == nil {
		name = u.Username
		if u.IsAdmin() {
			name += " (yönetici)"
		}
	}
	fmt.Fprintf(&b, "Bu sohbet %s hesabına bağlı; hesabın bildirimleri buraya gelir.", name)
	if as, err := s.store.Alerts(c.Owner, ""); err == nil {
		n := 0
		for _, a := range as {
			if a.Active {
				n++
			}
		}
		fmt.Fprintf(&b, "\nKurulu alarm: %d", n)
	}
	if n := s.pushDevices(c.Owner); n > 0 {
		fmt.Fprintf(&b, "\nBildirim açık tarayıcı: %d", n)
	}
	return bot.Reply{Text: b.String()}, nil
}

/* ── market ────────────────────────────────────────────────────────────── */

// botAliases are names people call instruments by that the catalogue does
// not carry.
var botAliases = map[string]string{
	"ALTIN": "XAUUSD", "GOLD": "XAUUSD", "GUMUS": "XAGUSD", "SILVER": "XAGUSD",
	"PETROL": "USOIL", "OIL": "USOIL", "WTI": "USOIL", "BRENT": "UKOIL",
	"SP500": "US500", "SPX500": "US500", "NASDAQ": "NAS100", "NQ": "NAS100", "NDQ": "NAS100",
	"DAX": "GER40", "BIST": "TR100", "BIST100": "TR100", "XU100": "TR100", "NIKKEI": "JP225", "DOW": "US30",
}

// botSymbol is an instrument the bot was asked about.
type botSymbol struct {
	ref    string // provider:symbol
	name   string // as the panel shows it: BTCUSDT, XAUUSD
	source string // where its prices come from, for the reader
}

var sourceNames = map[string]string{"binance": "Binance", "binancef": "Binance vadeli", "hl": "Hyperliquid", "yahoo": "Yahoo"}

func botSymbolOf(ref, name string) botSymbol {
	prov, bare, ok := strings.Cut(ref, ":")
	if !ok { // one written down by hand, or imported
		prov, bare = "", ref
	}
	if name == "" {
		name = bare
	}
	src := sourceNames[prov]
	if src == "" {
		src = prov
	}
	return botSymbol{ref: ref, name: name, source: src}
}

// resolveBotSymbol reads a symbol as people type it: btc, BTCUSDT, eurusd,
// altın, us500, binance:ETHBTC. The panel's catalogue comes first, so eur is
// not read as a coin; then a coin against USDT, as Binance lists it.
func (s *Server) resolveBotSymbol(word string) (botSymbol, error) {
	w := strings.ToUpper(bot.Fold(strings.TrimSpace(word)))
	notFound := bot.Usagef("“%s” bulunamadı. Ör. btc, eth, sol, xauusd, eurusd, us500.", word)
	if w == "" || len(w) > 40 {
		return botSymbol{}, notFound
	}
	if strings.Contains(w, ":") {
		ref, err := s.feed.Canonical(w)
		if err != nil {
			return botSymbol{}, notFound
		}
		return botSymbolOf(ref, ""), nil
	}
	if a, ok := botAliases[w]; ok {
		w = a
	}
	for _, m := range s.feed.Reg.Search(w, 200) {
		_, bare, _ := strings.Cut(m.Symbol, ":")
		if m.Alias == w || plainName(bare) == w || plainName(m.Label) == w {
			name := m.Alias
			if name == "" && plainName(m.Label) == w {
				name = w // EURUSD, not Yahoo's EURUSD=X
			}
			return botSymbolOf(m.Symbol, name), nil
		}
	}
	if !quoted(w) {
		if ref, err := s.feed.Canonical(w + "USDT"); err == nil && strings.HasPrefix(ref, "binance:") {
			return botSymbolOf(ref, ""), nil
		}
	}
	if ref, err := s.feed.Canonical(w); err == nil {
		return botSymbolOf(ref, ""), nil
	}
	return botSymbol{}, notFound
}

// plainName is a catalogue name as it is typed: EUR/USD and Yahoo's
// EURUSD=X are both EURUSD.
var plainName = func() func(string) string {
	r := strings.NewReplacer("/", "", " ", "", "=X", "")
	return func(s string) string { return r.Replace(strings.ToUpper(s)) }
}()

// quoted reports whether a symbol already names what it is priced in.
func quoted(w string) bool {
	for _, q := range []string{"USDT", "USDC", "FDUSD", "TRY", "BTC", "ETH"} {
		if len(w) > len(q)+1 && strings.HasSuffix(w, q) {
			return true
		}
	}
	return false
}

// botDigits is the places a price is written to: the instrument's tick, and
// more for a coin worth less than a few dollars, so it shows four or five
// figures as the exchange does.
func botDigits(ref string, price float64) int {
	d := instrument.Infer(ref).Digits
	if price > 0 {
		d = max(d, min(8, 4-int(math.Floor(math.Log10(price)))))
	}
	return d
}

// botCandles is the last n bars of a timeframe.
func (s *Server) botCandles(ctx context.Context, ref string, iv market.Interval, n int) ([]market.Candle, error) {
	now := time.Now()
	cs, err := s.feed.Candles(ctx, ref, iv, now.Add(-time.Duration(n+10)*iv.Duration()), now.Add(iv.Duration()))
	if err != nil {
		return nil, err
	}
	if len(cs) > n {
		cs = cs[len(cs)-n:]
	}
	return cs, nil
}

// noData is the answer when the bars cannot be had: the symbol may be
// listed but not priced, or the source may be down; the cause is logged.
func noData(sym botSymbol, err error) bot.Reply {
	log.Printf("telegram: %s verisi alınamadı: %v", sym.ref, err)
	return bot.Reply{Text: fmt.Sprintf("%s için veri şu an alınamadı. Sembolü kontrol et ya da biraz sonra yeniden dene.", sym.name)}
}

func (s *Server) botChart(ctx context.Context, c bot.Call) (bot.Reply, error) {
	word, iv, err := bot.SplitSymbolInterval(c.Args)
	if err != nil {
		return bot.Reply{}, err
	}
	if iv == "" {
		iv = market.Min15
	}
	sym, err := s.resolveBotSymbol(word)
	if err != nil {
		return bot.Reply{}, err
	}
	cs, err := s.botCandles(ctx, sym.ref, iv, 120)
	if err != nil || len(cs) == 0 {
		return noData(sym, err), nil
	}
	last := cs[len(cs)-1]
	digits := botDigits(sym.ref, last.Close)
	png, err := chartimg.Render(chartimg.Spec{Symbol: sym.name, Interval: iv, Source: sym.source, Candles: cs, Digits: digits, Loc: botZone, English: c.Lang == lang.English, Theme: s.chartTheme(c.Owner)})
	if err != nil {
		return bot.Reply{}, err
	}
	return bot.Reply{Text: fmt.Sprintf("%s · %s · %s", sym.name, iv, chartimg.Price(last.Close, digits)), Photo: png}, nil
}

func (s *Server) botPrice(ctx context.Context, c bot.Call) (bot.Reply, error) {
	word, iv, err := bot.SplitSymbolInterval(c.Args)
	if err != nil {
		return bot.Reply{}, err
	}
	sym, err := s.resolveBotSymbol(word)
	if err != nil {
		return bot.Reply{}, err
	}
	days, err := s.botCandles(ctx, sym.ref, market.Day1, 2)
	if err != nil || len(days) == 0 {
		return noData(sym, err), nil
	}
	day := days[len(days)-1]
	price, at := day.Close, day.Time
	if p, ts, err := s.feed.LastPrice(ctx, sym.ref); err == nil && p > 0 {
		price, at = p, ts
	}
	d := botDigits(sym.ref, price)
	px := func(v float64) string { return chartimg.Price(v, d) }
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s", sym.name, px(price))
	if len(days) > 1 && days[0].Close > 0 {
		prev := days[0].Close
		fmt.Fprintf(&b, "  %s (%s)", signedPct(price-prev, prev), signedNum(px(price-prev)))
	}
	fmt.Fprintf(&b, "\nGün: A %s · Y %s · D %s", px(day.Open), px(math.Max(day.High, price)), px(math.Min(day.Low, price)))
	if iv != "" && iv != market.Day1 {
		bars, err := s.botCandles(ctx, sym.ref, iv, 2)
		if err == nil && len(bars) > 0 {
			k := bars[len(bars)-1]
			fmt.Fprintf(&b, "\n%s mum: A %s · Y %s · D %s · K %s", iv, px(k.Open), px(k.High), px(k.Low), px(k.Close))
			if k.Open > 0 {
				fmt.Fprintf(&b, "  %s", signedPct(k.Close-k.Open, k.Open))
			}
		}
	}
	if !at.IsZero() {
		fmt.Fprintf(&b, "\n%s · %s (UTC+3)", sym.source, at.In(botZone).Format("02.01 15:04"))
	}
	return bot.Reply{Text: b.String()}, nil
}

func signedPct(d, base float64) string {
	return signedNum(fmt.Sprintf("%.2f%%", d/base*100))
}

func signedNum(s string) string {
	if strings.HasPrefix(s, "-") || strings.Trim(s, "0.,%") == "" {
		return s
	}
	return "+" + s
}

/* ── the account's own ─────────────────────────────────────────────────── */

var botConds = map[string]string{
	store.CondUp: "üstüne çıkarsa", store.CondDown: "altına inerse", store.CondCross: "seviyesini keserse",
	store.CondEnter: "bölgeye girerse", store.CondExit: "bölgeden çıkarsa",
}

// describeAlert is one alert on one line, as the panel's list writes it.
func describeAlert(a store.Alert) string {
	var b strings.Builder
	fmt.Fprintf(&b, "#%d %s — ", a.ID, botSymbolOf(a.Symbol, "").name)
	switch {
	case a.Kind == store.AlertPrice && a.Price > 0:
		fmt.Fprintf(&b, "%s %s", chartimg.Price(a.Price, botDigits(a.Symbol, a.Price)), botConds[a.Cond])
	case a.Level != "":
		fmt.Fprintf(&b, "%s %s", a.Level, botConds[a.Cond])
	default:
		what := a.Tool
		if what == "" {
			what = a.Kind
		}
		fmt.Fprintf(&b, "%s, %s", what, botConds[a.Cond])
	}
	if a.Close != "" {
		fmt.Fprintf(&b, " · %s kapanışı", a.Close)
	}
	if a.Mode == store.ModeEvery {
		b.WriteString(" · her seferinde")
	}
	if a.Note != "" {
		fmt.Fprintf(&b, " · “%s”", a.Note)
	}
	return b.String()
}

func (s *Server) botAlerts(_ context.Context, c bot.Call) (bot.Reply, error) {
	all, err := s.store.Alerts(c.Owner, "")
	if err != nil {
		return bot.Reply{}, err
	}
	var on []store.Alert
	for _, a := range all {
		if a.Active {
			on = append(on, a)
		}
	}
	if len(on) == 0 {
		return bot.Reply{Text: "Kurulu alarmın yok. Grafikte bir seviyeye sağ tıklayıp Alarm kur… ile kurabilirsin."}, nil
	}
	const show = 20
	lines := []string{fmt.Sprintf("🔔 %d kurulu alarm:", len(on))}
	for i, a := range on {
		if i == show {
			lines = append(lines, fmt.Sprintf("…ve %d tane daha; hepsi panelde Alarmlar'da.", len(on)-show))
			break
		}
		lines = append(lines, describeAlert(a))
	}
	return bot.Reply{Text: strings.Join(lines, "\n")}, nil
}

func (s *Server) botPositions(ctx context.Context, c bot.Call) (bot.Reply, error) {
	demos, err := s.store.Demos(c.Owner)
	if err != nil {
		return bot.Reply{}, err
	}
	demos = slices.DeleteFunc(demos, func(a store.DemoAccount) bool { return a.State != store.DemoRunning })
	if len(demos) == 0 {
		return bot.Reply{Text: "Açık demo hesabın yok. Panelde, grafiğin yanındaki Demo hesap bölmesinden başlatabilirsin."}, nil
	}
	open, err := s.store.DemoOpen(c.Owner)
	if err != nil {
		return bot.Reply{}, err
	}
	pending, err := s.store.DemoPending(c.Owner)
	if err != nil {
		return bot.Reply{}, err
	}
	var b strings.Builder
	prices, shown := map[string]float64{}, 0
	for i, a := range demos {
		if i > 0 {
			b.WriteString("\n\n")
		}
		money := func(v float64) string { return chartimg.Price(v, 2) + " " + a.Currency }
		name := a.Name
		if a.Rules == nil {
			name = "Demo hesap"
		}
		fmt.Fprintf(&b, "%s · bakiye %s", name, money(a.Balance))
		held, waits, float := 0, 0, 0.0
		for _, p := range open {
			if p.DemoID != a.ID {
				continue
			}
			held++
			price, ok := prices[p.Symbol]
			if !ok {
				if v, _, err := s.feed.LastPrice(ctx, p.Symbol); err == nil {
					price = v
				}
				prices[p.Symbol] = price
			}
			if price > 0 {
				float += p.PnLAt(price, time.Now())
			}
			if shown++; shown <= 10 {
				b.WriteString(describeDemo(p, price, money))
			}
		}
		for _, o := range pending {
			if o.DemoID == a.ID {
				waits++
			}
		}
		if held == 0 {
			b.WriteString("\nAçık pozisyon yok.")
		} else {
			fmt.Fprintf(&b, "\n\nAçık kâr/zarar: %s · varlık %s", signedNum(money(float)), money(a.Balance+float))
		}
		if waits > 0 {
			fmt.Fprintf(&b, "\nBekleyen emir: %d", waits)
		}
	}
	if shown > 10 {
		fmt.Fprintf(&b, "\n…ve %d pozisyon daha; hepsi panelde.", shown-10)
	}
	return bot.Reply{Text: b.String()}, nil
}

// describeDemo is an open position in the bot's words; price is 0 when it
// could not be read.
func describeDemo(p store.DemoPosition, price float64, money func(float64) string) string {
	var b strings.Builder
	d := botDigits(p.Symbol, p.Entry)
	arrow := "▲ LONG"
	if p.Side == "short" {
		arrow = "▼ SHORT"
	}
	fmt.Fprintf(&b, "\n\n%s %s %s lot @ %s", arrow, botSymbolOf(p.Symbol, "").name, trimNum(p.Lots), chartimg.Price(p.Entry, d))
	if price > 0 {
		fmt.Fprintf(&b, "\n   şimdi %s · %s", chartimg.Price(price, d), signedNum(money(p.PnLAt(price, time.Now()))))
	}
	var risk []string
	if p.Stop > 0 {
		risk = append(risk, "SL "+chartimg.Price(p.Stop, d))
	}
	if p.Target > 0 {
		risk = append(risk, "TP "+chartimg.Price(p.Target, d))
	}
	if len(risk) > 0 {
		fmt.Fprintf(&b, "\n   %s", strings.Join(risk, " · "))
	}
	return b.String()
}

func trimNum(v float64) string {
	s := fmt.Sprintf("%.4f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

// botTrades is the Journal's last trades, scored as its page scores them: R as it has
// it, what a trade made where it has none, and a rate without those and the
// breakevens. Backtests are no trades of the account.
func (s *Server) botTrades(_ context.Context, c bot.Call) (bot.Reply, error) {
	trades, err := s.store.JournalTrades(c.Owner, store.JournalQuery{})
	if err != nil {
		return bot.Reply{}, err
	}
	set := defaultBookSettings()
	if err := s.store.Pref(c.Owner, bookSettingsKey, &set); err != nil && !errors.Is(err, store.ErrNoPref) {
		return bot.Reply{}, err
	}
	trades = slices.DeleteFunc(trades, func(t journal.Trade) bool { return t.Book != "" })
	if len(trades) == 0 {
		return bot.Reply{Text: "Günlüğünde işlem yok. Panelde Journal'dan ekleyebilir ya da Excel'den içe aktarabilirsin."}, nil
	}
	sort.SliceStable(trades, func(i, j int) bool { return trades[i].End().After(trades[j].End()) })
	trades = trades[:min(len(trades), 50)]
	closed, scored, wins, losses, totalR := 0, 0, 0, 0, 0.0
	for i := range trades {
		if trades[i].Open() {
			continue
		}
		closed++
		if r, ok := trades[i].Result(); ok {
			scored++
			totalR += r
			switch {
			case r > set.BreakevenR:
				wins++
			case r < -set.BreakevenR:
				losses++
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Son %d işlem", min(len(trades), 8))
	for i, t := range trades {
		if i == 8 {
			break
		}
		side := "long"
		if t.Side == "short" {
			side = "short"
		}
		fmt.Fprintf(&b, "\n%s · %s %s · ", t.End().In(botZone).Format("02.01"), botSymbolOf(t.Symbol, "").name, side)
		r, ok := t.Result()
		switch {
		case t.Open():
			b.WriteString("açık")
		case ok:
			fmt.Fprintf(&b, "%sR (%s)", plusMinus(r, ""), outcomeTR(t.Outcome))
		case t.PnL != nil:
			fmt.Fprintf(&b, "%s$ (%s)", plusMinus(*t.PnL, ""), outcomeTR(t.Outcome))
		default:
			fmt.Fprintf(&b, "— (%s)", outcomeTR(t.Outcome))
		}
	}
	if closed > 0 {
		fmt.Fprintf(&b, "\n\nSon %d işlemde %d kapalı", len(trades), closed)
		if n := wins + losses; n > 0 {
			fmt.Fprintf(&b, " · kazanma oranı %d%%", int(math.Round(float64(wins)*100/float64(n))))
		}
		if scored > 0 {
			fmt.Fprintf(&b, " · toplam %sR", plusMinus(totalR, ""))
		}
		if n := closed - scored; n > 0 {
			fmt.Fprintf(&b, " · %d işlem R'siz", n)
		}
	}
	return bot.Reply{Text: b.String()}, nil
}

func outcomeTR(o string) string {
	switch o {
	case "target":
		return "hedef"
	case "stop":
		return "stop"
	case "manual":
		return "elle"
	}
	return o
}
