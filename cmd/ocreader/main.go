package main

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/sangtd05/ocreader/internal/server"
	"github.com/sangtd05/ocreader/internal/store"
)

var Version = "dev"
var GitHash = "unknown"

func opt(env, fallback string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	return fallback
}

func redactDB(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.User != nil {
		return u.Redacted()
	}
	return raw
}

func main() {
	addr := opt("OCREADER_ADDR", "0.0.0.0:8097")
	base := opt("OCREADER_BASE", "/booksapi")
	db := opt("OCREADER_DB", "")
	versionFlag := false
	for _, arg := range os.Args[1:] {
		if arg == "--version" || arg == "-version" {
			versionFlag = true
		}
	}
	if versionFlag {
		fmt.Printf("%s (%s)\n", Version, GitHash)
		return
	}
	if db == "" {
		log.Fatal("OCREADER_DB is required (mysql://user:***@host:3306/database, postgres://user:***@host:5432/database or sqlite:///path/ocreader.db)")
	}
	log.Printf("using db %s", redactDB(db))
	multi, err := store.NewMulti(db)
	if err != nil {
		log.Fatal("Failed to initialise database: ", err)
	}
	defer multi.Close()
	srv := server.New(strings.TrimSpace(addr), strings.TrimRight(strings.TrimSpace(base), "/"), multi)
	if err := srv.Start(); err != nil {
		log.Fatal(err)
	}
}
