package embedded

import (
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// words searches passages through the knowledge_words FTS5 table, each asked word matched by its start.
func words() sqlstore.Words {
	return sqlstore.Words{
		Query: `SELECT p.body FROM knowledge_words JOIN knowledge_passages p ON p.id = knowledge_words.rowid
			JOIN knowledge_documents d ON d.id = p.document_id
			WHERE knowledge_words MATCH ? AND p.tenant = ? AND p.kset = ?
			AND (? = '' OR (d.kind = ? AND d.digest = ?))
			ORDER BY knowledge_words.rank, p.id LIMIT ?`,
		Match: func(tokens []string) string {
			quoted := make([]string, 0, len(tokens))
			for _, token := range tokens {
				quoted = append(quoted, `"`+token+`"*`)
			}
			return strings.Join(quoted, " OR ")
		},
	}
}
