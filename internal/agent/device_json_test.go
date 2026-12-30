package agent

import (
	"encoding/json"
	"testing"
)

func TestDeviceSuccessWireName(test *testing.T) {
	for _, example := range []struct {
		name    string
		encoded string
		decode  func([]byte) (bool, []byte, error)
	}{
		{
			name:    "message",
			encoded: `{"type":"result","id":7,"ok":true}`,
			decode: func(encoded []byte) (bool, []byte, error) {
				var message deviceMessage
				err := json.Unmarshal(encoded, &message)
				if err != nil {
					return false, nil, err
				}
				reencoded, err := json.Marshal(message)
				return message.IsSuccessful, reencoded, err
			},
		},
		{
			name:    "answer",
			encoded: `{"ok":true}`,
			decode: func(encoded []byte) (bool, []byte, error) {
				var answer deviceAnswer
				err := json.Unmarshal(encoded, &answer)
				if err != nil {
					return false, nil, err
				}
				reencoded, err := json.Marshal(answer)
				return answer.IsSuccessful, reencoded, err
			},
		},
	} {
		test.Run(example.name, func(test *testing.T) {
			isSuccessful, reencoded, err := example.decode([]byte(example.encoded))
			if err != nil {
				test.Fatal(err)
			}
			if !isSuccessful || string(reencoded) != example.encoded {
				test.Fatalf("decoded success %t, encoded %s", isSuccessful, reencoded)
			}
		})
	}
}
