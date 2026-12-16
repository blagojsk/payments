// Command simrun is the manual run against Bankart's Sim connector. Start it by hand, with the sim connector's
// credentials in the environment (see package sim); no build, test or CI job ever runs it.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/blagojsk/payments/golang/payments/bankart/sim"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := sim.Main(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr, sim.Options{})
	stop()
	os.Exit(code)
}
