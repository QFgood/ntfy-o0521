package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDockgeTopicAllowlist(t *testing.T) {
	require.True(t, dockgeTopicAllowed(" , ", "any-topic"))
	require.True(t, dockgeTopicAllowed(" system, mediary-scout ", "mediary-scout"))
	require.False(t, dockgeTopicAllowed("system,mediary-scout", "mediary"))
	require.False(t, dockgeTopicAllowed("system", "System"))
}

func TestDockgeForwardsPublishedMessages(t *testing.T) {
	type received struct {
		method, path, auth string
		notice             dockgeNotice
	}
	messages := make(chan received, 5)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var notice dockgeNotice
		if err := json.NewDecoder(r.Body).Decode(&notice); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		messages <- received{r.Method, r.URL.Path, r.Header.Get("Authorization"), notice}
		w.WriteHeader(http.StatusCreated)
	}))
	defer endpoint.Close()
	c := newTestConfig(t, "")
	c.DockgeForwardURL = endpoint.URL + "/api/notifications/push"
	c.DockgeForwardToken = "fixture-token"
	c.DockgeForwardTopics = "mediary-scout, system"
	s := newTestServer(t, c)
	require.Equal(t, 200, request(t, s, "POST", "/mediary-scout", "Day report", map[string]string{"Title": "Media", "Priority": "4"}).Code)
	select {
	case got := <-messages:
		require.Equal(t, "POST", got.method)
		require.Equal(t, "/api/notifications/push", got.path)
		require.Equal(t, "Bearer fixture-token", got.auth)
		require.Equal(t, "mediary-scout", got.notice.SourceID)
		require.Equal(t, "巡影 Scout", got.notice.SourceName)
		require.Equal(t, "Media", got.notice.Title)
		require.Equal(t, "Day report", got.notice.Body)
		require.Equal(t, "warning", got.notice.Level)
		require.NotNil(t, got.notice.TargetModuleID)
		require.Equal(t, "mediary_scout", *got.notice.TargetModuleID)
	case <-time.After(5 * time.Second):
		t.Fatal("notification was not forwarded")
	}
	require.Equal(t, 200, request(t, s, "POST", "/system", "High CPU", map[string]string{"Priority": "5"}).Code)
	select {
	case got := <-messages:
		require.Equal(t, "Linux 主机", got.notice.SourceName)
		require.Equal(t, "system", got.notice.Title)
		require.Equal(t, "error", got.notice.Level)
		require.Nil(t, got.notice.TargetModuleID)
	case <-time.After(5 * time.Second):
		t.Fatal("system notification was not forwarded")
	}
	require.Equal(t, 200, request(t, s, "POST", "/blocked", "Ignore", nil).Code)
	select {
	case got := <-messages:
		t.Fatalf("forwarded a blocked topic: %s", got.notice.SourceID)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestDockgeForwardSupportsOlderOptionalFieldContract(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, exists := body["targetModuleId"]; exists {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"msg":"Invalid notification fields"}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer endpoint.Close()
	require.NoError(t, postDockgeNotice(endpoint.URL, "", dockgeNotice{SourceID: "system", Title: "test", Body: "test", Level: "info"}))
}
