//go:build integration && freebsd

package integration

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/zombocoder/go-freebsd-pf/pf"
	relay "github.com/zombocoder/go-freebsd-relay"
)

// openPF opens /dev/pf for inspecting relayd's redirect anchor. PF is
// running whenever relayd is (see ensurePF).
func openPF(t *testing.T) *pf.Client {
	t.Helper()
	p, err := pf.OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

func rdrRules(t *testing.T, p *pf.Client) int {
	t.Helper()
	rules, err := p.ListRules(pf.RuleQuery{Anchor: "relayd/w", RuleSet: pf.RuleSetRDR})
	if err != nil {
		return 0 // the anchor does not exist while the redirect is down
	}
	return len(rules)
}

func pfTableHas(t *testing.T, p *pf.Client, addr string) bool {
	t.Helper()
	ok, err := p.TestTableAddress(pf.Table{Name: "w", Anchor: "relayd/w"}, net.ParseIP(addr))
	return err == nil && ok
}

func TestRedirectToggle(t *testing.T) {
	p := openPF(t)
	restartRelayd(t, fixturesPath("relayd-rdr.conf"))
	c := openClient(t)
	ctx := context.Background()

	var w *relay.Redirect
	waitFor(t, 10*time.Second, "redirect w with rules in relayd/w", func() bool {
		rs, err := c.Redirects(ctx)
		if err != nil || len(rs) != 1 {
			return false
		}
		w = &rs[0]
		return w.Name == "w" && !w.Disabled && w.Port == 18200 && rdrRules(t, p) > 0
	})
	waitFor(t, 10*time.Second, "both backends in pf table w", func() bool {
		return pfTableHas(t, p, "10.250.0.2") && pfTableHas(t, p, "10.250.0.3")
	})

	host := relay.HostRef{Name: "10.250.0.3", Table: "trdr"}
	if err := c.DisableHost(ctx, host); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "10.250.0.3 removed from pf table", func() bool {
		return !pfTableHas(t, p, "10.250.0.3") && pfTableHas(t, p, "10.250.0.2")
	})
	if err := c.EnableHost(ctx, host); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "10.250.0.3 back in pf table", func() bool { return pfTableHas(t, p, "10.250.0.3") })

	if err := c.DisableRedirect(ctx, relay.RedirectRef{Name: "w"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "rdr rules removed", func() bool { return rdrRules(t, p) == 0 })
	rs, err := c.Redirects(ctx)
	if err != nil || !rs[0].Disabled || rs[0].Stats != nil {
		t.Fatalf("after disable: %v %+v", err, rs)
	}
	if err := c.EnableRedirect(ctx, relay.RedirectRef{Name: "w"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "rdr rules back", func() bool { return rdrRules(t, p) > 0 })
}
