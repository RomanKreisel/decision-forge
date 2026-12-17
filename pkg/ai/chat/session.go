package chat

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// sessionFile stores the provider session ID for the project's single persisted
// conversation. It lives next to the transcript so Clear and Settle can rotate
// it with the conversation.
const sessionFile = "session.json"

type sessionRecord struct {
	ID string `json:"id"`
}

func (s *Service) sessionPath() string {
	return filepath.Join(s.stateDir, sessionFile)
}

// sessionID returns the persisted conversation session ID, creating one when
// the file is missing or malformed. A malformed file is recoverable state: a new
// ID is generated rather than failing the run.
func (s *Service) sessionID() (string, error) {
	return ensureSessionID(s.stateDir)
}

func ensureSessionID(stateDir string) (string, error) {
	path := filepath.Join(stateDir, sessionFile)
	data, err := os.ReadFile(path)
	if err == nil {
		var record sessionRecord
		if json.Unmarshal(data, &record) == nil && validSessionID(record.ID) {
			return record.ID, nil
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("read chat session: %w", err)
	}
	id := newSessionID()
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return "", fmt.Errorf("create chat state directory: %w", err)
	}
	payload, err := json.Marshal(sessionRecord{ID: id})
	if err != nil {
		return "", fmt.Errorf("marshal chat session: %w", err)
	}
	if err := fsutil.WriteFileAtomic(path, append(payload, '\n'), 0o644); err != nil {
		return "", fmt.Errorf("write chat session: %w", err)
	}
	return id, nil
}

func newSessionID() string {
	return "ses_" + strings.ReplaceAll(uuid.New().String(), "-", "")
}

func validSessionID(id string) bool {
	return strings.HasPrefix(id, "ses_") && len(id) > len("ses_")
}
