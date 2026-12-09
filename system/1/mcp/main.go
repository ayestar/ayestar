package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"mem/system/2/core/network"
	"mem/system/2/core/store"
	"mem/system/2/core/wiki"
)

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	test := flag.Bool("test", false, "run mcp server in test mode")
	address := flag.String("addr", envOrDefault("SYSTEM1_ADDR", "0.0.0.0:8080"), "HTTP listen address")
	databaseURL := flag.String("database-url", os.Getenv("DATABASE_URL"), "Postgres connection URL; when empty, files under -data-dir are used")
	dataDirectory := flag.String("data-dir", envOrDefault("SYSTEM1_DATA_DIR", "../../2/data"), "backend data directory containing episodes/, conversations/, and wikis/")
	networkID := flag.String("network", os.Getenv("MEM_NETWORK"), "the network to serve. empty means serve all network, id-ed by tokenn")
	flag.Parse()

	ctx := context.Background()
	hosted, err := hostedConfig(oidc.ClientContext(ctx, &http.Client{Timeout: 10 * time.Second}))
	if err != nil {
		log.Fatal(err)
	}
	multiTenant := *networkID == ""
	if multiTenant && (hosted == nil || *databaseURL == "") {
		log.Fatal("serving every network requires WORKOS_ISSUER, MEM_MCP_RESOURCE and DATABASE_URL; set MEM_NETWORK to serve one network")
	}
	if !multiTenant && hosted != nil {
		log.Fatal("MEM_NETWORK serves one network without auth; unset it or unset WORKOS_ISSUER and MEM_MCP_RESOURCE")
	}
	model := wiki.OpenAIEmbeddingsFromEnv()
	backend, err := store.Open(ctx, store.Config{DatabaseURL: *databaseURL, DataDir: *dataDirectory, Network: *networkID, Embeddings: model})
	if err != nil {
		log.Fatal(err)
	}
	defer backend.Close()
	if !multiTenant {
		go backend.Wikis.WarmSearch(network.With(ctx, *networkID))
	}
	log.Printf("system1 MCP listening on http://%s/mcp", *address)
	if multiTenant {
		log.Printf("system1 storage: authenticated PostgreSQL at resource %s", hosted.resource)
	} else if *databaseURL != "" {
		log.Printf("system1 storage: postgres, network %s", *networkID)
	} else {
		log.Printf("system1 storage: files in %s", *dataDirectory)
	}
	if err := http.ListenAndServe(*address, newHTTPHandler(backend, model, *networkID, *test, hosted)); err != nil {
		log.Fatal(err)
	}
}
