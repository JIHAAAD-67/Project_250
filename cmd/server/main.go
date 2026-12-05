// Command server is the starting point of the whole ShikkhaSetu application.
//
// Running "go run ./cmd/server" runs the main() function below. Its only job is
// to wire the three main pieces together and then start listening for requests:
//
//	database.Open  -> opens the SQLite file and prepares the tables
//	app.New        -> builds the object that holds all the request handlers
//	ListenAndServe -> starts the web server so a browser can connect
//
// Keeping startup in its own small file means the code that implements school
// features (students, attendance, marks) stays separate from the code that
// merely starts the program.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"school-management/internal/app"
	"school-management/internal/database"
)

func main() {
	// Step 1: read optional command-line settings.
	// A "flag" is an option typed after the command, for example:
	//     go run ./cmd/server -addr :8081 -db data/practice.db
	// If the user types nothing, the default values below are used.
	//
	// A hosting platform such as Render does not run the program with flags. It
	// passes settings through environment variables instead, so each default
	// below reads the environment first and falls back to the value that is
	// convenient on a laptop. Typing a flag still overrides both.
	addr := flag.String("addr", defaultAddr(), "HTTP listen address")
	dbPath := flag.String("db", envOr("DATABASE_PATH", "data/school.db"), "SQLite database path")
	secure := flag.Bool("secure", envOr("SECURE_COOKIES", "") == "true", "send session cookies only over HTTPS (use in a real deployment)")
	flag.Parse()

	// Step 2: open the database.
	// Open also creates the tables and the demo records the first time it runs.
	// The * in front of dbPath reads the value out of the flag.
	db, err := database.Open(*dbPath)
	if err != nil {
		// log.Fatal prints the problem and stops the program. There is no point
		// in serving a school website with no database behind it.
		log.Fatal(err)
	}
	// "defer" schedules this to run when main() ends, so the database file is
	// always closed tidily.
	defer db.Close()

	// Step 3: build the application.
	// application.Handler() returns the list of URL routes (see internal/app/app.go).
	application := app.New(db)
	application.SetSecureCookies(*secure)

	// Step 4: housekeeping for sessions.
	// Sessions are rows in the database, so old ones must be cleared out. Do it
	// once at startup, then once an hour while the server runs.
	if err := application.DeleteExpiredSessions(); err != nil {
		log.Printf("clean up expired sessions: %v", err)
	}
	stopCleanup := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := application.DeleteExpiredSessions(); err != nil {
					log.Printf("clean up expired sessions: %v", err)
				}
			case <-stopCleanup:
				return
			}
		}
	}()

	server := &http.Server{
		Addr:    *addr,
		Handler: application.Handler(),
		// Safety limit: if a browser starts a request but never finishes sending
		// its headers, give up after 5 seconds instead of waiting forever.
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Step 5: start listening in the background.
	// ListenAndServe blocks until the server stops, so it runs in its own
	// goroutine and reports any failure back through this channel. That leaves
	// main() free to wait for Ctrl+C below.
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	log.Printf("Database ready: %s", *dbPath)
	log.Printf("ShikkhaSetu is running at http://localhost%s", *addr)
	log.Printf("Demo logins: admin / Admin123!, teacher / Teacher123!, student / Student123!")
	log.Printf("Press Ctrl+C to stop.")

	// Step 6: wait for either a failure or Ctrl+C.
	// signal.Notify asks Go to send us a message instead of killing the program
	// immediately, which is what makes a tidy shutdown possible.
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		// ErrServerClosed means "shut down normally", so it is not a bug.
		if err != nil && err != http.ErrServerClosed {
			log.Printf("server failed: %v", err)
			close(stopCleanup)
			return
		}
	case sig := <-shutdown:
		log.Printf("Received %v, finishing requests that are already in progress...", sig)
		close(stopCleanup)
		// Give in-flight requests up to 10 seconds to complete. Without this,
		// pressing Ctrl+C while a teacher is saving a register could cut the
		// request off midway.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("could not shut down gently: %v", err)
			server.Close()
		}
		log.Printf("Stopped cleanly. Data is saved in %s", *dbPath)
	}
}

// envOr returns the value of the environment variable named key, or fallback
// when that variable is empty or is not set at all.
func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// defaultAddr decides which address the web server listens on.
//
// Hosting platforms (Render, Railway, Fly.io, Cloud Run) choose the port
// themselves and announce it in the PORT environment variable; a program that
// ignores PORT is reported as unreachable and the deploy fails. On a laptop
// PORT is not set, so the project keeps its familiar :8080.
//
// The address deliberately has no host part in front of the colon, which means
// "listen on every network interface". A container needs that: listening only
// on 127.0.0.1 would hide the service from the platform's load balancer.
func defaultAddr() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return ":" + port
	}
	return ":8080"
}
