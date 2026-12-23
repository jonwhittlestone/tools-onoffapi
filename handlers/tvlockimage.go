package handlers

import "time"

// lockImageStore keeps the pictures shown on countdown locks (Feature 21),
// one re-encoded JPEG per id in dir.
type lockImageStore struct {
	dir string
}

func newLockImageStore(dir string) *lockImageStore { return &lockImageStore{dir: dir} }

// sweep deletes pictures that aren't keep and are over an hour old.
// Stub: Feature 21 commit 123 fills it in.
func (s *lockImageStore) sweep(keep string, now time.Time) {}
