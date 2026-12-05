// Command tables lists relayd tables, or enables/disables one.
//
//	doas go run ./examples/tables
//	doas go run ./examples/tables -disable web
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
	enable := flag.String("enable", "", "table to enable")
	disable := flag.String("disable", "", "table to disable")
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
		err = c.EnableTable(ctx, relay.TableRef{Name: *enable})
	case *disable != "":
		err = c.DisableTable(ctx, relay.TableRef{Name: *disable})
	}
	if err != nil {
		log.Fatal(err)
	}

	tables, err := c.Tables(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, t := range tables {
		down, known := t.HostsDown()
		hosts := "unknown (table disabled)"
		if known {
			hosts = fmt.Sprintf("%d up, %d not up", t.HostsUp, down)
		}
		fmt.Printf("%4d %-24s port=%-5d check=%-12s disabled=%-5v hosts: %s\n",
			t.ID, t.Name, t.Port, t.Check, t.Disabled, hosts)
	}
}
