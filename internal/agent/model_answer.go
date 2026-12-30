package agent

import "github.com/ziyan/teanode/internal/llm"

type modelAnswer[T any] = llm.ModelAnswer[T]

func readModelAnswer[T any](text string, required ...string) modelAnswer[T] {
	return llm.ReadModelAnswer[T](text, required...)
}
