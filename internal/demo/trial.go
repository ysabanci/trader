package demo

import (
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"time"

	"trader/internal/market"
	"trader/internal/prop"
	"trader/internal/store"
)

// trial is a running demo held to a firm's rules. What it is worth is weighed
// against its floors on every price, whether a page is open or not, and it
// ends when one is gone through or when it has done what the phase asks.
//
// It changes with both Engine.deal and Engine.mu held, so either will do to
// read it.
type trial struct {
	a store.DemoAccount
	// began and next bound the firm's day a.DayKey names.
	began, next time.Time
	// since is when the balance or the peak last moved: a candle that began
	// before says where the price was, not what the demo stood to lose there.
	since time.Time
	// moved says its day, peak or worst moment changed since last written.
	moved bool
}

// turnLocked opens the firm's day that at falls in, unless it is open already.
// It comes before anything of that day is booked: the day's limit hangs from
// the balance the day began with, or from the equity where that stood higher
// and the firm goes by it. e.deal and e.mu are held.
func (e *Engine) turnLocked(t *trial, at time.Time) {
	if !t.next.IsZero() && at.Before(t.next) {
		return
	}
	key, began, next, err := t.a.Rules.DayOf(at)
	if err != nil || key < t.a.DayKey {
		return
	}
	t.began, t.next = began, next
	if key == t.a.DayKey {
		return // picked up again after a restart
	}
	open := t.a.Balance
	if t.a.DayHigher {
		if equity, ok := e.equityLocked(t); ok {
			open = max(open, equity)
		}
	}
	if t.a.Rules.MaxLossMode == prop.TrailingEOD {
		t.a.Peak = max(t.a.Peak, t.a.Balance)
	}
	t.a.DayKey, t.a.DayStart, t.a.DayTaken, t.a.Paused, t.moved = key, open, 0, "", true
}

// floors are the equity below which the day's and the overall limit are
// broken, nil where the firm sets none.
func (t *trial) floors() (day, most *float64) {
	p := t.a.Rules
	if p.DailyLossPct > 0 {
		v := t.a.DayStart - t.a.DayTaken - p.DailyLimit(t.a.DayStart)
		day = &v
	}
	if p.MaxLossPct > 0 {
		v := t.a.Floor()
		most = &v
	}
	return day, most
}

// weigh moves a trailing peak up to what the demo is worth at at, and says
// which limit equity breaks: "" while it stands above both.
func (t *trial) weigh(equity float64, at time.Time) string {
	peak := t.a.Peak
	switch t.a.Rules.MaxLossMode {
	case prop.TrailingLive:
		peak = max(peak, t.a.Balance, equity)
	case prop.TrailingBalance:
		peak = max(peak, t.a.Balance)
	}
	if peak > t.a.Peak {
		t.a.Peak, t.since, t.moved = peak, at, true
	}
	return t.broken(equity, true)
}

// broken is weigh's judgement alone. The day's limit is left out where equity is
// not of the day that is open.
func (t *trial) broken(equity float64, today bool) string {
	p := t.a.Rules
	day, most := t.floors()
	rule, at := "", 0.0
	if most != nil {
		limit := p.InitialBalance * p.MaxLossPct / 100
		t.worst(&t.a.WorstMax, (*most+limit-equity)/limit)
		if equity < *most {
			rule, at = store.DemoMaxLoss, *most
		}
	}
	if day != nil && today && t.a.Paused == "" {
		start := t.a.DayStart - t.a.DayTaken
		t.worst(&t.a.WorstDay, (start-equity)/(start-*day))
		// With both broken, the one that stood higher went first.
		if equity < *day && (rule == "" || *day > at) {
			rule = store.DemoDailyLoss
		}
	}
	return rule
}

func (t *trial) worst(of *float64, used float64) {
	if used = min(used, 1); used > *of+0.001 {
		*of, t.moved = used, true
	}
}

/* ── what is held ───────────────────────────────────────────────────────── */

// heldLocked is the trials with an open position in symbol. e.mu is held.
func (e *Engine) heldLocked(symbol string) []*trial {
	if len(e.trials) == 0 {
		return nil
	}
	var out []*trial
	for _, p := range e.open[symbol] {
		if t := e.trials[p.DemoID]; t != nil && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// positionsLocked is what demo id has open, in every symbol. e.mu is held.
func (e *Engine) positionsLocked(id int64) []store.DemoPosition {
	var out []store.DemoPosition
	for _, list := range e.open {
		for _, p := range list {
			if p.DemoID == id {
				out = append(out, p)
			}
		}
	}
	return out
}

// equityLocked is what a trial would hold with everything closed at the latest
// prices. It is not known while a position's symbol has had none yet. e.mu is
// held.
func (e *Engine) equityLocked(t *trial) (float64, bool) {
	equity := t.a.Balance
	for _, p := range e.positionsLocked(t.a.ID) {
		q, ok := e.quotes[p.Symbol]
		if !ok {
			return 0, false
		}
		equity += p.PnLAt(q.closeAt(p.Side), e.now())
	}
	return equity, true
}

func (e *Engine) dropOrdersOfLocked(id int64) {
	for sym, list := range e.orders {
		e.orders[sym] = slices.DeleteFunc(list, func(o store.DemoOrder) bool { return o.DemoID == id })
	}
}

/* ── the rules ──────────────────────────────────────────────────────────── */

type verdict struct {
	t    *trial
	rule string
	// price is where a candle met the floor; 0 closes at the latest prices.
	price float64
}

// judge weighs every trial that holds symbol, whose price has moved. e.deal is
// held.
func (e *Engine) judge(symbol string) {
	at := e.now()
	var over []verdict
	e.mu.Lock()
	for _, t := range e.heldLocked(symbol) {
		if equity, ok := e.equityLocked(t); ok {
			if rule := t.weigh(equity, at); rule != "" {
				over = append(over, verdict{t: t, rule: rule})
			}
		}
	}
	e.mu.Unlock()
	for _, v := range over {
		e.breach(v, "")
	}
}

// judgeBar does for a closed candle what judge does for a price: a wick between
// two samples breaks a limit as surely as one that was seen. It judges only
// what the candle can tell: a demo with nothing open but this symbol, whose
// positions, balance, peak and day all stand where they stood as the candle
// began. For any other, what the demo was worth at that moment is not known,
// and nobody is failed on a guess. e.deal is held.
func (e *Engine) judgeBar(symbol string, b market.Candle, when string) {
	var over []verdict
	e.mu.Lock()
	for _, t := range e.heldLocked(symbol) {
		held := e.positionsLocked(t.a.ID)
		if b.Time.Before(t.began) || b.Time.Before(t.since) || slices.ContainsFunc(held, func(p store.DemoPosition) bool {
			return p.Symbol != symbol || b.Time.Before(p.EntryTime)
		}) {
			continue
		}
		worth := func(price float64) float64 {
			equity := t.a.Balance
			for _, p := range held {
				equity += p.PnLAt(price, b.Time)
			}
			return equity
		}
		low, high := worth(b.Low), worth(b.High)
		rule := t.broken(min(low, high), true)
		if rule == "" {
			continue
		}
		floor, most := t.floors()
		if rule == store.DemoMaxLoss {
			floor = most
		}
		// The demo's worth moves in a line with the price, so where the floor was
		// met follows from the candle's two ends; one that opened beyond it had
		// jumped it.
		price := b.Open
		if worth(b.Open) > *floor {
			price = b.Low + (*floor-low)/(high-low)*(b.High-b.Low)
		}
		over = append(over, verdict{t, rule, price})
	}
	e.mu.Unlock()
	for _, v := range over {
		e.breach(v, when)
	}
}

// breach acts on a broken limit: what is open closes, the pending orders go,
// and the demo has failed. A firm that only stops the day has it go on with the
// next. Where the store will not take a close, what is left stays with the
// engine and the next price tries again. e.deal is held.
func (e *Engine) breach(v verdict, when string) {
	t, now := v.t, e.now()
	id, owner := t.a.ID, t.a.Owner
	e.mu.Lock()
	held := e.positionsLocked(id)
	prices := make([]float64, len(held))
	for i, p := range held {
		if prices[i] = v.price; v.price == 0 {
			prices[i] = e.quotes[p.Symbol].closeAt(p.Side)
		}
	}
	e.mu.Unlock()
	for i, p := range held {
		done, err := e.store.CloseDemoPosition(owner, p.ID, prices[i], store.DemoClosed, now, p.MAE, p.MFE)
		if err != nil && !errors.Is(err, store.ErrDemoGone) {
			log.Printf("demo: limiti aşan demo %d, pozisyon %d kapatılamadı: %v", id, p.ID, err)
			return
		}
		e.book(p, done.Booked, now)
	}

	if v.rule == store.DemoDailyLoss && t.a.Rules.DailyPauses {
		if err := e.store.CancelDemoOrders(id, now); err != nil {
			log.Printf("demo: %d emirleri iptal edilemedi: %v", id, err)
		}
		e.mu.Lock()
		e.dropOrdersOfLocked(id)
		t.a.Paused, t.moved = t.a.DayKey, true
		e.mu.Unlock()
		e.saveDay(t)
		e.say(owner, fmt.Sprintf("⏸ %s bugünlük durdu: günlük zarar limiti doldu%s", t.a.Name, also(when)), map[string]any{"event": "paused", "demo": id})
		return
	}
	if a, ok := e.end(t, store.DemoFailed, v.rule, now); ok {
		limit := "toplam"
		if v.rule == store.DemoDailyLoss {
			limit = "günlük"
		}
		over := "kaldı"
		if a.Payout != nil {
			over = "kapandı" // a funded account is no test to fail
		}
		e.say(owner, fmt.Sprintf("⛔ %s %s: %s zarar limiti doldu · %s%s", a.Name, over, limit, money(a.Made()), also(when)),
			map[string]any{"event": "failed", "demo": id})
	}
}

// end writes a trial's result and lets go of it. e.deal is held.
func (e *Engine) end(t *trial, state, reason string, now time.Time) (store.DemoAccount, bool) {
	a, err := e.store.EndDemo(t.a.ID, state, reason, now)
	if err != nil {
		log.Printf("demo: %d bitirilemedi: %v", t.a.ID, err)
		return a, false
	}
	e.mu.Lock()
	delete(e.trials, t.a.ID)
	e.dropOrdersOfLocked(t.a.ID)
	e.mu.Unlock()
	e.saveDay(t)
	return a, true
}

func (e *Engine) saveDay(t *trial) {
	if err := e.store.SaveDemoDay(t.a); err != nil {
		log.Printf("demo: %d günü yazılamadı: %v", t.a.ID, err)
	}
}

// book takes what the store has closed out of the engine and puts what it made
// on the balance, both at once. e.deal is held.
func (e *Engine) book(p store.DemoPosition, made float64, at time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.moved, p.ID)
	e.open[p.Symbol] = slices.DeleteFunc(e.open[p.Symbol], func(x store.DemoPosition) bool { return x.ID == p.ID })
	e.paidLocked(p.DemoID, made, at)
}

func (e *Engine) paidLocked(id int64, made float64, at time.Time) {
	if t := e.trials[id]; t != nil {
		t.a.Balance, t.since = t.a.Balance+made, at
	}
}

// settle follows a close that has been booked: the balance has moved, which can
// break a limit by itself, and with nothing left open the phase may have been
// passed. e.deal is held.
func (e *Engine) settle(id int64, when string) {
	now := e.now()
	e.mu.Lock()
	t := e.trials[id]
	if t == nil {
		e.mu.Unlock()
		return
	}
	rule := ""
	if equity, ok := e.equityLocked(t); ok {
		rule = t.weigh(equity, now)
	}
	flat := len(e.positionsLocked(id)) == 0
	e.mu.Unlock()
	if rule != "" {
		e.breach(verdict{t: t, rule: rule}, when)
		return
	}
	if !flat || !t.a.Rules.TargetMet(t.a.Balance) {
		return
	}
	trades, err := e.store.DemoTradesOf(id)
	if err != nil {
		log.Printf("demo: %d işlemleri okunamadı: %v", id, err)
		return
	}
	got, err := Progress(t.a.Rules, t.a.Balance, trades)
	if err != nil || !got.Passed {
		return
	}
	if a, ok := e.end(t, store.DemoPassed, "", now); ok {
		e.say(a.Owner, fmt.Sprintf("🏁 %s geçti: %s · %d işlem günü", a.Name, money(a.Made()), got.TradingDays),
			map[string]any{"event": "passed", "demo": id})
	}
}

// review settles the trials with nothing open: one whose last close was booked
// as the run before this one stopped may have passed or failed by it.
func (e *Engine) review() {
	e.deal.Lock()
	defer e.deal.Unlock()
	var flat []int64
	e.mu.Lock()
	for id, t := range e.trials {
		if len(e.positionsLocked(id)) == 0 {
			e.turnLocked(t, e.now())
			flat = append(flat, id)
		}
	}
	e.mu.Unlock()
	for _, id := range flat {
		e.settle(id, "")
	}
}

// Progress is how far a demo's closed trades have brought it.
func Progress(p *prop.Profile, balance float64, trades []store.DemoPosition) (prop.Progress, error) {
	booked, entries := dealt(trades)
	return p.Progress(balance, booked, entries)
}

func dealt(trades []store.DemoPosition) (booked []prop.Booked, entries []time.Time) {
	for _, t := range trades {
		entries = append(entries, t.EntryTime)
		if t.ExitTime != nil {
			booked = append(booked, prop.Booked{Exit: *t.ExitTime, PnL: t.PnL})
		}
	}
	return booked, entries
}

// Due is where a funded demo stands for its next payout, by its trades and the payouts
// it has made, oldest first; nil for a demo that pays nothing.
func Due(a store.DemoAccount, trades []store.DemoPosition, made []store.DemoPayout, now time.Time) (*prop.Due, error) {
	if a.Payout == nil || a.Rules == nil {
		return nil, nil
	}
	booked, entries := dealt(trades)
	paid := make([]prop.Paid, len(made))
	for i, p := range made {
		paid[i] = prop.Paid{At: p.At, Amount: p.Amount}
	}
	due, err := a.Payout.Due(a.Rules, a.Balance, a.Floor(), booked, entries, paid, a.Created, now)
	return &due, err
}

/* ── what a page asks for ───────────────────────────────────────────────── */

// Start opens a demo for owner, free or held to a.Rules, and puts it before
// them. The ones already running go on.
func (e *Engine) Start(a store.DemoAccount) (store.DemoAccount, error) {
	a, err := e.store.StartDemo(a, e.now())
	if err != nil {
		return a, err
	}
	if a.Rules != nil {
		e.deal.Lock()
		e.mu.Lock()
		e.trials[a.ID] = &trial{a: a}
		e.turnLocked(e.trials[a.ID], e.now())
		e.mu.Unlock()
		e.deal.Unlock()
	}
	e.tellPages(a.Owner, map[string]any{"event": "started", "demo": a.ID})
	return a, nil
}

// Leave ends a running demo without a result, refusing while a position is
// open in it.
func (e *Engine) Leave(owner string, id int64) (store.DemoAccount, error) {
	e.deal.Lock()
	defer e.deal.Unlock()
	if _, err := e.store.Demo(owner, id); err != nil {
		return store.DemoAccount{}, err
	}
	a, err := e.store.EndDemo(id, store.DemoLeft, "", e.now())
	if err != nil {
		return a, err
	}
	e.mu.Lock()
	t := e.trials[id]
	delete(e.trials, id)
	e.dropOrdersOfLocked(id)
	e.mu.Unlock()
	if t != nil {
		e.saveDay(t)
	}
	e.tellPages(owner, map[string]any{"event": "left", "demo": id})
	return a, nil
}

// Payout takes amount of a funded demo's profit out of it, if its firm's rules let it
// go now. Nothing may be open: the balance is what the account is worth then.
func (e *Engine) Payout(owner string, id int64, amount float64) (store.DemoPayout, error) {
	e.deal.Lock()
	defer e.deal.Unlock()
	now, none := e.now(), store.DemoPayout{}
	a, err := e.store.Demo(owner, id)
	if err != nil {
		return none, err
	}
	if a.Payout == nil || a.State != store.DemoRunning {
		return none, errors.New("ödeme yalnız süren bir fonlanmış hesaptan alınır")
	}
	e.mu.Lock()
	t := e.trials[id]
	if t == nil {
		e.mu.Unlock()
		return none, store.ErrNoDemo
	}
	e.turnLocked(t, now)
	a = t.a
	held := len(e.positionsLocked(id))
	e.mu.Unlock()
	if held > 0 {
		return none, errors.New("ödeme almadan önce açık pozisyonları kapat")
	}
	trades, err := e.store.DemoTradesOf(id)
	if err != nil {
		return none, err
	}
	all, err := e.store.DemoPayouts(owner)
	if err != nil {
		return none, err
	}
	due, err := Due(a, trades, all[id], now)
	if err != nil {
		return none, err
	}
	amount = math.Round(amount*100) / 100
	switch {
	case len(due.Missing) > 0:
		return none, errors.New("firmanın ödeme için istediği koşullar daha tamamlanmadı")
	case !(amount > 0) || amount > due.Most:
		return none, fmt.Errorf("en çok %.2f $ alınabilir", due.Most)
	case amount < due.Least:
		return none, fmt.Errorf("en az %.2f $ alınabilir", due.Least)
	}
	p := store.DemoPayout{At: now, Amount: amount}
	p.Paid, p.Cost = a.Payout.Split(amount, a.Taken, due.Nth)
	if due.Nth == a.Payout.RefundOn {
		p.Refund, p.RefundCurrency = a.Payout.Refund, a.Payout.RefundCurrency
	}
	moveFloor(&a, amount)
	if a, p, err = e.store.PayDemo(a, p); err != nil {
		return none, err
	}
	e.mu.Lock()
	t.a, t.since = a, now
	e.mu.Unlock()
	e.tellPages(owner, map[string]any{"event": "payout", "demo": id})
	return p, nil
}

// moveFloor puts a's overall floor where its firm has it once amount is paid out.
func moveFloor(a *store.DemoAccount, amount float64) {
	switch a.Payout.Floor {
	case prop.FloorStart:
		a.FloorAt = a.Payout.FloorAt
	case prop.FloorDown:
		a.Peak -= amount
	case prop.FloorReset:
		a.Peak = a.Balance - amount
	}
}

// Drop deletes a demo that has ended, with its trades (store.DropDemo).
func (e *Engine) Drop(owner string, id int64) error {
	e.deal.Lock()
	defer e.deal.Unlock()
	if err := e.store.DropDemo(owner, id); err != nil {
		return err
	}
	e.tellPages(owner, map[string]any{"event": "deleted", "demo": id})
	return nil
}

func (e *Engine) tellPages(owner string, data map[string]any) {
	if e.publish != nil {
		e.publish(owner, data)
	}
}

// Standing is where a running trial stands, as the engine holds it; false for
// a demo without rules or one that has ended.
func (e *Engine) Standing(id int64) (a store.DemoAccount, day, most *float64, ok bool) {
	e.deal.Lock()
	defer e.deal.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.trials[id]
	if t == nil {
		return a, nil, nil, false
	}
	e.turnLocked(t, e.now()) // the day may have turned with no price since
	day, most = t.floors()
	return t.a, day, most, true
}

// ended says why a demo takes no more trades, nil while it runs.
func ended(a store.DemoAccount) error {
	switch a.State {
	case store.DemoPassed:
		return errors.New("bu demo hedefini geçti; sıradaki hesabını aç ya da yeni demo başlat")
	case store.DemoFailed:
		return errors.New("bu demo zarar limitini doldurdu; yeni işlem için yeni demo başlat")
	case store.DemoLeft:
		return store.ErrDemoOver
	}
	return nil
}

// takes says why a running demo takes no trade at this moment, nil when it
// does. e.deal is held.
func (e *Engine) takes(id int64) error {
	now := e.now()
	e.mu.Lock()
	t := e.trials[id]
	if t == nil {
		e.mu.Unlock()
		return nil
	}
	e.turnLocked(t, now)
	rule := ""
	if equity, ok := e.equityLocked(t); ok {
		rule = t.weigh(equity, now)
	}
	paused, next := t.a.Paused != "", t.next
	e.mu.Unlock()
	if rule != "" {
		e.breach(verdict{t: t, rule: rule}, "")
		return errors.New("zarar limiti doldu; bu demo yeni işlem almıyor")
	}
	if paused {
		return fmt.Errorf("günlük zarar limiti doldu; %s itibarıyla yeniden işlem açılabilir", next.In(trTime).Format("02.01 15:04"))
	}
	return nil
}

// nameOf is what a message calls a demo: the evaluation's name, or "Demo".
func (e *Engine) nameOf(id int64) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if t := e.trials[id]; t != nil {
		return t.a.Name
	}
	return store.DemoName
}
