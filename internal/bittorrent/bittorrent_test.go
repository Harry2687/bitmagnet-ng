package bittorrent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type staticNameLookup map[protocol.ID]string

func (m staticNameLookup) LookupTorrentNames(
	_ context.Context,
	hashes []protocol.ID,
) (map[protocol.ID]string, error) {
	out := make(map[protocol.ID]string, len(hashes))

	for _, h := range hashes {
		if name, ok := m[h]; ok {
			out[h] = name
		}
	}

	return out, nil
}

func TestQBittorrentLoginAddAndReauth(t *testing.T) {
	t.Parallel()

	loginCalls := 0
	addCalls := 0

	var lastForm url.Values

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			loginCalls++

			bodyBytes, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			form, err := url.ParseQuery(string(bodyBytes))
			require.NoError(t, err)
			assert.Equal(t, "admin", form.Get("username"))
			assert.Equal(t, "secret", form.Get("password"))

			h := make(http.Header)
			h.Add("Set-Cookie", "SID=session-abc; Path=/")

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("Ok.")),
				Header:     h,
			}, nil
		case "/api/v2/torrents/add":
			addCalls++
			// Simulate expired cookie on the first add call to verify automatic re-auth retry.
			if addCalls == 1 {
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Body:       io.NopCloser(bytes.NewBufferString("Forbidden")),
					Header:     make(http.Header),
				}, nil
			}

			bodyBytes, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			lastForm, err = url.ParseQuery(string(bodyBytes))
			require.NoError(t, err)

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("Ok.")),
				Header:     make(http.Header),
			}, nil
		case "/api/v2/app/version":
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("v5.0.3")),
				Header:     make(http.Header),
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewBufferString("not found")),
				Header:     make(http.Header),
			}, nil
		}
	})

	hash, err := protocol.ParseID("0123456789abcdef0123456789abcdef01234567")
	require.NoError(t, err)

	cfg := NewDefaultConfig()
	cfg.QBittorrent = QBittorrentConfig{
		Enabled:  true,
		URL:      "http://qbittorrent.local:8080",
		Username: "admin",
		Password: "secret",
		Category: "movies",
		SavePath: "/downloads/movies",
		Paused:   true,
	}

	svc := NewService(cfg, staticNameLookup{hash: "Example Movie"}, transport)
	ctx := context.Background()

	testRes, err := svc.TestClient(ctx, ClientIDQBittorrent)
	require.NoError(t, err)
	assert.True(t, testRes.OK)
	assert.Equal(t, "v5.0.3", testRes.Version)

	sendRes, err := svc.SendTorrents(ctx, SendInput{
		ClientID:   ClientIDQBittorrent,
		InfoHashes: []protocol.ID{hash},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, sendRes.Sent)
	assert.Equal(t, 0, sendRes.Failed)
	assert.Equal(t, 2, loginCalls)
	assert.Equal(t, 2, addCalls)
	assert.Contains(t, lastForm.Get("urls"), "xt=urn:btih:0123456789abcdef0123456789abcdef01234567")
	assert.Equal(t, "movies", lastForm.Get("category"))
	assert.Equal(t, "/downloads/movies", lastForm.Get("savepath"))
	assert.Equal(t, "true", lastForm.Get("paused"))
}

func TestQBittorrentLoginAcceptsNoContentAndRejectsFails(t *testing.T) {
	t.Parallel()

	hash, err := protocol.ParseID("0123456789abcdef0123456789abcdef01234567")
	require.NoError(t, err)

	cfg := NewDefaultConfig()
	cfg.QBittorrent = QBittorrentConfig{
		Enabled:  true,
		URL:      "http://qbittorrent.local:8080",
		Username: "admin",
		Password: "secret",
	}

	t.Run("accepts HTTP 204 No Content from subnet whitelist", func(t *testing.T) {
		t.Parallel()

		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				return &http.Response{
					StatusCode: http.StatusNoContent,
					Body:       io.NopCloser(bytes.NewBuffer(nil)),
					Header:     make(http.Header),
				}, nil
			case "/api/v2/app/version":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString("v5.1.0")),
					Header:     make(http.Header),
				}, nil
			case "/api/v2/torrents/add":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString("Ok.")),
					Header:     make(http.Header),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(bytes.NewBufferString("not found")),
					Header:     make(http.Header),
				}, nil
			}
		})

		svc := NewService(cfg, staticNameLookup{hash: "Example Movie"}, transport)
		ctx := context.Background()

		testRes, testErr := svc.TestClient(ctx, ClientIDQBittorrent)
		require.NoError(t, testErr)
		assert.True(t, testRes.OK)
		assert.Equal(t, "v5.1.0", testRes.Version)

		sendRes, sendErr := svc.SendTorrents(ctx, SendInput{
			ClientID:   ClientIDQBittorrent,
			InfoHashes: []protocol.ID{hash},
		})
		require.NoError(t, sendErr)
		assert.Equal(t, 1, sendRes.Sent)
		assert.Equal(t, 0, sendRes.Failed)
	})

	t.Run("still rejects HTTP 200 Fails", func(t *testing.T) {
		t.Parallel()

		transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("Fails.")),
				Header:     make(http.Header),
			}, nil
		})

		svc := NewService(cfg, nil, transport)
		testRes, testErr := svc.TestClient(context.Background(), ClientIDQBittorrent)
		require.NoError(t, testErr)
		assert.False(t, testRes.OK)
		assert.Contains(t, testRes.Error, "HTTP 200")
	})
}

func TestTransmissionHandshakeAndAdd(t *testing.T) {
	t.Parallel()

	rpcCalls := 0

	var lastMethod string

	var lastArgs map[string]any

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rpcCalls++

		assert.Equal(t, "/transmission/rpc", r.URL.Path)

		user, pass, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "truser", user)
		assert.Equal(t, "trpass", pass)

		if r.Header.Get(transmissionSessionHeader) != "tok-409" {
			h := make(http.Header)
			h.Set(transmissionSessionHeader, "tok-409")

			return &http.Response{
				StatusCode: http.StatusConflict,
				Body:       io.NopCloser(bytes.NewBufferString("409 Conflict")),
				Header:     h,
			}, nil
		}

		var reqBody transmissionRPCRequest

		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		lastMethod = reqBody.Method
		lastArgs = reqBody.Arguments

		var respPayload string
		if reqBody.Method == "session-get" {
			respPayload = `{"result":"success","arguments":{"version":"4.0.6"}}`
		} else {
			respPayload = `{"result":"success","arguments":{"torrent-added":{"id":1}}}`
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewBufferString(respPayload)),
			Header:     make(http.Header),
		}, nil
	})

	hash, err := protocol.ParseID("fedcba9876543210fedcba9876543210fedcba98")
	require.NoError(t, err)

	cfg := NewDefaultConfig()
	cfg.Transmission = TransmissionConfig{
		Enabled:     true,
		URL:         "http://transmission.local:9091",
		Username:    "truser",
		Password:    "trpass",
		DownloadDir: "/data/torrents",
		Paused:      false,
	}

	svc := NewService(cfg, staticNameLookup{hash: "Linux ISO"}, transport)
	ctx := context.Background()

	testRes, err := svc.TestClient(ctx, ClientIDTransmission)
	require.NoError(t, err)
	assert.True(t, testRes.OK)
	assert.Equal(t, "4.0.6", testRes.Version)
	assert.Equal(t, 2, rpcCalls) // 409 handshake + retry

	pausedOverride := true
	sendRes, err := svc.SendTorrents(ctx, SendInput{
		ClientID:   ClientIDTransmission,
		InfoHashes: []protocol.ID{hash},
		Paused:     &pausedOverride,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, sendRes.Sent)
	assert.Equal(t, 0, sendRes.Failed)
	assert.Equal(t, "torrent-add", lastMethod)
	assert.Equal(t, "/data/torrents", lastArgs["download-dir"])
	assert.Equal(t, true, lastArgs["paused"])
}
