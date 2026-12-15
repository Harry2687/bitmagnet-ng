package banning

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/stretchr/testify/require"
)

func TestDeceptiveChecker(t *testing.T) {
	t.Parallel()

	checker := deceptiveChecker{}

	t.Run("rejects double extension lures", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name:   "Movie.2024.1080p.mkv.exe",
			Length: 500_000,
		}), errDeceptiveExecutable)

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name: "Some.Book.Release",
			Files: []metainfo.FileInfo{
				{Path: []string{"Book.pdf.lnk"}, Length: 4096},
				{Path: []string{"readme.txt"}, Length: 512},
			},
		}), errDeceptiveExecutable)

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name: "Video.2025.mp4.scr",
			Files: []metainfo.FileInfo{
				{Path: []string{"Video.mp4.scr"}, Length: 2048},
			},
		}), errDeceptiveExecutable)
	})

	t.Run("rejects video-disguised executable-dominant releases", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name:   "Dune.Part.Two.2024.1080p.WEB-DL.x264.exe",
			Length: 2_000_000,
		}), errDeceptiveExecutable)

		require.ErrorIs(t, checker.Check(metainfo.Info{
			Name: "Severance.S02E01.1080p.WEB-DL",
			Files: []metainfo.FileInfo{
				{Path: []string{".pad", "10000000"}, Length: 10_000_000},
				{Path: []string{"CodecInstaller.msi"}, Length: 5_000_000},
				{Path: []string{"ReadMe.txt"}, Length: 1_000},
			},
		}), errDeceptiveExecutable)
	})

	t.Run("allows legitimate software and games", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, checker.Check(metainfo.Info{
			Name: "Cyberpunk.2077.FitGirl.Repack",
			Files: []metainfo.FileInfo{
				{Path: []string{"setup.exe"}, Length: 5_000_000},
				{Path: []string{"fg-01.bin"}, Length: 20_000_000_000},
			},
		}))

		require.NoError(t, checker.Check(metainfo.Info{
			Name: "Some.Game.2024.CODEX",
			Files: []metainfo.FileInfo{
				{Path: []string{"Setup.exe"}, Length: 2_000_000},
			},
		}))

		require.NoError(t, checker.Check(metainfo.Info{
			Name:   "Windows.11.2024.Setup.exe",
			Length: 5_000_000,
		}))
	})

	t.Run("allows legitimate video releases", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, checker.Check(metainfo.Info{
			Name: "Dune.Part.Two.2024.1080p.WEB-DL.x264",
			Files: []metainfo.FileInfo{
				{Path: []string{"Dune.Part.Two.2024.1080p.mkv"}, Length: 4_000_000_000},
				{Path: []string{"info.txt"}, Length: 512},
			},
		}))

		require.NoError(t, checker.Check(metainfo.Info{
			Name:   "Valid.Movie.2024.1080p.mkv",
			Length: 2_000_000_000,
		}))
	})
}
