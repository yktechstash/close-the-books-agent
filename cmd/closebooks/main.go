// Command closebooks checks the invented sample books and prints what it finds.
package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func main() {
	for _, c := range sample.Firm() {
		r, err := check.Run(c.Month)
		if err != nil {
			log.Fatalf("%s: %v", c.Month.Client, err)
		}
		write(os.Stdout, r)
	}
}

func write(w io.Writer, r check.Report) {
	fmt.Fprintf(w, "%s, %s\n", r.Client, r.Start.Format("January 2006"))
	fmt.Fprintf(w, "  %d matches in the books, %d at the bank, %d in transit\n",
		len(r.Matches), len(r.BankMatches), len(r.InTransit))
	fmt.Fprintf(w, "  Books are off by %s, with %d exceptions\n", r.Difference, len(r.Exceptions))
	for _, e := range r.Exceptions {
		x := explain.Plain(e)
		fmt.Fprintf(w, "\n  %s\n    %s\n", x.Title, x.Why)
		if x.Proposal != "" {
			fmt.Fprintf(w, "    Proposed fix: %s\n", x.Proposal)
		}
		if x.CheckFirst != "" {
			fmt.Fprintf(w, "    Check first: %s\n", x.CheckFirst)
		}
	}
	fmt.Fprintln(w)
}
