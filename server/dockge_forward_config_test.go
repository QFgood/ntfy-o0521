package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"heckel.io/ntfy/v2/user"

	"github.com/stretchr/testify/require"
)

func TestDockgeConfigAdminHotReload(t *testing.T) {
	const endpoint = "/v1/dockge/config"
	const secret = "relay-secret-never-returned"
	relayed := make(chan dockgeNotice, 2)
	forward := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var notice dockgeNotice
		if json.NewDecoder(r.Body).Decode(&notice) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		relayed <- notice
		w.WriteHeader(http.StatusCreated)
	}))
	defer forward.Close()

	config := newTestConfigWithAuthFile(t, "")
	config.DockgeForwardURL = "http://example.invalid/original"
	config.DockgeForwardTopics = "original"
	server := newTestServer(t, config)
	require.NoError(t, server.userManager.AddUser("admin", "admin-pass", user.RoleAdmin, false))
	require.NoError(t, server.userManager.AddUser("reader", "reader-pass", user.RoleUser, false))
	authenticate := func(value string) map[string]string {
		return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(value))}
	}
	for _, method := range []string{"GET", "PUT"} {
		require.Equal(t, http.StatusForbidden, request(t, server, method, endpoint, "", nil).Code)
		require.Equal(t, http.StatusForbidden, request(t, server, method, endpoint, "", authenticate("reader:reader-pass")).Code)
	}
	admin, err := server.userManager.User("admin")
	require.NoError(t, err)
	token, err := server.userManager.CreateToken(admin.ID, "admin", time.Now().Add(time.Hour), netip.IPv4Unspecified(), false)
	require.NoError(t, err)
	original := request(t, server, "GET", endpoint, "", map[string]string{"Authorization": "Bearer " + token.Value})
	require.Equal(t, 200, original.Code)
	require.Contains(t, original.Body.String(), config.DockgeForwardURL)

	input, err := json.Marshal(dockgeForwardConfig{URL: forward.URL, Token: secret, Topics: []string{"updates"}})
	require.NoError(t, err)
	set := request(t, server, "PUT", endpoint, string(input), authenticate("admin:admin-pass"))
	require.Equal(t, 200, set.Code)
	require.NotContains(t, set.Body.String(), secret)
	require.Contains(t, set.Body.String(), `"tokenConfigured":true`)
	require.Equal(t, 400, request(t, server, "PUT", endpoint, strings.ReplaceAll(string(input), "updates", "bad/topic"), authenticate("admin:admin-pass")).Code)

	checkPublish := func(server *Server) {
		require.Equal(t, 200, request(t, server, "POST", "/excluded", "ignore", nil).Code)
		require.Equal(t, 200, request(t, server, "POST", "/updates", "reloaded", nil).Code)
		select {
		case got := <-relayed:
			require.Equal(t, "updates", got.SourceID)
			require.Equal(t, "reloaded", got.Body)
		case <-time.After(5 * time.Second):
			t.Fatal("forwarding did not use the saved configuration")
		}
	}
	checkPublish(server)
	info, err := os.Stat(filepath.Join(filepath.Dir(config.AuthFile), "dockge-forward.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	server.Stop()
	checkPublish(newTestServer(t, config))
}
