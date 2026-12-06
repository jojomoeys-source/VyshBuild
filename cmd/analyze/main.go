package main

import (
	"log"
	"net/http"
	"os"

	"vyshbuild/internal/analyzer"
	"vyshbuild/internal/httpapi"
)

func main() {
	s, err := analyzer.New(getenv("ANALYZE_DATA", "/data"))
	if err != nil {
		log.Fatal(err)
	}
	addr := getenv("PORT", ":8082")
	storeURL := getenv("STORE_URL", "http://store:8081")
	log.Printf("analyze listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, httpapi.NewAnalyzeHandler(s, storeURL)))
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
