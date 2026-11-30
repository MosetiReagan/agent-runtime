package protocol

import (
	"encoding/json"
	"errors"
)

type ExecutionEvent struct {
	Type      string `json:"type"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	State     string `json:"state"`
	ExitCode  *int   `json:"exit_code"`
	Truncated *bool  `json:"truncated"`
	Error     string `json:"error,omitempty"`
}

func DecodeExecutionEvent(data []byte) (ExecutionEvent, error) {
	var event ExecutionEvent
	var fields map[string]json.RawMessage
	if len(data) > MaxBody || json.Unmarshal(data, &fields) != nil || json.Unmarshal(data, &event) != nil {
		return event, errors.New("invalid execution stream event")
	}
	switch event.Type {
	case "output":
		if fields["stdout"] == nil && fields["stderr"] == nil {
			break
		}
		for _, key := range []string{"stdout", "stderr"} {
			if value, ok := fields[key]; ok && (len(value) == 0 || value[0] != '"') {
				return event, errors.New("invalid execution output")
			}
		}
		return event, nil
	case "exit":
		if (event.State == "COMPLETED" || event.State == "CANCELLED") && event.ExitCode != nil && event.Truncated != nil {
			return event, nil
		}
	}
	return event, errors.New("invalid execution stream event")
}
