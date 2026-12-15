package banning

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
)

var errClaimedSizeBait = errors.New("claimed size bait")

const maxSanityClaimedBytes = 100 * 1_000_000_000_000 // 100 TB

var (
	claimedSizeRegex = regexp.MustCompile(
		`(?i)(?:^|[\s._\-\[\(\/])(\d+(?:[.,]\d+)?)\s*(gb|gib|tb|tib|mb|mib)(?:$|[\s._\-\]\)\/])`,
	)
	hardwareSpecContextRegex = regexp.MustCompile(
		`(?i)\b(?:ram|ddr\d?|vram|ssd|hdd|nvme|usb|rom|memory|storage|flash|sd|gpu|swap|cache|card)\b`,
	)
)

type claimedSizeBaitChecker struct{}

func (claimedSizeBaitChecker) Check(info metainfo.Info) error {
	actualSize := nonPaddingTotalSize(info)
	if actualSize <= 0 {
		return nil
	}

	name := info.BestName()
	matches := claimedSizeRegex.FindAllStringSubmatchIndex(name, -1)

	for _, idx := range matches {
		if len(idx) < 6 {
			continue
		}

		// Ignore hardware specs such as "16GB RAM" or "256GB SSD".
		prefixStart := max(0, idx[0]-16)
		suffixEnd := min(len(name), idx[1]+16)

		if hardwareSpecContextRegex.MatchString(name[prefixStart:idx[2]]) ||
			hardwareSpecContextRegex.MatchString(name[idx[5]:suffixEnd]) {
			continue
		}

		numStr := strings.ReplaceAll(name[idx[2]:idx[3]], ",", ".")
		unit := strings.ToLower(name[idx[4]:idx[5]])

		val, err := strconv.ParseFloat(numStr, 64)
		if err != nil || val <= 0 {
			continue
		}

		claimedFloat := val * float64(sizeUnitMultiplier(unit))
		if claimedFloat <= 0 || claimedFloat > float64(maxSanityClaimedBytes) {
			continue
		}

		claimed := uint64(claimedFloat)
		actual := uint64(actualSize)

		if (claimed >= 1_000_000_000 && actual < 10_000_000 && claimed/actual >= 50) ||
			(claimed >= 500_000_000 && actual < 5_000_000 && claimed/actual >= 100) {
			return errClaimedSizeBait
		}
	}

	return nil
}

func nonPaddingTotalSize(info metainfo.Info) int64 {
	if len(info.Files) == 0 {
		return info.Length
	}

	var total int64

	for _, f := range info.Files {
		if metainfo.IsPaddingFile(f) {
			continue
		}

		if f.Length > 0 {
			total += f.Length
		}
	}

	return total
}

func sizeUnitMultiplier(unit string) uint64 {
	switch unit {
	case "mb":
		return 1_000_000
	case "mib":
		return 1 << 20
	case "gb":
		return 1_000_000_000
	case "gib":
		return 1 << 30
	case "tb":
		return 1_000_000_000_000
	case "tib":
		return 1 << 40
	default:
		return 0
	}
}
