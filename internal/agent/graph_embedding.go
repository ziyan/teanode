package agent

import (
	"context"
	"strings"

	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// embedderFor is the embedding model as this deployment has it, the width
// to ask for, and whether there is one at all.
//
// The name carries the width where one was asked for, because two widths
// of one model are two spaces: a vector written at 512 must never be
// ranked against one the same model wrote at 1536.
func (self *Agent) embedderFor() (embedder llm.Embedder, model, modelName string, dimensions int, ok bool) {
	if !self.settings.Registry.HasEmbedding() {
		return nil, "", "", 0, false
	}
	selection, err := self.settings.Registry.Embedding()
	if err != nil {
		log.Warningf("no embedding model for the graph: %s", err)
		return nil, "", "", 0, false
	}
	return selection.Embedder, selection.Model, selection.Name, selection.Dimensions, true
}

// meaning is what a piece of text means: the vector, and the model that
// read it, which is part of the key every vector is stored under.
//
// It exists so that the embedding can be worked out before the
// transaction that needs it. Embedding is an HTTP call to another
// service; made with a transaction open it holds a database connection --
// and whatever rows that transaction has locked -- for as long as the
// provider takes to answer, which on a bad minute is the whole request
// timeout, once per fact, on a run that files fifteen of them.
type meaning = memoryjobs.Meaning

// meaningOf is one embedding call for one piece of text. Nil where there
// is no embedding model, or the call failed, or there was nothing to
// embed: every caller reads that as "compare by name alone", which is
// what a deployment without an embedder has always done.
func (self *Agent) meaningOf(ctx context.Context, agentId, kind, text string) *meaning {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	vectors, modelName, ok := self.embed(ctx, agentId, kind, []string{text})
	if !ok || len(vectors[0]) == 0 {
		return nil
	}
	return &meaning{ModelName: modelName, Vector: vectors[0]}
}

// embed is one call to the embedding model, at the configured width. It does
// not wait on the daily budget: embedding stays outside the daily allowance
// (see ingest_embedding.go).
func (self *Agent) embed(ctx context.Context, agentId, kind string, texts []string) ([][]float32, string, bool) {
	vectors, modelName, err := self.embedOrError(ctx, agentId, kind, texts)
	if err != nil {
		log.Warningf("cannot embed: %s", err)
		return nil, modelName, false
	}
	return vectors, modelName, len(vectors) > 0
}

// embedOrError is embed for a caller that has to tell the embedding model
// refusing for want of allowance (a LimitError, which is a reason to wait
// for the reset) from the other ways a call fails. There being no embedding
// model, or nothing to embed, is no error and no vectors.
func (self *Agent) embedOrError(ctx context.Context, agentId, kind string, texts []string) ([][]float32, string, error) {
	embedder, model, modelName, dimensions, ok := self.embedderFor()
	if !ok || len(texts) == 0 {
		return nil, "", nil
	}
	vectors, usage, err := embedder.Embed(ctx, llm.EmbedRequest{
		Model: model, Inputs: texts, Dimensions: dimensions,
	})
	RecordUsage(self.recallDatabase(ctx), agentId, "", modelName, kind, usage)
	if err != nil {
		return nil, modelName, err
	}
	return vectors, modelName, nil
}

type pendingMeaning struct {
	ready chan struct{}
	found *meaning
}

func (self *pendingMeaning) wait(ctx context.Context) *meaning {
	if self.ready == nil {
		return self.found
	}
	select {
	case <-ctx.Done():
		return nil
	case <-self.ready:
		return self.found
	}
}

// The knowledge search may time out while the graph still needs the same vector.
func (self *AskRun) meaningOfQuestion(ctx context.Context, kind, words string) *meaning {
	return self.startMeanings(ctx, kind, []string{words})[0].wait(ctx)
}

// Reserve the whole plan before its searches start so that only missing texts go on the wire.
func (self *AskRun) startMeanings(ctx context.Context, kind string, questions []string) []*pendingMeaning {
	pending := make([]*pendingMeaning, len(questions))
	var inputs []string
	var requested []*pendingMeaning
	for index, words := range questions {
		text := cutRunes(strings.TrimSpace(words), graphEmbedCharacters)
		if text == "" || ctx.Err() != nil {
			pending[index] = &pendingMeaning{}
			continue
		}
		entry, start := self.reserveMeaning(text)
		pending[index] = entry
		if start {
			inputs = append(inputs, text)
			requested = append(requested, entry)
		}
	}
	if len(inputs) == 0 {
		return pending
	}
	runContext := self.ctx
	if runContext == nil {
		runContext = context.WithoutCancel(ctx)
	}
	self.agent.waitGroup.Add(1)
	go func() {
		defer self.agent.waitGroup.Done()
		defer func() {
			for index, text := range inputs {
				self.finishMeaning(text, requested[index])
			}
		}()
		defer deferutil.Recover()
		vectors, modelName, ok := self.agent.embed(runContext, self.settings.Agent.ID, kind, inputs)
		if !ok || len(vectors) != len(inputs) {
			return
		}
		// Nearest would otherwise probe for pgvector on another connection
		// inside the first ranking transaction on a newly started server.
		if database, ok := runContext.Value(recallDatabaseKey{}).(*recallDatabase); ok {
			database.VectorIndexing()
		}
		for index, vector := range vectors {
			if len(vector) != 0 {
				requested[index].found = &meaning{ModelName: modelName, Vector: vector}
			}
		}
	}()
	return pending
}

func (self *AskRun) reserveMeaning(text string) (*pendingMeaning, bool) {
	self.meaningsMutex.Lock()
	defer self.meaningsMutex.Unlock()
	if found := self.meanings[text]; found != nil {
		return &pendingMeaning{found: found}, false
	}
	if pending := self.pendingMeanings[text]; pending != nil {
		return pending, false
	}
	if self.pendingMeanings == nil {
		self.pendingMeanings = make(map[string]*pendingMeaning)
	}
	pending := &pendingMeaning{ready: make(chan struct{})}
	self.pendingMeanings[text] = pending
	return pending, true
}

func (self *AskRun) finishMeaning(text string, pending *pendingMeaning) {
	self.meaningsMutex.Lock()
	defer self.meaningsMutex.Unlock()
	delete(self.pendingMeanings, text)
	if pending.found != nil {
		if self.meanings == nil {
			self.meanings = make(map[string]*meaning)
		}
		self.meanings[text] = pending.found
	}
	close(pending.ready)
}

// factText is what is embedded of a fact: the sentence and the page it is
// on, so that "moved to the fleet team" carries whose move it was.
func factText(fact *models.AgentFact, path, name string) string {
	text := strings.TrimSpace(fact.Text)
	if name != "" {
		text = name + ": " + text
	} else if path != "" {
		text = path + ": " + text
	}
	return cutRunes(text, graphEmbedCharacters)
}

// nodeText is what is embedded of a page.
func nodeText(node *models.AgentNode) string {
	text := strings.TrimSpace(node.Name + "\n" + node.Summary)
	if len(node.Aliases) > 0 {
		text += "\n" + strings.Join(node.Aliases, " ")
	}
	if strings.TrimSpace(text) == "" {
		text = node.Path
	}
	return cutRunes(text, graphEmbedCharacters)
}
