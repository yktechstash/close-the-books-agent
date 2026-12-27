package agent

import "context"

// Desk is where the agent works. It offers no way to decide anything.
type Desk interface {
	// Look starts the month end if nobody has, or checks its books again.
	Look(ctx context.Context, client string) (Sight, error)
	// Tell keeps the news in the history, and sends it to the people who need it.
	Tell(ctx context.Context, n News) error
}

// Activities do the work that touches the outside world.
type Activities struct{ Desk Desk }

// Look looks at the books as they are now.
func (a *Activities) Look(ctx context.Context, client string) (Sight, error) {
	return a.Desk.Look(ctx, client)
}

// Tell passes on what is new.
func (a *Activities) Tell(ctx context.Context, n News) error { return a.Desk.Tell(ctx, n) }
