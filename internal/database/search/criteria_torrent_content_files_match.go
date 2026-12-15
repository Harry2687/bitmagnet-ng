package search

import (
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLikePattern(term string) string {
	return "%" + likeEscaper.Replace(term) + "%"
}

// TorrentContentFilesMatchCriteria restricts torrent_contents rows to torrents
// that have at least one file in torrent_files whose path matches any of the
// provided search terms, or single-file torrents whose name matches. Intended
// to pair with weight-D FTS filtering so non-file weight-D tokens (such as
// genres or metadata IDs) do not produce false positives when searching
// strictly by file name.
func TorrentContentFilesMatchCriteria(terms []string) query.Criteria {
	if len(terms) == 0 {
		return query.RawCriteria{}
	}

	fileClauses := make([]string, 0, len(terms))
	nameClauses := make([]string, 0, len(terms))
	fileArgs := make([]any, 0, len(terms))
	nameArgs := make([]any, 0, len(terms))

	for _, term := range terms {
		pattern := escapeLikePattern(term)

		fileClauses = append(fileClauses, `torrent_files.path ILIKE ? ESCAPE '\'`)
		nameClauses = append(nameClauses, `torrents.name ILIKE ? ESCAPE '\'`)
		fileArgs = append(fileArgs, pattern)
		nameArgs = append(nameArgs, pattern)
	}

	args := make([]any, 0, len(fileArgs)+len(nameArgs))
	args = append(args, fileArgs...)
	args = append(args, nameArgs...)

	sql := "(EXISTS (" +
		"SELECT 1 FROM torrent_files " +
		"WHERE torrent_files.info_hash = torrent_contents.info_hash " +
		"AND (" + strings.Join(fileClauses, " OR ") + ")" +
		") OR (torrents.files_status = 'single' AND (" + strings.Join(nameClauses, " OR ") + ")))"

	return query.RawCriteria{
		Query: sql,
		Args:  args,
		Joins: maps.NewInsertMap(
			maps.MapEntry[string, struct{}]{Key: model.TableNameTorrent},
		),
	}
}
