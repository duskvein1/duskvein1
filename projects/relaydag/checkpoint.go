package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type checkpoint struct {
	Version int             `json:"version"`
	Plan    string          `json:"plan"`
	Done    map[string]bool `json:"done"`
}

func lockState(path string) (*os.File, error) {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot acquire checkpoint lock: %w", err)
	}
	return f, nil
}

func readState(path, fingerprint string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]bool), nil
	}
	if err != nil {
		return nil, err
	}
	var c checkpoint
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	if c.Version != 1 || c.Plan != fingerprint || c.Done == nil {
		return nil, fmt.Errorf("incompatible checkpoint: use a fresh -state path for a new plan")
	}
	return c.Done, nil
}

func writeState(path, fingerprint string, done map[string]bool) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".relaydag-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(checkpoint{1, fingerprint, done}); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
