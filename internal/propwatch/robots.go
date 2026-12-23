package propwatch

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// robots is a site's robots.txt as it concerns this program: the rules of the
// group that names it, or of the one for everybody.
type robots struct {
	at    time.Time
	rules []robotRule
}

type robotRule struct {
	allow bool
	path  string
}

// allowed asks the site whether the page may be read by a program. A site
// without the file allows it; one that cannot say so now is asked tomorrow.
func (w *Watcher) allowed(ctx context.Context, u *url.URL) (bool, error) {
	r, ok := w.robots[u.Host]
	if !ok || w.now().Sub(r.at) > readEvery/2 {
		body, code, err := w.get(ctx, u.Scheme+"://"+u.Host+"/robots.txt")
		if err != nil {
			return false, errors.New(u.Host + " yanıt vermiyor: " + err.Error())
		}
		r = robots{at: w.now()}
		switch {
		case code == http.StatusOK:
			r.rules = parseRobots(body)
		case code >= 500:
			return false, errors.New(u.Host + "/robots.txt okunamadı")
		}
		w.robots[u.Host] = r
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return r.allow(path), nil
}

// allow is RFC 9309's rule: the longest match decides, and a tie allows.
func (r robots) allow(path string) bool {
	best, yes := -1, true
	for _, rule := range r.rules {
		if n := len(rule.path); robotMatch(rule.path, path) && (n > best || n == best && rule.allow) {
			best, yes = n, rule.allow
		}
	}
	return yes
}

// robotMatch matches a rule's path, where * is anything and a final $ the end.
func robotMatch(rule, path string) bool {
	if rule == "" {
		return false
	}
	end := strings.HasSuffix(rule, "$")
	parts := strings.Split(strings.TrimSuffix(rule, "$"), "*")
	if !strings.HasPrefix(path, parts[0]) {
		return false
	}
	rest := path[len(parts[0]):]
	for i, p := range parts[1:] {
		if end && i == len(parts)-2 {
			return strings.HasSuffix(rest, p)
		}
		j := strings.Index(rest, p)
		if j < 0 {
			return false
		}
		rest = rest[j+len(p):]
	}
	return !end || rest == ""
}

func parseRobots(body string) []robotRule {
	var ours, everyone []robotRule
	named := false
	var group []string // the agents the current group speaks to
	inRules := false
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
		switch name {
		case "user-agent":
			if inRules {
				group, inRules = nil, false
			}
			group = append(group, strings.ToLower(value))
			named = named || strings.EqualFold(value, agent)
		case "allow", "disallow":
			inRules = true
			for _, a := range group {
				switch r := (robotRule{name == "allow", value}); a {
				case agent:
					ours = append(ours, r)
				case "*":
					everyone = append(everyone, r)
				}
			}
		}
	}
	if named {
		return ours
	}
	return everyone
}
