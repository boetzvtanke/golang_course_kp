package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type api struct {
	store   *store
	model   chatModel
	logger  *slog.Logger
	running chan struct{}
}

type chatHistory struct {
	chat
	Turns []turn `json:"turns"`
}

func newAPI(database *store, model chatModel, logger *slog.Logger) http.Handler {
	handlers := &api{
		store:   database,
		model:   model,
		logger:  logger,
		running: make(chan struct{}, 1),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/chats", handlers.createChat)
	mux.HandleFunc("GET /api/v1/chats", handlers.listChats)
	mux.HandleFunc("GET /api/v1/chats/{id}", handlers.getChat)
	mux.HandleFunc("POST /api/v1/chats/{id}/messages", handlers.sendMessage)
	addSwagger(mux)
	return mux
}

func (a *api) createChat(w http.ResponseWriter, r *http.Request) {
	c, err := a.store.createChat(r.Context())
	if err != nil {
		a.databaseError(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/chats/"+strconv.FormatInt(c.ID, 10))
	writeJSON(w, http.StatusCreated, c)
}

func (a *api) listChats(w http.ResponseWriter, r *http.Request) {
	chats, err := a.store.listChats(r.Context())
	if err != nil {
		a.databaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chats)
}

func (a *api) getChat(w http.ResponseWriter, r *http.Request) {
	c, ok := a.chatFromPath(w, r)
	if !ok {
		return
	}
	turns, err := a.store.loadTurns(r.Context(), c.ID, allTurns)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chatHistory{chat: c, Turns: turns})
}

func (a *api) sendMessage(w http.ResponseWriter, r *http.Request) {
	c, ok := a.chatFromPath(w, r)
	if !ok {
		return
	}
	prompt, ok := readPrompt(w, r)
	if !ok {
		return
	}

	// The channel has one slot. If it is full, a request is already using the model.
	select {
	case a.running <- struct{}{}:
		defer func() { <-a.running }()
	default:
		writeError(w, http.StatusServiceUnavailable, "model is busy; try again shortly")
		return
	}

	ctx := r.Context()
	const recentTurns = 3
	history, err := a.store.loadTurns(ctx, c.ID, recentTurns)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	var messages []message
	for _, previous := range history {
		messages = append(messages, message{Role: "user", Content: previous.Prompt})
		messages = append(messages, message{Role: "assistant", Content: previous.Reply})
	}
	messages = append(messages, message{Role: "user", Content: prompt})
	reply, err := a.model.reply(ctx, messages)
	if err != nil {
		a.logger.Warn("generation failed", "chat_id", c.ID, "error", err)
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, "Ollama took too long to respond")
			return
		}
		writeError(w, http.StatusBadGateway, "Ollama could not generate a reply; check the service and model")
		return
	}
	t, err := a.store.saveTurn(ctx, c.ID, prompt, reply)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.logger.Info("reply saved", "chat_id", c.ID, "turn_id", t.ID)
	writeJSON(w, http.StatusCreated, t)
}

func (a *api) chatFromPath(w http.ResponseWriter, r *http.Request) (chat, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "chat ID must be a positive integer")
		return chat{}, false
	}
	c, err := a.store.getChat(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "chat not found")
		return chat{}, false
	}
	if err != nil {
		a.databaseError(w, err)
		return chat{}, false
	}
	return c, true
}

func readPrompt(w http.ResponseWriter, r *http.Request) (string, bool) {
	const maxBody = 8 << 10
	const maxPrompt = 1000
	body := http.MaxBytesReader(w, r.Body, maxBody)
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	var input struct {
		Message string `json:"message"`
	}
	err := decoder.Decode(&input)
	if err == nil {
		// A second successful decode means the body contains two JSON values.
		var extra json.RawMessage
		err = decoder.Decode(&extra)
		switch err {
		case io.EOF:
			err = nil
		case nil:
			err = errors.New("multiple JSON values")
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body exceeds 8 KiB")
		return "", false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "expected a JSON object with a message string")
		return "", false
	}
	prompt := strings.TrimSpace(input.Message)
	if prompt == "" || utf8.RuneCountInString(prompt) > maxPrompt {
		writeError(w, http.StatusBadRequest, "message must contain 1 to 1000 characters")
		return "", false
	}
	return prompt, true
}

func (a *api) databaseError(w http.ResponseWriter, err error) {
	a.logger.Error("database operation failed", "error", err)
	writeError(w, http.StatusInternalServerError, "database operation failed")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
