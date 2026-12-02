package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

var reVerb = regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)

// Every language must keep the same placeholders in the same order.
func TestWhatsAppPlaceholders(t *testing.T) {
	for k, v := range mergedWA() {
		want := strings.Join(reVerb.FindAllString(v[0], -1), " ")
		for i, s := range v {
			if s == "" {
				t.Errorf("%s: language %d is empty", k, i)
			}
			if got := strings.Join(reVerb.FindAllString(s, -1), " "); got != want {
				t.Errorf("%s: language %d has placeholders %q, English has %q", k, i, got, want)
			}
		}
	}
}

// WhatsApp rejects buttons over 20 characters and list rows over 24 / 72.
func TestWhatsAppLengths(t *testing.T) {
	buttons := map[string]bool{"wa.b.createalert": true, "wa.b.stopalert": true, "wa.menu.button": true, "wa.m.approvals": true, "wa.m.reports": true, "wa.m.settings": true,
		"wa.m.packs": true, "wa.stmt.pick": true, "wa.stmt.missing": true, "wa.q.order": true}
	for k, v := range mergedWA() {
		limit := 0
		switch {
		case strings.HasPrefix(k, "wa.b.") || buttons[k]:
			limit = 20
		case strings.HasSuffix(k, ".d"):
			limit = 72
		case strings.HasPrefix(k, "wa.m.") || strings.HasPrefix(k, "wa.r.") && k != "wa.r.title" && k != "wa.r.tip" ||
			k == "wa.p.mis" || k == "wa.p.dunning" || k == "wa.p.close" || k == "wa.p.last" || k == "wa.p.cur" || k == "wa.p.today" || k == "wa.set.company":
			limit = 24
		}
		for i, s := range v {
			if n := utf8.RuneCountInString(s); limit > 0 && n > limit {
				t.Errorf("%s: language %d is %d characters, limit %d: %q", k, i, n, limit, s)
			}
		}
	}
}

// Every key the WhatsApp code asks for must exist.
func TestWhatsAppKeysExist(t *testing.T) {
	files, _ := filepath.Glob("../web/*.go")
	re := regexp.MustCompile(`"((?:wa|st|al)\.[a-z0-9._]*[a-z0-9])"`)
	dyn := map[string][]string{
		"wa.r.": {"pnl", "bs", "tb", "cf", "gst", "stock", "recv", "pay", "exp", "day"},
		"wa.p.": {"mis", "dunning", "close"},
		"st.":   {"pending", "approved", "posted", "failed", "rejected"},
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if _, ok := cat[m[1]]; !ok {
				t.Errorf("%s uses %s, which has no text", filepath.Base(f), m[1])
			}
		}
	}
	for p, ids := range dyn {
		for _, id := range ids {
			for _, k := range []string{p + id, p + id + ".d"} {
				if _, ok := cat[k]; !ok && !(p != "wa.r." && strings.HasSuffix(k, ".d")) {
					t.Errorf("missing %s", k)
				}
			}
		}
	}
}

func mergedWA() map[string][3]string {
	m := map[string][3]string{}
	for k, v := range waCat {
		m[k] = v
	}
	for k, v := range alCat {
		m[k] = v
	}
	return m
}
