package main

import (
	"context"
	"testing"
)

func TestRunStopsWhenCancelled(t *testing.T) {
	t.Setenv("GIDORA_ADDR", "127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx); err != nil {
		t.Fatalf("run = %v, want a clean stop", err)
	}
}

func TestRunReportsBadAddress(t *testing.T) {
	t.Setenv("GIDORA_ADDR", "not an address")
	if err := run(context.Background()); err == nil {
		t.Fatal("run accepted a bad address")
	}
}
