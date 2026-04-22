package session

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	_ "modernc.org/sqlite"
)

//go:embed migrations/001_init.sql
var initSQL string

// Store wraps a SQLite database for session persistence.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path and runs migrations.
func Open(path string) (*Store, error) {
	path = expandHome(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite WAL handles readers; single writer avoids lock contention

	if _, err := db.Exec(initSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Create inserts a new session and returns it.
func (s *Store) Create(ctx context.Context, title, agent, model string) (*Session, error) {
	now := time.Now().UTC()
	sess := &Session{
		ID:        newID(),
		Title:     title,
		Agent:     agent,
		Model:     model,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, title, agent, model, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.Title, sess.Agent, sess.Model,
		sess.CreatedAt.Format(time.RFC3339Nano),
		sess.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return sess, nil
}

// Get returns the session with the given ID.
func (s *Store) Get(ctx context.Context, id string) (*Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, title, agent, model, created_at, updated_at,
		       total_prompt_tokens, total_completion_tokens
		FROM sessions WHERE id = ?`, id)
	return scanSession(row)
}

// List returns all sessions ordered by updated_at descending.
func (s *Store) List(ctx context.Context) ([]*Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, agent, model, created_at, updated_at,
		       total_prompt_tokens, total_completion_tokens
		FROM sessions ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []*Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

// AppendMessage inserts a message into a session.
func (s *Store) AppendMessage(ctx context.Context, msg *Message) error {
	if msg.ID == "" {
		msg.ID = newID()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO messages
		  (id, session_id, role, content, tool_calls, tool_call_id,
		   prompt_tokens, completion_tokens, compacted, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		msg.ID, msg.SessionID, msg.Role, msg.Content,
		nullStr(msg.ToolCalls), nullStr(msg.ToolCallID),
		msg.PromptTokens, msg.CompletionTokens,
		boolInt(msg.Compacted),
		msg.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("append message: %w", err)
	}
	// Touch session updated_at.
	_, err = s.db.ExecContext(ctx,
		`UPDATE sessions SET updated_at = ? WHERE id = ?`,
		msg.CreatedAt.Format(time.RFC3339Nano), msg.SessionID,
	)
	return err
}

// RecentMessages returns up to limit non-compacted messages for a session,
// ordered oldest-first.
func (s *Store) RecentMessages(ctx context.Context, sessionID string, limit int) ([]*Message, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, role, content,
		       COALESCE(tool_calls,''), COALESCE(tool_call_id,''),
		       prompt_tokens, completion_tokens, compacted, created_at
		FROM messages
		WHERE session_id = ? AND compacted = 0
		ORDER BY created_at ASC
		LIMIT ?`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []*Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// AddTokens increments the session's running token totals.
func (s *Store) AddTokens(ctx context.Context, sessionID string, prompt, completion int) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET total_prompt_tokens     = total_prompt_tokens + ?,
		    total_completion_tokens = total_completion_tokens + ?,
		    updated_at              = ?
		WHERE id = ?`,
		prompt, completion,
		time.Now().UTC().Format(time.RFC3339Nano),
		sessionID,
	)
	return err
}

// Rename updates a session's title.
func (s *Store) Rename(ctx context.Context, id, title string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET title = ?, updated_at = ? WHERE id = ?`,
		title, time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	return err
}

// Delete removes a session and its messages (via ON DELETE CASCADE).
func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// ─── helpers ────────────────────────────────────────────────────────────────

type scanner interface {
	Scan(dest ...any) error
}

func scanSession(s scanner) (*Session, error) {
	var sess Session
	var createdAt, updatedAt string
	err := s.Scan(
		&sess.ID, &sess.Title, &sess.Agent, &sess.Model,
		&createdAt, &updatedAt,
		&sess.TotalPromptTokens, &sess.TotalCompletionTokens,
	)
	if err != nil {
		return nil, err
	}
	sess.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	sess.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	return &sess, nil
}

func scanMessage(s scanner) (*Message, error) {
	var msg Message
	var createdAt string
	var compacted int
	err := s.Scan(
		&msg.ID, &msg.SessionID, &msg.Role, &msg.Content,
		&msg.ToolCalls, &msg.ToolCallID,
		&msg.PromptTokens, &msg.CompletionTokens,
		&compacted, &createdAt,
	)
	if err != nil {
		return nil, err
	}
	msg.Compacted = compacted != 0
	msg.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	return &msg, nil
}

func newID() string {
	entropy := ulid.Monotonic(rand.New(rand.NewSource(time.Now().UnixNano())), 0)
	return ulid.MustNew(ulid.Timestamp(time.Now()), entropy).String()
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}
