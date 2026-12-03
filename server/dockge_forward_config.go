package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

type dockgeForwardConfig struct {
	URL    string   `json:"forwardUrl"`
	Token  string   `json:"forwardToken"`
	Topics []string `json:"forwardTopics"`
}

type dockgeForwardState struct {
	file    string
	mu      sync.Mutex
	current atomic.Pointer[dockgeForwardConfig]
}

func loadDockgeForward(conf *Config) (*dockgeForwardState, error) {
	file := conf.DockgeForwardFile
	if file == "" {
		for _, database := range []string{conf.AuthFile, conf.CacheFile} {
			if database != "" {
				file = filepath.Join(filepath.Dir(database), "dockge-forward.json")
				break
			}
		}
	}
	if file == "" {
		file = "/var/cache/ntfy/dockge-forward.json"
	}
	state := &dockgeForwardState{file: file}
	config := dockgeForwardConfig{
		URL: strings.TrimSpace(conf.DockgeForwardURL), Token: strings.TrimSpace(conf.DockgeForwardToken),
		Topics: []string{},
	}
	for _, value := range strings.Split(conf.DockgeForwardTopics, ",") {
		if topic := strings.TrimSpace(value); topic != "" {
			config.Topics = append(config.Topics, topic)
		}
	}
	data, err := os.ReadFile(file)
	if err == nil {
		var saved dockgeForwardConfig
		if json.Unmarshal(data, &saved) != nil || !saved.valid() {
			return nil, fmt.Errorf("invalid persisted Dockge forwarding configuration")
		}
		config = saved
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read Dockge forwarding configuration: %w", err)
	}
	state.current.Store(&config)
	return state, nil
}

func (c dockgeForwardConfig) valid() bool {
	if c.Topics == nil || len(c.Topics) > subscribeTopicsLimit ||
		len(c.Token) > 1024 || strings.ContainsAny(c.Token, "\r\n") || len(c.URL) > 2048 {
		return false
	}
	if c.URL != "" {
		target, err := url.Parse(c.URL)
		if err != nil || target.Hostname() == "" || target.User != nil || target.Fragment != "" ||
			(target.Scheme != "http" && target.Scheme != "https") {
			return false
		}
	}
	for _, topic := range c.Topics {
		if !topicRegex.MatchString(topic) {
			return false
		}
	}
	return true
}

func (s *dockgeForwardState) save(config dockgeForwardConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".dockge-forward-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = json.NewEncoder(temp).Encode(config)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), s.file); err != nil {
		return err
	}
	s.current.Store(&config)
	return nil
}

func (s *Server) handleDockgeForwardConfig(w http.ResponseWriter, r *http.Request, v *visitor) error {
	if !v.User().IsAdmin() {
		return errHTTPForbidden
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodPut:
		config, err := readJSONWithLimit[dockgeForwardConfig](r.Body, 16384, false)
		if err != nil {
			return err
		}
		if !config.valid() {
			return errHTTPBadRequest.Wrap("invalid Dockge forwarding configuration")
		}
		if err := s.dockgeForward.save(*config); err != nil {
			return fmt.Errorf("persist Dockge forwarding configuration: %w", err)
		}
	case http.MethodGet:
	default:
		w.Header().Set("Allow", "GET, PUT")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return nil
	}
	config := s.dockgeForward.current.Load()
	return s.writeJSON(w, map[string]any{
		"forwardUrl": config.URL, "forwardTopics": config.Topics,
		"tokenConfigured": config.Token != "", "enabled": config.URL != "",
	})
}
