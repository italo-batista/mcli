package defaultmodel

import (
	"context"

	"github.com/italo-batista/mcli/internal/core"
)

// Complete implements core.RecommenderStrategy. Ranking of completions is implemented
// together with the autocomplete user story.
func (m *Model) Complete(ctx context.Context, req core.CompletionRequest, limit int) []core.Suggestion {
	return nil
}
