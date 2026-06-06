// package main

// import (
// 	"database/sql"
// 	"encoding/json"
// 	"log"
// 	"net/http"
// 	"os"

// 	_ "github.com/jackc/pgx/v5/stdlib"

// 	"finecore/internal/wallet"
// )

// func main() {
// 	dsn := os.Getenv("DATABASE_URL")
// 	if dsn == "" {
// 		dsn = "postgres://finecore:finecore@localhost:5433/finecore?sslmode=disable"
// 	}

// 	db, err := sql.Open("pgx", dsn)
// 	if err != nil {
// 		log.Fatal(err)
// 	}
// 	defer db.Close()
// 	if err := db.Ping(); err != nil {
// 		log.Fatal(err)
// 	}

// 	svc := wallet.NewService(db)
// 	h := wallet.NewHandler(svc)

// 	mux := http.NewServeMux()
// 	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
// 		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
// 	})
// 	h.Routes(mux)

// 	log.Println("listening on :8080")
// 	log.Fatal(http.ListenAndServe(":8080", mux))
// }

package main

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"finecore/internal/wallet"
)

//go:embed openapi.yaml
var openapiSpec []byte

const swaggerUI = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Finecore Wallet API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>window.ui = SwaggerUIBundle({ url: '/openapi.yaml', dom_id: '#swagger-ui' });</script>
</body>
</html>`

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

func mustGetenv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("required environment variable %s is not set", key)
	}
	return v
}

func main() {
	// Load .env if present. 
	_ = godotenv.Load()

	dsn := mustGetenv("DATABASE_URL")
    addr := mustGetenv("HTTP_ADDR") 

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	svc := wallet.NewService(db)
	h := wallet.NewHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(openapiSpec)
	})
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(swaggerUI))
	})
	h.Routes(mux)

	log.Printf("listening on %s  (docs at %s/docs)", addr, addr)
	log.Fatal(http.ListenAndServe(addr, logging(mux)))
}