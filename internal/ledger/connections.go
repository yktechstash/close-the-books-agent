package ledger

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
)

// ErrNotConnected means nobody has connected QuickBooks for the client yet.
var ErrNotConnected = errors.New("QuickBooks is not connected for this client")

const connections = `
CREATE TABLE IF NOT EXISTS connections (
	client text PRIMARY KEY, company text NOT NULL, tokens bytea NOT NULL, by text NOT NULL, at timestamptz NOT NULL DEFAULT now());`

// Connections keeps the QuickBooks tokens. They are encrypted, so a copy of the
// database does not open anyone's books.
type Connections struct {
	db   *Postgres
	seal cipher.AEAD
}

// Connections needs a secret that is kept outside the database.
func (l *Postgres) Connections(secret string) (*Connections, error) {
	if len(secret) < 32 {
		return nil, errors.New("CONNECTION_SECRET needs at least 32 characters")
	}
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	seal, err := cipher.NewGCMWithRandomNonce(block)
	return &Connections{l, seal}, err
}

// Save connects a client to a company in QuickBooks, replacing an earlier connection.
func (c *Connections) Save(ctx context.Context, client, company string, t quickbooks.Tokens, by string) error {
	hidden, err := c.hide(client, company, t)
	if err != nil {
		return err
	}
	_, err = c.db.pool.Exec(ctx, `INSERT INTO connections (client, company, tokens, by) VALUES ($1, $2, $3::bytea, $4)
		ON CONFLICT (client) DO UPDATE SET company = excluded.company, tokens = excluded.tokens, by = excluded.by, at = now()`,
		client, company, hidden, by)
	return err
}

// Open returns a client's company and an access token that works. It renews the
// tokens when it has to. The row stays locked until the new ones are saved,
// because two renewals at once could leave the connection with dead tokens.
func (c *Connections) Open(ctx context.Context, client string, app quickbooks.App) (company, access string, err error) {
	// A caller that gives up must not stop new tokens from being saved. Waiting for
	// someone else's slow renewal has to leave enough time for one of our own.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 40*time.Second)
	defer cancel()
	err = pgx.BeginFunc(ctx, c.db.pool, func(tx pgx.Tx) error {
		var hidden []byte
		err := tx.QueryRow(ctx, `SELECT company, tokens FROM connections WHERE client = $1 FOR UPDATE`, client).Scan(&company, &hidden)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotConnected
		}
		if err != nil {
			return err
		}
		t, err := c.show(client, company, hidden)
		if err != nil {
			return err
		}
		if !t.Fresh(time.Now()) {
			if t, err = app.Renew(ctx, t, time.Now()); err != nil {
				return err
			}
			if hidden, err = c.hide(client, company, t); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE connections SET tokens = $2::bytea WHERE client = $1`, client, hidden); err != nil {
				return err
			}
		}
		access = t.Access
		return nil
	})
	if err != nil {
		return "", "", err
	}
	return company, access, nil
}

// hide encrypts tokens so that they only open for the same client and company.
func (c *Connections) hide(client, company string, t quickbooks.Tokens) ([]byte, error) {
	data, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	return c.seal.Seal(nil, nil, data, owner(client, company)), nil
}

func (c *Connections) show(client, company string, hidden []byte) (quickbooks.Tokens, error) {
	var t quickbooks.Tokens
	data, err := c.seal.Open(nil, nil, hidden, owner(client, company))
	if err != nil {
		return t, errors.New("the saved QuickBooks tokens cannot be read, so CONNECTION_SECRET may have changed")
	}
	return t, json.Unmarshal(data, &t)
}

func owner(client, company string) []byte { return fmt.Appendf(nil, "%q %q", client, company) }
