package service

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"flows/model"
)

type StateStore struct {
	filePath string
}

func NewStateStore(filePath string) *StateStore {
	return &StateStore{filePath: filePath}
}

func (s *StateStore) Save(state *model.BotState) error {
	state.LastSavedAt = time.Now().Unix()

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("gagal serialisasi state: %w", err)
	}

	tmpFile := s.filePath + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return fmt.Errorf("gagal tulis file tmp: %w", err)
	}

	if err := os.Rename(tmpFile, s.filePath); err != nil {
		return fmt.Errorf("gagal rename file: %w", err)
	}

	return nil
}

func (s *StateStore) Load() (*model.BotState, error) {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return nil, fmt.Errorf("gagal baca state file: %w", err)
	}

	state := model.NewBotState()
	if err := json.Unmarshal(data, state); err != nil {
		return nil, fmt.Errorf("gagal deserialisasi state: %w", err)
	}

	return state, nil
}

func (s *StateStore) Exists() bool {
	_, err := os.Stat(s.filePath)
	return err == nil
}
