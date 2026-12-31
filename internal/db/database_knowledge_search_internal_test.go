package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

func TestKnowledgeWordFrequencyUsesItsRarestLexeme(test *testing.T) {
	words := knowledgeWordsFromLexemes([]searchLexeme{
		{Word: "orchard’s", Term: "'orchard' & 's'", Frequency: 0.08, IsCommon: true, Position: 1},
		{Word: "orchard’s", Term: "'orchard' & 's'", Frequency: 0.16, IsCommon: true, Position: 1},
		{Word: "build-branch", Term: "'build-branch' & 'build' & 'branch'", Frequency: 0.008, Position: 2},
		{Word: "build-branch", Term: "'build-branch' & 'build' & 'branch'", Frequency: 0.12, IsCommon: true, Position: 2},
	})
	if len(words) != 2 || words[0].Frequency != 0.08 || !words[0].IsCommon ||
		words[1].Frequency != 0.008 || words[1].IsCommon {
		test.Fatalf("composite words have the wrong frequency or probe rule: %+v", words)
	}
}

func TestGroupedKnowledgeSearchMatchesTheNumberOfWordsPresent(test *testing.T) {
	host := os.Getenv("TEANODE_TEST_DATABASE_HOST")
	if host == "" {
		test.Skip("TEANODE_TEST_DATABASE_HOST is not set")
	}
	connection, err := sql.Open("postgres", fmt.Sprintf("host=%s port=5432 user=teanode password=teanode dbname=postgres sslmode=disable", host))
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	for wordCount := 1; wordCount <= 10; wordCount++ {
		words := make([]knowledgeSearchWord, wordCount)
		for position := range words {
			words[position].Term = fmt.Sprintf("'word%d'", position)
		}
		for minimum := 1; minimum <= min(3, wordCount); minimum++ {
			var disagreements int
			err := connection.QueryRow(`WITH masks AS (
				SELECT generate_series(0, (1 << $1) - 1) AS mask
			), vectors AS (
				SELECT mask, to_tsvector('simple', coalesce((
					SELECT string_agg('word' || position, ' ')
					FROM generate_series(0, $1 - 1) AS position
					WHERE mask & (1 << position) <> 0
				), '')) AS search FROM masks
			)
			SELECT count(*) FROM vectors
			WHERE (search @@ $2::tsquery) IS DISTINCT FROM (bit_count(mask::bit(32)) >= $3)`,
				wordCount, knowledgeSearchAtLeast(words, minimum), minimum).Scan(&disagreements)
			if err != nil || disagreements != 0 {
				test.Fatalf("%d words, need %d: %d wrong masks, error %v", wordCount, minimum, disagreements, err)
			}
		}
	}
}

func TestFailedKnowledgeProbeRestoresPlannerForTheNextRead(test *testing.T) {
	host := os.Getenv("TEANODE_TEST_DATABASE_HOST")
	if host == "" {
		test.Skip("TEANODE_TEST_DATABASE_HOST is not set")
	}
	database, err := Open(&Settings{Host: host, Port: 5432, User: "teanode", Password: "teanode", DBName: "postgres", BackendID: "fixture"})
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	err = database.TransactionContext(context.Background(), func(operation Transaction) error {
		transaction := operation.(*transaction)
		budget, err := transaction.knowledgeSearchBudget(time.Now().Add(time.Minute))
		if err != nil {
			return err
		}
		var oldSequential, oldIndex, oldParallel string
		if err := transaction.tx.Raw(`SELECT current_setting('enable_seqscan')`).Scan(&oldSequential).Error; err != nil {
			return err
		}
		if err := transaction.tx.Raw(`SELECT current_setting('enable_indexscan')`).Scan(&oldIndex).Error; err != nil {
			return err
		}
		if err := transaction.tx.Raw(`SELECT current_setting('max_parallel_workers_per_gather')`).Scan(&oldParallel).Error; err != nil {
			return err
		}
		var ignored int
		if err := budget.ginProbe(transaction.tx.Raw(`SELECT 1 / 0`), &ignored); err == nil {
			test.Fatal("the probe unexpectedly succeeded")
		}
		var sequential, index, parallel, one string
		if err := transaction.tx.Raw(`SELECT current_setting('enable_seqscan')`).Scan(&sequential).Error; err != nil {
			return err
		}
		if err := transaction.tx.Raw(`SELECT current_setting('enable_indexscan')`).Scan(&index).Error; err != nil {
			return err
		}
		if err := transaction.tx.Raw(`SELECT current_setting('max_parallel_workers_per_gather')`).Scan(&parallel).Error; err != nil {
			return err
		}
		if err := transaction.tx.Raw(`SELECT 1::text`).Scan(&one).Error; err != nil {
			return err
		}
		if sequential != oldSequential || index != oldIndex || parallel != oldParallel || one != "1" {
			test.Fatalf("the next read saw planner settings %q, %q, %q and value %q", sequential, index, parallel, one)
		}
		return budget.finish(nil)
	})
	if err != nil {
		test.Fatal(err)
	}
}

func TestKnowledgeSearchWidensThroughEveryCandidateStep(test *testing.T) {
	words := make([]knowledgeSearchWord, 10)
	for position := range words {
		words[position].Term = fmt.Sprintf("'word%d'", position)
	}
	var calls []string
	capped := make([]string, knowledgeSearchCandidateLimit+1)
	for position := range capped {
		capped[position] = fmt.Sprintf("capped-%d", position)
	}
	fetch := func(candidate string) ([]string, error) {
		calls = append(calls, candidate)
		if candidate == knowledgeSearchAtLeast(words[:3], 3) {
			return nil, nil
		}
		if candidate == knowledgeSearchAtLeast(words, 2) {
			ids := make([]string, 100)
			for position := range ids {
				ids[position] = fmt.Sprintf("two-%d", position)
			}
			return ids, nil
		}
		if candidate == knowledgeSearchAtLeast(words, 1) {
			ids := make([]string, 150)
			for position := range ids {
				ids[position] = fmt.Sprintf("one-%d", position)
			}
			return ids, nil
		}
		return capped, nil
	}
	seen, isPartial, err := knowledgeSearchCollectCandidates(words, nil, fetch)
	if err != nil || isPartial || len(seen) != 250 {
		test.Fatalf("the candidate union has %d passages, partial %v, error %v", len(seen), isPartial, err)
	}
	expected := []string{
		knowledgeSearchAtLeast(words[:10], 3), knowledgeSearchAtLeast(words[:8], 3),
		knowledgeSearchAtLeast(words[:6], 3), knowledgeSearchAtLeast(words[:4], 3), knowledgeSearchAtLeast(words[:3], 3),
		knowledgeSearchAtLeast(words[:10], 2), knowledgeSearchAtLeast(words[:10], 1),
	}
	if !slices.Equal(calls, expected) {
		test.Fatalf("the ladder took %d steps, wanted %d", len(calls), len(expected))
	}
	calls = nil
	seen, isPartial, err = knowledgeSearchCollectCandidates(words, nil, func(candidate string) ([]string, error) {
		calls = append(calls, candidate)
		return capped, nil
	})
	if err != nil || !isPartial || len(seen) != knowledgeSearchCandidateLimit {
		test.Fatalf("a capped final step has %d passages, partial %v, error %v", len(seen), isPartial, err)
	}
	if !slices.Equal(calls, expected[:5]) {
		test.Fatalf("the capped three-word step made %d calls, wanted five", len(calls))
	}
}
