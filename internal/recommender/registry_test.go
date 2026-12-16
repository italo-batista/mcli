package recommender_test

import (
	"context"
	"strings"
	"testing"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/recommender"
	_ "github.com/italo-batista/mcli/internal/recommender/defaultmodel"
)

type stub struct{ name string }

func (s stub) Name() string { return s.name }
func (stub) Next(context.Context, core.SessionView, int) []core.Suggestion {
	return nil
}
func (stub) Complete(context.Context, core.CompletionRequest, int) []core.Suggestion {
	return nil
}
func (stub) Observe(core.CommandEvent) {}
func (stub) Flush() error              { return nil }

func init() { // registered once per test binary (tests may run with -count > 1)
	recommender.Register("test-stub", func(recommender.Deps) (core.RecommenderStrategy, error) {
		return stub{"test-stub"}, nil
	})
}

func TestRegistry(t *testing.T) {
	if !recommender.Has("test-stub") || !recommender.Has("default") {
		t.Fatalf("names %v", recommender.Names())
	}
	names := recommender.Names()
	if names[0] != "default" || names[len(names)-1] != "test-stub" {
		t.Fatalf("names not sorted: %v", names)
	}
	s, err := recommender.New("test-stub", recommender.Deps{})
	if err != nil || s.Name() != "test-stub" {
		t.Fatalf("New: %v %v", s, err)
	}
}

func TestUnknownModel(t *testing.T) {
	_, err := recommender.New("gpt", recommender.Deps{})
	if err == nil || !strings.Contains(err.Error(), "default") || core.ExitCodeOf(err) != core.ExitCodeUsage {
		t.Fatalf("err %v (code %d)", err, core.ExitCodeOf(err))
	}
}

func TestDuplicatePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	recommender.Register("default", nil)
}
