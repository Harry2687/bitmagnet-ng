package search

import (
	"strings"

	"github.com/bitmagnet-io/bitmagnet/internal/database/query"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLikePattern(term string) string {
	return "%" + likeEscaper.Replace(term) + "%"
}

// TorrentContentFilesMatchCriteria restricts torrent_contents rows to torrents
// that have at least one file in torrent_files whose path matches any of the
// provided search terms. Intended to pair with weight-D FTS filtering so
// non-file weight-D tokens (such as genres or metadata IDs) do not produce
// false positives when searching strictly by file name.
func TorrentContentFilesMatchCriteria(terms []string) query.Criteria {
	if len(terms) == 0 {
		return query.RawCriteria{}
	}

	clauses := make([]string, 0, len(terms))
	args := make([]any, 0, len(terms))

	for _, term := range terms {
		clauses = append(clauses, `torrent_files.path ILIKE ? ESCAPE '\'`)
		args = append(args, escapeLikePattern(term))
	}

	sql := "EXISTS (" +
		"SELECT 1 FROM torrent_files " +
		"WHERE torrent_files.info_hash = torrent_contents.info_hash " +
		"AND (" + strings.Join(clauses, " OR ") + ")" +
		")"

	return query.RawCriteria{
		Query: sql,
		Args:  args,
	}
}
