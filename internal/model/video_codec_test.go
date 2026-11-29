package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVideoCodecAV1(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"AV1", "av1", "Av1"} {
		codec, err := ParseVideoCodec(input)
		require.NoError(t, err)
		assert.Equal(t, VideoCodecAV1, codec)
	}
}

func TestInferVideoCodecAndReleaseGroupAV1(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         string
		expectedCodec NullVideoCodec
		expectedGroup NullString
	}{
		{
			name:          "uppercase AV1 with release group",
			input:         "Example.Movie.2025.2160p.WEB-DL.AV1-GROUP",
			expectedCodec: NewNullVideoCodec(VideoCodecAV1),
			expectedGroup: NewNullString("GROUP"),
		},
		{
			name:          "lowercase av1 at end",
			input:         "Example.Movie.2025.1080p.av1",
			expectedCodec: NewNullVideoCodec(VideoCodecAV1),
			expectedGroup: NullString{},
		},
		{
			name:          "does not match partial token",
			input:         "Example.av100.2025",
			expectedCodec: NullVideoCodec{},
			expectedGroup: NullString{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			codec, group := InferVideoCodecAndReleaseGroup(tt.input)
			assert.Equal(t, tt.expectedCodec, codec)
			assert.Equal(t, tt.expectedGroup, group)
		})
	}
}
