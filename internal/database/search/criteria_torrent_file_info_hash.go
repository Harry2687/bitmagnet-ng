package search

import (
	"github.com/Harry2687/bitmagnet-ng/internal/database/query"
	"github.com/Harry2687/bitmagnet-ng/internal/model"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol"
)

func TorrentFileInfoHashCriteria(infoHashes ...protocol.ID) query.Criteria {
	return infoHashCriteria(model.TableNameTorrentFile, infoHashes...)
}
