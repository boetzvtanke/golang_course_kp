package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "modernc.org/sqlite"
)

type chat struct {
	ID        int64  `json:"id"`
	CreatedAt string `json:"created_at"`
}

type turn struct {
	ID        int64  `json:"id"`
	Prompt    string `json:"prompt"`
	Reply     string `json:"reply"`
	CreatedAt string `json:"created_at"`
}

type store struct {
	db *sql.DB
}

// SQLite treats LIMIT -1 as an unlimited query.
const allTurns = -1

const schema = `
CREATE TABLE IF NOT EXISTS chats (
	id INTEGER PRIMARY KEY,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE TABLE IF NOT EXISTS turns (
	id INTEGER PRIMARY KEY,
	chat_id INTEGER NOT NULL REFERENCES chats(id),
	prompt TEXT NOT NULL,
	reply TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX IF NOT EXISTS turns_by_chat ON turns(chat_id, id);
`

func openStore(ctx context.Context, filename string) (*store, error) {
	absolutePath, err := filepath.Abs(filename)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolutePath), 0o755); err != nil {
		return nil, err
	}
	// Use a file URL so paths with spaces work on Windows and Linux.
	path := filepath.ToSlash(absolutePath)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize SQLite: %w", err)
	}
	return &store{db: db}, nil
}

func (s *store) createChat(ctx context.Context) (chat, error) {
	row := s.db.QueryRowContext(ctx, "INSERT INTO chats DEFAULT VALUES RETURNING id, created_at")
	var newChat chat
	err := row.Scan(&newChat.ID, &newChat.CreatedAt)
	return newChat, err
}

func (s *store) getChat(ctx context.Context, id int64) (chat, error) {
	row := s.db.QueryRowContext(ctx, "SELECT id, created_at FROM chats WHERE id = ?", id)
	var foundChat chat
	err := row.Scan(&foundChat.ID, &foundChat.CreatedAt)
	return foundChat, err
}

func (s *store) listChats(ctx context.Context) ([]chat, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, created_at FROM chats ORDER BY id DESC LIMIT 50")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	chats := make([]chat, 0)
	for rows.Next() {
		var c chat
		if err := rows.Scan(&c.ID, &c.CreatedAt); err != nil {
			return nil, err
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

func (s *store) loadTurns(ctx context.Context, chatID int64, limit int) ([]turn, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, prompt, reply, created_at FROM turns WHERE chat_id = ? ORDER BY id DESC LIMIT ?`,
		chatID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	turns := make([]turn, 0)
	for rows.Next() {
		var t turn
		if err := rows.Scan(&t.ID, &t.Prompt, &t.Reply, &t.CreatedAt); err != nil {
			return nil, err
		}
		turns = append(turns, t)
	}
	slices.Reverse(turns) // Send the newest turns in conversation order.
	return turns, rows.Err()
}

func (s *store) saveTurn(ctx context.Context, chatID int64, prompt, reply string) (turn, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO turns (chat_id, prompt, reply) VALUES (?, ?, ?) RETURNING id, created_at`,
		chatID, prompt, reply)
	savedTurn := turn{Prompt: prompt, Reply: reply}
	err := row.Scan(&savedTurn.ID, &savedTurn.CreatedAt)
	return savedTurn, err
}
