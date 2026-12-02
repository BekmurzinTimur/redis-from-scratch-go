package main

import (
	"os"
	"strings"
	"sync"
)

type RDPStore struct {
	mu     sync.RWMutex
	config map[string]string
}

func NewRDPStore(args []string) *RDPStore {
	store := &RDPStore{config: map[string]string{}}
	for i := 0; i+1 < len(args); i += 2 {
		name := strings.TrimPrefix(args[i], "--")
		value := args[i+1]
		store.config[name] = value
	}
	return store
}

var rdpStore = NewRDPStore(os.Args[1:])

func (s *RDPStore) Get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.config[key]
	return v, ok
}

func (s *RDPStore) Set(key string, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config[key] = value
}
