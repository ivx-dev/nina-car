// nina-car-try: one deed of an installed plugin, asked of Nina's running core on the device, from her model's call to
// what became of it. It stands in for her model: it types a line on her panel, answers with the call of a tool, and
// reads in her log who judged it, that the plugin was called, and how it ended. No key, no microphone, no network, and
// nothing of her voice is tried.
//
//	nina-car-try -setup -home DIR            writes a dialogue config whose mind is this program (before she starts)
//	nina-car-try -home DIR -sock PATH        the try; exit 0 when the deed ended as -want says
//	nina-car-try -sock PATH -ask "WORDS"     no stand-in: the words typed to her own model (it needs her key and the
//	                                         network, or a model of the stand's), and what she calls and says (ask.go);
//	                                         with -json every event of her stream, one JSON line each
//	nina-car-try -sock PATH -watch 60s       her cards (her event "card") and the tools she calls, as her panel's
//	                                         stream tells them, one JSON line each (ask.go)
//	nina-car-try -sock PATH -do "ACTION ARG" one action of her panel: "choice_answer {"card":..,"generation":..,"option":"yes"}"
//
// A deed held for the person's yes: a call that gives no words of theirs (-args '{"evidence": ""}', a key -args gives
// is kept) is the interpreter's reading alone, and her rules hold it and ask (her card); -want refused -says "Held for the person's yes"
// (until nina-core cbdf60a the answer began "Not done yet", and she said that to the person).
//
// Static with CGO_ENABLED=0, so that it runs in a guest as it is.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

func main() {
	home := flag.String("home", "", "her home (nina-car-core -home)")
	sock := flag.String("sock", "/run/nina/core.sock", "her panel's socket")
	listen := flag.String("listen", "127.0.0.1:18990", "where this program is her model; the same in both calls")
	setup := flag.Bool("setup", false, "write her dialogue config, and nothing else; refused when she has one")
	line := flag.String("line", "play Radio Paradise", "what the person types")
	tool := flag.String("tool", "radio_play", "the tool her model then calls")
	args := flag.String("args", `{"station":"Radio Paradise"}`, "with these arguments")
	turnWas := flag.String("act", "request", "what the stand-in says the line was (her dialogue gate's act: request, question, …), "+
		"with the line as the person's words; empty: it names nothing, and her gate refuses the call")
	want := flag.String("want", "confirmed", "how it must end: confirmed, failed, unknown, refused (then the plugin must not be called), or ok (a question, such as radio_now)")
	says := flag.String("says", "", "words that must be in what her model is told, or in how the deed ended")
	wait := flag.Duration("wait", 20*time.Second, "for all of it")
	words := flag.String("ask", "", "type these words to her own model, and print what she calls and says")
	quiet := flag.Duration("quiet", 3*time.Second, "-ask: how long after her last words it ends")
	asJSON := flag.Bool("json", false, "-ask: every event of her panel's stream as it came, one JSON line each ({\"at\": seconds, \"event\": …}), for a program to read (ivx-testing sitl/)")
	do := flag.String("do", "", "one action of her panel, and nothing else: \"mic on\", \"new_conversation\"")
	watch := flag.Duration("watch", 0, "print every card of hers on her panel's stream (her event \"card\") and every tool she calls, as JSON, for this long")
	flag.Parse()
	if *watch > 0 {
		if err := watchCards(*sock, *watch); err != nil {
			fmt.Println("FAIL", err)
			os.Exit(1)
		}
		return
	}
	if *do != "" {
		if err := act(*sock, *do); err != nil {
			fmt.Println("FAIL", err)
			os.Exit(1)
		}
		return
	}
	if *words != "" {
		if err := ask(*sock, *words, *wait, *quiet, *asJSON); err != nil {
			fmt.Println("FAIL", err)
			os.Exit(1)
		}
		return
	}
	if *home == "" {
		fmt.Fprintln(os.Stderr, "nina-car-try: -home is needed")
		os.Exit(2)
	}
	var err error
	if *setup {
		err = writeConfig(*home, *listen)
	} else {
		err = try(*home, *sock, *listen, *line, *tool, *args, *turnWas, *want, *says, *wait)
	}
	if err != nil {
		fmt.Println("FAIL", err)
		os.Exit(1)
	}
}

func writeConfig(home, listen string) error {
	f := filepath.Join(home, ".config", "nina-car", "dialogue.yaml")
	if _, err := os.Stat(f); err == nil {
		return fmt.Errorf("%s is there: this is for a home of its own", f)
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(`# written by nina-car-try: her model is that program, not Gemini
charter: charter.md
models:
  mind: openai:try
  mind_url: http://`+listen+`/v1
audio: {device: none, ref: -1}
dialog: {start_asleep: false, wake: {mode: cloud}}
prefs: {mic: false, voice: false}
plugins: {web: {enabled: true, addr: ""}}
`), 0o600)
}

// mind is her model for one line: it calls the tool once, and has one word for everything else.
type mind struct {
	mu               sync.Mutex
	line, tool, args string
	act              string // what the stand-in says the turn was; "": it names nothing, as a model that forgot would
	system           string
	declared, asked  bool
	answer           string // what the call gave her
}

func (m *mind) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name       string `json:"name"`
				Parameters struct {
					Properties map[string]any `json:"properties"`
				} `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	json.NewDecoder(r.Body).Decode(&q)
	m.mu.Lock()
	defer m.mu.Unlock()
	hers := false
	for _, x := range q.Messages {
		s, _ := x.Content.(string)
		switch {
		case x.Role == "system" && m.system == "":
			m.system = s
		case x.Role == "user" && strings.Contains(s, m.line):
			hers = true
		case x.Role == "tool" && m.asked:
			m.answer = s
		}
	}
	args := m.args
	for _, t := range q.Tools {
		if t.Function.Name == m.tool {
			m.declared = true
			args = m.gated(t.Function.Parameters.Properties)
		}
	}
	msg, end := map[string]any{"role": "assistant", "content": "All right."}, "stop"
	if hers && !m.asked {
		m.asked, end = true, "tool_calls"
		msg = map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": "c1", "type": "function",
			"function": map[string]any{"name": m.tool, "arguments": args}}}}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg, "finish_reason": end}}})
}

// gated: the call's arguments with what her dialogue gate asks of every call, where the tool's declaration has it and
// -args does not: the act (-act), whom the line was said to (her), and the line itself as the person's words.
func (m *mind) gated(declared map[string]any) string {
	var a map[string]any
	if m.act == "" || json.Unmarshal([]byte(m.args), &a) != nil {
		return m.args
	}
	if a == nil {
		a = map[string]any{}
	}
	for name, v := range map[string]any{"act": m.act, "said_to": "you", "evidence": m.line} {
		if _, has := a[name]; !has && declared[name] != nil {
			a[name] = v
		}
	}
	b, _ := json.Marshal(a)
	return string(b)
}

func try(home, sock, listen, line, tool, args, act, want, says string, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	m := &mind{line: line, tool: tool, args: args, act: act}
	l, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: m}
	go srv.Serve(l)
	defer srv.Close()

	path := filepath.Join(home, ".local", "share", "nina-car", "log.db")
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("she has not run in this home: %w", err)
	}
	log, err := nlog.Open(path)
	if err != nil {
		return err
	}
	defer log.Close()
	var from int64
	if err := log.Read(ctx, 0, func(e nlog.Event) error { from = e.Seq; return nil }); err != nil {
		return err
	}
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer cc.Close()
	began := time.Now()
	if _, err := panelv1.NewPanelClient(cc).Do(ctx, &panelv1.Action{Action: "type", Arg: line}, grpc.WaitForReady(true)); err != nil {
		return fmt.Errorf("her panel at %s: %w", sock, err)
	}

	var judged, called, later, ended string
	read := func() error {
		return log.Read(ctx, from, func(e nlog.Event) error {
			from = e.Seq
			if !strings.HasPrefix(e.Kind, "package-") && e.Kind != "plugin_call" {
				return nil
			}
			fmt.Printf("%6d ms  %s %s\n", time.Since(began).Milliseconds(), e.Kind, e.Data)
			switch e.Kind {
			case "package-call":
				judged = string(e.Data)
			case "plugin_call":
				called = string(e.Data)
			case "package-carry-later":
				var d struct{ Status string }
				json.Unmarshal(e.Data, &d)
				later, ended = d.Status, string(e.Data)
			}
			return nil
		})
	}
	last := ""
	for last == "" {
		if ctx.Err() != nil {
			m.mu.Lock()
			defer m.mu.Unlock()
			return fmt.Errorf("nothing came of it in %v: her model was asked %v, has the tool %v, was answered %q", wait, m.asked, m.declared, m.answer)
		}
		m.mu.Lock()
		answer := m.answer
		m.mu.Unlock()
		if err := read(); err != nil && ctx.Err() == nil { // after the answer: what led to it is in her log by then
			return err
		}
		if answer != "" {
			var a struct{ Status string }
			json.Unmarshal([]byte(answer), &a)
			switch a.Status {
			case "sent", "unknown":
				last = later // its end comes by itself
			case "done":
				last = "confirmed"
			default:
				last = a.Status
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	fmt.Printf("the tool declared to her: %v\nwhat is plugged in, in her prompt: %v\nher model was told: %s\n",
		m.declared, strings.Contains(m.system, "# What is plugged in"), m.answer)
	switch {
	case last != want:
		return fmt.Errorf("it ended as %q, not %q", last, want)
	case !strings.Contains(m.answer+ended, says):
		return fmt.Errorf("%q was not said", says)
	case want == "refused" && called != "":
		return fmt.Errorf("refused, and called all the same: %s", called)
	case want != "refused" && want != "ok" && (judged == "" || called == ""):
		return fmt.Errorf("judged %q, called %q", judged, called)
	case !m.declared || !strings.Contains(m.system, "# What is plugged in"):
		return fmt.Errorf("the tool or the plugin's part is not hers")
	}
	fmt.Printf("PASS %s: %s\n", tool, last)
	return nil
}
