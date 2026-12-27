package office

import (
	"context"
	"sync"
)

// Open connects an office to everything it needs and starts its worker. The
// function it returns lets go of all that.
type Open func(context.Context) (*Office, func(), error)

// Share returns an Open that gives requests running at the same time one office,
// and lets go of it after the last one. A worker that stops while others still
// run can take work from them and drop it.
func Share(open Open) Open {
	var mu sync.Mutex
	var users int
	var shared *Office
	var letGo func()
	return func(ctx context.Context) (*Office, func(), error) {
		mu.Lock()
		defer mu.Unlock()
		if users == 0 {
			var err error
			if shared, letGo, err = open(ctx); err != nil {
				return nil, nil, err
			}
		}
		users++
		return shared, func() {
			mu.Lock()
			defer mu.Unlock()
			if users--; users == 0 {
				letGo()
			}
		}, nil
	}
}
