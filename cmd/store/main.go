package main

import (
	"log"
	"net/http"
	"os"

	"vyshbuild/internal/httpapi"
	"vyshbuild/internal/store"
)

func main() {
	root := getenv("STORE_DATA", "/data")
	s, err := store.New(root)
	if err != nil {
		log.Fatal(err)
	}
	addr := getenv("PORT", ":8081")
	log.Printf("store listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, httpapi.NewStoreHandler(s)))
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
