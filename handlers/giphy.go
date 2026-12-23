package handlers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/gif"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/webp"
)

// Feature 22: an animated GIF from Giphy on the countdown lock. The dashboard
// searches Giphy itself (Giphy requires search from the client) and sends the
// server a Giphy id. The server asks Giphy for that id at rating g, downloads
// the first rendition under 5 MB from Giphy's own hosts, and stores it as
// received: a public GIF carries no location data, and re-encoding an
// animation is a lot of code for nothing.

const (
	giphyAPI        = "https://api.giphy.com/v1/gifs/"
	giphyMaxBytes   = lockImageMaxBytes
	giphyMaxSide    = 2000
	giphyRating     = "g" // the TVs are the children's
	giphyBodyMaxLen = 1 << 10
)

var (
	giphyIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,40}$`)

	errGiphyNotFound = errors.New("Giphy has no such GIF at rating g")
	errGiphyTooBig   = errors.New("Giphy has no version of that GIF under 5 MB")
	errGiphyUpstream = errors.New("Giphy sent something we can't use")
)

// giphyClient looks GIFs up on Giphy and downloads them.
type giphyClient struct {
	key  string
	http *http.Client
}

// newGiphyClient is nil without a key: the dashboard then hides 🔍 GIPHY.
func newGiphyClient(key string) *giphyClient {
	if key == "" {
		return nil
	}
	return newGiphyClientWith(key, nil)
}

// newGiphyClientWith uses rt for every request; tests pass a fake Giphy.
func newGiphyClientWith(key string, rt http.RoundTripper) *giphyClient {
	return &giphyClient{key: key, http: &http.Client{Transport: rt, Timeout: 15 * time.Second, CheckRedirect: giphyRedirect}}
}

// giphyRedirect refuses a redirect off Giphy before it's followed, so a
// redirect can't make the server request any other address.
func giphyRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !giphyHost(req.URL) {
		return fmt.Errorf("%w: redirected off Giphy", errGiphyUpstream)
	}
	return nil
}

type giphyRendition struct {
	URL      string `json:"url"`
	Size     string `json:"size"`
	WebP     string `json:"webp"`
	WebPSize string `json:"webp_size"`
}

// fetch returns the GIF with Giphy id: its bytes and "gif" or "webp".
func (c *giphyClient) fetch(id string) ([]byte, string, error) {
	images, err := c.images(id)
	if err != nil {
		return nil, "", err
	}
	u, err := pickRendition(images)
	if err != nil {
		return nil, "", err
	}
	b, err := c.download(u)
	if err != nil {
		return nil, "", err
	}
	ext, err := animationExt(b)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", errGiphyUpstream, err)
	}
	return b, ext, nil
}

// images is GET /v1/gifs/{id}?rating=g's data.images. A GIF rated above g
// comes back with an empty data array.
func (c *giphyClient) images(id string) (map[string]giphyRendition, error) {
	q := url.Values{"api_key": {c.key}, "rating": {giphyRating}}
	res, err := c.http.Get(giphyAPI + id + "?" + q.Encode())
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errGiphyUpstream, withoutURL(err))
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errGiphyNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", errGiphyUpstream, res.StatusCode)
	}
	var reply struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&reply); err != nil {
		return nil, fmt.Errorf("%w: %v", errGiphyUpstream, err)
	}
	if len(reply.Data) == 0 || reply.Data[0] == '[' {
		return nil, errGiphyNotFound
	}
	var data struct {
		Images map[string]giphyRendition `json:"images"`
	}
	if err := json.Unmarshal(reply.Data, &data); err != nil {
		return nil, fmt.Errorf("%w: %v", errGiphyUpstream, err)
	}
	return data.Images, nil
}

// pickRendition is the first of these under 5 MB: the full-size animated WebP
// (smallest for its size), a GIF of at most 5 MB, then a 200 px WebP.
func pickRendition(images map[string]giphyRendition) (string, error) {
	for _, c := range []struct{ url, size string }{
		{images["original"].WebP, images["original"].WebPSize},
		{images["downsized_medium"].URL, images["downsized_medium"].Size},
		{images["fixed_height"].WebP, images["fixed_height"].WebPSize},
	} {
		if n, err := strconv.Atoi(c.size); c.url != "" && err == nil && n > 0 && n <= giphyMaxBytes {
			return c.url, nil
		}
	}
	return "", errGiphyTooBig
}

// withoutURL is err without the URL that Go's *url.Error puts in its text:
// the lookup's URL carries the api_key.
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// giphyHost reports whether u is https on giphy.com or one of its subdomains.
// Giphy said where the file is, but nothing else is ever fetched.
func giphyHost(u *url.URL) bool {
	h := u.Hostname()
	return u.Scheme == "https" && (h == "giphy.com" || strings.HasSuffix(h, ".giphy.com"))
}

func (c *giphyClient) download(raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || !giphyHost(u) {
		return nil, fmt.Errorf("%w: not a Giphy address", errGiphyUpstream)
	}
	res, err := c.http.Get(u.String())
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errGiphyUpstream, withoutURL(err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", errGiphyUpstream, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, giphyMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errGiphyUpstream, err)
	}
	if len(b) > giphyMaxBytes {
		return nil, errGiphyTooBig
	}
	return b, nil
}

// animationExt checks b is a GIF or WebP the TV can play, no bigger than
// 2000 px on its long side, and says which.
func animationExt(b []byte) (string, error) {
	var w, h int
	var ext string
	switch {
	case bytes.HasPrefix(b, []byte("GIF8")):
		cfg, err := gif.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return "", err
		}
		w, h, ext = cfg.Width, cfg.Height, "gif"
	case len(b) >= 30 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		if string(b[12:16]) == "VP8X" { // extended: the canvas size is in the header
			w = int(b[24]) | int(b[25])<<8 | int(b[26])<<16 + 1
			h = int(b[27]) | int(b[28])<<8 | int(b[29])<<16 + 1
			if binary.LittleEndian.Uint32(b[16:20]) < 10 {
				return "", errors.New("short VP8X chunk")
			}
		} else {
			cfg, err := webp.DecodeConfig(bytes.NewReader(b))
			if err != nil {
				return "", err
			}
			w, h = cfg.Width, cfg.Height
		}
		ext = "webp"
	default:
		return "", errors.New("not a GIF or WebP")
	}
	if w <= 0 || h <= 0 || max(w, h) > giphyMaxSide {
		return "", fmt.Errorf("%d×%d is outside 1–%d px", w, h, giphyMaxSide)
	}
	return ext, nil
}

// giphyKey handles GET /giphy/key: the key for the dashboard's own search.
// Giphy keys are client keys; this only keeps it out of the page source.
func (h *MachineHandler) giphyKey(w http.ResponseWriter, r *http.Request) {
	if h.giphy == nil {
		writeError(w, http.StatusNotFound, "GIPHY_API_KEY is not set")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": h.giphy.key})
}

// importGiphy is POST /machines/{id}/tv/lock-images with {"giphy": id}.
func (h *MachineHandler) importGiphy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Giphy string `json:"giphy"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, giphyBodyMaxLen)).Decode(&req); err != nil || !giphyIDPattern.MatchString(req.Giphy) {
		writeError(w, http.StatusBadRequest, `send {"giphy": "<a Giphy id>"}`)
		return
	}
	if h.giphy == nil {
		writeError(w, http.StatusServiceUnavailable, "GIPHY_API_KEY is not set")
		return
	}
	b, ext, err := h.giphy.fetch(req.Giphy)
	switch {
	case errors.Is(err, errGiphyNotFound):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, errGiphyTooBig):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil:
		log.Printf("giphy %s: %v", req.Giphy, err) // the detail stays in the server log
		writeError(w, http.StatusBadGateway, "Giphy couldn't be reached, or sent something we can't use")
		return
	}
	id, err := h.lockImages.write(b, ext)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not store the GIF")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"image": id, "animated": true})
}
