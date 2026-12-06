package metainfo

import (
	"strconv"
	"strings"

	mi "github.com/anacrolix/torrent/metainfo"
)

type (
	Info              = mi.Info
	FileInfo          = mi.FileInfo
	ExtendedFileAttrs = mi.ExtendedFileAttrs
)

// IsPaddingFile reports whether file is a BEP 47 or BitComet padding entry.
func IsPaddingFile(file FileInfo) bool {
	if strings.Contains(file.Attr, "p") {
		return true
	}

	pathSegments := file.BestPath()
	if len(pathSegments) > 0 {
		lastSegment := pathSegments[len(pathSegments)-1]
		if strings.HasPrefix(lastSegment, "_____padding_file_") {
			return true
		}
	}

	if len(pathSegments) > 1 {
		for i := range len(pathSegments) - 1 {
			if pathSegments[i] != ".pad" {
				continue
			}

			if size, err := strconv.ParseInt(pathSegments[i+1], 10, 64); err == nil && size == file.Length {
				return true
			}
		}
	}

	return false
}
