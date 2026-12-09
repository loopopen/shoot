package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

func startServer() {
	mux := http.NewServeMux()
	mux.HandleFunc("/items", createItem)
	mux.HandleFunc("/items/", getItem)
	mux.HandleFunc("/unstable", unstable)
	mux.HandleFunc("/download", download)

	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		panic(err)
	}
	go http.Serve(ln, mux)
}

var (
	store = map[string]string{}
	mu    sync.Mutex

	unstableHits int
)

func authorize(w http.ResponseWriter, r *http.Request) bool {
	user, password, ok := r.BasicAuth()
	if !ok || user != "demo" || password != "secret" {
		http.Error(w, "basic auth was not applied by resty", http.StatusUnauthorized)
		return false
	}
	if r.Header.Get("X-App") != "resty3-example" {
		http.Error(w, "resty client header was not applied", http.StatusUnauthorized)
		return false
	}
	if r.Header.Get("X-Resty-Hook") != "before" {
		http.Error(w, "resty request middleware did not run", http.StatusUnauthorized)
		return false
	}
	if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "resty-session" {
		http.Error(w, "resty request cookie was not applied", http.StatusUnauthorized)
		return false
	}
	return true
}

func createItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !authorize(w, r) {
		if r.Method != http.MethodPost {
			http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	mu.Lock()
	store[body.Name] = body.Name
	mu.Unlock()
	writeItem(w, body.Name, 1, r)
}

func getItem(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r) {
		return
	}
	name := r.URL.Path[len("/items/"):]
	mu.Lock()
	_, ok := store[name]
	mu.Unlock()
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeItem(w, name, 1, r)
}

func unstable(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r) {
		return
	}
	mu.Lock()
	unstableHits++
	attempt := unstableHits
	mu.Unlock()
	if attempt == 1 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]int{"attempts": attempt})
		return
	}
	writeItem(w, "recovered", attempt, r)
}

func download(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r) {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	for i := 1; i <= 3; i++ {
		if i > 1 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(time.Second):
			}
		}
		if _, err := fmt.Fprintf(w, "chunk %d\n", i); err != nil {
			return
		}
		flusher.Flush()
	}
}

func writeItem(w http.ResponseWriter, name string, attempts int, r *http.Request) {
	cookie, _ := r.Cookie("session")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"name":     name,
		"auth":     "demo",
		"hook":     r.Header.Get("X-Resty-Hook"),
		"app":      r.Header.Get("X-App"),
		"cookie":   cookie.Value,
		"attempts": attempts,
	})
}
