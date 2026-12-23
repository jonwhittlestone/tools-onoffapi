package handlers

import "net/http"

// giphyClient looks GIFs up on Giphy and downloads them (Feature 22).
type giphyClient struct {
	key  string
	http *http.Client
}

// newGiphyClientWith uses rt for every request; tests pass a fake Giphy.
// Stub: Feature 22 commit 132 fills it in.
func newGiphyClientWith(key string, rt http.RoundTripper) *giphyClient {
	return &giphyClient{key: key, http: &http.Client{Transport: rt}}
}
