package db

import (
	"strings"
	"unicode"
)

const graphCommonWordShare = 0.03
const graphSearchMinimumRowCount = 10000
const graphSearchDominantAgentShare = 0.8

// graphKeptWords is empty when the current query should be used as it is.
func (self *transaction) graphKeptWords(tableName, agentId, query string) (string, error) {
	if len(strings.Fields(query)) <= 3 {
		return "", nil
	}
	// The simple dictionary cannot divide scripts written without spaces into useful words.
	if strings.IndexFunc(query, func(letter rune) bool {
		return unicode.In(letter, unicode.Han, unicode.Hiragana, unicode.Katakana,
			unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	}) >= 0 {
		return "", nil
	}
	var isEligible bool
	if err := self.tx.Raw(`SELECT coalesce((SELECT reltuples >= ? FROM pg_class
		WHERE oid = to_regclass(?)), false) AND EXISTS (
		SELECT 1 FROM pg_stats AS stats
		CROSS JOIN LATERAL unnest(stats.most_common_vals::text::text[],
			stats.most_common_freqs::text::real[]) AS agents(agent_id, share)
		WHERE stats.schemaname = current_schema() AND stats.tablename = ?
			AND stats.attname = 'agent_id' AND agents.agent_id = ? AND agents.share >= ?)`,
		graphSearchMinimumRowCount, tableName, tableName, agentId, graphSearchDominantAgentShare).Scan(&isEligible).Error; err != nil {
		return "", err
	}
	if !isEligible {
		return "", nil
	}
	lexemes, err := self.searchWordLexemes(tableName, query)
	if err != nil {
		return "", err
	}
	terms := make([]string, 0, len(lexemes))
	hasFiller := false
	for _, lexeme := range lexemes {
		if lexeme.IsCommon && lexeme.Frequency > graphCommonWordShare {
			hasFiller = true
			continue
		}
		terms = append(terms, lexeme.Lexeme)
	}
	if !hasFiller || len(terms) == 0 {
		return "", nil
	}
	return strings.Join(terms, " | "), nil
}

func (self *transaction) graphKeptWordsMatch(tableName, agentId, kept string) (bool, error) {
	var statement string
	switch tableName {
	case "agent_node":
		statement = `SELECT EXISTS(SELECT 1 FROM "agent_node" WHERE "agent_id" = ?
			AND "search" @@ ?::tsquery)`
	case "agent_fact":
		statement = `SELECT EXISTS(SELECT 1 FROM "agent_fact" WHERE "agent_id" = ?
			AND NOT "dormant" AND "superseded_by" IS NULL AND "search" @@ ?::tsquery)`
	default:
		panic("db: graph search needs a graph table")
	}
	var hasMatches bool
	if err := self.ginProbe(self.tx.Raw(statement, agentId, kept), &hasMatches); err != nil {
		return false, err
	}
	return hasMatches, nil
}
