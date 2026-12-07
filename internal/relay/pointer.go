package relay

import (
	"fmt"
	"slices"
	"strings"
)

// Pointer is the line Tracks types into an agent's pane when msgs came
// for it: how many, from whom, and the command that reads them, never
// the messages themselves. It starts with a digit, so it can't switch
// an agent's input to a shell or slash command, and holds nothing but a
// count and handles. No messages need no pointer: "".
func Pointer(msgs []Message) string {
	return pointer(msgs, "run `tracks relay read`")
}

// TrainPointer is Pointer for a plugin train, which runs no commands and
// reads its relay with the relay_read tool.
func TrainPointer(msgs []Message) string {
	how := "read it with the `relay_read` tool"
	if len(msgs) > 1 {
		how = "read them with the `relay_read` tool"
	}
	return pointer(msgs, how)
}

func pointer(msgs []Message, how string) string {
	if len(msgs) == 0 {
		return ""
	}
	var from []string
	for _, m := range msgs {
		h := "@" + m.From
		if !slices.Contains(from, h) {
			from = append(from, h)
		}
	}
	count := "1 message"
	if len(msgs) != 1 {
		count = fmt.Sprintf("%d messages", len(msgs))
	}
	if len(from) == 1 {
		return count + " from " + from[0] + " on the relay: " + how + "."
	}
	return count + " on the relay, from " + and(from) + ": " + how + "."
}

// and lists items as people do: a, b and c.
func and(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
