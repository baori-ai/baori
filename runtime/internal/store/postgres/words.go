package postgres

import (
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// words searches passages through the generated words_tsv column and its GIN index, each asked word matched by its
// start and the passages ranked by ts_rank.
func words() sqlstore.Words {
	return sqlstore.Words{
		Query: `WITH asked AS (SELECT to_tsquery('simple', ?) AS q)
			SELECT p.body FROM asked, knowledge_passages p JOIN knowledge_documents d ON d.id = p.document_id
			WHERE p.words_tsv @@ asked.q AND p.tenant = ? AND p.kset = ?
			AND (CAST(? AS TEXT) = '' OR (d.kind = ? AND d.digest = ?))
			ORDER BY ts_rank(p.words_tsv, asked.q) DESC, p.id LIMIT ?`,
		Match: func(tokens []string) string {
			prefixed := make([]string, 0, len(tokens))
			for _, token := range tokens {
				prefixed = append(prefixed, token+":*")
			}
			return strings.Join(prefixed, " | ")
		},
	}
}
