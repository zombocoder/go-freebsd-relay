// Command hosts lists relayd hosts, or enables/disables one.
//
//	doas go run ./examples/hosts
//	doas go run ./examples/hosts -disable 10.0.0.11 -table web
//	doas go run ./examples/hosts -enable 10.0.0.11 -table web
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
)

func main() {
	enable := flag.String("enable", "", "host name to enable")
	disable := flag.String("disable", "", "host name to disable")
	table := flag.String("table", "", "restrict the host name to this table (base name or name:port)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := relay.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	switch {
	case *enable != "":
		err = c.EnableHost(ctx, relay.HostRef{Name: *enable, Table: *table})
	case *disable != "":
		err = c.DisableHost(ctx, relay.HostRef{Name: *disable, Table: *table})
	}
	if err != nil {
		log.Fatal(err) // ErrAmbiguousReference: pass -table
	}

	hosts, err := c.Hosts(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, h := range hosts {
		fmt.Printf("%4d table=%-4d %-20s %-8s disabled=%-5v checks=%d/%d last=%s\n",
			h.ID, h.TableID, h.Name, h.State, h.Disabled,
			h.Health.UpCount, h.Health.CheckCount, h.Health.Error)
	}
}
