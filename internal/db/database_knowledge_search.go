package db

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
	"gorm.io/gorm"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

const knowledgeSearchCandidateLimit = 2000
const knowledgeSearchCandidatesWanted = 200
const searchCommonWordShare = 0.03

type knowledgeSearchWord struct {
	Word      string
	Term      string
	Frequency float64
	IsCommon  bool
	Position  int
}

type searchLexeme struct {
	Word      string  `gorm:"column:word"`
	Term      string  `gorm:"column:term"`
	Lexeme    string  `gorm:"column:lexeme"`
	Frequency float64 `gorm:"column:frequency"`
	IsCommon  bool    `gorm:"column:is_common"`
	Position  int     `gorm:"column:position"`
}

// searchWordLexemes reads the frequencies of the words PostgreSQL actually indexed.
func (self *transaction) searchWordLexemes(tableName, query string) ([]searchLexeme, error) {
	var lexemes []searchLexeme
	err := self.tx.Raw(`
		WITH frequency AS (
			SELECT lower(element.word) AS word, element.share
			FROM pg_stats AS stats
			CROSS JOIN LATERAL unnest(stats.most_common_elems::text::text[],
				stats.most_common_elem_freqs::text::real[]) AS element(word, share)
			WHERE stats.schemaname = current_schema() AND stats.tablename = ? AND stats.attname = 'search'
		), floor AS (SELECT coalesce(min(share), 0.008) AS share FROM frequency),
		input AS (SELECT word, position FROM unnest(?::text[]) WITH ORDINALITY AS input(word, position))
		SELECT input.word, plainto_tsquery('simple', input.word)::text AS term,
			quote_literal(lexeme.word) AS lexeme,
			coalesce(frequency.share, floor.share) AS frequency,
			frequency.word IS NOT NULL AS is_common, input.position
		FROM input CROSS JOIN LATERAL unnest(tsvector_to_array(to_tsvector('simple', input.word)))
			AS lexeme(word)
		CROSS JOIN floor LEFT JOIN frequency ON frequency.word = lower(lexeme.word)
		ORDER BY input.position, lexeme.word`, tableName, pq.Array(strings.Fields(query))).Scan(&lexemes).Error
	return lexemes, err
}

type knowledgeSearchScope struct {
	agentId        string
	sourceIds      []string
	documentPrefix string
}

// The same filters apply to every candidate tier and to its index probe.
const knowledgeSearchFilter = `"agent_id" = ? AND "search" @@ ?::tsquery
	AND (? OR "source_id" = ANY(?))
	AND (? = '' OR "document_id" IN (
		SELECT "id" FROM "agent_document" WHERE "agent_id" = ?
		AND (? OR "source_id" = ANY(?)) AND "external_id" LIKE ?))`

func (self knowledgeSearchScope) arguments(candidate string) []any {
	return []any{
		self.agentId, candidate, len(self.sourceIds) == 0, pq.Array(self.sourceIds),
		self.documentPrefix, self.agentId, len(self.sourceIds) == 0,
		pq.Array(self.sourceIds), LikePrefix(self.documentPrefix),
	}
}

type knowledgeSearchBudget struct {
	transaction *transaction
	deadline    time.Time
	previousMs  int64
}

func (self *transaction) knowledgeSearchBudget(deadline time.Time) (*knowledgeSearchBudget, error) {
	var previousMs int64
	if err := self.tx.Raw(`SELECT setting::bigint FROM pg_settings WHERE name = 'statement_timeout'`).Scan(&previousMs).Error; err != nil {
		return nil, err
	}
	if deadline.IsZero() {
		deadline = time.Now().Add(time.Duration(knowledgeSearchTimeoutMs) * time.Millisecond)
	}
	if previousMs > 0 {
		otherDeadline := time.Now().Add(time.Duration(previousMs) * time.Millisecond)
		if otherDeadline.Before(deadline) {
			deadline = otherDeadline
		}
	}
	return &knowledgeSearchBudget{transaction: self, deadline: deadline, previousMs: previousMs}, nil
}

func (self *knowledgeSearchBudget) before() error {
	remaining := time.Until(self.deadline).Milliseconds()
	if remaining <= 0 {
		return errorprefix.New("db: knowledge search took too long; use fewer words or narrow it to one source")
	}
	return self.transaction.setStatementTimeout(remaining)
}

func (self *knowledgeSearchBudget) finish(err error) error {
	restoreError := self.transaction.setStatementTimeout(self.previousMs)
	if err != nil {
		if self.transaction.ctx.Err() != nil {
			return self.transaction.ctx.Err()
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "57014" && strings.Contains(postgresError.Message, "statement timeout") {
			return errorprefix.New("db: knowledge search took too long; use fewer words or narrow it to one source")
		}
		return err
	}
	return restoreError
}

func (self *knowledgeSearchBudget) ginProbe(query *gorm.DB, result any) error {
	if err := self.before(); err != nil {
		return err
	}
	return self.transaction.ginProbe(query, result)
}

func (self *transaction) ginProbe(query *gorm.DB, result any) error {
	var oldSequential, oldIndex, oldParallel string
	if err := self.tx.Raw(`SELECT current_setting('enable_seqscan')`).Scan(&oldSequential).Error; err != nil {
		return err
	}
	if err := self.tx.Raw(`SELECT current_setting('enable_indexscan')`).Scan(&oldIndex).Error; err != nil {
		return err
	}
	if err := self.tx.Raw(`SELECT current_setting('max_parallel_workers_per_gather')`).Scan(&oldParallel).Error; err != nil {
		return err
	}
	if err := self.tx.Exec(`SAVEPOINT teanode_search_probe`).Error; err != nil {
		return err
	}
	rollback := func(err error) error {
		_ = self.tx.Exec(`ROLLBACK TO SAVEPOINT teanode_search_probe`).Error
		_ = self.tx.Exec(`RELEASE SAVEPOINT teanode_search_probe`).Error
		return err
	}
	for _, setting := range []struct{ name, value string }{
		{"enable_seqscan", "off"}, {"enable_indexscan", "off"}, {"max_parallel_workers_per_gather", "0"},
	} {
		var changed string
		if err := self.tx.Raw(`SELECT set_config(?, ?, true)`, setting.name, setting.value).Scan(&changed).Error; err != nil {
			return rollback(err)
		}
	}
	err := query.Scan(result).Error
	if err != nil {
		return rollback(err)
	}
	for _, setting := range []struct{ name, value string }{
		{"enable_seqscan", oldSequential}, {"enable_indexscan", oldIndex}, {"max_parallel_workers_per_gather", oldParallel},
	} {
		var changed string
		if err := self.tx.Raw(`SELECT set_config(?, ?, true)`, setting.name, setting.value).Scan(&changed).Error; err != nil {
			return rollback(err)
		}
	}
	return self.tx.Exec(`RELEASE SAVEPOINT teanode_search_probe`).Error
}

// SearchAgentChunks ranks the exact all-words matches first, then a bounded
// union of matches for fewer words. The identifier breaks ranking ties so
// a deeper page starts with the same passages as a shallower page.
func (self *transaction) SearchAgentChunks(agentId string, sourceIds []string, documentPrefix string, query string, limit int, deadline time.Time) (chunks []*models.AgentChunk, isPartial bool, err error) {
	if strings.TrimSpace(query) == "" {
		return nil, false, nil
	}
	if limit <= 0 {
		limit = 20
	}
	query = SearchText(query)
	budget, err := self.knowledgeSearchBudget(deadline)
	if err != nil {
		return nil, false, err
	}
	defer func() { err = budget.finish(err) }()
	scope := knowledgeSearchScope{agentId: agentId, sourceIds: sourceIds, documentPrefix: documentPrefix}
	words, err := self.knowledgeSearchWords(budget, agentId, query)
	if err != nil {
		return nil, false, err
	}
	if len(words) == 0 {
		return nil, false, nil
	}
	allWordIds, err := self.knowledgeSearchCandidateIds(budget, scope, knowledgeSearchAllWords(words), nil, knowledgeSearchCandidateLimit+1)
	if err != nil {
		return nil, false, err
	}
	if len(allWordIds) > knowledgeSearchCandidateLimit {
		chunks, err = self.knowledgeSearchRankIds(budget, agentId, query, allWordIds[:knowledgeSearchCandidateLimit], limit)
		return chunks, true, err
	}
	selected := append([]knowledgeSearchWord(nil), words...)
	sort.SliceStable(selected, func(left, right int) bool {
		return selected[left].Frequency < selected[right].Frequency
	})
	selected = selected[:knowledgeSearchPickedCount(len(selected))]
	seen, isPartial, err := knowledgeSearchCollectCandidates(selected, allWordIds, func(candidate string) ([]string, error) {
		return self.knowledgeSearchCandidateIds(budget, scope, candidate, nil, knowledgeSearchCandidateLimit+1)
	})
	if err != nil {
		return nil, false, err
	}
	var broadIds []string
	if len(seen) < knowledgeSearchCandidatesWanted && len(selected) < len(words) {
		broadIds, err = self.knowledgeSearchCandidateIds(budget, scope, knowledgeSearchAnyWords(words), knowledgeSearchIds(seen), knowledgeSearchCandidateLimit+1)
		if err != nil {
			return nil, false, err
		}
		if len(broadIds) > knowledgeSearchCandidateLimit {
			broadIds = broadIds[:knowledgeSearchCandidateLimit]
			isPartial = true
		}
	}
	if len(allWordIds) > 0 {
		chunks, err = self.knowledgeSearchRankIds(budget, agentId, query, allWordIds, limit)
		if err != nil {
			return nil, false, err
		}
	}
	if len(chunks) >= limit {
		return chunks, isPartial, nil
	}
	for _, id := range allWordIds {
		delete(seen, id)
	}
	moreIds := knowledgeSearchIds(seen)
	more, err := self.knowledgeSearchRankIds(budget, agentId, query, moreIds, limit-len(chunks))
	if err != nil {
		return nil, false, err
	}
	chunks = append(chunks, more...)
	if len(chunks) >= limit {
		return chunks, isPartial, nil
	}
	broad, err := self.knowledgeSearchRankIds(budget, agentId, query, broadIds, limit-len(chunks))
	return append(chunks, broad...), isPartial, err
}

func knowledgeSearchCollectCandidates(selected []knowledgeSearchWord, allWordIds []string, fetch func(string) ([]string, error)) (map[string]bool, bool, error) {
	seen := make(map[string]bool, knowledgeSearchCandidatesWanted)
	for _, id := range allWordIds {
		seen[id] = true
	}
	for minimum := min(3, len(selected)); minimum >= 1 && len(seen) < knowledgeSearchCandidatesWanted; minimum-- {
		for chosen := len(selected); chosen >= minimum; chosen = max(minimum, chosen-2) {
			ids, err := fetch(knowledgeSearchAtLeast(selected[:chosen], minimum))
			if err != nil {
				return nil, false, err
			}
			if len(ids) <= knowledgeSearchCandidateLimit {
				for _, id := range ids {
					seen[id] = true
				}
				break
			}
			if chosen == minimum {
				for _, id := range ids[:knowledgeSearchCandidateLimit] {
					seen[id] = true
				}
				return seen, true, nil
			}
		}
	}
	return seen, false, nil
}

func knowledgeSearchPickedCount(wordCount int) int {
	switch {
	case wordCount >= 15:
		return 10
	case wordCount >= 7:
		return 6
	case wordCount == 6:
		return 5
	default:
		return wordCount
	}
}

func (self *transaction) knowledgeSearchWords(budget *knowledgeSearchBudget, agentId, query string) ([]knowledgeSearchWord, error) {
	if err := budget.before(); err != nil {
		return nil, err
	}
	lexemes, err := self.searchWordLexemes("agent_chunk", query)
	if err != nil {
		return nil, err
	}
	words := knowledgeWordsFromLexemes(lexemes)
	seen := map[string]bool{}
	existing := make([]knowledgeSearchWord, 0, len(words))
	for _, word := range words {
		if word.Term == "" || seen[word.Term] {
			continue
		}
		seen[word.Term] = true
		if !word.IsCommon {
			var exists bool
			probe := self.tx.Raw(`SELECT EXISTS(SELECT 1 FROM "agent_chunk"
				WHERE "agent_id" = ? AND "search" @@ plainto_tsquery('simple', ?) LIMIT 1)`, agentId, word.Word)
			if err := budget.ginProbe(probe, &exists); err != nil {
				return nil, err
			}
			if !exists {
				continue
			}
		}
		existing = append(existing, word)
	}
	return existing, nil
}

func knowledgeWordsFromLexemes(lexemes []searchLexeme) []knowledgeSearchWord {
	words := make([]knowledgeSearchWord, 0, len(lexemes))
	for _, lexeme := range lexemes {
		if len(words) == 0 || words[len(words)-1].Position != lexeme.Position {
			words = append(words, knowledgeSearchWord{
				Word: lexeme.Word, Term: lexeme.Term, Frequency: lexeme.Frequency,
				IsCommon: lexeme.IsCommon, Position: lexeme.Position,
			})
			continue
		}
		word := &words[len(words)-1]
		word.Frequency = min(word.Frequency, lexeme.Frequency)
		word.IsCommon = word.IsCommon && lexeme.IsCommon
	}
	return words
}

func knowledgeSearchAllWords(words []knowledgeSearchWord) string {
	terms := make([]string, 0, len(words))
	for _, word := range words {
		terms = append(terms, "("+word.Term+")")
	}
	return strings.Join(terms, " & ")
}

func knowledgeSearchAnyWords(words []knowledgeSearchWord) string {
	terms := make([]string, 0, len(words))
	for _, word := range words {
		terms = append(terms, "("+word.Term+")")
	}
	return strings.Join(terms, " | ")
}

// Factor the threshold across two halves so GIN evaluates shared groups
// instead of every three-word combination separately.
func knowledgeSearchAtLeast(words []knowledgeSearchWord, minimum int) string {
	if minimum <= 1 {
		return knowledgeSearchAnyWords(words)
	}
	if minimum >= len(words) {
		return knowledgeSearchAllWords(words)
	}
	middle := len(words) / 2
	left, right := words[:middle], words[middle:]
	parts := make([]string, 0, minimum+1)
	for leftNeeded := max(0, minimum-len(right)); leftNeeded <= min(minimum, len(left)); leftNeeded++ {
		rightNeeded := minimum - leftNeeded
		var both []string
		if leftNeeded > 0 {
			both = append(both, "("+knowledgeSearchHalf(left, leftNeeded)+")")
		}
		if rightNeeded > 0 {
			both = append(both, "("+knowledgeSearchHalf(right, rightNeeded)+")")
		}
		parts = append(parts, "("+strings.Join(both, " & ")+")")
	}
	return strings.Join(parts, " | ")
}

func knowledgeSearchHalf(words []knowledgeSearchWord, minimum int) string {
	if minimum == 1 {
		return knowledgeSearchAnyWords(words)
	}
	if minimum == len(words) {
		return knowledgeSearchAllWords(words)
	}
	var combinations []string
	var choose func(start int, picked []string)
	choose = func(start int, picked []string) {
		if len(picked) == minimum {
			combinations = append(combinations, "("+strings.Join(picked, " & ")+")")
			return
		}
		for position := start; position < len(words); position++ {
			choose(position+1, append(picked, "("+words[position].Term+")"))
		}
	}
	choose(0, nil)
	return strings.Join(combinations, " | ")
}

func (self *transaction) knowledgeSearchCandidateIds(budget *knowledgeSearchBudget, scope knowledgeSearchScope, candidate string, excluded []string, limit int) ([]string, error) {
	var rows []struct {
		ID string `gorm:"column:id"`
	}
	statement := `SELECT "id" FROM "agent_chunk" WHERE ` + knowledgeSearchFilter
	arguments := scope.arguments(candidate)
	if len(excluded) > 0 {
		statement += ` AND "id" <> ALL(?)`
		arguments = append(arguments, pq.Array(excluded))
	}
	query := self.tx.Raw(statement+` LIMIT ?`, append(arguments, limit)...)
	if err := budget.ginProbe(query, &rows); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids, nil
}

func knowledgeSearchIds(seen map[string]bool) []string {
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (self *transaction) knowledgeSearchRankIds(budget *knowledgeSearchBudget, agentId, query string, ids []string, limit int) ([]*models.AgentChunk, error) {
	if len(ids) == 0 || limit <= 0 {
		return nil, nil
	}
	if err := budget.before(); err != nil {
		return nil, err
	}
	var rows []agentChunkModel
	if err := self.tx.Raw(`SELECT * FROM "agent_chunk" WHERE "agent_id" = ? AND "id" = ANY(?)
		ORDER BY ts_rank("search", `+AnyWord+`) DESC, "id" ASC LIMIT ?`,
		agentId, pq.Array(ids), query, limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	chunks := make([]*models.AgentChunk, 0, len(rows))
	for _, row := range rows {
		chunks = append(chunks, &models.AgentChunk{
			ID: row.ID, AgentID: row.AgentID, DocumentID: row.DocumentID, SourceID: row.SourceID,
			Number: row.Number, Text: row.Text, Segmented: row.Segmented, CreatedAt: row.CreatedAt,
		})
	}
	return chunks, nil
}
