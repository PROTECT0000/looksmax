package agent

import (
	"looksmax/internal/httpx"
)

// SSEEmitter adapts Runner.Run events to Server-Sent Events: `event: <type>` + JSON data, as documented
// in docs/API.md (coach). The runner emits run_started, text_delta, tool_started, tool_finished,
// action_proposed, card and safety; the HTTP handler sends message_done (after persisting the messages)
// and error itself. Write errors (client gone) are ignored; the run notices via ctx cancellation.
func SSEEmitter(sse *httpx.SSE) func(Event) {
	return func(ev Event) {
		data := ev.Data
		if data == nil {
			data = struct{}{}
		}
		_ = sse.Send(string(ev.Type), data)
	}
}
