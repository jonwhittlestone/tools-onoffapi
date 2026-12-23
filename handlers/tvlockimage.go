package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "image/png" // decoders the upload accepts, registered with image.Decode

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Feature 21: a picture on the TV's countdown lock. The dashboard uploads it,
// the server re-encodes it, and the TV fetches it with its device token.

const (
	lockImageMaxBytes = 5 << 20 // 5 MB, before the server shrinks it
	lockImageMaxSide  = 1280    // stored pictures fit 1280 × 1280
	lockImageKeepFor  = time.Hour
)

var lockImageIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// lockImageTypes are the raw bodies the upload accepts. A form isn't one of
// them: the dashboard sends the image itself.
var lockImageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// lockImageStore keeps the pictures shown on countdown locks, one
// re-encoded JPEG per id in dir.
type lockImageStore struct {
	dir string
}

func newLockImageStore(dir string) *lockImageStore { return &lockImageStore{dir: dir} }

func (s *lockImageStore) path(id string) string { return filepath.Join(s.dir, id+".jpg") }

// has reports whether id is a well-formed id with a stored picture.
func (s *lockImageStore) has(id string) bool {
	if !lockImageIDPattern.MatchString(id) {
		return false
	}
	_, err := os.Stat(s.path(id))
	return err == nil
}

// put decodes src, scales it to fit lockImageMaxSide (never up) and stores it
// as a JPEG. Only pixels survive the round trip, so EXIF data is gone. The id
// is from the stored bytes: the same picture gets the same id.
func (s *lockImageStore) put(src image.Image) (string, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > lockImageMaxSide {
		w, h = max(1, w*lockImageMaxSide/long), max(1, h*lockImageMaxSide/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
		return "", err
	}
	sum := sha256.Sum256(buf.Bytes())
	id := hex.EncodeToString(sum[:8])
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.dir, ".upload-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	return id, os.Rename(tmp.Name(), s.path(id)) // whole file or nothing
}

// sweep deletes pictures that aren't in keep and are over an hour old. The
// hour lets a just-uploaded picture wait for Start to be pressed.
func (s *lockImageStore) sweep(now time.Time, keep ...string) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	kept := map[string]bool{}
	for _, id := range keep {
		kept[id] = true
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".jpg")
		if !ok || !lockImageIDPattern.MatchString(id) || kept[id] {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(now.Add(-lockImageKeepFor)) {
			os.Remove(s.path(id)) //nolint:errcheck
		}
	}
}

// sweepLockImages runs the sweep, keeping every TV's current picture.
func (h *MachineHandler) sweepLockImages(now time.Time) {
	var keep []string
	for _, m := range h.store.GetAll() {
		if !m.HasTVScreentime {
			continue
		}
		if ls := h.tvStore.get(m.ID, now).LockScreen; ls != nil && ls.Image != "" {
			keep = append(keep, ls.Image)
		}
	}
	h.lockImages.sweep(now, keep...)
}

// uploadLockImage handles POST /machines/{id}/tv/lock-images: a raw
// image/jpeg, png or webp body of up to 5 MB. Replies 201 {"image": id}.
func (h *MachineHandler) uploadLockImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.tvMachine(w, r); !ok {
		return
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !lockImageTypes[mt] {
		writeError(w, http.StatusUnsupportedMediaType, "send the image itself as image/jpeg, image/png or image/webp")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, lockImageMaxBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read the image")
		return
	}
	if len(body) > lockImageMaxBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "the image is over 5 MB")
		return
	}
	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, "that isn't an image this server can read")
		return
	}
	id, err := h.lockImages.put(src)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not store the image")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"image": id})
}

// getLockImage handles GET /machines/{id}/tv/lock-images/{img}, for the
// dashboard's preview (API key) and the TV (its device token). An id never
// changes its picture, so it can be cached for good.
func (h *MachineHandler) getLockImage(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	if r.Header.Get("X-Device-Token") != "" && !h.deviceAuthed(w, r, m) {
		return
	}
	id := r.PathValue("img")
	if !h.lockImages.has(id) {
		writeError(w, http.StatusNotFound, "no such picture")
		return
	}
	b, err := os.ReadFile(h.lockImages.path(id))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such picture")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.WriteHeader(http.StatusOK)
	w.Write(b) //nolint:errcheck
}
