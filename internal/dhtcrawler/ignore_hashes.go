package dhtcrawler

import (
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bits-and-blooms/bloom/v3"
)

const (
	defaultIgnoreHashesCapacity         uint    = 2_000_000
	defaultIgnoreHashesFPRate           float64 = 0.001
	defaultIgnoreHashesRotationInterval         = 6 * time.Hour
)

// ignoreHashes deduplicates recently seen infohashes using a rotating
// two-generation bloom filter. Unlike a single StableBloomFilter, rotating
// standard bloom filters avoid random eviction of freshly added hashes and
// maintain bounded memory and false-positive rates across multi-day runs.
type ignoreHashes struct {
	mutex            sync.Mutex
	current          *bloom.BloomFilter
	previous         *bloom.BloomFilter
	currentCount     uint
	maxEntries       uint
	fpRate           float64
	rotationInterval time.Duration
	rotatedAt        time.Time
	now              func() time.Time
}

func newDefaultIgnoreHashes() *ignoreHashes {
	return newIgnoreHashes(
		defaultIgnoreHashesCapacity,
		defaultIgnoreHashesFPRate,
		defaultIgnoreHashesRotationInterval,
	)
}

func newIgnoreHashes(maxEntries uint, fpRate float64, rotationInterval time.Duration) *ignoreHashes {
	if maxEntries == 0 {
		maxEntries = defaultIgnoreHashesCapacity
	}

	if fpRate <= 0 || fpRate >= 1 {
		fpRate = defaultIgnoreHashesFPRate
	}

	nowFn := time.Now

	return &ignoreHashes{
		current:          bloom.NewWithEstimates(maxEntries, fpRate),
		maxEntries:       maxEntries,
		fpRate:           fpRate,
		rotationInterval: rotationInterval,
		rotatedAt:        nowFn(),
		now:              nowFn,
	}
}

func (i *ignoreHashes) testAndAdd(id protocol.ID) bool {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	if i.current == nil {
		i.maxEntries = defaultIgnoreHashesCapacity
		i.fpRate = defaultIgnoreHashesFPRate
		i.current = bloom.NewWithEstimates(i.maxEntries, i.fpRate)
		i.now = time.Now
		i.rotatedAt = i.now()
	}

	i.maybeRotateLocked()

	key := id[:]
	inCurrent := i.current.Test(key)
	inPrevious := i.previous != nil && i.previous.Test(key)

	if !inCurrent {
		i.current.Add(key)

		i.currentCount++
	}

	return inCurrent || inPrevious
}

func (i *ignoreHashes) maybeRotateLocked() {
	shouldRotate := i.currentCount >= i.maxEntries
	if !shouldRotate && i.rotationInterval > 0 && i.now().Sub(i.rotatedAt) >= i.rotationInterval {
		shouldRotate = true
	}

	if !shouldRotate {
		return
	}

	i.previous = i.current
	i.current = bloom.NewWithEstimates(i.maxEntries, i.fpRate)
	i.currentCount = 0
	i.rotatedAt = i.now()
}
