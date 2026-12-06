package main

import (
	"log"
	"net/http"
	"os"

	"vyshbuild/internal/httpapi"
)

func main() {
	addr := getenv("PORT", ":8080")
	storeURL := getenv("STORE_URL", "http://store:8081")
	analyzeURL := getenv("ANALYZE_URL", "http://analyze:8082")
	log.Printf("gateway listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, httpapi.NewGatewayHandler(storeURL, analyzeURL)))
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
