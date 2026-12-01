package edge

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// State is the connector's only local memory: how far each (company, kind)
// has been synced. A watermark advances only after the server acknowledged
// the batch, so a crash at any point means "re-send", never "skip".
type State struct {
	path       string
	Cycles     int                         `json:"cycles"`
	Watermarks map[string]map[string]int64 `json:"watermarks"` // companyGUID -> kind -> AlterID
}

func LoadState(path string) (*State, error) {
	s := &State{path: path, Watermarks: map[string]map[string]int64{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Watermarks == nil {
		s.Watermarks = map[string]map[string]int64{}
	}
	return s, nil
}

func (s *State) Watermark(company, kind string) int64 { return s.Watermarks[company][kind] }

func (s *State) SetWatermark(company, kind string, v int64) {
	if s.Watermarks[company] == nil {
		s.Watermarks[company] = map[string]int64{}
	}
	s.Watermarks[company][kind] = v
}

// Save writes atomically (temp file + fsync + rename) with owner-only perms.
func (s *State) Save() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
