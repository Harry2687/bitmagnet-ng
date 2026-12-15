package search

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

func TorrentFileTypeCriteria(fileTypes ...model.FileType) query.Criteria {
	var extensions []string
	for _, fileType := range fileTypes {
		extensions = append(extensions, fileType.Extensions()...)
	}

	return TorrentFileExtensionCriteria(extensions...)
}
