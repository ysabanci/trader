package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"trader/internal/server"
)

const userUsage = `Kullanım: trader user <komut> [--email adres] [--socket yol | --db yol]

Komutlar:
  add          yeni hesap aç (--username --first --last --admin; ilk hesap
               yönetici olur ve eski "local" verilerini devralır)
  passwd       şifre değiştir (hesabın bütün oturumları kapanır)
  profile      kullanıcı adı / ad / soyad ayarla, --admin ile yönetici yap
  logout-all   hesabın bütün oturumlarını kapat
  delete       hesabı ve bütün verilerini kalıcı olarak sil (e-postayı
               bir kez daha yazarak onaylanır; geri alınamaz)
  list         hesapları, rolleri ve açık oturum sayılarını göster
  pending      onay bekleyen kayıt başvurularını göster
  approve      başvuruyu onayla, etkinleştirme e-postası gönder (--id)
  reject       başvuruyu reddet (--id; e-posta gönderilmez)
  log          son 50 giriş kaydını göster

Komut çalışan servise konuşur; servis kapalıysa çalışmaz. Sunucuda:
  sudo trader user add --email sen@ornek.com`

// runUser implements `trader user …`. It never opens the database: it sends
// the command to the running service over its admin socket (see
// internal/server/admin.go for why).
func runUser(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Println(userUsage)
		return 0
	}
	op := args[0]
	fs := flag.NewFlagSet("user "+op, flag.ContinueOnError)
	email := fs.String("email", "", "hesabın e-postası")
	username := fs.String("username", "", "kullanıcı adı")
	first := fs.String("first", "", "ad")
	last := fs.String("last", "", "soyad")
	admin := fs.Bool("admin", false, "yönetici yap")
	id := fs.Int64("id", 0, "başvuru numarası (pending çıktısındaki #)")
	sock := fs.String("socket", "", "servisin yönetim soketi")
	db := fs.String("db", "", "servisin veritabanı yolu (soket onun yanında aranır)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}

	path, err := findSocket(*sock, *db)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	req := server.AdminRequest{Op: op}
	in := bufio.NewReader(os.Stdin)

	req.Username, req.FirstName, req.LastName, req.Admin, req.ID = *username, *first, *last, *admin, *id
	switch op {
	case "add", "passwd", "logout-all", "profile", "delete":
		if *email == "" {
			*email = prompt(in, "E-posta: ")
		}
		req.Email = *email
	case "approve", "reject":
		if *id == 0 {
			fmt.Fprintln(os.Stderr, "--id gerekli (trader user pending ile görün)")
			return 2
		}
	case "list", "log", "pending":
	default:
		fmt.Fprintf(os.Stderr, "bilinmeyen komut %q\n\n%s\n", op, userUsage)
		return 2
	}
	if op == "add" || op == "passwd" {
		pw, err := readNewPassword(in)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		req.Password = pw
	}

	if op == "delete" && !strings.EqualFold(prompt(in, "Geri alınamaz. Onaylamak için e-postayı yeniden yaz: "), strings.TrimSpace(*email)) {
		fmt.Fprintln(os.Stderr, "e-posta eşleşmedi, hiçbir şey silinmedi")
		return 1
	}

	resp, err := call(path, req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !resp.OK {
		fmt.Fprintln(os.Stderr, "hata:", resp.Error)
		return 1
	}
	if resp.Message != "" {
		fmt.Println(resp.Message)
	}
	for _, u := range resp.Users {
		last := "-"
		if !u.LastSeen.IsZero() {
			last = u.LastSeen.Local().Format("2006-01-02 15:04")
		}
		fmt.Printf("%-30s  @%-16s  %-22s  %-5s  açılış %s  oturum %d  son görülme %s\n", u.Email, u.Username, u.Name, u.Role,
			u.Created.Local().Format("2006-01-02"), u.Sessions, last)
	}
	if op == "list" && len(resp.Users) == 0 {
		fmt.Println("henüz hesap yok — trader user add")
	}
	for _, r := range resp.Requests {
		warn := ""
		if r.SameEmail > 0 {
			warn = fmt.Sprintf("  ⚠ aynı adresle %d başvuru daha", r.SameEmail)
		}
		fmt.Printf("#%-4d %s  @%-16s  %s %s  <%s>  IP %s%s\n", r.ID, r.Created.Local().Format("2006-01-02 15:04"),
			r.Username, r.FirstName, r.LastName, r.Email, r.IP, warn)
	}
	if op == "pending" && len(resp.Requests) == 0 {
		fmt.Println("bekleyen başvuru yok")
	}
	for _, e := range resp.Events {
		fmt.Printf("%s  %-16s  %-28s  %-15s  %s\n", e.Time.Local().Format("2006-01-02 15:04:05"), e.Kind, e.Email, e.IP, e.Agent)
	}
	return 0
}

// findSocket picks the socket: explicit, next to an explicit database, or the
// first of the server and local defaults that exists.
func findSocket(sock, db string) (string, error) {
	if sock != "" {
		return sock, nil
	}
	if db != "" {
		return filepath.Join(filepath.Dir(db), "admin.sock"), nil
	}
	candidates := []string{"/var/lib/trader/admin.sock"}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".trader", "admin.sock"))
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return c, nil
		}
	}
	return "", errors.New("servisin yönetim soketi bulunamadı — servis çalışıyor mu? " +
		"(sunucuda sudo ile çalıştırın; yol farklıysa --socket ya da --db verin)")
}

func call(path string, req server.AdminRequest) (server.AdminResponse, error) {
	var resp server.AdminResponse
	conn, err := net.DialTimeout("unix", path, 5*time.Second)
	if err != nil {
		return resp, fmt.Errorf("servise bağlanılamadı (%s): %w", path, err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(90 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return resp, err
	}
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return resp, fmt.Errorf("servisin yanıtı okunamadı: %w", err)
	}
	return resp, nil
}

func prompt(in *bufio.Reader, label string) string {
	fmt.Fprint(os.Stderr, label)
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(line)
}

// readNewPassword asks twice without echo. When stdin is not a terminal —
// a pipe in a script or a test — it reads two lines instead.
func readNewPassword(in *bufio.Reader) (string, error) {
	read := func(label string) (string, error) {
		fmt.Fprint(os.Stderr, label)
		if term.IsTerminal(int(os.Stdin.Fd())) {
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			return string(b), err
		}
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	a, err := read("Şifre (en az 12 karakter, ekranda görünmez): ")
	if err != nil {
		return "", err
	}
	b, err := read("Şifre (tekrar): ")
	if err != nil {
		return "", err
	}
	if a != b {
		return "", errors.New("şifreler eşleşmiyor")
	}
	return a, nil
}
