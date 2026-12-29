package computer

import (
	"fmt"
	"testing"
)

func TestCodexCommandsAreCountedWhileTheyRun(t *testing.T) {
	t.Parallel()
	commands := &codexCommands{}
	call := func(minute int, name, callId, arguments string) {
		commands.readLine(fmt.Appendf(nil, `{"timestamp":"2026-01-02T10:%02d:00Z","type":"response_item","payload":{"type":"function_call","name":%q,"call_id":%q,"arguments":%q}}`, minute, name, callId, arguments))
	}
	answer := func(callId, text string) {
		commands.readLine(fmt.Appendf(nil, `{"timestamp":"2026-01-02T10:30:00Z","type":"response_item","payload":{"type":"function_call_output","call_id":%q,"output":[{"type":"input_text","text":%q}]}}`, callId, text))
	}
	expect := func(when string, count, oldestMinute int) {
		t.Helper()
		running, oldestAt := commands.running()
		if running != count || (count > 0 && oldestAt.Minute() != oldestMinute) {
			t.Fatalf("%s: %d commands, the oldest at %v", when, running, oldestAt)
		}
	}
	call(1, "exec", "one", "")
	call(2, "exec", "two", "")
	expect("two called", 2, 1)
	answer("two", "Script completed\nWall time 1 seconds\nOutput:\nScript running with")
	expect("one answered", 1, 1)
	answer("one", "Script running with cell ID g1:7\nWall time 10 seconds")
	expect("one goes on", 1, 1)
	call(3, "wait", "three", `{"cell_id":"g1:7","yield_time_ms":1000}`)
	answer("three", "Script running with cell ID g1:7\nWall time 20 seconds")
	expect("still on", 1, 1)
	call(4, "wait", "four", `{"cell_id":"g1:7"}`)
	answer("four", "Script completed\nWall time 30 seconds")
	expect("it ended", 0, 0)
	call(5, "exec_command", "five", "{}")
	answer("five", "Wall time: 1 seconds\nProcess running with session ID 42")
	call(6, "write_stdin", "six", `{"session_id":42}`)
	expect("a session that is waited for", 1, 5)
	answer("six", "Process exited with code 0")
	expect("it exited", 0, 0)
	call(7, "exec", "seven", "")
	commands.readLine([]byte(`{"timestamp":"2026-01-02T10:40:00Z","type":"event_msg","payload":{"type":"task_complete"}}`))
	expect("the turn is over", 0, 0)
}
