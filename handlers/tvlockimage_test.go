package handlers

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Feature 21: a picture on the TV's countdown lock, with or instead of the
// purpose. The dashboard uploads it; the TV fetches it with its device token.

const imagesPath = "/machines/front-room-tv/tv/lock-images"

var lockImageID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// newPictureHandler is newMovingTVHandler that also hands back the handler,
// whose lockImages store is in a temp dir (newTVTestHandler).
func newPictureHandler(t *testing.T, at time.Time) (*MachineHandler, *http.ServeMux, *time.Time) {
	t.Helper()
	h, mux := newClockedTVHandler(t, at)
	clock := at
	h.now = func() time.Time { return clock }
	return h, mux, &clock
}

// testPNG is a w×h picture with a diagonal, so it's not all one colour.
func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, x*h/w, color.RGBA{200, 40, 40, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testJPEGWithEXIF is a small JPEG carrying an APP1 Exif segment, the way a
// phone photo carries its location.
func testJPEGWithEXIF(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 64, 48)), nil); err != nil {
		t.Fatal(err)
	}
	payload := append([]byte("Exif\x00\x00"), []byte("GPS 51.5007 N 0.1246 W")...)
	n := len(payload) + 2
	app1 := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	b := buf.Bytes()
	return append(append(append([]byte{}, b[:2]...), app1...), b[2:]...) // after SOI
}

// upload POSTs a raw image body, as the dashboard does.
func upload(t *testing.T, mux *http.ServeMux, contentType string, body []byte) (*httptest.ResponseRecorder, string) {
	t.Helper()
	req := httptest.NewRequest("POST", imagesPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var out struct {
		Image string `json:"image"`
	}
	_ = jsonUnmarshal(w.Body.Bytes(), &out)
	return w, out.Image
}

func uploaded(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	w, id := upload(t, mux, "image/png", testPNG(t, 320, 200))
	if w.Code != http.StatusCreated || !lockImageID.MatchString(id) {
		t.Fatalf("upload: want 201 and a 16-hex id, got %d %q (%s)", w.Code, id, w.Body)
	}
	return id
}

func fetch(t *testing.T, mux *http.ServeMux, id string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", imagesPath+"/"+id, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

// --- the lock screen ---

func TestLockScreen_PurposeOrImage(t *testing.T) {
	good := []tvLockScreen{
		{Kind: "countdown", Image: "0123456789abcdef", Minutes: 10},                      // picture only
		{Kind: "countdown", Purpose: "Shoes on", Image: "0123456789abcdef", Minutes: 30}, // both
	}
	for _, ls := range good {
		if err := ls.validate(); err != nil {
			t.Errorf("%+v rejected: %v", ls, err)
		}
	}
	bad := []tvLockScreen{
		{Kind: "countdown", Minutes: 10},                             // neither
		{Kind: "countdown", Purpose: "  ", Image: "", Minutes: 10},   // blank purpose, no picture
		{Kind: "countdown", Image: "../../etc/passwd", Minutes: 10},  // not an id
		{Kind: "countdown", Image: "0123456789ABCDEF", Minutes: 10},  // upper case
		{Kind: "countdown", Image: "0123456789abcdef0", Minutes: 10}, // 17 characters
	}
	for _, ls := range bad {
		if ls.validate() == nil {
			t.Errorf("want an error for %+v", ls)
		}
	}
	if err := (tvLockScreen{Kind: "countdown", Minutes: 10}).validate(); err == nil ||
		!strings.Contains(err.Error(), "purpose or a picture") {
		t.Errorf("neither: want \"…purpose or a picture\", got %v", err)
	}
}

func TestLockScreen_DefaultDropsTheImage(t *testing.T) {
	if got := (tvLockScreen{Kind: "default", Image: "0123456789abcdef"}).normal(); got != (tvLockScreen{Kind: "default"}) {
		t.Errorf("default normalised to %+v", got)
	}
}

func TestLockImage_StartWithNeitherIs400(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":{"kind":"countdown","minutes":10}}`, nil)
	if w.Code != http.StatusBadRequest || !strings.Contains(out["error"].(string), "purpose or a picture") {
		t.Errorf("want 400 \"…purpose or a picture\", got %d %v", w.Code, out)
	}
	if _, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil); st["state"] != "idle" {
		t.Errorf("a rejected start must not start anything, got %v", st["state"])
	}
}

func TestLockImage_StartWithAnUnknownImageIs400(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":{"kind":"countdown","image":"0123456789abcdef","minutes":10}}`, nil)
	if w.Code != http.StatusBadRequest {
		t.Errorf("an id that was never uploaded: want 400, got %d", w.Code)
	}
}

func TestLockImage_PictureOnlyCountdownReachesTheTV(t *testing.T) {
	_, mux, clock := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	id := uploaded(t, mux)
	body := `{"duration":"10m","lock_screen":{"kind":"countdown","image":"` + id + `","minutes":10,"audio":true}}`
	if w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", body, nil); w.Code != http.StatusOK {
		t.Fatalf("start: want 200, got %d %v", w.Code, out)
	}
	*clock = london(2026, 12, 23, 17, 11)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	ls := lockScreenOf(t, st)
	if st["state"] != "locked" || ls["kind"] != "countdown" || ls["image"] != id {
		t.Errorf("17:11: want the picture countdown, got %v", st)
	}
	if _, ok := ls["purpose"]; ok {
		t.Errorf("no purpose was given, got %v", ls["purpose"])
	}
}

func TestLockImage_BlockRefusesAnImage(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 7, 0))
	id := uploaded(t, mux)
	body := `{"purpose":"School run","start":"07:45","end":"08:15","days":[1],"enabled":true,` +
		`"lock_screen":{"kind":"countdown","purpose":"Shoes on","image":"` + id + `","minutes":30}}`
	if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", body, nil); w.Code != http.StatusBadRequest {
		t.Errorf("a block with a picture: want 400, got %d", w.Code)
	}
}

// --- upload ---

func TestLockImage_UploadTheSamePictureTwiceGivesTheSameID(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	if a, b := uploaded(t, mux), uploaded(t, mux); a != b {
		t.Errorf("the same picture: want the same id, got %s and %s", a, b)
	}
}

func TestLockImage_UploadRefusals(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	cases := []struct {
		name, ct string
		body     []byte
		want     int
	}{
		{"not an image type", "text/plain", []byte("hello"), http.StatusUnsupportedMediaType},
		{"a form, not a raw image", "multipart/form-data; boundary=x", testPNG(t, 8, 8), http.StatusUnsupportedMediaType},
		{"a gif", "image/gif", []byte("GIF89a"), http.StatusUnsupportedMediaType},
		{"over 5 MB", "image/png", make([]byte, 5<<20+1), http.StatusRequestEntityTooLarge},
		{"says png, isn't", "image/png", []byte("not really a png"), http.StatusBadRequest},
	}
	for _, c := range cases {
		if w, _ := upload(t, mux, c.ct, c.body); w.Code != c.want {
			t.Errorf("%s: want %d, got %d", c.name, c.want, w.Code)
		}
	}
}

func TestLockImage_StoredAsJPEGAtMost1280(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	w, id := upload(t, mux, "image/png", testPNG(t, 2000, 1000))
	if w.Code != http.StatusCreated {
		t.Fatalf("upload: want 201, got %d %s", w.Code, w.Body)
	}
	got := fetch(t, mux, id, nil)
	img, err := jpeg.Decode(got.Body)
	if err != nil {
		t.Fatalf("stored picture isn't a JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 1280 || b.Dy() != 640 {
		t.Errorf("2000×1000 should fit to 1280×640, got %d×%d", b.Dx(), b.Dy())
	}
	// A small picture is not blown up.
	_, small := upload(t, mux, "image/png", testPNG(t, 320, 200))
	if img, err := jpeg.Decode(fetch(t, mux, small, nil).Body); err != nil || img.Bounds().Dx() != 320 {
		t.Errorf("320×200 should stay 320 wide, got %v %v", img, err)
	}
}

func TestLockImage_EXIFIsStripped(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	w, id := upload(t, mux, "image/jpeg", testJPEGWithEXIF(t))
	if w.Code != http.StatusCreated {
		t.Fatalf("upload: want 201, got %d %s", w.Code, w.Body)
	}
	if b := fetch(t, mux, id, nil).Body.Bytes(); bytes.Contains(b, []byte("Exif")) || bytes.Contains(b, []byte("GPS")) {
		t.Errorf("the stored picture still carries EXIF data")
	}
}

// --- fetch ---

func TestLockImage_FetchForTheDashboardAndTheTV(t *testing.T) {
	_, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	id := uploaded(t, mux)
	for _, who := range []map[string]string{nil, deviceHeaders} {
		w := fetch(t, mux, id, who)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("fetch (%v): want 200 image/jpeg, got %d %q", who, w.Code, w.Header().Get("Content-Type"))
		}
		if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "private") {
			t.Errorf("an id never changes its picture: want private, immutable caching, got %q", cc)
		}
	}
	if w := fetch(t, mux, id, map[string]string{"X-Device-Token": "wrong"}); w.Code != http.StatusUnauthorized {
		t.Errorf("a wrong device token: want 401, got %d", w.Code)
	}
	for _, missing := range []string{"0123456789abcdef", "..%2F..%2Fetc%2Fpasswd", "ZZZ"} {
		if w := fetch(t, mux, missing, nil); w.Code != http.StatusNotFound {
			t.Errorf("fetch %q: want 404, got %d", missing, w.Code)
		}
	}
}

func TestDeviceDoor_LockImageGETOnly(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := RequireAuth("secret", "", inner)
	try := func(method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-Device-Token", "some-tv")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if c := try("GET", imagesPath+"/0123456789abcdef"); c != http.StatusOK {
		t.Errorf("the TV fetching its picture: want through, got %d", c)
	}
	for _, r := range [][2]string{
		{"POST", imagesPath},                         // uploading is the dashboard's
		{"GET", imagesPath},                          // no listing
		{"DELETE", imagesPath + "/0123456789abcdef"}, // no deleting
		{"GET", imagesPath + "/0123456789abcdef/x"},  // nothing below an image
	} {
		if c := try(r[0], r[1]); c != http.StatusUnauthorized {
			t.Errorf("device token on %s %s: want 401, got %d", r[0], r[1], c)
		}
	}
}

// --- clean-up ---

// age sets a stored picture's time back by d.
func age(t *testing.T, h *MachineHandler, id string, d time.Duration, now time.Time) {
	t.Helper()
	if err := os.Chtimes(filepath.Join(h.lockImages.dir, id+".jpg"), now.Add(-d), now.Add(-d)); err != nil {
		t.Fatal(err)
	}
}

func TestLockImage_SweepKeepsTheCurrentAndTheNew(t *testing.T) {
	h, mux, _ := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	now := h.now()
	current := uploaded(t, mux)
	_, old := upload(t, mux, "image/png", testPNG(t, 300, 200))
	_, fresh := upload(t, mux, "image/png", testPNG(t, 200, 300))
	age(t, h, current, 2*time.Hour, now)
	age(t, h, old, 2*time.Hour, now)
	age(t, h, fresh, 10*time.Minute, now)

	h.lockImages.sweep(current, now)

	for id, want := range map[string]int{current: 200, fresh: 200, old: 404} {
		if w := fetch(t, mux, id, nil); w.Code != want {
			t.Errorf("after the sweep %s: want %d, got %d", id, want, w.Code)
		}
	}
}

func TestLockImage_UnlockSweepsThePicture(t *testing.T) {
	h, mux, clock := newPictureHandler(t, london(2026, 12, 23, 17, 0))
	id := uploaded(t, mux)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":{"kind":"countdown","image":"`+id+`","minutes":10}}`, nil)
	*clock = london(2026, 12, 23, 19, 0)
	age(t, h, id, 2*time.Hour, *clock)
	if w := fetch(t, mux, id, deviceHeaders); w.Code != http.StatusOK {
		t.Fatalf("19:00, still locked on it: want the picture kept, got %d", w.Code)
	}
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	if w := fetch(t, mux, id, nil); w.Code != http.StatusNotFound {
		t.Errorf("after unlock: want the picture swept, got %d", w.Code)
	}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
