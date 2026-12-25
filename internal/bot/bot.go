// Package bot is the language of the service's Telegram bot: short commands
// typed as a trader types them — "fc btc 5m", "f eth", "/alarmlar" — read the
// same with or without the slash, in either case, with Turkish letters or
// without. Parsing, help, the command menu, the per-chat rate limit and the
// check that a chat is linked to an account live here, so a new command is
// a name, a line of help and a function.
//
// The package knows nothing of Telegram or of the store: the server hands it
// a message with the account already worked out and sends back what it
// returns.
package bot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"trader/internal/lang"
)

// Msg is one message written to the bot.
type Msg struct {
	Chat  string // where the reply goes
	Name  string // the sender as Telegram shows them
	Owner string // the account the chat is linked to; empty when none
	Text  string
	Lang  string // the language it is answered in
}

// Reply is what goes back: text, or a picture with the text as its caption.
type Reply struct {
	Text  string
	Photo []byte // a PNG
}

// Call is a command as it was written: the message and the words after the
// command's name.
type Call struct {
	Msg
	Args []string
}

// Command is one thing the bot can do.
type Command struct {
	Name    string   // the menu's name: lower-case ASCII, "fiyat"
	English string   // the same in the English menu: "price"
	Aliases []string // short forms: "f", "p"
	Usage   string   // what follows the name: "<sembol> [periyot]"
	Help    string   // one line
	Example string   // written out in full: "f btc"
	Account bool     // needs a chat linked to an account
	Hidden  bool     // left out of the help and the menu
	Cost    int      // rate-limit tokens it takes; 0 is 1
	Run     func(ctx context.Context, c Call) (Reply, error)
}

// UsageError is a mistake in what was written. Its text goes back as it is,
// followed by the command's usage.
type UsageError struct{ Text string }

func (e UsageError) Error() string { return e.Text }

// Usagef builds a UsageError.
func Usagef(format string, a ...any) error { return UsageError{fmt.Sprintf(format, a...)} }

// Bot is the set of commands and the state the rate limit keeps.
type Bot struct {
	cmds   []*Command
	byName map[string]*Command
	limit  *limiter

	// LinkHint is the line that says how to link a chat to an account.
	LinkHint string
	// Logf records a command that failed; log.Printf when nil.
	Logf func(format string, a ...any)
}

// New returns a bot with no commands and the default rate limit: six
// messages at once, then one every four seconds.
func New() *Bot {
	return &Bot{byName: map[string]*Command{}, limit: newLimiter(6, 4*time.Second)}
}

var menuName = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// Add registers a command. A clash of names is a programming mistake and
// panics, so it is found by the first test that builds the bot.
func (b *Bot) Add(c Command) {
	if !menuName.MatchString(c.Name) {
		panic("bot: komut adı a-z0-9_ olmalı: " + c.Name)
	}
	if c.Run == nil {
		panic("bot: " + c.Name + " için Run yok")
	}
	cmd := &c
	names := append([]string{c.Name}, c.Aliases...)
	if c.English != "" && !slices.Contains(names, c.English) {
		names = append(names, c.English)
	}
	for _, n := range names {
		k := Fold(n)
		if _, dup := b.byName[k]; dup {
			panic("bot: iki komut aynı adı kullanıyor: " + n)
		}
		b.byName[k] = cmd
	}
	b.cmds = append(b.cmds, cmd)
}

// Lookup finds a command by any of its names.
func (b *Bot) Lookup(name string) (*Command, bool) {
	c, ok := b.byName[Fold(name)]
	return c, ok
}

// Handle answers one message. It never fails: a mistake is answered with
// what was wrong, a failure with a line saying to try again.
//
// Commands answer in Turkish, as everything on the server does, and the answer
// is put into the chat's language here, line by line.
func (b *Bot) Handle(ctx context.Context, m Msg) Reply {
	r := b.handle(ctx, m)
	r.Text = lang.Load(m.Lang).Say(r.Text)
	return r
}

func (b *Bot) handle(ctx context.Context, m Msg) Reply {
	words := strings.Fields(m.Text)
	if len(words) == 0 {
		return Reply{}
	}
	verb := strings.TrimPrefix(words[0], "/")
	verb, _, _ = strings.Cut(verb, "@") // /fiyat@SaboxbtBot
	cmd, ok := b.Lookup(verb)
	if !ok {
		return Reply{Text: fmt.Sprintf("“%s” diye bir komut yok. Komutların listesi için /yardim yaz.", clip(words[0], 32))}
	}
	cost := max(cmd.Cost, 1)
	switch b.limit.take(m.Chat, cost, time.Now()) {
	case refused:
		return Reply{}
	case warned:
		return Reply{Text: "Biraz yavaş: birkaç saniye sonra yeniden dene."}
	}
	if cmd.Account && m.Owner == "" {
		return Reply{Text: "Bu komut sohbetin bir hesaba bağlı olmasını ister. " + b.LinkHint}
	}
	r, err := cmd.Run(ctx, Call{Msg: m, Args: words[1:]})
	if err != nil {
		var u UsageError
		if errors.As(err, &u) {
			return Reply{Text: u.Text + "\n\nKullanım: " + b.usage(cmd, m.Lang)}
		}
		logf := b.Logf
		if logf == nil {
			logf = log.Printf
		}
		logf("bot: %s komutu yapılamadı: %v", cmd.Name, err)
		return Reply{Text: "Şu an yapılamadı, biraz sonra yeniden dene."}
	}
	return r
}

func (c *Command) nameIn(code string) string {
	if code == lang.English && c.English != "" {
		return c.English
	}
	return c.Name
}

// englishAlias are the short forms that are English words; the others of more
// than two letters are Turkish.
var englishAlias = map[string]bool{"demo": true, "journal": true, "chart": true, "price": true, "help": true}

func (b *Bot) usage(c *Command, code string) string {
	s := "/" + c.nameIn(code)
	if c.Usage != "" {
		s += " " + lang.Load(code).Say(c.Usage)
	}
	if c.Example != "" {
		s += "\nÖrnek: " + c.Example
	}
	return s
}

// Help lists the commands; a chat that is not linked is told which ones
// need an account and how to link one.
func (b *Bot) Help(linked bool, code string) string {
	d := lang.Load(code)
	var open, account []string
	for _, c := range b.cmds {
		if c.Hidden {
			continue
		}
		line, short := "/"+c.nameIn(code), "kısa: "
		if c.Usage != "" {
			line += " " + d.Say(c.Usage)
		}
		line += " — " + d.Say(c.Help)
		aliases := slices.DeleteFunc(slices.Clone(c.Aliases), func(a string) bool { return a == c.nameIn(code) })
		if code == lang.English {
			// Of the short forms, the ones a reader of English would type.
			short = "short: "
			aliases = slices.DeleteFunc(aliases, func(a string) bool { return len(a) > 2 && !englishAlias[a] })
		}
		if len(aliases) > 0 {
			line += " (" + short + strings.Join(aliases, ", ") + ")"
		}
		if c.Example != "" {
			line += "\n   " + d.Say("ör.") + " " + c.Example
		}
		if c.Account {
			account = append(account, line)
		} else {
			open = append(open, line)
		}
	}
	var sb strings.Builder
	sb.WriteString(d.Say("Komutlar — eğik çizgi şart değil, büyük/küçük harf fark etmez:") + "\n\n")
	sb.WriteString(strings.Join(open, "\n"))
	if len(account) > 0 {
		sb.WriteString("\n\n" + d.Say("Hesabınla:") + "\n\n")
		sb.WriteString(strings.Join(account, "\n"))
		if !linked && b.LinkHint != "" {
			sb.WriteString("\n\n" + d.Say(b.LinkHint))
		}
	}
	return sb.String()
}

// MenuItem is one row of the command menu Telegram shows by the text box.
type MenuItem struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// Menu is the command menu: every visible command, in the order added.
func (b *Bot) Menu(code string) []MenuItem {
	var out []MenuItem
	for _, c := range b.cmds {
		if !c.Hidden {
			out = append(out, MenuItem{Command: c.nameIn(code), Description: clip(lang.Load(code).Say(c.Help), 256)})
		}
	}
	return out
}

// Names lists every name a command answers to, sorted; for tests.
func (b *Bot) Names() []string {
	out := make([]string, 0, len(b.byName))
	for n := range b.byName {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Fold is a word as a command or a symbol is matched: lower case, Turkish
// letters written as their plain Latin ones — İşlemler, islemler and
// ISLEMLER are the same word.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'İ', 'I', 'ı', 'i':
			b.WriteByte('i')
		case 'Ş', 'ş':
			b.WriteByte('s')
		case 'Ğ', 'ğ':
			b.WriteByte('g')
		case 'Ü', 'ü':
			b.WriteByte('u')
		case 'Ö', 'ö':
			b.WriteByte('o')
		case 'Ç', 'ç':
			b.WriteByte('c')
		case '̇': // the dot strings.ToLower leaves after İ
		default:
			b.WriteString(strings.ToLower(string(r)))
		}
	}
	return b.String()
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
