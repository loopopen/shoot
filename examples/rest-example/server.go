package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

var (
	store = make(map[string]string)
	mu    sync.RWMutex
)

func startServer() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /set", setHandler)
	mux.HandleFunc("GET /get", getHandler)
	mux.HandleFunc("GET /users/{id}", getUserHandler)

	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		panic(err)
	}
	log.Println("Server started at :8080")
	go func() {
		if err := http.Serve(ln, mux); err != nil {
			log.Println(err)
		}
	}()
}

type userResponse struct {
	Data userData `json:"data"`
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
}

type userData struct {
	Name string `json:"name"`
}

func getUserHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.PathValue("id") {
	case "1":
		writeJSON(w, http.StatusOK, userResponse{
			Data: userData{Name: "Alice"},
			Code: 0,
			Msg:  "success",
		})
	case "2":
		writeJSON(w, http.StatusNotFound, userResponse{
			Code: http.StatusNotFound,
			Msg:  "user not found",
		})
	default:
		writeJSON(w, http.StatusBadRequest, userResponse{
			Code: http.StatusBadRequest,
			Msg:  "unsupported user id",
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func setHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	mu.Lock()
	store[req.Key] = req.Value
	mu.Unlock()
	time.Sleep(time.Second)
	w.WriteHeader(http.StatusOK)
}

var c = 0

func getHandler(w http.ResponseWriter, r *http.Request) {
	for c < 3 {
		c++
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte("too many requests"))
		return
	}

	key := r.URL.Query().Get("key")
	mu.RLock()
	value, ok := store[key]
	mu.RUnlock()
	if !ok {
		http.Error(w, "Key not found", http.StatusNotFound)
		return
	}
	resp := map[string]string{"key": key, "value": value}
	w.Header().Set("Content-Type", "application/json")
	time.Sleep(time.Second)
	json.NewEncoder(w).Encode(resp)
}
