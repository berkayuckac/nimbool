// Package nimbool provides fast feature flag lookup from JSON payloads
package nimbool

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sync/atomic"
)

// ID is the integer handle for a flag
// Callers own ID assignment, usually with const + int:
//
//	const (
//		Checkout nimbool.ID = 1
//		Search nimbool.ID = 2
//	)
type ID int

// Flags is the feature flag cache
// Hot-path reads use one atomic pointer load and an array lookup
type Flags struct {
	activeValues atomic.Pointer[flagValues]
}

type flagValues struct {
	enabled     []uint8
	percentages []uint8
}

// New creates a Flags cache from a JSON object
func New(payload []byte) (*Flags, error) {
	f := &Flags{}
	if err := f.Replace(payload); err != nil {
		return nil, err
	}
	return f, nil
}

// Replace publishes a new flag payload.
func (f *Flags) Replace(payload []byte) error {
	values, err := parsePayload(payload)
	if err != nil {
		return err
	}
	f.activeValues.Store(values)
	return nil
}

// Enabled reports whether a given id is enabled in the active flag payload.
// Percentages between 1 and 99 are decided once per Replace, so this is the
// fastest lookup mode.
func (f *Flags) Enabled(id ID) bool {
	values := f.activeValues.Load()
	i := int(id)
	if values == nil || uint(i) >= uint(len(values.enabled)) {
		return false
	}
	return values.enabled[i] == 1
}

// EnabledFor reports whether a given id is enabled for key.
// Percentages between 1 and 99 use a stable hash of id and key, which is the
// right mode for sticky user, account, device, session, or request rollout.
func (f *Flags) EnabledFor(id ID, key string) bool {
	values := f.activeValues.Load()
	i := int(id)
	if values == nil || uint(i) >= uint(len(values.percentages)) {
		return false
	}

	percentage := values.percentages[i]
	if percentage == 100 {
		return true
	}
	if percentage == 0 {
		return false
	}
	return hashBucket(id, key) < uint64(percentage)
}

// EnabledRandom reports whether a given id is enabled in the active flag payload.
// Percentages between 1 and 99 are evaluated independently per lookup.
func (f *Flags) EnabledRandom(id ID) bool {
	values := f.activeValues.Load()
	i := int(id)
	if values == nil || uint(i) >= uint(len(values.percentages)) {
		return false
	}

	percentage := values.percentages[i]
	if percentage == 100 {
		return true
	}
	if percentage == 0 {
		return false
	}
	return uint8(rand.UintN(100)) < percentage
}

func parsePayload(payload []byte) (*flagValues, error) {
	var raw map[ID]uint8
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, fmt.Errorf("nimbool: payload must be a JSON object")
	}

	maxID := ID(-1)
	for id, percentage := range raw {
		if id < 0 {
			return nil, fmt.Errorf("nimbool: invalid flag ID %d", id)
		}
		if id > maxID {
			maxID = id
		}
		if percentage > 100 {
			return nil, fmt.Errorf("nimbool: invalid percentage %d for flag ID %d", percentage, id)
		}
	}

	if maxID == ID(maxInt()) {
		return nil, fmt.Errorf("nimbool: flag ID %d is too large", maxID)
	}

	size := int(maxID) + 1
	enabled := make([]uint8, size)
	percentages := make([]uint8, size)
	for id, value := range raw {
		i := int(id)
		percentages[i] = value
		switch value {
		case 0:
			enabled[i] = 0
		case 100:
			enabled[i] = 1
		default:
			if rand.UintN(100) < uint(value) {
				enabled[i] = 1
			}
		}
	}
	return &flagValues{enabled: enabled, percentages: percentages}, nil
}

// FNV, avoids the package dependency, and the extra allocations of the extra calls
func hashBucket(id ID, key string) uint64 {
	const (
		offset uint64 = 14695981039346656037
		prime  uint64 = 1099511628211
	)

	hash := offset
	x := uint64(id)
	for i := 0; i < 8; i++ {
		hash ^= uint64(byte(x))
		hash *= prime
		x >>= 8
	}
	hash ^= 0xff
	hash *= prime
	for i := 0; i < len(key); i++ {
		hash ^= uint64(key[i])
		hash *= prime
	}
	return hash % 100
}

func maxInt() int {
	return int(^uint(0) >> 1)
}
