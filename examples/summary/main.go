// Command summary prints relayd's runtime state, like `relayctl show
// summary`, using the control socket directly.
//
//	doas go run ./examples/summary
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, err := relay.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	s, err := c.Summary(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%-4s %-9s %-24s %-8s %s\n", "Id", "Type", "Name", "Avlblty", "Status")
	for _, r := range s.Redirects {
		fmt.Printf("%-4d %-9s %-24s %-8s %s\n", r.ID, "redirect", r.Name, "", status(r.Disabled, "active"))
	}
	for _, r := range s.Relays {
		fmt.Printf("%-4d %-9s %-24s %-8s %s\n", r.ID, "relay", r.Name, "", status(r.Disabled, "active"))
	}
	for _, t := range s.Tables {
		state := fmt.Sprintf("%d/%d up", t.HostsUp, len(t.Hosts))
		if !t.HostsKnown {
			state = "hosts not reported"
		}
		fmt.Printf("%-4d %-9s %-24s %-8s %s\n", t.ID, "table", t.Name, "", status(t.Disabled, state))
		for _, h := range t.Hosts {
			avail := ""
			if a, ok := h.Health.Availability(); ok {
				avail = fmt.Sprintf("%.2f%%", a*100)
			}
			fmt.Printf("%-4d %-9s %-24s %-8s %s\n", h.ID, "host", h.Name, avail, status(h.Disabled, h.State.String()))
		}
	}
}

func status(disabled bool, s string) string {
	if disabled {
		return "disabled"
	}
	return s
}
