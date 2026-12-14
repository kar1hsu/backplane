package task

import "testing"

func TestQueueNames(t *testing.T) {
	for _, tt := range []struct{ prefix, logical, physical string }{
		{"", "low", "low"},
		{"dev:", "default", "dev:default"},
		{"dev", "critical", "dev:critical"},
		{"dev:eu:", "low", "dev:eu:low"},
		{"dev:", "eu:low", "dev:eu%3Alow"},
		{"", "dev:low", "dev%3Alow"},
	} {
		names := NewQueueNames(tt.prefix)
		if got := names.Physical(tt.logical); got != tt.physical {
			t.Errorf("queue %q: got %q, want %q", tt.logical, got, tt.physical)
		}
		if got, ok := names.Logical(tt.physical); !ok || got != tt.logical {
			t.Errorf("queue %q: decoded %q, ok=%v", tt.physical, got, ok)
		}
	}
	names := NewQueueNames("dev:")
	for _, other := range []string{"dev:eu:low", "dev2:low", "other:low", "low", "dev:", "dev:bad%"} {
		if _, ok := names.Logical(other); ok {
			t.Errorf("admitted unrelated queue %q", other)
		}
	}
	if _, ok := NewQueueNames("").Logical("dev:low"); ok {
		t.Error("empty prefix included another project's queue")
	}
}
