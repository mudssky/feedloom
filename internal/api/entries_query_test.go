package api

import "testing"

func TestValidateMetricKey(t *testing.T) {
	valid := []string{"", "seeders", "size_bytes", "completed", "reply_count_2"}
	for _, k := range valid {
		got, err := validateMetricKey(k)
		if err != nil {
			t.Fatalf("expected valid metric key %q, got err: %v", k, err)
		}
		if got != k {
			t.Fatalf("expected %q, got %q", k, got)
		}
	}

	invalid := []string{"1abc", "Seeders", "seeders; DROP TABLE entries;--", "a-b", "a.b"}
	for _, k := range invalid {
		if _, err := validateMetricKey(k); err == nil {
			t.Fatalf("expected error for invalid metric key %q", k)
		}
	}
}

func TestCollectSourceFilters(t *testing.T) {
	single := "rss"
	multi := "tracker, rss , ,forum"
	got := collectSourceFilters(&single, &multi)
	want := []string{"rss", "tracker", "forum"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("idx %d: expected %q, got %q", i, want[i], got[i])
		}
	}
}
