// Command demo checks the sample books and writes the result as one web page,
// so anyone can try the approvals without running a server.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
	"github.com/yktechstash/close-the-books-agent/internal/money"
	"github.com/yktechstash/close-the-books-agent/internal/recon"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

//go:embed page.html
var page []byte

const marker = "/*DATA*/{}"

// client is what the page needs to know about one month end.
type client struct {
	Name        string         `json:"name"`
	Difference  money.Micros   `json:"difference"`
	Matches     int            `json:"matches"`
	BankMatches int            `json:"bank_matches"`
	InTransit   int            `json:"in_transit"`
	Items       []closing.Item `json:"items"`
	Records     []recon.Record `json:"records"`
}

func main() {
	out, err := render()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stdout.Write(out); err != nil {
		log.Fatal(err)
	}
}

func render() ([]byte, error) {
	set, err := flows.Default()
	if err != nil {
		return nil, err
	}
	var clients []client
	for _, c := range sample.Firm() {
		r, err := check.Run(c.Month)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.Month.Client, err)
		}
		board := recon.NewBoard(set)
		if _, err := board.Update(r); err != nil {
			return nil, err
		}
		items := []closing.Item{}
		for _, e := range r.Exceptions {
			items = append(items, closing.Item{Exception: e, Explanation: explain.Plain(e)})
		}
		clients = append(clients, client{r.Client, r.Difference, len(r.Matches), len(r.BankMatches), len(r.InTransit), items, board.Records})
	}
	data, err := json.Marshal(map[string]any{"clients": clients, "flows": set}) // Marshal escapes <, > and &, so this is safe inside a script
	if err != nil {
		return nil, err
	}
	if bytes.Count(page, []byte(marker)) != 1 {
		return nil, fmt.Errorf("page.html must contain %s once", marker)
	}
	return bytes.Replace(page, []byte(marker), data, 1), nil
}
