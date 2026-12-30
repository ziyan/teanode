package computer

import (
	"encoding/json"
	"testing"
)

func TestComputerSuccessWireName(test *testing.T) {
	encoded := []byte(`{"type":"result","id":7,"ok":true}`)
	var message message
	if err := json.Unmarshal(encoded, &message); err != nil {
		test.Fatal(err)
	}
	if !message.IsSuccessful {
		test.Fatal("the result was not successful")
	}
	reencoded, err := json.Marshal(message)
	if err != nil {
		test.Fatal(err)
	}
	if string(reencoded) != string(encoded) {
		test.Fatalf("encoded %s", reencoded)
	}
}
