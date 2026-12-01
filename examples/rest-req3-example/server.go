package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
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
	if r.Header.Get("Authorization") != "Bearer req-token" {
		http.Error(w, "bearer token was not applied by req", http.StatusUnauthorized)
		return false
	}
	if r.Header.Get("X-App") != "req3-example" {
		http.Error(w, "req client header was not applied", http.StatusUnauthorized)
		return false
	}
	if r.Header.Get("X-Req-Hook") != "before" {
		http.Error(w, "req OnBeforeRequest did not run", http.StatusUnauthorized)
		return false
	}
	if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "req-session" {
		http.Error(w, "req request cookie was not applied", http.StatusUnauthorized)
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
	w.Header().Set("Content-Type", "text/plain")
	io.WriteString(w, "stream-payload")
}

func writeItem(w http.ResponseWriter, name string, attempts int, r *http.Request) {
	cookie, _ := r.Cookie("session")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"name":     name,
		"auth":     "req-token",
		"hook":     r.Header.Get("X-Req-Hook"),
		"app":      r.Header.Get("X-App"),
		"cookie":   cookie.Value,
		"attempts": attempts,
	})
}
