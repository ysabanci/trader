package server

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"trader/web"
)

// nginxRule is one line of the known-bad-path map in deploy/nginx/trader.conf.
type nginxRule struct {
	re    *regexp.Regexp
	block bool
	src   string
}

// nginxBlocklist reads the map nginx closes requests with (444) before they
// reach the app. nginx reads the patterns as PCRE and this test as RE2; a
// pattern only one of them reads fails here rather than meaning two things.
func nginxBlocklist(t *testing.T) []nginxRule {
	t.Helper()
	b, err := os.ReadFile("../../deploy/nginx/trader.conf")
	if err != nil {
		t.Fatal(err)
	}
	const head = "map $request_uri $trader_blocked_path {"
	i := bytes.Index(b, []byte(head))
	if i < 0 {
		t.Fatalf("trader.conf'ta %q yok", head)
	}
	body := b[i+len(head):]
	body = body[:bytes.Index(body, []byte("\n}"))]
	line := regexp.MustCompile(`^"~\*(.+)"\s+([01]);$`)
	var rules []nginxRule
	for _, l := range strings.Split(string(body), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") || l == "default 0;" {
			continue
		}
		m := line.FindStringSubmatch(l)
		if m == nil {
			t.Fatalf("okunamayan satır (yalnız \"~*desen\" 0|1; biçimi): %s", l)
		}
		re, err := regexp.Compile("(?i)" + m[1])
		if err != nil {
			t.Fatalf("desen iki okuyucunun ortak dilinde değil: %s: %v", m[1], err)
		}
		rules = append(rules, nginxRule{re: re, block: m[2] == "1", src: m[1]})
	}
	if len(rules) < 10 {
		t.Fatalf("yalnız %d kural okundu", len(rules))
	}
	return rules
}

// blockedBy answers as nginx's map does: the first pattern that matches
// decides, and nothing matching lets the request through.
func blockedBy(rules []nginxRule, uri string) (bool, string) {
	for _, r := range rules {
		if r.re.MatchString(uri) {
			return r.block, r.src
		}
	}
	return false, ""
}

// appPaths is every address the app answers: each route registered in this
// package, each file of the embedded site (bare and under /v/<version>/),
// the page addresses the browser writes, with instrument names in the path,
// and API queries carrying ordinary words.
func appPaths(t *testing.T) []string {
	t.Helper()
	var paths []string

	srcs, _ := filepath.Glob("*.go")
	route := regexp.MustCompile(`Handle(?:Func)?\("(?:[A-Z]+ )?(/[^"]*)"`)
	wild := regexp.MustCompile(`\{[^}]*\}`)
	for _, f := range srcs {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range route.FindAllStringSubmatch(string(b), -1) {
			paths = append(paths, wild.ReplaceAllString(m[1], "1"))
		}
	}
	if len(paths) < 50 {
		t.Fatalf("yalnız %d rota bulundu", len(paths))
	}

	err := fs.WalkDir(web.Assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, "/"+p, "/v/0123456789abcdef01234567/"+p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	paths = append(paths,
		"/pano", "/haberler", "/grafik", "/chartgo", "/kayitli/12", "/pozisyonlar", "/profil", "/kilavuz",
		"/journal", "/journal/takvim/2026-12", "/journal/2026-12-01", "/journal/liste/7",
		"/journal/backtest/3", "/journal/istatistik", "/journal/bt-analiz", "/journal/ayarlar",
		"/grafik/BTCUSDT/15m", "/grafik/XAUUSDT.P/1h", "/grafik/SP500.HL/4h",
		"/grafik/yahoo%3AEURUSD%3DX/1d", "/chartgo/ETHUSDT/5m",
		// Instruments that share a word with an attack scan.
		"/grafik/DUMPUSDT/15m", "/grafik/BACKUPUSDT.P/1h", "/grafik/OLDUSDT/1d",
		"/grafik/ENVUSDT.P/4h", "/grafik/GITUSDT/1h", "/grafik/ASPUSDT/1m",
		"/login?next=%2Fgrafik%2FDUMPUSDT", "/api/symbols?q=dump", "/api/symbols?q=backup",
		"/api/news?q=.env", "/api/news?q=old.php", "/api/candles?symbol=binance%3ADUMPUSDT&interval=1m",
	)
	guide, err := fs.ReadFile(web.Assets, "guidetext.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`\bid: "([^"]+)"`).FindAllStringSubmatch(string(guide), -1) {
		paths = append(paths, "/kilavuz/"+m[1])
	}
	return paths
}

// TestNginxBlocklistLeavesTheAppAlone: nginx closes a matching request
// without a word, so a pattern that catches one of the app's own paths shows
// only as a page that never loads. The chart library was lost that way once
// ("/vendor/"), and searching for "dump" was cut off by a pattern read over
// the whole address.
func TestNginxBlocklistLeavesTheAppAlone(t *testing.T) {
	rules := nginxBlocklist(t)
	for _, p := range appPaths(t) {
		if hit, by := blockedBy(rules, p); hit {
			t.Errorf("nginx %s adresini kesiyor (desen %s)", p, by)
		}
	}
}

// TestNginxBlocklistStillCloses: the narrowing kept the scans the list is
// there for, from the honeypot's categories.
func TestNginxBlocklistStillCloses(t *testing.T) {
	rules := nginxBlocklist(t)
	for _, p := range []string{
		"/.env", "/api/.env", "/.git/config", "/wp-login.php", "/wp-admin/", "/xmlrpc.php",
		"/.aws/credentials", "/.ssh/id_rsa", "/db.sql", "/site.bak", "/config.old",
		"/backup/", "/backups/db.tar.gz", "/backup.zip", "/dump.sql", "/dump/",
		"/vendor/composer/installed.json", "/vendor/phpunit/phpunit/src/Util/PHP/eval-stdin.php",
		"/phpinfo", "/index.php?s=/Index/think", "/x.php/y", "/admin.asp", "/login.jsp",
		"/cgi-bin/luci", "/shell.cgi", "/static/../../../etc/passwd", "/x?file=../../etc/passwd",
		"/%2e%2e/%2e%2e/etc/passwd", "/proc/self/environ", "/boaform/admin/formLogin",
		"/HNAP1/", "/goform/set", "/actuator/health", "/.well-known/security.txt",
	} {
		if hit, _ := blockedBy(rules, p); !hit {
			t.Errorf("nginx %s adresini artık kesmiyor", p)
		}
	}
	if hit, by := blockedBy(rules, "/.well-known/acme-challenge/token"); hit {
		t.Errorf("sertifika doğrulaması kesiliyor (desen %s)", by)
	}
}

// While the program restarts, the visitor gets the page that loads itself
// again and the panel a status it asks again on; never the panel's
// error_page, which would ask the absent program for its picture of a 502.
func TestNginxHasAPageForARestart(t *testing.T) {
	b, err := os.ReadFile("../../deploy/nginx/trader.conf")
	if err != nil {
		t.Fatal(err)
	}
	conf := string(b)
	for _, want := range []string{"error_page 502 504 =503 @away;", "location @away {", "return 503 '<!doctype html>", `http-equiv="refresh"`} {
		if strings.Count(conf, want) != 1 {
			t.Errorf("trader.conf'ta %q bir kez olmalı", want)
		}
	}
	if strings.Contains(conf, "proxy_intercept_errors on") {
		t.Error("uygulamanın kendi hata yanıtları olduğu gibi geçmeli")
	}
}
