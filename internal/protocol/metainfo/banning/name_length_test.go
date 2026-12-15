package banning

import (
	"strings"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/stretchr/testify/require"
)

func TestNameLengthChecker(t *testing.T) {
	t.Parallel()

	checker := nameLengthChecker{min: 8, max: maxIndexedStringBytes}

	require.ErrorContains(t, checker.Check(metainfo.Info{Name: "short"}), "too short")
	require.NoError(t, checker.Check(metainfo.Info{Name: "Valid.Torrent.Name.2026"}))

	tooLongName := strings.Repeat("x", maxIndexedStringBytes+1)
	require.ErrorContains(t, checker.Check(metainfo.Info{Name: tooLongName}), "too long")

	tooLongPath := metainfo.Info{
		Name: "Valid.Torrent.Name.2026",
		Files: []metainfo.FileInfo{
			{Path: []string{strings.Repeat("d", maxIndexedStringBytes+1)}},
		},
	}
	require.ErrorContains(t, checker.Check(tooLongPath), "file path too long")
}
