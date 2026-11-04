package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://api.spotify.com/v1"

// APIError describes a non-successful Spotify Web API response.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("spotify status %d: %s", e.StatusCode, e.Body)
}

// Client is a thin HTTP client for the Spotify Web API.
type Client struct {
	http        *http.Client
	accessToken string
	baseURL     string
}

// NewClient creates a client from an access token.
func NewClient(token string) *Client {
	return NewClientWithBaseURL(token, baseURL)
}

// NewClientWithBaseURL creates a client with a custom Spotify API base URL.
func NewClientWithBaseURL(token, apiBaseURL string) *Client {
	return &Client{
		http:        &http.Client{Timeout: 30 * time.Second},
		accessToken: token,
		baseURL:     strings.TrimRight(apiBaseURL, "/"),
	}
}

// SetToken updates the access token used for requests.
func (c *Client) SetToken(token string) {
	c.accessToken = token
}

func (c *Client) request(ctx context.Context, method, path string, params url.Values, body io.Reader, out any) error {
	u := c.baseURL + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}

	const maxRetries = 3
	var resp *http.Response
	var err error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		var req *http.Request
		req, err = http.NewRequestWithContext(ctx, method, u, body)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err = c.http.Do(req)
		if err != nil {
			if attempt < maxRetries {
				select {
				case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
					continue
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return fmt.Errorf("spotify request: %w", err)
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			resp.Body.Close()
			if attempt < maxRetries {
				retryAfterSec := 2
				if retryHeader := resp.Header.Get("Retry-After"); retryHeader != "" {
					if seconds, parseErr := strconv.Atoi(retryHeader); parseErr == nil && seconds > 0 {
						retryAfterSec = seconds
					}
				}
				log.Printf("Spotify API rate limit (429) hit. Waiting for %d seconds before retrying...", retryAfterSec)
				select {
				case <-time.After(time.Duration(retryAfterSec) * time.Second):
					continue
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
		break
	}

	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read spotify response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return &APIError{StatusCode: resp.StatusCode, Body: string(respBody)}
	}
	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("parse spotify response: %w", err)
		}
	}
	return nil
}

// Search queries the Spotify search endpoint for the requested types.
func (c *Client) Search(ctx context.Context, query string, types []string, limit, offset int) (SearchResult, error) {
	var result SearchResult
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	params := url.Values{}
	params.Set("q", query)
	params.Set("type", strings.Join(types, ","))
	params.Set("limit", strconv.Itoa(limit))
	params.Set("offset", strconv.Itoa(offset))
	if err := c.request(ctx, http.MethodGet, "/search", params, nil, &result); err != nil {
		return result, err
	}
	return result, nil
}

// GetTrack fetches a single track by Spotify ID.
func (c *Client) GetTrack(ctx context.Context, id string) (Track, error) {
	var track Track
	if err := c.request(ctx, http.MethodGet, "/tracks/"+id, nil, nil, &track); err != nil {
		return track, err
	}
	return track, nil
}

// GetPlaylist fetches playlist metadata.
func (c *Client) GetPlaylist(ctx context.Context, id string) (Playlist, error) {
	var p Playlist
	if err := c.request(ctx, http.MethodGet, "/playlists/"+id, nil, nil, &p); err != nil {
		return p, err
	}
	return p, nil
}

// GetPlaylistTracks fetches one page of tracks inside a playlist.
func (c *Client) GetPlaylistTracks(ctx context.Context, id string, limit, offset int) (Paging[Track], error) {
	var out Paging[Track]
	if limit <= 0 {
		limit = 50
	}
	if limit > 50 {
		limit = 50
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	params.Set("offset", strconv.Itoa(offset))
	var page Paging[struct {
		Track Track `json:"track"`
	}]
	if err := c.request(ctx, http.MethodGet, "/playlists/"+id+"/tracks", params, nil, &page); err != nil {
		return out, err
	}
	for _, item := range page.Items {
		if item.Track.ID != "" {
			out.Items = append(out.Items, item.Track)
		}
	}
	out.Next = page.Next
	out.Offset = page.Offset
	out.Total = page.Total
	out.Limit = page.Limit
	return out, nil
}

// GetUserPlaylists returns one page of the current user's playlists.
func (c *Client) GetUserPlaylists(ctx context.Context, limit, offset int) (Paging[Playlist], error) {
	var page Paging[Playlist]
	if limit <= 0 {
		limit = 50
	}
	if limit > 50 {
		limit = 50
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	params.Set("offset", strconv.Itoa(offset))
	if err := c.request(ctx, http.MethodGet, "/me/playlists", params, nil, &page); err != nil {
		return page, err
	}
	return page, nil
}

// GetCurrentUser fetches the current user's profile.
func (c *Client) GetCurrentUser(ctx context.Context) (User, error) {
	var user User
	if err := c.request(ctx, http.MethodGet, "/me", nil, nil, &user); err != nil {
		return user, err
	}
	return user, nil
}

// GetUserLibrary returns one page of the current user's liked tracks.
func (c *Client) GetUserLibrary(ctx context.Context, limit, offset int) (Paging[Track], error) {
	var out Paging[Track]
	if limit <= 0 {
		limit = 50
	}
	if limit > 50 {
		limit = 50
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	params.Set("offset", strconv.Itoa(offset))
	var page Paging[struct {
		Track Track `json:"track"`
	}]
	if err := c.request(ctx, http.MethodGet, "/me/tracks", params, nil, &page); err != nil {
		return out, err
	}
	for _, item := range page.Items {
		if item.Track.ID != "" {
			out.Items = append(out.Items, item.Track)
		}
	}
	out.Next = page.Next
	out.Offset = page.Offset
	out.Total = page.Total
	out.Limit = page.Limit
	return out, nil
}
