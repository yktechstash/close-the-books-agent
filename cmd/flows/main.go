// Command flows checks a firm's file of states and prints each state machine as
// a Mermaid diagram. With no file, it shows the default.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/flow"
)

func main() {
	log.SetFlags(0)
	set, err := flows.Default()
	if len(os.Args) > 1 {
		set, err = flows.Open(os.Args[1])
	}
	if err != nil {
		log.Fatalf("This file cannot be used:\n%v", err)
	}
	show("Each record in the books", set.Books)
	show("Each payout and deposit at the bank", set.Bank)
	show("The month end", set.Month)
}

func show(title string, f flow.Flow) {
	fmt.Printf("## %s\n\n```mermaid\n%s```\n\n", title, f.Diagram())
}
