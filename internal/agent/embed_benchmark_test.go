package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func BenchmarkMailMeaningSearch(benchmark *testing.B) {
	database, closeDatabase := dbtest.AcquireDatabase(benchmark)
	defer closeDatabase()
	var largeMailbox, smallMailbox *models.Mailbox
	err := database.Transaction(func(transaction db.Transaction) error {
		owner, err := transaction.CreateUser(&models.User{Username: "fixture"})
		if err != nil {
			return err
		}
		largeMailbox, err = transaction.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Large"})
		if err != nil {
			return err
		}
		smallMailbox, err = transaction.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Small"})
		return err
	})
	if err != nil {
		benchmark.Fatal(err)
	}
	const modelName = "fixture:embed@3"
	if err := database.EnsureVectorIndex(db.MailEmbeddingTable, modelName, 3); err != nil {
		benchmark.Fatal(err)
	}
	dbtest.Exec(benchmark, database, `INSERT INTO mail (id)
		SELECT lpad(number::text, 32, '0') FROM generate_series(1, 25200) AS number`)
	for _, mailbox := range []struct {
		id          string
		first, last int
		step        float64
	}{
		{largeMailbox.ID, 1, 25000, 0.017},
		{smallMailbox.ID, 25001, 25200, 0.12},
	} {
		statement := fmt.Sprintf(`INSERT INTO mail_embedding (mail_id, mailbox_id, model, vector, created_at)
			SELECT lpad(number::text, 32, '0'), %s, %s,
			ARRAY[cos(number * %g)::real, sin(number * %g)::real, 0.01::real], now()
			FROM generate_series(%d, %d) AS number`,
			pq.QuoteLiteral(mailbox.id), pq.QuoteLiteral(modelName), mailbox.step, mailbox.step, mailbox.first, mailbox.last)
		dbtest.Exec(benchmark, database, statement)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		data := make([]map[string]any, len(body.Input))
		for index, input := range body.Input {
			var question int
			_, _ = fmt.Sscanf(input, "question-%d", &question)
			angle := float64(question) * 0.7
			data[index] = map[string]any{"index": index, "embedding": []float32{float32(math.Cos(angle)), float32(math.Sin(angle)), 0.01}}
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"data": data})
	}))
	defer provider.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fixture", Kind: "openai", BaseURL: provider.URL, APIKey: "fixture"}}
	configuration.Agent.Models.Embedding = "fixture:embed"
	configuration.Agent.Models.EmbeddingDimensions = 3
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		benchmark.Fatal(err)
	}
	worker := agent.New(&agent.Settings{Database: database, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "fixture", Tick: time.Hour})
	for _, mailbox := range []struct {
		name        string
		id          string
		first, last int
		step        float64
	}{
		{"large", largeMailbox.ID, 1, 25000, 0.017},
		{"small", smallMailbox.ID, 25001, 25200, 0.12},
	} {
		for question := 0; question < 5; question++ {
			benchmark.Run(fmt.Sprintf("%s/question-%d", mailbox.name, question), func(benchmark *testing.B) {
				angle := float64(question) * 0.7
				queryVector := []float32{float32(math.Cos(angle)), float32(math.Sin(angle)), 0.01}
				type rankedMessage struct {
					id    string
					score float64
				}
				var exact []rankedMessage
				for number := mailbox.first; number <= mailbox.last; number++ {
					angle := float64(number) * mailbox.step
					vector := []float32{float32(math.Cos(angle)), float32(math.Sin(angle)), 0.01}
					exact = append(exact, rankedMessage{fmt.Sprintf("%032d", number), db.CosineSimilarity(queryVector, vector)})
				}
				sort.Slice(exact, func(left, right int) bool {
					if exact[left].score != exact[right].score {
						return exact[left].score > exact[right].score
					}
					return exact[left].id < exact[right].id
				})
				top := make(map[string]bool, 20)
				for _, message := range exact[:20] {
					top[message.id] = true
				}
				found, err := worker.MeaningSearch(context.Background(), nil, mailbox.id, fmt.Sprintf("question-%d", question), 20)
				if err != nil || len(found) != 20 {
					benchmark.Fatalf("comparison found %d messages: %v", len(found), err)
				}
				agreed := 0
				for _, id := range found {
					if top[id] {
						agreed++
					}
				}
				benchmark.Logf("exact top 20 agreement: %d/20", agreed)
				benchmark.ReportAllocs()
				benchmark.ResetTimer()
				for range benchmark.N {
					found, err := worker.MeaningSearch(context.Background(), nil, mailbox.id, fmt.Sprintf("question-%d", question), 20)
					if err != nil || len(found) != 20 {
						benchmark.Fatalf("found %d messages: %v", len(found), err)
					}
				}
			})
		}
	}
}
