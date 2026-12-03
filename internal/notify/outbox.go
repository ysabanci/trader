package notify

import (
	"errors"
	"sync"
	"time"
)

// Pending is a message waiting in the outbox for Telegram to take it.
type Pending struct {
	ID       int64
	To       string // toPrivate or toGroup
	Text     string
	Created  time.Time
	Attempts int
}

// Outbox keeps messages until Telegram has them, so a message that meets a
// dropped connection, a rate limit or a restart is sent later rather than
// lost. The store keeps it in the database (store.Outbox); MemOutbox keeps it
// in memory, for tests and for a run without a database.
type Outbox interface {
	// Put adds a message, due at once. It refuses when the outbox is full,
	// so a flood (say, of failed sign-ins) cannot grow it without end.
	Put(to, text string, created time.Time) error
	// Due returns up to limit messages whose time has come, oldest first.
	Due(now time.Time, limit int) ([]Pending, error)
	// Done removes a message: sent, or given up on.
	Done(id int64) error
	// Later puts a message off until next, counting the attempt.
	Later(id int64, next time.Time, attempts int, lastErr string) error
}

// ErrOutboxFull is Put's refusal when the outbox already holds OutboxLimit.
var ErrOutboxFull = errors.New("bildirim kuyruğu dolu")

// OutboxLimit is how many messages may wait at once.
const OutboxLimit = 1000

// MemOutbox is an Outbox in memory: lost with the process, which is what a
// run without a database can offer.
type MemOutbox struct {
	mu   sync.Mutex
	next int64
	msgs []memMsg
}

type memMsg struct {
	Pending
	due time.Time
}

func (b *MemOutbox) Put(to, text string, created time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.msgs) >= OutboxLimit {
		return ErrOutboxFull
	}
	b.next++
	b.msgs = append(b.msgs, memMsg{Pending{ID: b.next, To: to, Text: text, Created: created}, created})
	return nil
}

func (b *MemOutbox) Due(now time.Time, limit int) ([]Pending, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []Pending
	for _, m := range b.msgs {
		if len(out) == limit {
			break
		}
		if !m.due.After(now) {
			out = append(out, m.Pending)
		}
	}
	return out, nil
}

func (b *MemOutbox) Done(id int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, m := range b.msgs {
		if m.ID == id {
			b.msgs = append(b.msgs[:i], b.msgs[i+1:]...)
			break
		}
	}
	return nil
}

func (b *MemOutbox) Later(id int64, next time.Time, attempts int, _ string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.msgs {
		if b.msgs[i].ID == id {
			b.msgs[i].due, b.msgs[i].Attempts = next, attempts
		}
	}
	return nil
}

// Len is how many messages wait.
func (b *MemOutbox) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.msgs)
}
