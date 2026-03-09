package fetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Response struct {
	URL        string
	StatusCode int
	Header     http.Header
	Body       []byte
}

type Client struct {
	httpClient *http.Client
	userAgent  string
}

func New(timeout time.Duration, userAgent string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
		userAgent:  userAgent,
	}
}

func (c *Client) HTTPClient() *http.Client {
	return c.httpClient
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if c.userAgent != "" && req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	return c.httpClient.Do(req)
}

func (c *Client) Get(ctx context.Context, rawURL string) (Response, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
		if err != nil {
			return Response{}, err
		}
		resp, err := c.Do(req)
		if err != nil {
			lastErr = err
			if attempt < 2 {
				time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
				continue
			}
			return Response{}, err
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		closeErr := resp.Body.Close()
		if readErr != nil {
			return Response{}, readErr
		}
		if closeErr != nil {
			return Response{}, closeErr
		}
		if resp.StatusCode >= 500 && attempt < 2 {
			lastErr = fmt.Errorf("status %d", resp.StatusCode)
			time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
			continue
		}
		return Response{
			URL:        resp.Request.URL.String(),
			StatusCode: resp.StatusCode,
			Header:     resp.Header.Clone(),
			Body:       body,
		}, nil
	}
	if lastErr != nil {
		return Response{}, lastErr
	}
	return Response{}, fmt.Errorf("unreachable")
}
