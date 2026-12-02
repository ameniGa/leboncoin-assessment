// Package userscache remembers users service answers in memory, so that reading an ad does not call the users service every time, and keeps working with the last known answers while the users service is down. See docs/assessment-decisions.md.
package userscache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"golang.org/x/sync/singleflight"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

// Config bounds the cache. Every value must be positive.
type Config struct {
	// Size is the maximum number of users kept. Least recently used users are evicted first.
	Size int
	// TTL is how long a found user is served before being refreshed, so how long a nickname change can take to show up.
	TTL time.Duration
	// NotFoundTTL is how long an unknown user is remembered as unknown before being asked again.
	NotFoundTTL time.Duration
	// RetryInterval is how long to wait before refreshing a user again after the users service failed to answer. The last known answer is served meanwhile.
	RetryInterval time.Duration
}

type entry struct {
	user      usersclient.User
	found     bool
	refreshAt time.Time
}

func (e entry) answer() (usersclient.User, error) {
	if !e.found {
		return usersclient.User{}, usersapi.ErrNotFound
	}

	return e.user, nil
}

// Cache is a usecase.UserGetter that serves users from memory and calls the wrapped UserGetter as little as possible:
//
//   - a user never seen is fetched, and the caller waits for the answer;
//   - a known user is always answered from memory right away. Once its answer is older than its TTL, it is refreshed in the background;
//   - if a refresh fails (timeout, 5xx, network), the last known answer keeps being served and the refresh is retried after RetryInterval.
//
// Found users and unknown users (usersapi.ErrNotFound) are both remembered. A failure for a user never seen is not: the next call tries again. Concurrent fetches of the same user share a single call.
type Cache struct {
	next     usecase.UserGetter
	cfg      Config
	entries  *lru.Cache[domain.UserID, entry]
	inflight singleflight.Group
	now      func() time.Time
}

// New returns a Cache.
func New(next usecase.UserGetter, cfg Config) (*Cache, error) {
	if cfg.Size <= 0 || cfg.TTL <= 0 || cfg.NotFoundTTL <= 0 || cfg.RetryInterval <= 0 {
		return nil, fmt.Errorf("invalid users cache config %+v: size and durations must be positive", cfg)
	}

	entries, err := lru.New[domain.UserID, entry](cfg.Size)
	if err != nil {
		return nil, fmt.Errorf("unable to create users cache: %w", err)
	}

	return &Cache{
		next:    next,
		cfg:     cfg,
		entries: entries,
		now:     time.Now,
	}, nil
}

// GetUserByID returns the user from memory, or fetches it when it was never seen.
func (c *Cache) GetUserByID(ctx context.Context, userID domain.UserID) (usersclient.User, error) {
	if known, ok := c.entries.Get(userID); ok {
		if !c.now().Before(known.refreshAt) {
			c.refresh(ctx, userID)
		}

		return known.answer()
	}

	select {
	case res := <-c.refresh(ctx, userID):
		if res.Err != nil {
			return usersclient.User{}, res.Err
		}

		user, _ := res.Val.(usersclient.User)

		return user, nil
	case <-ctx.Done():
		return usersclient.User{}, ctx.Err()
	}
}

func (c *Cache) refresh(ctx context.Context, userID domain.UserID) <-chan singleflight.Result {
	detached := context.WithoutCancel(ctx)

	return c.inflight.DoChan(userID.String(), func() (any, error) {
		// A fetch that completed between the caller's cache lookup and this call already stored a fresh answer: use it instead of calling the users service again.
		if known, ok := c.entries.Peek(userID); ok && c.now().Before(known.refreshAt) {
			if !known.found {
				return nil, usersapi.ErrNotFound
			}

			return known.user, nil
		}

		user, err := c.next.GetUserByID(detached, userID)
		now := c.now()

		switch {
		case err == nil:
			c.entries.Add(userID, entry{user: user, found: true, refreshAt: now.Add(c.cfg.TTL)})

			return user, nil
		case errors.Is(err, usersapi.ErrNotFound):
			c.entries.Add(userID, entry{refreshAt: now.Add(c.cfg.NotFoundTTL)})
		default:
			c.keepServingStale(detached, userID, now, err)
		}

		return nil, err
	})
}

func (c *Cache) keepServingStale(ctx context.Context, userID domain.UserID, now time.Time, err error) {
	known, ok := c.entries.Peek(userID)
	if !ok {
		return
	}

	known.refreshAt = now.Add(c.cfg.RetryInterval)
	c.entries.Add(userID, known)

	slog.WarnContext(ctx, "unable to refresh user",
		"user_id", userID.String(), "retry_in", c.cfg.RetryInterval.String(), "error", err)
}
