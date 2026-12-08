package handlers

import (
	"os"
	"strings"
	"testing"
)

// Private pages (deploy/README.md, "Private pages") depend on two things
// in each Caddyfile. Their behaviour is proved by
// `deploy/private-pages.sh selftest`, which runs the real config in a
// container and so cannot run here. This holds the two lines in place, so
// a later edit cannot drop one without a test saying what it was for.
func TestTheProxyLoadsPrivatePagesAndHidesTheBrowserPrompt(t *testing.T) {
	for _, name := range []string{"Caddyfile.prod", "Caddyfile"} {
		raw, err := os.ReadFile("../../../../deploy/caddy/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		conf := string(raw)

		// The pages themselves are outside the repository. Without this
		// line an installed page is silently not served, and its address
		// falls through to the web app.
		if !strings.Contains(conf, "import /data/private-pages/caddy/*.caddy") {
			t.Errorf("%s no longer loads private pages from the web server's data volume", name)
		}
		// A refused sign-in is a 401 raised by Caddy. Sent with
		// WWW-Authenticate, it makes the browser put its own password
		// prompt over the page's sign-in box.
		if !strings.Contains(conf, "handle_errors") || !strings.Contains(conf, "header -WWW-Authenticate") {
			t.Errorf("%s no longer takes WWW-Authenticate off a refused private-page sign-in", name)
		}
	}
}

// Nothing about any one private page belongs in this repository: the
// Caddyfiles say where pages are loaded from and nothing else.
func TestNoPrivatePageIsNamedInTheProxyConfig(t *testing.T) {
	for _, name := range []string{"Caddyfile.prod", "Caddyfile"} {
		raw, err := os.ReadFile("../../../../deploy/caddy/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			text := strings.TrimSpace(line)
			if strings.HasPrefix(text, "#") {
				continue
			}
			if strings.Contains(text, "basic_auth") || strings.Contains(text, "/data/private-pages/sites/") {
				t.Errorf("%s holds a private page's own config: %q. A page's snippet is built by deploy/private-pages.sh and lives on the server", name, text)
			}
		}
	}
}
