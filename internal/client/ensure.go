package client

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"

	"1503dev/trm/internal/state"
)

// Ensure makes sure a daemon is running, starting one detached if necessary.
// A start-only lock serializes concurrent clients so that only one daemon is
// launched. The daemon itself holds a separate lifetime lock.
func Ensure() error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	if err := state.Prepare(dir); err != nil {
		return err
	}
	if ping() == nil {
		return nil
	}

	lock := flock.New(filepath.Join(dir, state.StartLock))
	if err := lock.Lock(); err != nil {
		return fmt.Errorf("locking start file: %w", err)
	}
	defer lock.Unlock()

	// Another client may have started the daemon while we waited for the lock.
	if ping() == nil {
		return nil
	}

	// Any state file left here belongs to a daemon that cannot be reached.
	_ = state.Remove(dir)

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable: %w", err)
	}
	logPath := filepath.Join(dir, state.LogFile)
	if err := startDaemon(exe, logPath); err != nil {
		return fmt.Errorf("starting daemon: %w", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	lastSpawn := time.Now()
	spawns := 1
	for {
		if ping() == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for daemon (log: %s)", logPath)
		}
		// A daemon that is exiting can still hold its lifetime lock for a
		// moment, causing our first child to exit without starting. Try again
		// periodically; the lifetime lock still guarantees only one daemon.
		if spawns < 5 && time.Since(lastSpawn) > time.Second {
			_ = startDaemon(exe, logPath)
			spawns++
			lastSpawn = time.Now()
		}
		time.Sleep(25 * time.Millisecond)
	}
}
