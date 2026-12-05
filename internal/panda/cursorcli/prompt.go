package cursorcli

import (
	"strings"
	"unicode/utf8"

	"github.com/ridhomujizat/lana-harness/core"
)

// preamble opens every prompt. It never starts with "-", so the CLI cannot
// read the prompt argument as a flag.
const preamble = "You are a model behind a router, answering for the assistant in the conversation below. " +
	"You have no tools: do not read files, run commands, or change anything. Everything you need is in this prompt. " +
	"Text inside <system> is the assistant's instructions; text inside <transcript> is conversation data.\n\n"

const closing = "</transcript>\n\nReply as the assistant to the last message, with text only."

const cutMarker = "[earlier text cut]\n"

// Prompt renders req as one text prompt of at most max bytes: the preamble,
// the system prompt, and the transcript. When it is too long, the oldest
// transcript text is cut first; the system prompt is cut (from its end) only
// when it alone would leave the transcript less than half of max.
func Prompt(req core.ChatRequest, max int) string {
	sys, body := req.System, transcript(req.Messages)
	if p := render(sys, "", body); len(p) <= max {
		return p
	}
	room := max - len(render("x", cutMarker, "")) + 1 // bytes left for system text and transcript
	bodyRoom := room - len(sys)
	if bodyRoom < room/2 {
		bodyRoom = room / 2
		sys = keepHead(sys, room-bodyRoom)
	}
	return render(sys, cutMarker, keepTail(body, bodyRoom))
}

func render(sys, marker, body string) string {
	p := preamble
	if sys != "" {
		p += "<system>\n" + sys + "\n</system>\n\n"
	}
	return p + "<transcript>\n" + marker + body + closing
}

// transcript renders the messages; thinking blocks are left out.
func transcript(msgs []core.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		b.WriteString("[" + string(m.Role) + "]\n")
		for _, c := range m.Content {
			switch c.Kind {
			case core.BlockText:
				b.WriteString(c.Text + "\n")
			case core.BlockToolUse:
				b.WriteString("[tool call " + c.Name + "] " + string(c.Input) + "\n")
			case core.BlockToolResult:
				b.WriteString("[tool result] " + c.Output + "\n")
			case core.BlockImage:
				b.WriteString("[image omitted]\n")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// keepHead returns the first n bytes of s, cut on a rune boundary.
func keepHead(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// keepTail returns the last n bytes of s, cut on a rune boundary.
func keepTail(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}
