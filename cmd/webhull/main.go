package main

import (
	"log"
	// The image may lack a zone database; time zones of events and hours need one.
	_ "time/tzdata"

	"github.com/layer87-labs/webhull/cmd/webhull/cmd"
)

func main() {
	if err := cmd.Run(); err != nil {
		log.Fatal(err)
	}
}
