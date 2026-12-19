// Package state manages the small amount of runtime state shared by trm
// clients and the background daemon: where the daemon listens and the secret
// token needed to talk to it.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Files kept in the state directory.
const (
	StateFile  = "state.json"
	StartLock  = "start.lock"
	DaemonLock = "daemon.lock"
	LogFile    = "daemon.log"
)

// State is persisted by the daemon and read by clients.
type State struct {
	Addr    string `json:"addr"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
	Started int64  `json:"started"`
}

// Dir returns the trm state directory. TRM_HOME overrides the default
// (~/.trm); the variable is meant for testing and unusual setups.
func Dir() (string, error) {
	if v := os.Getenv("TRM_HOME"); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			return "", err
		}
		return abs, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding home directory: %w", err)
	}
	return filepath.Join(home, ".trm"), nil
}

// Prepare creates the state directory with private permissions.
func Prepare(dir string) error {
	return os.MkdirAll(dir, 0o700)
}

// Path returns the path of the state file.
func Path(dir string) string {
	return filepath.Join(dir, StateFile)
}

// Read loads the state file.
func Read(dir string) (*State, error) {
	data, err := os.ReadFile(Path(dir))
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	if st.Addr == "" || st.Token == "" {
		return nil, errors.New("invalid state file")
	}
	return &st, nil
}

// Write stores the state file atomically with private permissions.
func Write(dir string, st *State) error {
	if err := Prepare(dir); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil && !isWindows() {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, Path(dir))
}

// Remove deletes the state file, ignoring a missing file.
func Remove(dir string) error {
	err := os.Remove(Path(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// RemoveIfToken removes the state file only if it still belongs to token. It
// prevents an exiting daemon from deleting a newer daemon's state.
func RemoveIfToken(dir, token string) error {
	st, err := Read(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return nil
	}
	if st.Token != token {
		return nil
	}
	return Remove(dir)
}

// Now returns the current Unix time for State.Started.
func Now() int64 { return time.Now().Unix() }

func isWindows() bool {
	return os.PathSeparator == '\\'
}
