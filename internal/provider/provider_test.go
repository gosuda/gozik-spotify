package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gg582/gozik-spotify/internal/config"
	"github.com/gg582/gozik-spotify/internal/spotify"
	musicv1 "github.com/gg582/gozik/api/music/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testServicer(baseURL string) *MusicProviderServicer {
	return &MusicProviderServicer{
		client: spotify.NewClientWithBaseURL("test-token", baseURL),
		tokens: &config.TokenStore{
			AccessToken: "test-token",
			ExpiresAt:   time.Now().Add(time.Hour).Unix(),
		},
	}
}

func TestSearchPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("path = %q, want /search", r.URL.Path)
		}
		if got := r.URL.Query().Get("offset"); got != "20" {
			t.Errorf("offset = %q, want 20", got)
		}
		if got := r.URL.Query().Get("limit"); got != "10" {
			t.Errorf("limit = %q, want 10", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"tracks":{"items":[{"id":"track-3","name":"Third","uri":"spotify:track:track-3"}],"next":"https://api.spotify.com/v1/search?offset=30"}}`)
	}))
	defer server.Close()

	resp, err := testServicer(server.URL).Search(context.Background(), &musicv1.SearchRequest{
		Query: "test", Limit: 10, PageToken: "20", Types: []musicv1.MediaType{musicv1.MediaType_MEDIA_TYPE_TRACK},
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if resp.NextPageToken != "30" {
		t.Fatalf("next page token = %q, want 30", resp.NextPageToken)
	}
	if len(resp.Tracks) != 1 || resp.Tracks[0].Id != "spotify:track:track-3" {
		t.Fatalf("unexpected tracks: %v", resp.Tracks)
	}
}

func TestSearchLastPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"tracks":{"items":[],"next":""}}`)
	}))
	defer server.Close()

	resp, err := testServicer(server.URL).Search(context.Background(), &musicv1.SearchRequest{Query: "test"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if resp.NextPageToken != "" {
		t.Fatalf("next page token = %q, want empty", resp.NextPageToken)
	}
}

func TestUserLibraryPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/me/tracks" {
			t.Errorf("path = %q, want /me/tracks", r.URL.Path)
		}
		if got := r.URL.Query().Get("offset"); got != "40" {
			t.Errorf("offset = %q, want 40", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"items":[{"track":{"id":"track-5","name":"Fifth"}}],"next":"https://api.spotify.com/v1/me/tracks?offset=60"}`)
	}))
	defer server.Close()

	resp, err := testServicer(server.URL).GetUserLibrary(context.Background(), &musicv1.GetUserLibraryRequest{
		Limit: 20, PageToken: "40",
	})
	if err != nil {
		t.Fatalf("GetUserLibrary: %v", err)
	}
	if resp.NextPageToken != "60" {
		t.Fatalf("next page token = %q, want 60", resp.NextPageToken)
	}
	if len(resp.Tracks) != 1 || resp.Tracks[0].Title != "Fifth" {
		t.Fatalf("unexpected tracks: %v", resp.Tracks)
	}
}

func TestUserPlaylistsPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/me/playlists" {
			t.Errorf("path = %q, want /me/playlists", r.URL.Path)
		}
		if got := r.URL.Query().Get("offset"); got != "5" {
			t.Errorf("offset = %q, want 5", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"items":[{"id":"playlist-2","name":"Second"}],"next":"https://api.spotify.com/v1/me/playlists?offset=10"}`)
	}))
	defer server.Close()

	resp, err := testServicer(server.URL).GetUserPlaylists(context.Background(), &musicv1.GetUserPlaylistsRequest{
		Limit: 5, PageToken: "5",
	})
	if err != nil {
		t.Fatalf("GetUserPlaylists: %v", err)
	}
	if resp.NextPageToken != "10" {
		t.Fatalf("next page token = %q, want 10", resp.NextPageToken)
	}
}

func TestPlaylistDetailsPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/playlists/playlist-1":
			fmt.Fprint(w, `{"id":"playlist-1","name":"Playlist"}`)
		case "/playlists/playlist-1/tracks":
			if got := r.URL.Query().Get("offset"); got != "30" {
				t.Errorf("offset = %q, want 30", got)
			}
			fmt.Fprint(w, `{"items":[{"track":{"id":"track-4","name":"Fourth"}},{"track":null}],"next":"https://api.spotify.com/v1/playlists/playlist-1/tracks?offset=40"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	resp, err := testServicer(server.URL).GetPlaylistDetails(context.Background(), &musicv1.GetPlaylistDetailsRequest{
		PlaylistId: "playlist-1", Limit: 10, PageToken: "30",
	})
	if err != nil {
		t.Fatalf("GetPlaylistDetails: %v", err)
	}
	if resp.NextPageToken != "40" {
		t.Fatalf("next page token = %q, want 40", resp.NextPageToken)
	}
	if len(resp.Tracks) != 1 {
		t.Fatalf("tracks = %d, want 1", len(resp.Tracks))
	}
}

func TestInvalidPageToken(t *testing.T) {
	s := &MusicProviderServicer{}
	calls := map[string]func() error{
		"search": func() error {
			_, err := s.Search(context.Background(), &musicv1.SearchRequest{Query: "test", PageToken: "bad"})
			return err
		},
		"library": func() error {
			_, err := s.GetUserLibrary(context.Background(), &musicv1.GetUserLibraryRequest{PageToken: "-1"})
			return err
		},
		"playlists": func() error {
			_, err := s.GetUserPlaylists(context.Background(), &musicv1.GetUserPlaylistsRequest{PageToken: "bad"})
			return err
		},
		"playlist details": func() error {
			_, err := s.GetPlaylistDetails(context.Background(), &musicv1.GetPlaylistDetailsRequest{PlaylistId: "id", PageToken: "-1"})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if code := status.Code(call()); code != codes.InvalidArgument {
				t.Fatalf("code = %s, want %s", code, codes.InvalidArgument)
			}
		})
	}
}

func TestSpotifyRPCError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{name: "bad request", err: &spotify.APIError{StatusCode: 400}, want: codes.InvalidArgument},
		{name: "unauthorized", err: &spotify.APIError{StatusCode: 401}, want: codes.Unauthenticated},
		{name: "forbidden", err: &spotify.APIError{StatusCode: 403}, want: codes.PermissionDenied},
		{name: "not found", err: &spotify.APIError{StatusCode: 404}, want: codes.NotFound},
		{name: "rate limited", err: &spotify.APIError{StatusCode: 429}, want: codes.ResourceExhausted},
		{name: "server error", err: &spotify.APIError{StatusCode: 503}, want: codes.Unavailable},
		{name: "canceled", err: context.Canceled, want: codes.Canceled},
		{name: "deadline", err: context.DeadlineExceeded, want: codes.DeadlineExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code := status.Code(spotifyRPCError("request failed", tt.err)); code != tt.want {
				t.Fatalf("code = %s, want %s", code, tt.want)
			}
		})
	}
}

func TestProviderMapsSpotifyHTTPStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":{"status":403,"message":"Forbidden"}}`)
	}))
	defer server.Close()

	_, err := testServicer(server.URL).Search(context.Background(), &musicv1.SearchRequest{Query: "test"})
	if code := status.Code(err); code != codes.PermissionDenied {
		t.Fatalf("code = %s, want %s (error: %v)", code, codes.PermissionDenied, err)
	}
}
