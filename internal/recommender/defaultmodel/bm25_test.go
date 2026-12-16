package defaultmodel_test

import (
	"reflect"
	"testing"

	"github.com/italo-batista/mcli/internal/recommender/defaultmodel"
)

func TestTokens(t *testing.T) {
	got := defaultmodel.Tokens("kubectl logs --previous {pod} -n {namespace}: Show LOGS")
	want := []string{"kubectl", "logs", "previous", "pod", "n", "namespace", "show", "logs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestBM25Ranking(t *testing.T) {
	x := defaultmodel.NewBM25()
	x.Add("kubectl logs", "logs Print the logs for a container in a pod")
	x.Add("kubectl describe", "describe Show details of a resource")
	x.Add("kubectl get", "get Display one or many resources")
	x.Add("kubectl get", "kubectl get pods -n {namespace} List pods")
	if x.Len() != 3 {
		t.Fatalf("len %d", x.Len())
	}
	hits := x.Search("pod logs", 0)
	if len(hits) == 0 || hits[0].ID != "kubectl logs" {
		t.Fatalf("hits %+v", hits)
	}
	if hits := x.Search("resources", 1); len(hits) != 1 {
		t.Fatalf("limit ignored: %+v", hits)
	}
	if x.Score("kubectl describe", "details") <= x.Score("kubectl get", "details") {
		t.Fatal("describe should match details")
	}
	if x.Search("", 5) != nil || x.Search("!!", 5) != nil || x.Score("missing", "logs") != 0 {
		t.Fatal("empty query / unknown id must score nothing")
	}
}
