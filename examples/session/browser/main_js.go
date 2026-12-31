// Command browser is the synthetic browser host of the row. It performs the
// effects of the same transitions the proof checks, on a real DOM with real
// requests. It never cancels a request, so late replies do arrive.
package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"syscall/js"

	"github.com/darrenoakey/uiproof/async"
)

// resource is the row's key. Every opening asks for this same resource.
const resource = "/children?row=activity"

type view = async.DisclosureView[string]

// row is the host. Its lock is never held while waiting.
type row struct {
	lock             sync.Mutex
	state            async.Disclosure[string]
	button, children js.Value
	origin           string
}

func main() {
	document := js.Global().Get("document")
	r := &row{
		button:   document.Call("getElementById", "row"),
		children: document.Call("getElementById", "children"),
		origin:   js.Global().Get("location").Get("origin").String(),
	}
	r.button.Call("addEventListener", "click", js.FuncOf(func(js.Value, []js.Value) any {
		r.lock.Lock()
		defer r.lock.Unlock()
		var effects []async.Effect[view]
		r.state, effects = r.state.Toggle()
		r.perform(effects)
		return nil
	}))
	r.button.Set("disabled", false)
	select {}
}

// perform is the host's half of the contract: effects happen in order.
func (r *row) perform(effects []async.Effect[view]) {
	for _, effect := range effects {
		switch effect.Kind {
		case async.Commit:
			r.render(effect.View)
		case async.Fetch:
			go r.fetch(effect.Generation)
		default:
			panic("unknown effect")
		}
	}
}

// fetch asks for the children. The response stays open, and every line of it is
// one delivery of the reply, so the server can hold it or deliver it twice.
func (r *row) fetch(generation int64) {
	response, err := http.Get(r.origin + resource)
	if err != nil {
		r.deliver(async.Reply[string]{Generation: generation, Problem: err.Error()})
		return
	}
	defer response.Body.Close()
	for lines := json.NewDecoder(response.Body); ; {
		reply := async.Reply[string]{Generation: generation}
		if err := lines.Decode(&reply.Value); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			reply.Problem = err.Error()
		}
		r.deliver(reply)
		if reply.Problem != "" {
			return
		}
	}
}

// deliver hands a reply to the component, then announces that it was handled.
// The announcement says nothing about the outcome: the lane reads that itself.
func (r *row) deliver(reply async.Reply[string]) {
	r.lock.Lock()
	defer r.lock.Unlock()
	var effects []async.Effect[view]
	r.state, effects = r.state.Reply(reply)
	r.perform(effects)
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("uiproof-delivered"))
}

func (r *row) render(v view) {
	r.button.Call("setAttribute", "aria-expanded", v.Expanded)
	r.button.Call("setAttribute", "aria-busy", v.Content.Busy)
	r.children.Set("hidden", !v.Expanded)
	r.children.Call("replaceChildren")
	switch {
	case v.Content.Busy:
		r.add("status", "Loading child activity…")
	case v.Content.Loaded:
		r.add("listitem", v.Content.Value)
	case v.Content.Problem != "":
		r.add("alert", v.Content.Problem)
	}
}

func (r *row) add(role, text string) {
	line := js.Global().Get("document").Call("createElement", "div")
	line.Call("setAttribute", "role", role)
	line.Set("textContent", text)
	r.children.Call("append", line)
}
