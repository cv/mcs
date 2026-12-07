package mqttd

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/cv/mcs/internal/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type reconnectBroker struct {
	mu        sync.Mutex
	onConnect func()
	pub       []string
	stopped   bool
}

func (b *reconnectBroker) Start(onConnect func(), _ func(string, []byte, bool)) error {
	b.mu.Lock()
	b.onConnect = onConnect
	b.mu.Unlock()
	onConnect()

	return nil
}

func (b *reconnectBroker) Publish(topic, payload string, _ bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pub = append(b.pub, topic+"="+payload)

	return nil
}

func (b *reconnectBroker) Subscribe(...string) error { return nil }

func (b *reconnectBroker) Stop() {
	b.mu.Lock()
	b.stopped = true
	b.mu.Unlock()
}

func (b *reconnectBroker) reconnect() {
	b.mu.Lock()
	fn := b.onConnect
	b.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (b *reconnectBroker) count(entry string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, p := range b.pub {
		if p == entry {
			n++
		}
	}

	return n
}

func TestHoldRepublishesOnReconnect(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cfg := testConfig()
	cfg.WaitOnAuthLoss = true
	b := &reconnectBroker{}
	d := New(cfg, nil, b, slog.New(slog.NewTextHandler(io.Discard, nil)))

	done := make(chan error, 1)
	go func() { done <- d.Hold(ctx) }()

	require.Eventually(t, func() bool {
		return b.count("mazda/cx90/status=offline") >= 1
	}, 2*time.Second, 10*time.Millisecond)

	b.reconnect()
	require.Eventually(t, func() bool {
		return b.count("mazda/cx90/status=offline") >= 2
	}, 2*time.Second, 10*time.Millisecond)

	cancel()
	require.NoError(t, <-done)
	assert.True(t, b.stopped)
}

func TestRunWaitOnAuthLossStaysConnected(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cfg := testConfig()
	cfg.WaitOnAuthLoss = true
	car := &fakeCar{statusEr: errors.New("explicit sign-in required")}
	b := &reconnectBroker{}
	d := New(cfg, car, b, slog.New(slog.NewTextHandler(io.Discard, nil)))

	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()

	require.Eventually(t, func() bool {
		return b.count("mazda/cx90/error=authentication required; polling paused") >= 1
	}, 2*time.Second, 10*time.Millisecond)

	b.reconnect()
	require.Eventually(t, func() bool {
		return b.count("mazda/cx90/error=authentication required; polling paused") >= 2
	}, 2*time.Second, 10*time.Millisecond)

	cancel()
	require.NoError(t, <-done)
}

type failingHealthCar struct {
	fakeCar

	failHealth bool
}

func (f *failingHealthCar) Health(ctx context.Context) (map[string]any, error) {
	f.record("health")
	if f.failHealth {
		return nil, errors.New("temporary health failure")
	}

	return f.fakeCar.Health(ctx)
}

func (f *failingHealthCar) HVAC(ctx context.Context) (map[string]any, error) {
	f.record("hvac")
	if f.failHealth {
		return nil, errors.New("temporary hvac failure")
	}

	return f.fakeCar.HVAC(ctx)
}

func TestReadHealthDoesNotAdvanceWhenAllFail(t *testing.T) {
	t.Parallel()
	car := &failingHealthCar{status: statusJSON, failHealth: true}
	d, _ := newTest(t, &car.fakeCar)
	d.car = car

	require.NoError(t, d.readHealth(t.Context()))
	assert.True(t, d.healthAt.IsZero())

	car.failHealth = false
	require.NoError(t, d.readHealth(t.Context()))
	assert.False(t, d.healthAt.IsZero())
}

func TestRefreshSetTrimsWhitespace(t *testing.T) {
	t.Parallel()
	car := &fakeCar{status: statusJSON}
	d, _ := newTest(t, car, GroupRefresh)
	d.onMessage("mazda/cx90/refresh/set", []byte("PRESS\n"), false)
	assert.True(t, d.refresh.Load())
}

func TestErrorKindNeverNil(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "result code 400S01", errorKind(&api.ResultCodeError{ResultCode: "400S01"}))
	assert.Equal(t, "timeout", errorKind(context.DeadlineExceeded))
	assert.Equal(t, "network", errorKind(&url.Error{Op: "Get", Err: errors.New("dial failed")}))
	assert.NotEqual(t, "<nil>", errorKind(errors.New("plain error")))
	assert.NotEqual(t, "<nil>", errorKind(api.NewAPIError("oops")))
}

func TestParseHomeAndConfigValidation(t *testing.T) {
	t.Parallel()
	h, err := ParseHome(" 49.28 , -123.12 ", 200)
	require.NoError(t, err)
	assert.InDelta(t, 49.28, h.Lat, 0.001)
	assert.InDelta(t, -123.12, h.Lon, 0.001)

	for _, bad := range []string{"49.28", "abc,123", "49.28,xyz"} {
		_, err := ParseHome(bad, 200)
		require.ErrorIs(t, err, ErrConfig)
	}

	c := Defaults()
	c.Prefix = "mazda/CX-90!"
	assert.Equal(t, "cx_90", c.ID())
	c.Prefix = "---"
	assert.Equal(t, "car", c.ID())

	// validateIntervals boundaries
	cases := []func(*Config){
		func(c *Config) { c.Poll = time.Minute },
		func(c *Config) { c.Health = time.Minute },
		func(c *Config) { c.Stale = 5 * time.Minute },
		func(c *Config) { c.CommandInterval = 10 * time.Second },
		func(c *Config) { c.EngineInterval = 30 * time.Second },
		func(c *Config) { c.RefreshInterval = 5 * time.Minute },
	}
	for _, mutate := range cases {
		cfg := testConfig()
		mutate(cfg)
		require.ErrorIs(t, cfg.Validate(), ErrConfig)
	}
}
