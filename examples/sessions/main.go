// Command sessions streams relayd's active sessions.
//
//	doas go run ./examples/sessions
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := relay.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	n := 0
	err = c.WalkSessions(ctx, func(s relay.Session) error {
		n++
		fmt.Printf("session %d relay %d: %s -> %s age %s idle %s pid %d\n",
			s.ID, s.RelayID, s.Source, s.Destination,
			s.Age.Round(time.Second), s.Idle.Round(time.Second), s.PID)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d sessions\n", n)
}
