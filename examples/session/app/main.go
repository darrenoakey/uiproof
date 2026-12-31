// Command app is the runnable session component. It drives the same transitions
// the proof checks, with real concurrent requests that stay held until told to
// answer. A held request is never cancelled, so obsolete replies do arrive.
package main

import (
	"bufio"
	"fmt"
	"html"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/darrenoakey/uiproof/async"
)

const help = `commands:
  press            open or collapse the row
  open SUBJECT     show progress for a subject, such as task or EGM
  release N        answer request N
  fail N           fail request N
  quit`

func main() {
	fmt.Println(help)
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// session owns both components. Only the goroutine in run touches it.
type session struct {
	out     io.Writer
	row     async.Disclosure[string]
	panel   async.Panel[string, string]
	held    map[int]chan string // a problem, or empty for success
	sent    int
	replies chan func()
}

func run(in io.Reader, out io.Writer) error {
	s := &session{out: out, held: map[int]chan string{}, replies: make(chan func())}
	lines := bufio.NewScanner(in)
	for lines.Scan() {
		verb, rest, _ := strings.Cut(strings.TrimSpace(lines.Text()), " ")
		fmt.Fprintf(out, "> %s\n", strings.TrimSpace(lines.Text()))
		switch {
		case verb == "press":
			var effects []async.Effect[async.DisclosureView[string]]
			s.row, effects = s.row.Toggle()
			perform(s, effects, rowHTML, "row children", func(r async.Reply[string]) {
				var effects []async.Effect[async.DisclosureView[string]]
				s.row, effects = s.row.Reply(r)
				perform(s, effects, rowHTML, "", nil)
			})
		case verb == "open" && rest != "":
			var effects []async.Effect[async.PanelView[string, string]]
			s.panel, effects = s.panel.Select(rest)
			perform(s, effects, panelHTML, rest+" progress", func(r async.Reply[string]) {
				var effects []async.Effect[async.PanelView[string, string]]
				s.panel, effects = s.panel.Reply(r)
				perform(s, effects, panelHTML, "", nil)
			})
		case verb == "release" || verb == "fail":
			n, err := strconv.Atoi(rest)
			gate := s.held[n]
			if err != nil || gate == nil {
				fmt.Fprintf(out, "no held request %q\n", rest)
				continue
			}
			delete(s.held, n)
			problem := ""
			if verb == "fail" {
				problem = "unavailable"
			}
			gate <- problem
			(<-s.replies)()
		case verb == "quit":
			return nil
		default:
			fmt.Fprintln(out, help)
		}
	}
	return lines.Err()
}

// perform is the host's half of the contract: effects happen in order.
func perform[V any](s *session, effects []async.Effect[V], draw func(V) string, what string, land func(async.Reply[string])) {
	if len(effects) == 0 {
		fmt.Fprintln(s.out, "  (nothing committed)")
	}
	for _, effect := range effects {
		switch effect.Kind {
		case async.Commit:
			fmt.Fprintf(s.out, "  commit  %s\n", draw(effect.View))
		case async.Fetch:
			s.sent++
			n, gate := s.sent, make(chan string)
			s.held[n] = gate
			fmt.Fprintf(s.out, "  request %d for %s (generation %d) is held\n", n, what, effect.Generation)
			go func() {
				reply := async.Reply[string]{Generation: effect.Generation, Problem: <-gate}
				if reply.Problem == "" {
					reply.Value = fmt.Sprintf("%s from request %d", what, n)
				}
				s.replies <- func() { land(reply) }
			}()
		default:
			panic(fmt.Sprintf("unknown effect %v", effect.Kind))
		}
	}
}

func rowHTML(v async.DisclosureView[string]) string {
	button := fmt.Sprintf(`<button aria-expanded="%t" aria-busy="%t">Activity</button>`, v.Expanded, v.Content.Busy)
	if !v.Expanded {
		return button
	}
	return button + `<div class="hierarchy-body">` + contentHTML(v.Content, "Loading child activity…") + `</div>`
}

func panelHTML(v async.PanelView[string, string]) string {
	return fmt.Sprintf(`<section aria-label="%s progress" aria-busy="%t">%s</section>`,
		html.EscapeString(v.Selected), v.Content.Busy, contentHTML(v.Content, "Loading progress…"))
}

func contentHTML(c async.Content[string], loading string) string {
	switch {
	case c.Busy:
		return `<div role="status">` + loading + `</div>`
	case c.Loaded:
		return `<div>` + html.EscapeString(c.Value) + `</div>`
	case c.Problem != "":
		return `<div role="alert">` + html.EscapeString(c.Problem) + `</div>`
	}
	return ""
}
