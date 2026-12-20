package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"trader/internal/auth"
	"trader/internal/store"
)

// Accounts are managed from the host, never from the web: there is no sign-up
// page, no password reset by email, nothing a stranger could start. The
// `trader user` command talks to the running service over a Unix socket next
// to the database instead of opening the database itself.
//
// That detour is deliberate. The service runs under DynamicUser and owns its
// database files; a command run as root that opened them directly would leave
// root-owned WAL and SHM files behind on first write, and the service could no
// longer write its own database. Going through the service also means a
// "sign out everywhere" takes effect in the process that is serving requests.
//
// Who can reach the socket is decided by the filesystem: it is created 0600
// inside the state directory, which on the server sits under /var/lib/private
// (root-only). Root and the service itself can connect; nobody else can.

// LegacyOwner is the owner key data was filed under before accounts existed.
// The first account created takes it over.
const LegacyOwner = "local"

// AdminRequest is one command sent over the socket.
type AdminRequest struct {
	Op        string `json:"op"`
	Email     string `json:"email,omitempty"`
	Password  string `json:"password,omitempty"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"firstName,omitempty"`
	LastName  string `json:"lastName,omitempty"`
	Admin     bool   `json:"admin,omitempty"`
	ID        int64  `json:"id,omitempty"`
}

// AdminResponse is the service's answer.
type AdminResponse struct {
	OK       bool                 `json:"ok"`
	Error    string               `json:"error,omitempty"`
	Message  string               `json:"message,omitempty"`
	Users    []AdminUser          `json:"users,omitempty"`
	Events   []store.AuthEvent    `json:"events,omitempty"`
	Requests []store.Registration `json:"requests,omitempty"`
}

// AdminUser is an account as the command lists it.
type AdminUser struct {
	Email    string    `json:"email"`
	Username string    `json:"username"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	Created  time.Time `json:"created"`
	Sessions int       `json:"sessions"`
	LastSeen time.Time `json:"lastSeen,omitempty"`
}

// ServeAdmin listens on path until ctx ends.
func (s *Server) ServeAdmin(ctx context.Context, path string) error {
	// A socket left by a previous run blocks Listen; nothing else lives at
	// this path, so a stale one is simply removed.
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("%s bir soket değil, silinmedi", path)
		}
		os.Remove(path)
	}
	old := umask0077()
	ln, err := net.Listen("unix", path)
	restoreUmask(old)
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return err
	}
	go func() { <-ctx.Done(); ln.Close() }()
	log.Printf("hesap yönetimi soketi: %s", path)
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				os.Remove(path)
				return nil
			}
			log.Printf("admin: bağlantı alınamadı: %v", err)
			continue
		}
		go s.handleAdmin(ctx, conn)
	}
}

func (s *Server) handleAdmin(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Minute))
	var req AdminRequest
	dec := json.NewDecoder(&limitedReader{r: conn, n: 16 << 10})
	if err := dec.Decode(&req); err != nil {
		json.NewEncoder(conn).Encode(AdminResponse{Error: "geçersiz istek"})
		return
	}
	resp, err := s.admin(ctx, req)
	if err != nil {
		resp = AdminResponse{Error: err.Error()}
	} else {
		resp.OK = true
	}
	json.NewEncoder(conn).Encode(resp)
}

// admin carries out one command. It is separate from the socket so tests can
// call it directly.
func (s *Server) admin(ctx context.Context, req AdminRequest) (AdminResponse, error) {
	now := time.Now()
	email := store.NormalizeEmail(req.Email)
	event := func(uid int64, kind string) {
		s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: uid, Email: email, Kind: kind, IP: "sunucu", Agent: "trader user"})
	}
	tell := func(format string, args ...any) {
		if s.sessions != nil {
			s.sessions.tell(format, args...)
		}
	}

	switch req.Op {
	case "add":
		if err := auth.CheckPassword(req.Password, email); err != nil {
			return AdminResponse{}, err
		}
		n := store.NewUser{Email: email, Role: store.RoleUser}
		if req.Username != "" {
			if err := auth.CheckUsername(req.Username); err != nil {
				return AdminResponse{}, err
			}
			if taken, _ := s.store.UsernameTaken(req.Username); taken {
				return AdminResponse{}, store.ErrUsernameTaken
			}
			n.Username = req.Username
		}
		for _, f := range []struct {
			in, label string
			out       *string
		}{{req.FirstName, "Ad", &n.FirstName}, {req.LastName, "Soyad", &n.LastName}} {
			if f.in == "" {
				continue
			}
			v, err := auth.CleanName(f.in, f.label)
			if err != nil {
				return AdminResponse{}, err
			}
			*f.out = v
		}
		before, err := s.store.CountUsers()
		if err != nil {
			return AdminResponse{}, err
		}
		// The first account on a server is its operator's.
		if req.Admin || before == 0 {
			n.Role = store.RoleAdmin
		}
		hash, err := auth.HashPassword(ctx, req.Password)
		if err != nil {
			return AdminResponse{}, err
		}
		n.PasswordHash = hash
		u, err := s.store.CreateUserWith(n, now)
		if err != nil {
			return AdminResponse{}, err
		}
		event(u.ID, "user_added")
		msg := fmt.Sprintf("hesap açıldı: %s (%s)", u.Email, u.Role)
		if before == 0 {
			moved, err := s.store.ReassignOwner(LegacyOwner, u.Owner())
			if err != nil {
				return AdminResponse{}, fmt.Errorf("hesap açıldı ama eski veriler taşınamadı: %w", err)
			}
			msg += "\n" + describeMoved(moved)
			// The rows left the old owner for the new account: the pages of
			// both may now price other symbols.
			s.liveSymbolsChanged(LegacyOwner)
			s.accountWake.fire(u.Owner())
		}
		tell("👤 Trader: hesap açıldı\n%s", u.Email)
		return AdminResponse{Message: msg}, nil

	case "profile":
		u, err := s.store.UserByEmail(email)
		if err != nil {
			return AdminResponse{}, err
		}
		if req.Username != "" {
			if err := auth.CheckUsername(req.Username); err != nil {
				return AdminResponse{}, err
			}
			if !strings.EqualFold(req.Username, u.Username) {
				if taken, _ := s.store.UsernameTaken(req.Username); taken {
					return AdminResponse{}, store.ErrUsernameTaken
				}
			}
		}
		first, last := "", ""
		if req.FirstName != "" {
			if first, err = auth.CleanName(req.FirstName, "Ad"); err != nil {
				return AdminResponse{}, err
			}
		}
		if req.LastName != "" {
			if last, err = auth.CleanName(req.LastName, "Soyad"); err != nil {
				return AdminResponse{}, err
			}
		}
		if err := s.store.SetProfile(u.ID, req.Username, first, last); err != nil {
			return AdminResponse{}, err
		}
		if req.Admin {
			if err := s.store.SetRole(u.ID, store.RoleAdmin); err != nil {
				return AdminResponse{}, err
			}
		}
		return AdminResponse{Message: "profil güncellendi: " + u.Email}, nil

	case "pending":
		list, err := s.store.PendingRegistrations()
		return AdminResponse{Requests: list}, err

	case "approve":
		res, err := s.approve(req.ID, "sunucu", "sunucu")
		if err != nil {
			return AdminResponse{}, err
		}
		return AdminResponse{Message: fmt.Sprintf("onaylandı, etkinleştirme bağlantısı gönderildi: %v", res["email"])}, nil

	case "reject":
		reg, err := s.store.RegistrationByID(req.ID)
		if err != nil {
			return AdminResponse{}, err
		}
		if err := s.store.RejectRegistration(req.ID); err != nil {
			return AdminResponse{}, err
		}
		s.store.LogAuthEvent(store.AuthEvent{Time: now, Email: reg.Email, Kind: "signup_rejected", IP: "sunucu", Agent: "trader user"})
		return AdminResponse{Message: "reddedildi: " + reg.Email}, nil

	case "passwd":
		u, err := s.store.UserByEmail(email)
		if err != nil {
			return AdminResponse{}, err
		}
		if err := auth.CheckPassword(req.Password, email); err != nil {
			return AdminResponse{}, err
		}
		hash, err := auth.HashPassword(ctx, req.Password)
		if err != nil {
			return AdminResponse{}, err
		}
		ended, err := s.store.SetPassword(u.ID, hash, now)
		if err != nil {
			return AdminResponse{}, err
		}
		event(u.ID, "password_changed")
		tell("🔑 Trader: şifre değiştirildi, %d oturum kapatıldı\n%s", ended, u.Email)
		return AdminResponse{Message: fmt.Sprintf("şifre değişti, %d oturum kapatıldı", ended)}, nil

	case "logout-all":
		u, err := s.store.UserByEmail(email)
		if err != nil {
			return AdminResponse{}, err
		}
		n, err := s.store.DeleteUserSessions(u.ID)
		if err != nil {
			return AdminResponse{}, err
		}
		event(u.ID, "logout_all")
		tell("🔒 Trader: tüm oturumlar sunucudan kapatıldı (%d)\n%s", n, u.Email)
		return AdminResponse{Message: fmt.Sprintf("%d oturum kapatıldı", n)}, nil

	case "delete":
		u, err := s.store.UserByEmail(email)
		if err != nil {
			return AdminResponse{}, err
		}
		if err := s.eraseAccount(ctx, u); err != nil {
			return AdminResponse{}, err
		}
		return AdminResponse{Message: fmt.Sprintf("hesap ve bütün verileri silindi: %s (#%d)", u.Email, u.ID)}, nil

	case "list":
		users, err := s.store.Users()
		if err != nil {
			return AdminResponse{}, err
		}
		out := make([]AdminUser, 0, len(users))
		for _, u := range users {
			ss, _ := s.store.SessionsFor(u.ID)
			au := AdminUser{Email: u.Email, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName),
				Role: u.Role, Created: u.Created, Sessions: len(ss)}
			if len(ss) > 0 {
				au.LastSeen = ss[0].LastSeen
			}
			out = append(out, au)
		}
		return AdminResponse{Users: out}, nil

	case "log":
		ev, err := s.store.AuthEvents(50)
		return AdminResponse{Events: ev}, err
	}
	return AdminResponse{}, fmt.Errorf("bilinmeyen komut %q", req.Op)
}

func describeMoved(moved map[string]int64) string {
	if len(moved) == 0 {
		return "taşınacak eski veri yoktu"
	}
	names := make([]string, 0, len(moved))
	for t := range moved {
		names = append(names, t)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, t := range names {
		parts = append(parts, fmt.Sprintf("%s %d", t, moved[t]))
	}
	return "eski veriler bu hesaba taşındı: " + strings.Join(parts, ", ")
}

type limitedReader struct {
	r interface{ Read([]byte) (int, error) }
	n int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, errors.New("istek çok büyük")
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}
