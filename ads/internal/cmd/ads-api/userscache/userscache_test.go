package userscache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
	mockusers "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

// The cache always calls the users service from a background goroutine (singleflight's). An unexpected call on the mock would fail with t.FailNow from that goroutine and leave the readers waiting on it hanging. So no call is ever unexpected here: the last expectation of each test accepts any number of calls, and the exact number is checked with AssertNumberOfCalls.

const (
	userID      = domain.UserID("00000000-0000-0000-0000-000000000001")
	getUserByID = "GetUserByID"
)

var (
	alice   = usersclient.User{UserID: userID, Nickname: "alice"}
	alice2  = usersclient.User{UserID: userID, Nickname: "alice-renamed"}
	errBoom = errors.New("identity service answered 503")
)

var testConfig = Config{Size: 100, TTL: 5 * time.Minute, NotFoundTTL: time.Minute, RetryInterval: 10 * time.Second}

// fakeClock is a clock the test moves forward by hand.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestCache(t *testing.T, cfg Config) (*Cache, *mockusers.Mock, *fakeClock) {
	t.Helper()

	users := mockusers.New(t)
	clock := &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}

	c, err := New(users, cfg)
	require.NoError(t, err)
	c.now = clock.Now

	return c, users, clock
}

// expectUser sets an answer of the users service for userID.
func expectUser(users *mockusers.Mock, user usersclient.User, err error) *mock.Call {
	return users.On(getUserByID, mock.Anything, userID).Return(user, err)
}

// waitForRefresh waits until the background refresh, if any, has finished and stored its answer
func waitForRefresh(c *Cache) {
	<-c.inflight.DoChan(userID.String(), func() (any, error) { return nil, nil })
}

func TestNew(t *testing.T) {
	for name, cfg := range map[string]Config{
		"zero size":          {Size: 0, TTL: time.Minute, NotFoundTTL: time.Minute, RetryInterval: time.Second},
		"zero TTL":           {Size: 10, TTL: 0, NotFoundTTL: time.Minute, RetryInterval: time.Second},
		"negative not found": {Size: 10, TTL: time.Minute, NotFoundTTL: -time.Second, RetryInterval: time.Second},
		"zero retry":         {Size: 10, TTL: time.Minute, NotFoundTTL: time.Minute, RetryInterval: 0},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := New(mockusers.New(t), cfg)

			assert.Error(t, err)
		})
	}
}

func TestCache_GetUserByID(t *testing.T) {
	ctx := context.Background()

	t.Run("fetches a user never seen, then serves it from memory", func(t *testing.T) {
		c, users, _ := newTestCache(t, testConfig)
		expectUser(users, alice, nil)

		for range 3 {
			got, err := c.GetUserByID(ctx, userID)

			require.NoError(t, err)
			assert.Equal(t, alice, got)
		}
		users.AssertNumberOfCalls(t, getUserByID, 1)
	})

	t.Run("remembers an unknown user until its TTL", func(t *testing.T) {
		c, users, clock := newTestCache(t, testConfig)
		expectUser(users, usersclient.User{}, usersapi.ErrNotFound).Once()
		expectUser(users, alice, nil)

		for range 3 {
			_, err := c.GetUserByID(ctx, userID)
			assert.ErrorIs(t, err, usersapi.ErrNotFound)
		}
		users.AssertNumberOfCalls(t, getUserByID, 1)

		clock.Advance(testConfig.NotFoundTTL)
		_, err := c.GetUserByID(ctx, userID)
		assert.ErrorIs(t, err, usersapi.ErrNotFound, "the last answer is served while refreshing")
		waitForRefresh(c)

		got, err := c.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, alice, got, "the user now exists")
		users.AssertNumberOfCalls(t, getUserByID, 2)
	})

	t.Run("does not remember a failure for a user never seen", func(t *testing.T) {
		c, users, _ := newTestCache(t, testConfig)
		expectUser(users, usersclient.User{}, errBoom)

		for range 3 {
			_, err := c.GetUserByID(ctx, userID)
			assert.ErrorIs(t, err, errBoom)
		}
		users.AssertNumberOfCalls(t, getUserByID, 3)
	})

	t.Run("serves an expired user right away and refreshes it in the background", func(t *testing.T) {
		c, users, clock := newTestCache(t, testConfig)
		release := make(chan struct{})
		expectUser(users, alice, nil).Once()
		expectUser(users, alice2, nil).Run(func(mock.Arguments) { <-release })

		_, err := c.GetUserByID(ctx, userID)
		require.NoError(t, err)

		clock.Advance(testConfig.TTL)
		got, err := c.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, alice, got, "the caller does not wait for the slow refresh")

		close(release)
		waitForRefresh(c)

		got, err = c.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, alice2, got, "the refreshed nickname is served")
		users.AssertNumberOfCalls(t, getUserByID, 2)
	})

	t.Run("keeps serving the last known user while the users service is down", func(t *testing.T) {
		c, users, clock := newTestCache(t, testConfig)
		expectUser(users, alice, nil).Once()
		expectUser(users, usersclient.User{}, errBoom).Times(2)
		expectUser(users, alice2, nil)

		_, err := c.GetUserByID(ctx, userID)
		require.NoError(t, err)

		clock.Advance(testConfig.TTL)
		for range 5 {
			got, err := c.GetUserByID(ctx, userID)
			require.NoError(t, err)
			assert.Equal(t, alice, got)
			waitForRefresh(c)
		}
		users.AssertNumberOfCalls(t, getUserByID, 2)

		clock.Advance(testConfig.RetryInterval)
		got, err := c.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, alice, got)
		waitForRefresh(c)
		users.AssertNumberOfCalls(t, getUserByID, 3)

		clock.Advance(testConfig.RetryInterval)
		_, err = c.GetUserByID(ctx, userID)
		require.NoError(t, err)
		waitForRefresh(c)

		got, err = c.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, alice2, got, "recovers once the users service answers again")
		users.AssertNumberOfCalls(t, getUserByID, 4)
	})

	t.Run("shares one call between concurrent fetches", func(t *testing.T) {
		c, users, _ := newTestCache(t, testConfig)
		started, release := make(chan struct{}, 32), make(chan struct{})
		expectUser(users, alice, nil).Run(func(mock.Arguments) {
			started <- struct{}{}
			<-release
		})

		const callers = 20
		var wg sync.WaitGroup
		errs := make(chan error, callers)
		for range callers {
			wg.Go(func() {
				_, err := c.GetUserByID(ctx, userID)
				errs <- err
			})
		}

		<-started
		close(release)
		wg.Wait()
		close(errs)

		for err := range errs {
			require.NoError(t, err)
		}
		users.AssertNumberOfCalls(t, getUserByID, 1)
	})
}
