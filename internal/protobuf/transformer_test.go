package protobuf

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTorrentPopulatesInMemoryExtensions(t *testing.T) {
	t.Parallel()

	t.Run("single file without pre-populated extension", func(t *testing.T) {
		t.Parallel()

		pb := NewTorrent(model.Torrent{
			Name:        "Example.Movie.2024.1080p.MKV",
			Size:        1_500_000_000,
			FilesStatus: model.FilesStatusSingle,
		})

		assert.Equal(t, "Example.Movie.2024.1080p", pb.GetBaseName())
		require.Len(t, pb.GetFiles(), 1)
		assert.Equal(t, "mkv", pb.GetFiles()[0].GetExtension())
		assert.Equal(t, "Example.Movie.2024.1080p", pb.GetFiles()[0].GetBaseName())
		assert.Equal(t, Torrent_File_video, pb.GetFiles()[0].GetFileType())
	})

	t.Run("multi file without pre-populated extensions", func(t *testing.T) {
		t.Parallel()

		pb := NewTorrent(model.Torrent{
			Name:        "Example.Show.S01",
			Size:        2_000_000_000,
			FilesStatus: model.FilesStatusMulti,
			Files: []model.TorrentFile{
				{Index: 0, Path: "Season 1/Episode.01.mp4", Size: 1_999_000_000},
				{Index: 1, Path: "Season 1/Episode.01.srt", Size: 1_000_000},
			},
		})

		require.Len(t, pb.GetFiles(), 2)
		assert.Equal(t, "mp4", pb.GetFiles()[0].GetExtension())
		assert.Equal(t, "Episode.01", pb.GetFiles()[0].GetBaseName())
		assert.Equal(t, Torrent_File_video, pb.GetFiles()[0].GetFileType())
		assert.Equal(t, "srt", pb.GetFiles()[1].GetExtension())
		assert.Equal(t, Torrent_File_subtitles, pb.GetFiles()[1].GetFileType())
	})
}
