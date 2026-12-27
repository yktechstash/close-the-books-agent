package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/live"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
	"github.com/yktechstash/close-the-books-agent/internal/stripe"
	"github.com/yktechstash/close-the-books-agent/internal/web"
)

// The one real client keeps its books in Singapore dollars, on Singapore time.
const currency = "SGD"

var singapore = time.FixedZone("Singapore", 8*60*60)

// real is the client whose records come from Stripe and QuickBooks.
type real struct {
	client, secret string
	month          books.Month // without its records
	stripe         *stripe.Client
	app            quickbooks.App
	accounts       quickbooks.Accounts
}

// setting reads the client's settings. Without LIVE_CLIENT there is no such client.
func setting(get func(string) string) (*real, error) {
	r := &real{client: get("LIVE_CLIENT"), secret: get("CONNECTION_SECRET")}
	if r.client == "" {
		return nil, nil
	}
	for _, name := range []string{"GOOGLE_CLIENT_ID", "SITE_URL", "QUICKBOOKS_CLIENT_ID", "QUICKBOOKS_CLIENT_SECRET", "QUICKBOOKS_ACCOUNTS"} {
		if get(name) == "" {
			return nil, fmt.Errorf("LIVE_CLIENT also needs %s", name)
		}
	}
	if len(r.secret) < 32 {
		return nil, errors.New("CONNECTION_SECRET needs at least 32 characters")
	}
	if slices.ContainsFunc(sample.Firm(), func(c sample.Case) bool { return c.Month.Client == r.client }) {
		return nil, errors.New("LIVE_CLIENT is also the name of an invented client")
	}
	// It is set by hand, because moving on by itself would hide a month end that is not finished.
	when, err := time.ParseInLocation("2006-01", get("LIVE_MONTH"), singapore)
	if err != nil {
		return nil, errors.New("LIVE_MONTH needs to look like 2026-12")
	}
	r.month = live.Month(r.client, currency, when, singapore)
	key := get("STRIPE_KEY")
	if !strings.HasPrefix(key, "rk_test_") { // QuickBooks is a test company too
		return nil, errors.New("STRIPE_KEY needs to be a restricted test key, which starts with rk_test_")
	}
	if r.stripe, err = stripe.New(key); err != nil {
		return nil, err
	}
	a := &r.accounts
	err = json.Unmarshal([]byte(get("QUICKBOOKS_ACCOUNTS")), a)
	if err != nil || a.Stripe == "" || a.Fees == "" || a.Bank == "" || a.Disputes == "" {
		return nil, errors.New(`QUICKBOOKS_ACCOUNTS needs to look like {"stripe":"99","fees":"Stripe fees","bank":"DBS","disputes":"Disputes"}`)
	}
	r.app = quickbooks.App{ID: get("QUICKBOOKS_CLIENT_ID"), Secret: get("QUICKBOOKS_CLIENT_SECRET"),
		Callback: strings.TrimSuffix(get("SITE_URL"), "/") + "/quickbooks/callback"}
	return r, nil
}

// join adds the client to an office.
func (r *real) join(o *office.Office, saved *ledger.Postgres) error {
	connections, err := saved.Connections(r.secret)
	if err != nil {
		return err
	}
	o.Clients = append(o.Clients, r.month)
	o.SaveStatement = saved.SaveStatement
	o.Live = map[string]office.Read{r.client: live.Sources{
		Stripe: r.stripe.Month, Statement: saved.Statement,
		QuickBooks: func(ctx context.Context, m books.Month) ([]books.Entry, error) {
			id, access, err := connections.Open(ctx, r.client, r.app)
			if err != nil {
				return nil, err
			}
			return quickbooks.Company{Base: quickbooks.Sandbox, ID: id, Access: access}.Entries(ctx, m, r.accounts)
		},
	}.Read}
	return nil
}

// pages lets a partner connect the client's QuickBooks.
func (r *real) pages() web.QuickBooks {
	return web.QuickBooks{App: r.app, Client: r.client, Save: func(ctx context.Context, client, company string, t quickbooks.Tokens, by string) error {
		saved, err := ledger.OpenPostgres(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			return err
		}
		defer saved.Close()
		connections, err := saved.Connections(r.secret)
		if err != nil {
			return err
		}
		return connections.Save(ctx, client, company, t, by)
	}}
}
