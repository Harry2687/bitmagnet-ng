package banning

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/stretchr/testify/require"
)

func TestClaimedSizeBaitChecker(t *testing.T) {
	t.Parallel()

	checker := claimedSizeBaitChecker{}

	t.Run("rejects claimed size bait torrents", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name:   "Some.Movie.2025.1080p.4.5GB.mkv",
			Length: 500_000,
		}), errClaimedSizeBait)

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name:   "Game.Release.[12 GB].zip",
			Length: 2_000_000,
		}), errClaimedSizeBait)

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name: "Fake.Movie.700MB.avi",
			Files: []metainfo.FileInfo{
				{Path: []string{".pad", "200000000"}, Length: 200_000_000},
				{Path: []string{"Fake.Movie.700MB.exe"}, Length: 1_000_000},
			},
		}), errClaimedSizeBait)
	})

	t.Run("allows legitimate torrents and hardware specs", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, checker.Check(metainfo.Info{
			Name:   "Some.Movie.2025.1080p.4.5GB.mkv",
			Length: 4_500_000_000,
		}))

		require.NoError(t, checker.Check(metainfo.Info{
			Name:   "Compressed.Archive.1GB.Repack.zip",
			Length: 200_000_000,
		}))

		require.NoError(t, checker.Check(metainfo.Info{
			Name:   "Laptop.Driver.16GB.RAM.256GB.SSD.Utility.zip",
			Length: 2_000_000,
		}))

		require.NoError(t, checker.Check(metainfo.Info{
			Name:   "Windows.App.64GB.Memory.Patch.zip",
			Length: 1_500_000,
		}))
	})
}
