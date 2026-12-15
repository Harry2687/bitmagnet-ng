package bloom

import (
	"encoding/binary"
	"math"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bits-and-blooms/bloom/v3"
)

type Filter = bloom.BloomFilter

const (
	size     = 32
	byteSize = size * 8
	M        = byteSize * 8
	K        = 2
)

var NewWithEstimates = bloom.NewWithEstimates

func FromScrape(f dht.ScrapeBloomFilter) Filter {
	return *bloom.FromWithM(convertBytes(f), M, K)
}

// SafeApproximatedSize estimates cardinality without producing +Inf or uint32/int32 overflow
// when the bloom filter is fully saturated.
func SafeApproximatedSize(f *Filter) uint {
	if f == nil || f.Cap() == 0 || f.K() == 0 {
		return 0
	}

	m := float64(f.Cap())
	k := float64(f.K())

	setBits := float64(f.BitSet().Count())
	if setBits >= m {
		setBits = m - 1
	}

	est := math.Floor(-m/k*math.Log(1-setBits/m) + 0.5)
	if math.IsNaN(est) || est <= 0 {
		return 0
	}

	if est >= math.MaxInt32 {
		return math.MaxInt32
	}

	return uint(est)
}

func convertBytes(b [byteSize]byte) []uint64 {
	ret := make([]uint64, size)

	for i := range size {
		startPos := i * 8
		ret[i] = binary.BigEndian.Uint64(b[startPos : startPos+8])
	}

	return ret
}
