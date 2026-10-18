package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"school-management/internal/app"
	"school-management/internal/database"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dbPath := flag.String("db", "data/school.db", "SQLite database path")
	flag.Parse()

	db, err := database.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	application := app.New(db)
	server := &http.Server{
		Addr:              *addr,
		Handler:           application.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Database ready: %s", *dbPath)
	log.Printf("ShikkhaSetu is running at http://localhost%s", *addr)
	log.Printf("Demo logins: admin / Admin123!, teacher / Teacher123!, student / Student123!")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("server failed: %v", err)
		os.Exit(1)
	}
}
