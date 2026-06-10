package core

import (
	"context"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
)

func TestRedisShortLinkStoreCreateAndGet(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	store, err := NewRedisShortLinkStore(RedisShortLinkConfig{
		Addr:            mr.Addr(),
		TTL:             24 * time.Hour,
		MinIDLength:     6,
		MaxIDLength:     10,
		MaxCodeBytes:    1024,
		MaxPayloadBytes: 8 * 1024,
	})
	if err != nil {
		t.Fatalf("failed to create shortlink store: %v", err)
	}
	defer store.Close()

	state := ShareState{
		Version:  1,
		Language: "kotlin",
		Code:     "fun main(){ println(42) }",
		Options:  "-O",
		AsmFilters: &ShareAsmFilters{
			Directives: true,
			Comments:   false,
			Labels:     true,
			Metadata:   false,
			Blank:      true,
		},
	}

	ctx := context.Background()
	id1, err := store.Create(ctx, state)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if id1 == "" {
		t.Fatal("expected non-empty shortlink id")
	}

	id2, err := store.Create(ctx, state)
	if err != nil {
		t.Fatalf("second create failed: %v", err)
	}
	if id2 != id1 {
		t.Fatalf("expected deterministic id reuse for same payload, got %q and %q", id1, id2)
	}

	loaded, err := store.Get(ctx, id1)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}

	if loaded.Language != state.Language {
		t.Fatalf("expected language %q, got %q", state.Language, loaded.Language)
	}
	if loaded.Code != state.Code {
		t.Fatalf("expected code %q, got %q", state.Code, loaded.Code)
	}
	if loaded.Options != state.Options {
		t.Fatalf("expected options %q, got %q", state.Options, loaded.Options)
	}
	if loaded.AsmFilters == nil {
		t.Fatal("expected asm filters to be present in loaded share state")
	}
	if loaded.AsmFilters.Comments != state.AsmFilters.Comments || loaded.AsmFilters.Metadata != state.AsmFilters.Metadata {
		t.Fatalf("expected asm filters to round-trip, got %#v", loaded.AsmFilters)
	}
}

func TestRedisShortLinkStoreRejectsInvalidPayload(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	store, err := NewRedisShortLinkStore(RedisShortLinkConfig{Addr: mr.Addr()})
	if err != nil {
		t.Fatalf("failed to create shortlink store: %v", err)
	}
	defer store.Close()

	_, err = store.Create(context.Background(), ShareState{Language: "", Code: ""})
	if err == nil {
		t.Fatal("expected validation error for empty payload")
	}
}
