package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"mem/system/2/core/network"
	"mem/system/2/core/store"
	"mem/system/2/core/wiki"
)

// yeesh
func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	address := flag.String("addr", envOrDefault("SYSTEM2_ADDR", "0.0.0.0:8081"), "HTTP listen address")
	databaseURL := flag.String("database-url", os.Getenv("DATABASE_URL"), "Postgres connection URL; when empty, files under -data-dir are used")
	dataDirectory := flag.String("data-dir", envOrDefault("SYSTEM2_DATA_DIR", "../data"), "backend data directory containing episodes/, conversations/, and wikis/")
	networkID := flag.String("network", os.Getenv("MEM_NETWORK"), "the network to serve. empty means serve all network, id-ed by token")
	claimLifetime := flag.Duration("claim-lifetime", 10*time.Minute, "lifetime of a dreamer claim; renewal extends it by this duration")
	flag.Parse()
	if *claimLifetime <= 0 {
		log.Fatal("claim-lifetime must be positive")
	}

	secret := []byte(os.Getenv("SYSTEM2_SECRET"))
	multiTenant := *networkID == ""
	if multiTenant && (len(secret) == 0 || *databaseURL == "") {
		log.Fatal("serving every network requires SYSTEM2_SECRET and DATABASE_URL; set MEM_NETWORK to serve one network")
	}
	if !multiTenant && len(secret) > 0 {
		log.Fatal("MEM_NETWORK serves one network without auth; unset it or unset SYSTEM2_SECRET")
	}

	ctx := context.Background()
	model := wiki.OpenAIEmbeddingsFromEnv()
	backend, err := store.Open(ctx, store.Config{DatabaseURL: *databaseURL, DataDir: *dataDirectory, Network: *networkID, Embeddings: model})
	if err != nil {
		log.Fatal(err)
	}
	defer backend.Close()
	if !multiTenant {
		go backend.Wikis.WarmSearch(network.With(ctx, *networkID))
	}

	log.Printf("system2 MCP listening on http://%s/mcp", *address)
	if multiTenant {
		log.Printf("system2 storage: postgres. serving every network")
	} else if *databaseURL != "" {
		log.Printf("system2 storage: postgres. serving network %s", *networkID)
	} else {
		log.Printf("system2 storage: files in %s", *dataDirectory)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", newHTTPHandler(backend.Episodes, backend.Conversations, backend.Wikis, backend.Pending, *claimLifetime))

	// server also handles supervisor event endpoints
	mux.Handle("/dreamer-events", activityHandler(backend.Activity))
	mux.HandleFunc("POST /episode-search", episodeSearchHandler(backend.EpisodeSearch, model))
	mux.HandleFunc("DELETE /wikis/{id}", deleteWikiHandler(backend.Wikis))
	var handler http.Handler
	if multiTenant {
		handler = scopedAccess(secret, backend.Accounts, mux)
	} else {
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mux.ServeHTTP(w, r.WithContext(network.With(r.Context(), *networkID)))
		})
	}
	if err := http.ListenAndServe(*address, handler); err != nil {
		log.Fatal(err)
	}
}
