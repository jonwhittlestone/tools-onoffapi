package handlers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Feature 22: an animated GIF from Giphy on the countdown lock. The dashboard
// searches Giphy itself and sends the server a Giphy id; the server asks Giphy
// for it (rating g), downloads the first rendition under 5 MB from Giphy's own
// hosts, and stores it as received.

const giphyID = "xT9IgG50Fb7Mi0prBC"

// fakeGiphy stands in for api.giphy.com and its media hosts. Every request
// the client makes goes through RoundTrip, so nothing leaves the machine.
type fakeGiphy struct {
	gifs      map[string]string // giphy id → the "images" JSON object
	media     map[string][]byte // host+path → file
	redirects map[string]string // host+path → Location
	asked     []string          // every URL requested
}

func (f *fakeGiphy) RoundTrip(r *http.Request) (*http.Response, error) {
	f.asked = append(f.asked, r.URL.String())
	reply := func(code int, body []byte) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, Request: r}, nil
	}
	if r.URL.Host == "api.giphy.com" && strings.HasPrefix(r.URL.Path, "/v1/gifs/") {
		images, ok := f.gifs[strings.TrimPrefix(r.URL.Path, "/v1/gifs/")]
		if !ok {
			return reply(404, []byte(`{"data":[],"meta":{"status":404}}`))
		}
		return reply(200, []byte(`{"data":{"id":"x","images":`+images+`},"meta":{"status":200}}`))
	}
	if loc, ok := f.redirects[r.URL.Host+r.URL.Path]; ok {
		res, _ := reply(http.StatusFound, nil)
		res.Header.Set("Location", loc)
		return res, nil
	}
	if b, ok := f.media[r.URL.Host+r.URL.Path]; ok {
		return reply(200, b)
	}
	return reply(404, nil)
}

// testGIF is a two-frame animated GIF, w×h.
func testGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	g := &gif.GIF{}
	for i, c := range []color.Color{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}} {
		f := image.NewPaletted(image.Rect(0, 0, w, h), palette.Plan9)
		for x := 0; x < w; x++ {
			f.Set(x, (x+i)%h, c)
		}
		g.Image, g.Delay = append(g.Image, f), append(g.Delay, 10)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testAnimatedWebP is the header of an animated WebP: RIFF, WEBP, a VP8X chunk
// with the animation flag and the canvas size, then an ANIM chunk.
func testAnimatedWebP(w, h int) []byte {
	vp8x := make([]byte, 10)
	vp8x[0] = 0x02 // animation
	put24 := func(b []byte, v int) { b[0], b[1], b[2] = byte(v), byte(v>>8), byte(v>>16) }
	put24(vp8x[4:], w-1)
	put24(vp8x[7:], h-1)
	chunk := func(name string, data []byte) []byte {
		out := append([]byte(name), binary.LittleEndian.AppendUint32(nil, uint32(len(data)))...)
		return append(out, data...)
	}
	body := append([]byte("WEBP"), chunk("VP8X", vp8x)...)
	body = append(body, chunk("ANIM", make([]byte, 6))...)
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

// images builds Giphy's "images" object from rendition → fields.
func images(r map[string]map[string]string) string {
	b, _ := json.Marshal(r)
	return string(b)
}

const (
	originalWebP = "media1.giphy.com/media/abc/giphy.webp"
	mediumGIF    = "media2.giphy.com/media/abc/giphy-downsized-medium.gif"
	fixedWebP    = "media3.giphy.com/media/abc/200.webp"
)

func newGiphyHandler(t *testing.T, f *fakeGiphy) (*MachineHandler, *http.ServeMux) {
	t.Helper()
	h, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	h.giphy = newGiphyClientWith("test-giphy-key", f)
	return h, mux
}

// allThree has every rendition, the original small enough.
func allThree(t *testing.T) *fakeGiphy {
	return &fakeGiphy{
		gifs: map[string]string{giphyID: images(map[string]map[string]string{
			"original":         {"webp": "https://" + originalWebP, "webp_size": "40000", "width": "480", "height": "270"},
			"downsized_medium": {"url": "https://" + mediumGIF, "size": "90000"},
			"fixed_height":     {"webp": "https://" + fixedWebP, "webp_size": "20000"},
		})},
		media: map[string][]byte{
			originalWebP: testAnimatedWebP(480, 270),
			mediumGIF:    testGIF(t, 320, 180),
			fixedWebP:    testAnimatedWebP(356, 200),
		},
	}
}

func importGiphy(t *testing.T, mux *http.ServeMux, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	return tvDo(t, mux, "POST", imagesPath, body, map[string]string{"Content-Type": "application/json"})
}

// --- the key for the dashboard's search ---

func TestGiphy_KeyForTheDashboard(t *testing.T) {
	_, mux := newGiphyHandler(t, &fakeGiphy{})
	w, out := tvDo(t, mux, "GET", "/giphy/key", "", nil)
	if w.Code != http.StatusOK || out["key"] != "test-giphy-key" {
		t.Errorf("want 200 with the key, got %d %v", w.Code, out)
	}
	h, mux2, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	h.giphy = nil
	if w, _ := tvDo(t, mux2, "GET", "/giphy/key", "", nil); w.Code != http.StatusNotFound {
		t.Errorf("no GIPHY_API_KEY: want 404 (the dashboard hides 🔍 GIPHY), got %d", w.Code)
	}
}

func TestGiphy_KeyIsBehindTheAPIKeyOnly(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := RequireAuth("secret", "kindle", inner)
	for _, hdr := range []map[string]string{nil, {"X-Device-Token": "some-tv"}, {"X-Automations-Token": "kindle"}, {"X-API-Key": "wrong"}} {
		req := httptest.NewRequest("GET", "/giphy/key", nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("GET /giphy/key with %v: want 401, got %d", hdr, w.Code)
		}
	}
	// The dashboard's script of the same name is a static file, open to all.
	js := httptest.NewRecorder()
	h.ServeHTTP(js, httptest.NewRequest("GET", "/giphy.js", nil))
	if js.Code != http.StatusOK {
		t.Errorf("GET /giphy.js: want the static file, open, got %d", js.Code)
	}
	req := httptest.NewRequest("GET", "/giphy/key", nil)
	req.Header.Set("X-API-Key", "secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("with the API key: want through, got %d", w.Code)
	}
}

// --- importing a GIF by its Giphy id ---

func TestGiphy_ImportTakesTheOriginalWebPAndAsksForRatingG(t *testing.T) {
	f := allThree(t)
	_, mux := newGiphyHandler(t, f)
	w, out := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	if w.Code != http.StatusCreated || !lockImageID.MatchString(fmt.Sprint(out["image"])) || out["animated"] != true {
		t.Fatalf("want 201 with an id and animated, got %d %v", w.Code, out)
	}
	if len(f.asked) == 0 || !strings.Contains(f.asked[0], "/v1/gifs/"+giphyID) ||
		!strings.Contains(f.asked[0], "rating=g") || !strings.Contains(f.asked[0], "api_key=test-giphy-key") {
		t.Errorf("want the id looked up with rating g and the key, asked %v", f.asked)
	}
	got := fetch(t, mux, out["image"].(string), deviceHeaders)
	if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "image/webp" ||
		!bytes.Equal(got.Body.Bytes(), testAnimatedWebP(480, 270)) {
		t.Errorf("want the original WebP as received, as image/webp; got %d %q", got.Code, got.Header().Get("Content-Type"))
	}
}

func TestGiphy_ImportFallsBackBySize(t *testing.T) {
	f := allThree(t)
	f.gifs[giphyID] = strings.Replace(f.gifs[giphyID], `"40000"`, fmt.Sprintf(`"%d"`, 6<<20), 1) // original too big
	_, mux := newGiphyHandler(t, f)
	_, out := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	if got := fetch(t, mux, fmt.Sprint(out["image"]), nil); got.Header().Get("Content-Type") != "image/gif" {
		t.Errorf("original over 5 MB: want downsized_medium's GIF, got %q", got.Header().Get("Content-Type"))
	}

	f2 := allThree(t)
	f2.gifs[giphyID] = images(map[string]map[string]string{
		"original":         {"webp": "https://" + originalWebP, "webp_size": fmt.Sprint(6 << 20)},
		"downsized_medium": {"url": "https://" + mediumGIF, "size": fmt.Sprint(6 << 20)},
		"fixed_height":     {"webp": "https://" + fixedWebP, "webp_size": "20000"},
	})
	_, mux2 := newGiphyHandler(t, f2)
	_, out2 := importGiphy(t, mux2, `{"giphy":"`+giphyID+`"}`)
	if got := fetch(t, mux2, fmt.Sprint(out2["image"]), nil); !bytes.Equal(got.Body.Bytes(), testAnimatedWebP(356, 200)) {
		t.Errorf("both over 5 MB: want fixed_height's WebP")
	}

	f3 := allThree(t)
	f3.gifs[giphyID] = images(map[string]map[string]string{
		"original": {"webp": "https://" + originalWebP, "webp_size": fmt.Sprint(6 << 20)},
	})
	_, mux3 := newGiphyHandler(t, f3)
	if w, _ := importGiphy(t, mux3, `{"giphy":"`+giphyID+`"}`); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("nothing under 5 MB: want 422, got %d", w.Code)
	}
}

func TestGiphy_TheSameGIFGetsTheSameID(t *testing.T) {
	_, mux := newGiphyHandler(t, allThree(t))
	_, a := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	_, b := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	if a["image"] == nil || a["image"] != b["image"] {
		t.Errorf("want the same id twice, got %v and %v", a["image"], b["image"])
	}
}

func TestGiphy_ImportRefusals(t *testing.T) {
	evil := allThree(t)
	evil.gifs[giphyID] = images(map[string]map[string]string{
		"original": {"webp": "https://169.254.169.254/latest/meta-data", "webp_size": "100"},
	})
	notAnImage := allThree(t)
	notAnImage.media[originalWebP] = []byte("<html>surprise</html>")
	plainHTTP := allThree(t)
	plainHTTP.gifs[giphyID] = strings.Replace(plainHTTP.gifs[giphyID], "https://"+originalWebP, "http://"+originalWebP, 1)
	lookalike := allThree(t)
	lookalike.gifs[giphyID] = strings.Replace(lookalike.gifs[giphyID], "https://"+originalWebP, "https://media1.giphy.com.evil.example/x.webp", 1)

	redirected := allThree(t)
	redirected.redirects = map[string]string{originalWebP: "https://169.254.169.254/latest/meta-data"}

	cases := []struct {
		name string
		f    *fakeGiphy
		body string
		want int
	}{
		{"a path, not an id", allThree(t), `{"giphy":"../../v1/x"}`, http.StatusBadRequest},
		{"an empty id", allThree(t), `{"giphy":""}`, http.StatusBadRequest},
		{"a URL instead of an id", allThree(t), `{"giphy":"https://media1.giphy.com/x.gif"}`, http.StatusBadRequest},
		{"not JSON", allThree(t), `giphy`, http.StatusBadRequest},
		{"unknown to Giphy, or above rating g", allThree(t), `{"giphy":"nope123"}`, http.StatusNotFound},
		{"Giphy points somewhere else", evil, `{"giphy":"` + giphyID + `"}`, http.StatusBadGateway},
		{"plain http", plainHTTP, `{"giphy":"` + giphyID + `"}`, http.StatusBadGateway},
		{"a lookalike host", lookalike, `{"giphy":"` + giphyID + `"}`, http.StatusBadGateway},
		{"the file isn't a GIF or WebP", notAnImage, `{"giphy":"` + giphyID + `"}`, http.StatusBadGateway},
		{"Giphy redirects off Giphy", redirected, `{"giphy":"` + giphyID + `"}`, http.StatusBadGateway},
	}
	for _, c := range cases {
		_, mux := newGiphyHandler(t, c.f)
		if w, out := importGiphy(t, mux, c.body); w.Code != c.want {
			t.Errorf("%s: want %d, got %d %v", c.name, c.want, w.Code, out)
		}
		for _, u := range c.f.asked {
			if strings.Contains(u, "169.254") || strings.Contains(u, "evil.example") || strings.HasPrefix(u, "http://") {
				t.Errorf("%s: must not fetch %s", c.name, u)
			}
		}
	}

	h, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	h.giphy = nil
	if w, _ := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`); w.Code != http.StatusServiceUnavailable {
		t.Errorf("no GIPHY_API_KEY: want 503, got %d", w.Code)
	}
}

// --- on the lock screen ---

func TestGiphy_TheLockScreenSaysAnimated(t *testing.T) {
	_, mux := newGiphyHandler(t, allThree(t))
	_, out := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	id := fmt.Sprint(out["image"])
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":{"kind":"countdown","image":"`+id+`","minutes":10}}`, nil)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if ls := lockScreenOf(t, st); ls["image"] != id || ls["animated"] != true {
		t.Errorf("a Giphy GIF: want animated, got %v", ls)
	}

	still := uploaded(t, mux) // a JPEG, whatever the dashboard claims
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":{"kind":"countdown","image":"`+still+`","animated":true,"minutes":10}}`, nil)
	_, st = tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if ls := lockScreenOf(t, st); ls["image"] != still || ls["animated"] != nil {
		t.Errorf("a still picture: want no animated flag, got %v", ls)
	}
}

func TestGiphy_TheSweepTakesGIFsToo(t *testing.T) {
	h, mux := newGiphyHandler(t, allThree(t))
	_, out := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	id := fmt.Sprint(out["image"])
	files, _ := filepath.Glob(filepath.Join(h.lockImages.dir, id+".*"))
	if len(files) != 1 {
		t.Fatalf("want one stored file for %s, got %v", id, files)
	}
	now := h.now()
	if err := chtimes(files[0], now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	h.lockImages.sweep(now)
	if w := fetch(t, mux, id, nil); w.Code != http.StatusNotFound {
		t.Errorf("an old GIF nobody shows: want swept, got %d", w.Code)
	}
}

// chtimes sets a stored file's time, as age does for a .jpg.
func chtimes(path string, t time.Time) error { return os.Chtimes(path, t, t) }

// failingGiphy fails every request the way a TLS or network error does: Go's
// *url.Error, whose text includes the URL, api_key and all.
type failingGiphy struct{}

func (failingGiphy) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("tls: failed to verify certificate: x509: certificate signed by unknown authority")
}

// The key must never come back in an error reply, nor anything of the URL.
func TestGiphy_AnErrorNeverRepeatsTheKey(t *testing.T) {
	h, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	h.giphy = newGiphyClientWith("test-giphy-key", failingGiphy{})
	w, _ := importGiphy(t, mux, `{"giphy":"`+giphyID+`"}`)
	if w.Code != http.StatusBadGateway {
		t.Errorf("Giphy unreachable: want 502, got %d", w.Code)
	}
	if body := w.Body.String(); strings.Contains(body, "test-giphy-key") || strings.Contains(body, "api_key") || strings.Contains(body, "api.giphy.com") {
		t.Errorf("the error reply gives away the request: %s", body)
	}
}
