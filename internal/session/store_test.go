package session

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestCreate_AndGet(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()

	sess, err := s.Create(ctx, "test session", "quick", "qwen3.5-9b")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	got, err := s.Get(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Title != "test session" {
		t.Errorf("Title = %q, want %q", got.Title, "test session")
	}
	if got.Agent != "quick" {
		t.Errorf("Agent = %q, want %q", got.Agent, "quick")
	}
	if got.Model != "qwen3.5-9b" {
		t.Errorf("Model = %q", got.Model)
	}
}

func TestAppendMessage_OrderPreserved(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()

	sess, _ := s.Create(ctx, "order test", "quick", "m")

	roles := []string{"user", "assistant", "user"}
	contents := []string{"hello", "hi there", "bye"}
	base := time.Now().UTC()

	for i, role := range roles {
		err := s.AppendMessage(ctx, &Message{
			SessionID: sess.ID,
			Role:      role,
			Content:   contents[i],
			CreatedAt: base.Add(time.Duration(i) * time.Millisecond),
		})
		if err != nil {
			t.Fatalf("AppendMessage[%d]: %v", i, err)
		}
	}

	msgs, err := s.RecentMessages(ctx, sess.ID, 100)
	if err != nil {
		t.Fatalf("RecentMessages: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("got %d messages, want 3", len(msgs))
	}
	for i, m := range msgs {
		if m.Role != roles[i] {
			t.Errorf("msg[%d].Role = %q, want %q", i, m.Role, roles[i])
		}
		if m.Content != contents[i] {
			t.Errorf("msg[%d].Content = %q, want %q", i, m.Content, contents[i])
		}
	}
}

func TestRecentMessages_Limit(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	sess, _ := s.Create(ctx, "limit test", "quick", "m")

	base := time.Now().UTC()
	for i := range 10 {
		s.AppendMessage(ctx, &Message{
			SessionID: sess.ID,
			Role:      "user",
			Content:   "msg",
			CreatedAt: base.Add(time.Duration(i) * time.Millisecond),
		})
	}

	msgs, err := s.RecentMessages(ctx, sess.ID, 3)
	if err != nil {
		t.Fatalf("RecentMessages: %v", err)
	}
	if len(msgs) != 3 {
		t.Errorf("got %d messages with limit 3", len(msgs))
	}
}

func TestAddTokens(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	sess, _ := s.Create(ctx, "tokens", "quick", "m")

	if err := s.AddTokens(ctx, sess.ID, 10, 5); err != nil {
		t.Fatalf("AddTokens: %v", err)
	}
	if err := s.AddTokens(ctx, sess.ID, 20, 8); err != nil {
		t.Fatalf("AddTokens: %v", err)
	}

	got, err := s.Get(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.TotalPromptTokens != 30 {
		t.Errorf("TotalPromptTokens = %d, want 30", got.TotalPromptTokens)
	}
	if got.TotalCompletionTokens != 13 {
		t.Errorf("TotalCompletionTokens = %d, want 13", got.TotalCompletionTokens)
	}
}

func TestRename(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	sess, _ := s.Create(ctx, "old title", "quick", "m")

	if err := s.Rename(ctx, sess.ID, "new title"); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	got, _ := s.Get(ctx, sess.ID)
	if got.Title != "new title" {
		t.Errorf("Title = %q, want %q", got.Title, "new title")
	}
}

func TestDelete(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	sess, _ := s.Create(ctx, "delete me", "quick", "m")

	if err := s.Delete(ctx, sess.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := s.Get(ctx, sess.ID)
	if err == nil {
		t.Error("expected error after Delete, got nil")
	}
}

func TestList_OrderedByUpdatedAt(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()

	a, _ := s.Create(ctx, "alpha", "quick", "m")
	time.Sleep(2 * time.Millisecond)
	b, _ := s.Create(ctx, "beta", "quick", "m")

	// Touch alpha to make it more recent.
	s.AppendMessage(ctx, &Message{SessionID: a.ID, Role: "user", Content: "hi"})

	list, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("List returned %d sessions", len(list))
	}
	if list[0].ID != a.ID {
		t.Errorf("expected alpha first (most recently updated), got %q", list[0].Title)
	}
	_ = b
}

func TestCompacted_ExcludedFromRecentMessages(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	sess, _ := s.Create(ctx, "compact test", "quick", "m")
	base := time.Now().UTC()

	s.AppendMessage(ctx, &Message{
		SessionID: sess.ID, Role: "user", Content: "old",
		Compacted: true, CreatedAt: base,
	})
	s.AppendMessage(ctx, &Message{
		SessionID: sess.ID, Role: "assistant", Content: "new",
		CreatedAt: base.Add(time.Millisecond),
	})

	msgs, _ := s.RecentMessages(ctx, sess.ID, 100)
	if len(msgs) != 1 {
		t.Errorf("got %d messages, want 1 (compacted excluded)", len(msgs))
	}
	if msgs[0].Content != "new" {
		t.Errorf("Content = %q, want %q", msgs[0].Content, "new")
	}
}
