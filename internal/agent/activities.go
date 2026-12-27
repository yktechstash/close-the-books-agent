package agent

import (
	"context"
	"time"
)

// Desk is where the agent works. It offers no way to decide anything.
type Desk interface {
	// Look starts the month end if nobody has, or checks its books again. The
	// month keeps an agent from following the client into the next one.
	Look(ctx context.Context, client string, month time.Time) (Sight, error)
	// Tell keeps the news in the history.
	Tell(ctx context.Context, n News) error
	// Write emails the questions to people. It says whether an email went out.
	Write(ctx context.Context, n News) (bool, error)
}

// Activities do the work that touches the outside world.
type Activities struct{ Desk Desk }

// Look looks at the books as they are now.
func (a *Activities) Look(ctx context.Context, client string, month time.Time) (Sight, error) {
	return a.Desk.Look(ctx, client, month)
}

// Write passes on what people have not had an email about.
func (a *Activities) Write(ctx context.Context, n News) (bool, error) { return a.Desk.Write(ctx, n) }

// Tell passes on what is new.
func (a *Activities) Tell(ctx context.Context, n News) error { return a.Desk.Tell(ctx, n) }
