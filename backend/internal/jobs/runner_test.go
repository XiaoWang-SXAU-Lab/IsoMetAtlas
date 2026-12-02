package jobs

import (
	"strings"
	"testing"
)

func TestMergeEnvOverridesExistingKey(t *testing.T) {
	got := mergeEnv([]string{"A=1", "B=2", "A=old"}, []string{"A=3", "C=4"})
	joined := strings.Join(got, " ")
	if strings.Contains(joined, "A=old") || strings.Contains(joined, "A=1") {
		t.Fatalf("old A value survived: %s", joined)
	}
	for _, want := range []string{"A=3", "B=2", "C=4"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
}
