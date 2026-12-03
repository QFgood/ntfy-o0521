package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"heckel.io/ntfy/v2/log"
	"heckel.io/ntfy/v2/model"
)

var dockgeForwardClient = &http.Client{
	Timeout: 5 * time.Second,
	// The configured endpoint is the only recipient of the bearer token.
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

type dockgeNotice struct {
	SourceID       string  `json:"sourceId"`
	SourceName     string  `json:"sourceName"`
	Title          string  `json:"title"`
	Body           string  `json:"body"`
	Level          string  `json:"level"`
	TargetModuleID *string `json:"targetModuleId"`
}

func dockgeTopicAllowed(allowlist, topic string) bool {
	hasTopics := false
	for _, part := range strings.Split(allowlist, ",") {
		configured := strings.TrimSpace(part)
		if configured != "" {
			hasTopics = true
			if configured == topic {
				return true
			}
		}
	}
	return !hasTopics
}

func (s *Server) forwardDockgeNotification(m *model.Message) {
	endpoint := strings.TrimSpace(s.config.DockgeForwardURL)
	if endpoint == "" || m.Event != model.MessageEvent || !dockgeTopicAllowed(s.config.DockgeForwardTopics, m.Topic) {
		return
	}
	notice := dockgeNotice{
		SourceID: m.Topic, SourceName: m.Topic, Title: m.Title, Body: m.Message, Level: "info",
	}
	if strings.TrimSpace(notice.Title) == "" {
		notice.Title = m.Topic
	}
	switch topic := strings.ToLower(m.Topic); {
	case strings.Contains(topic, "mediary") || strings.Contains(topic, "scout"):
		notice.SourceName = "巡影 Scout"
		module := "mediary_scout"
		notice.TargetModuleID = &module
	case topic == "system":
		notice.SourceName = "Linux 主机"
	}
	if m.Priority >= 5 {
		notice.Level = "error"
	} else if m.Priority == 4 {
		notice.Level = "warning"
	}
	token := strings.TrimSpace(s.config.DockgeForwardToken)
	go func() {
		if err := postDockgeNotice(endpoint, token, notice); err != nil {
			log.Tag(tagPublish).Field("topic", notice.SourceID).Err(err).Warn("Could not forward notification to Dockge")
		}
	}()
}

func postDockgeNotice(endpoint, token string, notice dockgeNotice) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status, response, err := sendDockgeNotice(ctx, endpoint, token, notice)
	if status == http.StatusBadRequest && notice.TargetModuleID == nil {
		var failure struct{ Msg string }
		if json.Unmarshal(response, &failure) == nil && failure.Msg == "Invalid notification fields" {
			// Older Dockge releases only accept an omitted optional module ID.
			compatible := struct {
				dockgeNotice
				TargetModuleID *string `json:"targetModuleId,omitempty"`
			}{dockgeNotice: notice}
			status, _, err = sendDockgeNotice(ctx, endpoint, token, compatible)
		}
	}
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("Dockge returned HTTP %d", status)
	}
	return nil
}

func sendDockgeNotice(ctx context.Context, endpoint, token string, notice any) (int, []byte, error) {
	body, err := json.Marshal(notice)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil || req.URL.Hostname() == "" || req.URL.User != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return 0, nil, fmt.Errorf("invalid Dockge forward URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := dockgeForwardClient.Do(req)
	if err != nil {
		// Avoid logging a configured URL, which could contain sensitive query parameters.
		return 0, nil, fmt.Errorf("Dockge notification request failed")
	}
	defer resp.Body.Close()
	response, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, response, nil
}
