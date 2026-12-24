package ratelimiter

import (
	"fmt"
	"sync"
	"time"
)

type limitValue struct {
	val        int64
	lastUpdate time.Time
}

// MapLimitStore represents internal limiter data database where data are stored in golang maps
type MapLimitStore struct {
	data           map[string]limitValue
	mutex          sync.RWMutex
	expirationTime time.Duration
	done           chan struct{}
	closeOnce      sync.Once
}

// NewMapLimitStore creates new in-memory data store for internal limiter data. Each element of MapLimitStore is set as expired after expirationTime from its last counter increment. Expired elements are removed with a period specified by the flushInterval argument. Call Close to stop the background flush goroutine when the store is no longer needed
func NewMapLimitStore(expirationTime time.Duration, flushInterval time.Duration) (m *MapLimitStore) {
	m = &MapLimitStore{
		data:           make(map[string]limitValue),
		expirationTime: expirationTime,
		done:           make(chan struct{}),
	}
	go func() {
		ticker := time.NewTicker(flushInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				m.flushExpired()
			case <-m.done:
				return
			}
		}
	}()
	return m
}

// flushExpired removes all elements whose last update is older than expirationTime
func (m *MapLimitStore) flushExpired() {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	threshold := time.Now().UTC().Add(-m.expirationTime)
	for key, val := range m.data {
		if val.lastUpdate.Before(threshold) {
			delete(m.data, key)
		}
	}
}

// Close stops the background flush goroutine. It is safe to call multiple times. Closing only disables periodic cleanup; Inc/Get/Size continue to work normally
func (m *MapLimitStore) Close() {
	m.closeOnce.Do(func() {
		close(m.done)
	})
}

// Inc increments current window limit counter for key
func (m *MapLimitStore) Inc(key string, window time.Time) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	data := m.data[mapKey(key, window)]
	data.val++
	data.lastUpdate = time.Now().UTC()
	m.data[mapKey(key, window)] = data
	return nil
}

// Get gets value of previous window counter and current window counter for key
func (m *MapLimitStore) Get(key string, previousWindow, currentWindow time.Time) (prevValue int64, currValue int64, err error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	prevValue = m.data[mapKey(key, previousWindow)].val
	currValue = m.data[mapKey(key, currentWindow)].val
	return prevValue, currValue, nil
}

// Size returns current length of data map
func (m *MapLimitStore) Size() int {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	return len(m.data)
}

func mapKey(key string, window time.Time) string {
	return fmt.Sprintf("%s_%s", key, window.Format(time.RFC3339Nano))
}
