package store

import (
	"context"
	"errors"
	"path/filepath"

	"mem/system/2/core/activity"
	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
	"mem/system/2/core/episode/pending"
	"mem/system/2/core/network"
	"mem/system/2/core/semantic"
	"mem/system/2/core/store/jsonl"
	"mem/system/2/core/store/postgres"
	"mem/system/2/core/wiki"
)

type Episodes interface {
	episode.Reader
	Save(context.Context, episode.Episode) error
	LinkConversation(ctx context.Context, id, conversationID, capturedAfter string) error
}

type EpisodeSearch interface {
	episode.Reader
	episode.Searcher
	SearchFiltered(context.Context, semantic.Query, episode.Query) ([]episode.Match, error)
}

type Conversations interface {
	conversation.Reader
	conversation.Writer
}

type Wikis interface {
	wiki.Store
	Delete(ctx context.Context, id, expectedFingerprint string) error
	WarmSearch(context.Context)
}

type Backend struct {
	Accounts      *postgres.DB // Signed-in users and their networks; nil for file storage.
	Episodes      Episodes
	EpisodeSearch EpisodeSearch
	Pending       pending.Store
	Conversations Conversations
	Wikis         Wikis
	Activity      activity.Store
	Close         func()
}

type Config struct {
	DatabaseURL string
	DataDir     string
	Network     string // The one network served; empty when every network is served (Postgres only).
	Embeddings  semantic.Embedder
}

func Open(ctx context.Context, config Config) (*Backend, error) {
	if config.Network != "" {
		if err := network.Validate(config.Network); err != nil {
			return nil, err
		}
	}
	if config.DatabaseURL != "" {
		return openPostgres(ctx, config)
	}
	if config.DataDir == "" {
		return nil, errors.New("set a database URL or a data directory")
	}
	if config.Network == "" {
		return nil, errors.New("serving every network requires PostgreSQL")
	}
	return openJSONL(config)
}

func openPostgres(ctx context.Context, config Config) (*Backend, error) {
	db, err := postgres.Open(ctx, config.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if config.Network != "" {
		if err := db.EnsureNetwork(ctx, config.Network); err != nil {
			db.Close()
			return nil, err
		}
	}
	episodes := db.Episodes()
	return &Backend{
		Accounts:      db,
		Episodes:      episodes,
		EpisodeSearch: episode.SearchStore{Reader: episodes, Vectors: db.Embeddings(config.Embeddings)},
		Pending:       db.Pending(),
		Conversations: db.Conversations(),
		Wikis:         db.Wikis(config.Embeddings),
		Activity:      db.Activity(),
		Close:         db.Close,
	}, nil
}

func openJSONL(config Config) (*Backend, error) {
	directory, err := filepath.Abs(config.DataDir)
	if err != nil {
		return nil, err
	}
	episodeDirectory := filepath.Join(directory, "episodes")
	episodes := &jsonl.Episodes{Directory: episodeDirectory}
	work := &jsonl.Pending{Path: filepath.Join(episodeDirectory, "pending.json"), Episodes: episodes}
	episodes.Pending = work
	return &Backend{
		Episodes:      episodes,
		EpisodeSearch: episode.SearchStore{Reader: episodes, Vectors: jsonl.Embeddings{Directory: episodeDirectory, Model: config.Embeddings}},
		Pending:       work,
		Conversations: &jsonl.Conversations{Directory: filepath.Join(directory, "conversations")},
		Wikis:         &jsonl.Wikis{Directory: filepath.Join(directory, "wikis"), Embeddings: config.Embeddings},
		Activity:      jsonl.Activity{Directory: filepath.Join(directory, "dreamer-events")},
		Close:         func() {},
	}, nil
}
