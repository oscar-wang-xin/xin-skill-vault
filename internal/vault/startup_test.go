package vault

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

func TestStartupActionConsumedOnce(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })

	os.Args = []string{"xinskillvault", "--settings"}
	s := &Service{}
	if got := s.StartupAction(); got != "settings" {
		t.Fatalf("first call = %q, want settings", got)
	}
	if got := s.StartupAction(); got != "" {
		t.Fatalf("second call = %q, want empty (consumed once)", got)
	}
	if got := s.StartupAction(); got != "" {
		t.Fatalf("third call = %q, want empty", got)
	}
}

func TestStartupActionWithoutFlag(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })

	os.Args = []string{"xinskillvault"}
	s := &Service{}
	for i := 0; i < 3; i++ {
		if got := s.StartupAction(); got != "" {
			t.Fatalf("call %d = %q, want empty", i, got)
		}
	}
}

func TestStartupActionConcurrentConsume(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })

	os.Args = []string{"xinskillvault", "--settings"}
	s := &Service{}
	var hits atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.StartupAction() == "settings" {
				hits.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := hits.Load(); got != 1 {
		t.Fatalf("settings delivered %d times, want 1", got)
	}
}
