package sourceproof

// This adapter is for the reviewed pure-Go engine with isolated afterEvaluate
// queues and native execution-span instrumentation. It runs the original
// pinned proof modules and bound application source, not browser substitutes.
import (
	"context"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	_ "time/tzdata" // pinned zones available without host timezone files

	quickjs "github.com/darrenoakey/uiproof-quickjs"
	"github.com/darrenoakey/uiproof-quickjs/stdlib"
)

// PinnedModule is a byte-exact reviewed module from the validated vendor
// ledger or the consumer's separately pinned local specification.
type PinnedModule struct {
	Text, SHA256 string
}

type NativeCaseInput struct {
	SpecFile   string
	BinderFile string
	Files      map[string]PinnedModule
	Source     Source
	Modules    map[string]Source
	Case       string
	Strict     bool
	Edit       *Edit
	Limits     SearchLimits
	// A higher-level independently verified producer clock pin, never a
	// caller self-attestation. Unqualified Date reads are refusals.
	clock            *time.Time
	clockZone        *time.Location
	clockProfileOnly bool
	pinned           *CommittedProof
	mutantName       string
	skipCoverage     bool
	directoryInput   bool
}

// These ranges are genuine native interpreter evidence. They must not be
// promoted into the final source-proof coverage receipt until the engine's
// full range catalog has passed producer differential conformance.
type NativeCoverageRange struct {
	File, Kind                             string
	ScriptID, FunctionID, Slot             int
	FunctionStart, FunctionEnd, Start, End int
	Count                                  uint64
}

type NativeEvidence struct {
	Search   SearchResult
	Reached  map[string]int
	Bound    map[string]BoundReceipt
	Coverage []NativeCoverageRange
	// True means a known missing range or event was detected. False is
	// necessary but not sufficient for full producer coverage parity.
	CoverageIncomplete   bool
	RawCatalogIncomplete bool
	// Only true for a named committed-spec mutation and matching actual violation.
	MutationRefused         bool
	Unexecuted              []string
	CoverageProjectionError string
	units                   map[string]BoundUnit
	coverageText            map[string]string
}

// NativeCase executes one real scenario and optional named source mutant.
// The result is evidence, not a publishable proof receipt or signed verdict.
type nativeSession struct {
	host   *nativeHost
	ctor   quickjs.Value
	cancel context.CancelFunc
	rt     *quickjs.Runtime
}

func (s *nativeSession) close() { s.rt.Close(); s.cancel() }

func normalizeNativeInput(in NativeCaseInput) NativeCaseInput {
	if in.pinned != nil {
		in.SpecFile, in.BinderFile = in.pinned.spec, in.pinned.binder
		in.Files, in.Source, in.Modules, in.Edit = in.pinned.files, in.pinned.source, nil, nil
	}
	return in
}

// NativeCase is the single developer witness using the same real session
// implementation as a complete source proof campaign.
func NativeCase(ctx context.Context, in NativeCaseInput, stderr io.Writer) (NativeEvidence, error) {
	session, err := openNativeSession(ctx, in, stderr)
	if err != nil {
		return NativeEvidence{}, err
	}
	defer session.close()
	return session.runCase(in)
}

func openNativeSession(ctx context.Context, in NativeCaseInput, stderr io.Writer) (*nativeSession, error) {
	if in.directoryInput && (in.pinned != nil || in.Edit != nil || in.mutantName != "" || in.skipCoverage) {
		return nil, fmt.Errorf("ordinary directory proofs only execute actual positive cases")
	}
	if in.pinned != nil {
		// Never honor a caller-provided source/module/edit map for a
		// committed proof. All of these derive from the verified commit.
		in.SpecFile, in.BinderFile = in.pinned.spec, in.pinned.binder
		in.Files, in.Source, in.Modules, in.Edit = in.pinned.files, in.pinned.source, nil, nil
		clock, err := in.pinned.entry.Clock.validated()
		if err != nil {
			return nil, err
		}
		in.clock = clock // always override even an in-package developer-supplied clock
		in.clockProfileOnly = clock != nil && !in.pinned.entry.Clock.permitsWallClock()
		in.clockZone = nil
		if clock != nil {
			zone, err := time.LoadLocation(in.pinned.entry.Clock.TimeZone)
			if err != nil {
				return nil, fmt.Errorf("cannot load pinned clock zone: %w", err)
			}
			in.clockZone = zone
		}
	}
	ctx, cancel := context.WithCancel(ctx)

	rt := quickjs.New(quickjs.WithNodeQuirks(), quickjs.WithDebugger())
	ok := false
	defer func() {
		if !ok {
			rt.Close()
			cancel()
		}
	}()
	rt.AbortOn(ctx.Done())
	host := &nativeHost{rt: rt, ctx: ctx, reached: map[string]int{}, cancel: cancel, clock: in.clock, clockZone: in.clockZone, clockProfileOnly: in.clockProfileOnly}
	files := in.Files
	if in.pinned != nil {
		var err error
		files, err = executionModules(in.pinned)
		if err != nil {
			return nil, err
		}
	}
	if err := host.install(files, stderr); err != nil {
		return nil, err
	}

	// The synthetic entry only obtains the real module namespace and actual
	// producer Program class; the reviewed spec and binder bytes are untouched.
	for _, file := range []string{in.SpecFile, in.BinderFile} {
		if _, ok := in.Files[file]; !ok {
			return nil, fmt.Errorf("unreviewed entry %q", file)
		}
	}
	entry := "import * as spec from " + strconv.Quote("./"+in.SpecFile) + "; import {Program} from " + strconv.Quote("./"+in.BinderFile) + "; export {spec,Program};"
	ns, err := rt.EvalModuleContext(ctx, "uiproof-native-entry.mjs", entry)
	if err != nil {
		return nil, err
	}
	if host.capabilityErr != nil {
		return nil, host.capabilityErr
	}
	if len(host.escaped) != 0 {
		return nil, fmt.Errorf("unhandled rejection during proof module loading")
	}
	host.spec, err = ns.Get("spec")
	if err != nil {
		return nil, err
	}
	ctor, err := ns.Get("Program")
	if err != nil || !ctor.IsFunction() {
		return nil, fmt.Errorf("actual producer Program is missing: %v", err)
	}

	if err = host.makeHelpers(); err != nil {
		return nil, err
	}
	ok = true
	return &nativeSession{host: host, ctor: ctor, cancel: cancel, rt: rt}, nil
}

func (session *nativeSession) runCase(in NativeCaseInput) (NativeEvidence, error) {
	if in.directoryInput && (in.pinned != nil || in.Edit != nil || in.mutantName != "" || in.skipCoverage) {
		return NativeEvidence{}, fmt.Errorf("ordinary directory proofs only execute actual positive cases")
	}
	in = normalizeNativeInput(in)
	host, rt, ctor, ctx := session.host, session.rt, session.ctor, session.host.ctx
	host.reached = map[string]int{}
	host.escaped = nil
	host.mutantSays = ""
	var err error
	previousScript := 0
	if !in.skipCoverage {
		previous, err := rt.ExecutionCatalog()
		if err != nil {
			return NativeEvidence{}, err
		}
		for _, span := range previous {
			previousScript = max(previousScript, span.ScriptID)
		}
	} else if err = rt.SetExecutionObserver(nil); err != nil {
		return NativeEvidence{}, err
	}
	host.setup, err = host.selectCase(in.Case, in.Strict)
	if err != nil {
		return NativeEvidence{}, err
	}
	if in.pinned != nil {
		if err := host.resolveCommittedSpec(&in); err != nil {
			return NativeEvidence{}, err
		}
	}
	if err := host.checkSourceInputs(in); err != nil {
		return NativeEvidence{}, err
	}

	// Go reads committed bytes and verifies exact inputs; Program receives
	// their original text and identities, with no access to filesystem or
	// process APIs. The actual producer performs its native-realm binding.
	modules := map[string]any{}
	for name, module := range in.Modules {
		modules[name] = jsSourceForInput(module, in.directoryInput)
	}
	var edit any
	if in.Edit != nil {
		edit = map[string]any{"name": in.Edit.Name, "in": in.Edit.In, "edits": in.Edit.Edits}
	}
	host.program, err = ctor.New(jsSourceForInput(in.Source, in.directoryInput), edit, modules)
	if err != nil {
		return NativeEvidence{}, err
	}
	bindings, err := NewBindings(in.Source, in.Modules, in.Edit)
	if err != nil {
		return NativeEvidence{}, err
	}
	if len(host.escaped) != 0 {
		return NativeEvidence{}, fmt.Errorf("unhandled rejection during native proof setup")
	}

	// The VM returns real source-span observations for executed interpreter
	// instructions. No source line is guessed from a trace or model.
	coverage := newNativeCoverage()
	if !in.skipCoverage {
		if err = rt.SetExecutionObserver(coverage.observe); err != nil {
			return NativeEvidence{}, err
		}
	}
	found, err := Explore(ctx, host, in.Limits)
	if host.capabilityErr != nil {
		return NativeEvidence{}, host.capabilityErr
	}
	if err != nil {
		return NativeEvidence{}, err
	}
	if found.Violation == nil {
		reach, err := host.setup.Get("reach")
		if err != nil || !reach.IsArray() {
			return NativeEvidence{}, fmt.Errorf("actual scenario reach obligations absent: %v", err)
		}
		for i := 0; i < reach.Len(); i++ {
			required, err := reach.Index(i)
			if err != nil || !required.IsString() || host.reached[required.String()] == 0 {
				return NativeEvidence{}, fmt.Errorf("case %s never gets to required reach %q", in.Case, required.String())
			}
		}
	}
	bound, units, err := host.boundReceipts(bindings)
	if err != nil {
		return NativeEvidence{}, err
	}
	mutationRefused := in.pinned != nil && in.mutantName != "" && found.Violation != nil &&
		(host.mutantSays == "" || strings.Contains(found.Violation.Because, host.mutantSays))
	if in.skipCoverage {
		// The original producer stops precise coverage before running its
		// named mutants. Actual mutation search and bound verification above
		// are unchanged; no coverage is ever synthesized for a mutant.
		return NativeEvidence{Search: found, Reached: host.reached, Bound: bound, MutationRefused: mutationRefused, CoverageIncomplete: true}, nil
	}
	catalog, err := rt.ExecutionCatalog()
	if err != nil {
		return NativeEvidence{}, err
	}
	var current []quickjs.ExecutionSpan
	for _, span := range catalog {
		if span.ScriptID > previousScript {
			current = append(current, span)
		}
	}
	ranges, incomplete := coverage.finish(current)
	subjects, err := host.subjectNames()
	if err != nil {
		return NativeEvidence{}, err
	}
	unexecuted, projectionErr := projectCoverage(coverage, ranges, units, subjects)
	projectionMessage := ""
	if projectionErr != nil {
		incomplete = true
		projectionMessage = projectionErr.Error()
	}

	return NativeEvidence{Search: found, Reached: host.reached, Bound: bound, Coverage: ranges, CoverageIncomplete: incomplete, RawCatalogIncomplete: coverage.incomplete, MutationRefused: mutationRefused, Unexecuted: unexecuted, CoverageProjectionError: projectionMessage, units: units, coverageText: coverage.text}, nil
}

func jsSource(s Source) map[string]any {
	return map[string]any{"commit": s.Commit, "file": s.File, "blob": s.Blob, "text": s.Text}
}

func jsSourceForInput(s Source, directory bool) map[string]any {
	if directory {
		return map[string]any{"file": s.File, "text": s.Text, "sha256": SHA256([]byte(s.Text))}
	}
	return jsSource(s)
}

type nativeHost struct {
	rt                                                               *quickjs.Runtime
	ctx                                                              context.Context
	cancel                                                           context.CancelFunc
	spec, program, setup, count                                      quickjs.Value
	start, choices, advance, check, mark, compiled, rejectionMessage quickjs.Value
	reached                                                          map[string]int
	escaped                                                          []quickjs.Value
	capabilityErr                                                    error
	clock                                                            *time.Time
	clockZone                                                        *time.Location
	clockProfileOnly                                                 bool
	mutantSays                                                       string
	loaded                                                           map[string]string
}

// An unsupported capability is sticky, even if JavaScript catches the
// exception. It can never become a no-op or a passing proof boundary.
func (h *nativeHost) refuseCapability(name string) error {
	if h.capabilityErr == nil {
		h.capabilityErr = fmt.Errorf("native verifier refused capability %q", name)
	}
	h.cancel()
	return h.capabilityErr
}

type deniedEntropy struct{ host *nativeHost }

func (d deniedEntropy) Read([]byte) (int, error) {
	return 0, d.host.refuseCapability("uncontrolled entropy")
}

// The native engine uses this source for Math.random across every realm.
// No random bit is ever silently substituted for an unstated boundary.
type deniedMathRandom struct{ host *nativeHost }

func (d deniedMathRandom) Uint64() uint64 {
	_ = d.host.refuseCapability("uncontrolled Math.random")
	return 0 // cancellation prevents a result from being certified
}

func (h *nativeHost) install(files map[string]PinnedModule, stderr io.Writer) error {
	rt := h.rt
	rt.SetRandomSource(deniedMathRandom{h})
	if h.clock != nil {
		zone := h.clockZone
		if zone == nil {
			zone = time.UTC
		}
		rt.SetTimeZone(zone)
		rt.SetLocale("en-US")
	}
	rt.SetClock(func() time.Time {
		if h.clock != nil && !h.clockProfileOnly {
			return *h.clock
		}
		_ = h.refuseCapability("unqualified wall clock")
		return time.Unix(0, 0)
	})
	if h.clock != nil {
		rt.SetDateNameReference(*h.clock)
	}
	for file, module := range files {
		if err := validateFile(file); err != nil {
			return err
		}
		if !sha256ID.MatchString(module.SHA256) || SHA256([]byte(module.Text)) != module.SHA256 {
			return fmt.Errorf("unverified module %q", file)
		}
	}
	h.loaded = map[string]string{}
	rt.SetModuleLoader(func(specifier, referrer string) (string, string, error) {
		if !(strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../")) {
			return "", "", h.refuseCapability("module " + specifier)
		}
		resolved := path.Clean(path.Join(path.Dir(referrer), specifier))
		if module, ok := files[resolved]; ok {
			h.loaded[resolved] = module.SHA256
			return module.Text, resolved, nil
		}
		return "", "", h.refuseCapability("unreviewed import " + resolved)
	})
	// These three implementations are in-process Go computation only. Do
	// not install stdlib.Install or the OS, FS, Fetch, Run, DNS, Workers,
	// Sockets, Serve or general timer/event-loop capabilities.
	if err := stdlib.WebAPIs(rt, deniedEntropy{h}); err != nil {
		return err
	}
	if err := stdlib.ByteBuffers(rt); err != nil {
		return err
	}
	if err := stdlib.Crypto(rt, deniedEntropy{h}); err != nil {
		return err
	}
	if err := stdlib.VM(rt); err != nil {
		return err
	}
	// WebAPIs implements its computational types in process, but its real
	// performance clock and asynchronous messaging are not qualified proof
	// boundaries. Disallow them before running any proof module.
	guards, err := rt.Eval(`(deny)=>{
		const performance = new Proxy({}, {
			get:()=>deny("unqualified performance clock"),
			set:()=>deny("unqualified performance clock"),
			has:()=>deny("unqualified performance clock"),
			ownKeys:()=>deny("unqualified performance clock"),
			getOwnPropertyDescriptor:()=>deny("unqualified performance clock"),
			getPrototypeOf:()=>deny("unqualified performance clock"),
			defineProperty:()=>deny("unqualified performance clock"),
			deleteProperty:()=>deny("unqualified performance clock"),
			setPrototypeOf:()=>deny("unqualified performance clock")
		});
		function MessageChannel(){return deny("unqualified MessageChannel")}
		function MessagePort(){return deny("unqualified MessagePort")}
		function BroadcastChannel(){return deny("unqualified BroadcastChannel")}
		return {performance,MessageChannel,MessagePort,BroadcastChannel};
	}`)
	if err != nil {
		return err
	}
	blocked, err := guards.CallContext(h.ctx, func(name string) error { return h.refuseCapability(name) })
	if err != nil {
		return err
	}
	for _, name := range []string{"performance", "MessageChannel", "MessagePort", "BroadcastChannel"} {
		value, err := blocked.Get(name)
		if err != nil {
			return err
		}
		if err = rt.Set(name, value); err != nil {
			return err
		}
	}
	denied := func(name string) func(...quickjs.Value) (quickjs.Value, error) {
		return func(...quickjs.Value) (quickjs.Value, error) { return quickjs.Value{}, h.refuseCapability(name) }
	}
	// The original binder imports these bindings for standalone Node CLI
	// methods which the Go host replaces. Link them to refusal, not to
	// process/file/browsing capabilities, so source execution cannot access
	// them even if a changed spec calls an old binder helper.
	if err := rt.SetModule("node:child_process", map[string]any{"execFileSync": denied("child_process")}); err != nil {
		return err
	}
	if err := rt.SetModule("node:fs", map[string]any{
		"readFileSync": denied("filesystem read"),
		"writeSync": func(fd int, message string) (int, error) {
			if fd != 2 || stderr == nil {
				return 0, h.refuseCapability("filesystem write")
			}
			return io.WriteString(stderr, message)
		},
	}); err != nil {
		return err
	}
	pathObject := rt.NewObject()
	for _, name := range []string{"join", "dirname", "resolve", "relative"} {
		if err := pathObject.Set(name, denied("legacy path IO")); err != nil {
			return err
		}
	}
	if err := rt.SetModuleValues("node:path", map[string]quickjs.Value{"default": pathObject}); err != nil {
		return err
	}
	process := rt.NewObject()
	if err := process.Set("exit", func(int) error { return h.refuseCapability("producer hard refusal") }); err != nil {
		return err
	}
	if err := rt.Set("process", process); err != nil {
		return err
	}
	rt.OnUnhandledRejection(func(reason quickjs.Value) {
		// Producer retains the actual rejection until its idle observation
		// and reads only the first reason's message then.
		h.escaped = append(h.escaped, reason)
	})
	return nil
}

func (h *nativeHost) selectCase(name string, strict bool) (quickjs.Value, error) {
	cases, err := h.spec.Get("cases")
	if err != nil || !cases.IsArray() {
		return quickjs.Value{}, fmt.Errorf("actual spec cases missing: %v", err)
	}
	var result quickjs.Value
	matches := 0
	for i := 0; i < cases.Len(); i++ {
		one, err := cases.Index(i)
		if err != nil {
			return quickjs.Value{}, err
		}
		n, err := one.Get("name")
		if err != nil {
			return quickjs.Value{}, err
		}
		if n.IsString() && n.String() == name {
			result = one
			matches++
		}
	}
	if matches != 1 {
		return quickjs.Value{}, fmt.Errorf("scenario %q occurs %d times", name, matches)
	}
	if strict {
		clone, err := h.rt.Eval("(setup)=>({...setup,strict:true})")
		if err != nil {
			return quickjs.Value{}, err
		}
		return clone.CallContext(h.ctx, result)
	}
	return result, nil
}

func (h *nativeHost) checkSourceInputs(in NativeCaseInput) error {
	check := func(source Source) error {
		if !in.directoryInput {
			return verifyNativeSource(source, in.Source.Commit)
		}
		if err := validateFile(source.File); err != nil {
			return err
		}
		if !utf8.ValidString(source.Text) {
			return fmt.Errorf("source %q is not valid UTF-8", source.File)
		}
		return nil
	}
	if err := check(in.Source); err != nil {
		return err
	}
	for _, module := range in.Modules {
		if err := check(module); err != nil {
			return err
		}
	}
	file, err := h.spec.Get("file")
	if err != nil || !file.IsString() || file.String() != in.Source.File {
		return fmt.Errorf("actual specification source differs: %v", err)
	}
	modules, err := h.spec.Get("modules")
	if err != nil {
		return err
	}
	keys := modules.Keys()
	if len(keys) != len(in.Modules) {
		return fmt.Errorf("actual specification module count differs")
	}
	for _, name := range keys {
		file, err := modules.Get(name)
		if err != nil {
			return err
		}
		got, ok := in.Modules[name]
		if !ok || !file.IsString() || file.String() != got.File {
			return fmt.Errorf("actual module %q does not match Go input", name)
		}
	}
	return nil
}

// The helpers preserve the actual source/explore.mjs object operations and
// callback order. They only construct handles to real JS events. The Go DFS
// owns selection/replay/counting and never models app behavior.
func (h *nativeHost) makeHelpers() error {
	helper, err := h.rt.Eval(`({
	start:(p,s,setup,count)=>p.run(()=>s.world(p,setup,count)),
	choices:(w)=>{
		const all=[
			...w.presses().map(({label,run})=>({label,owner:0,run})),
			...w.queue.items.flatMap((item)=>item.choices.map(([name,run])=>({
				label: ` + "`" + `${item.label}${name}` + "`" + `, owner:item.owner, name,
				run:()=>{w.queue.items.splice(w.queue.items.indexOf(item),1);run();}
			})))
		];
		return w.narrow ? w.narrow(all) : all;
	},
	advance:(p,w,event)=>{
		w.queue.owner=event.owner;
		w.queue.turn+=1;
		w.before(event);
		p.run(event.run);
	},
	check:(w,event)=>[w.check(event),w.refused()],
	mark:(w)=>w.mark(),
	compiled:(p)=>Array.from(p.compiled,([name,{kind,line,digest,code,prefix}])=>[name,kind,line,digest,code,prefix]),
	rejectionMessage:(reason)=>` + "`" + `${reason?.message}` + "`" + `
})`)
	if err != nil {
		return err
	}
	for name, dst := range map[string]*quickjs.Value{"start": &h.start, "choices": &h.choices, "advance": &h.advance, "check": &h.check, "mark": &h.mark, "compiled": &h.compiled, "rejectionMessage": &h.rejectionMessage} {
		*dst, err = helper.Get(name)
		if err != nil {
			return err
		}
	}
	obj := h.rt.NewObject()
	if err = obj.Set("count", func(what string) { h.reached[what]++ }); err != nil {
		return err
	}
	h.count, err = obj.Get("count")
	return err
}

func (h *nativeHost) Start() (World, error) {
	w, err := h.start.CallContext(h.ctx, h.program, h.spec, h.setup, h.count)
	if err != nil {
		return nil, err
	}
	return &nativeWorld{h: h, value: w}, nil
}
func (h *nativeHost) Idle() error {
	// No real timers or host I/O are available. This explicit shared job
	// checkpoint is the producer's idle-observation boundary.
	return h.rt.RunJobsContext(h.ctx)
}
func (h *nativeHost) SameMark(a, b any) (bool, error) {
	x, ok := a.(quickjs.Value)
	if !ok {
		return false, fmt.Errorf("invalid engine mark")
	}
	y, ok := b.(quickjs.Value)
	if !ok {
		return false, fmt.Errorf("invalid engine mark")
	}
	return x.StrictEqual(y), nil
}
func (h *nativeHost) ResetRejections() error { h.escaped = nil; return nil }
func (h *nativeHost) Rejections() ([]string, error) {
	if len(h.escaped) == 0 {
		return nil, nil
	}
	message, err := h.rejectionMessage.CallContext(h.ctx, h.escaped[0])
	if err != nil || !message.IsString() {
		return nil, fmt.Errorf("actual rejected promise message: %v", err)
	}
	return []string{message.String()}, nil
}

type nativeWorld struct {
	h     *nativeHost
	value quickjs.Value
}

func (w *nativeWorld) Check(event *Event) (string, string, error) {
	var handle any
	if event != nil {
		handle = event.Handle
	}
	got, err := w.h.check.CallContext(w.h.ctx, w.value, handle)
	if err != nil {
		return "", "", err
	}
	wrong, err := got.Index(0)
	if err != nil {
		return "", "", err
	}
	refused, err := got.Index(1)
	if err != nil {
		return "", "", err
	}
	if wrong.Bool() && !wrong.IsString() || refused.Bool() && !refused.IsString() {
		return "", "", fmt.Errorf("non-string source refusal or violation")
	}
	var a, b string
	if wrong.Bool() {
		a = wrong.String()
	}
	if refused.Bool() {
		b = refused.String()
	}
	return a, b, nil
}
func (w *nativeWorld) Choices() ([]Event, error) {
	values, err := w.h.choices.CallContext(w.h.ctx, w.value)
	if err != nil || !values.IsArray() {
		return nil, fmt.Errorf("actual JS choices refused: %v", err)
	}
	out := make([]Event, 0, values.Len())
	for i := 0; i < values.Len(); i++ {
		handle, err := values.Index(i)
		if err != nil {
			return nil, err
		}
		label, err := handle.Get("label")
		if err != nil || !label.IsString() {
			return nil, fmt.Errorf("actual event missing label: %v", err)
		}
		out = append(out, Event{Label: label.String(), Handle: handle})
	}
	return out, nil
}
func (w *nativeWorld) Advance(event Event) error {
	_, err := w.h.advance.CallContext(w.h.ctx, w.h.program, w.value, event.Handle)
	return err
}
func (w *nativeWorld) Mark() (any, error) { return w.h.mark.CallContext(w.h.ctx, w.value) }

func (h *nativeHost) boundReceipts(bindings *Bindings) (map[string]BoundReceipt, map[string]BoundUnit, error) {
	items, err := h.compiled.CallContext(h.ctx, h.program)
	if err != nil || !items.IsArray() {
		return nil, nil, fmt.Errorf("actual source binding receipts absent: %v", err)
	}
	out := map[string]BoundReceipt{}
	units := map[string]BoundUnit{}
	for i := 0; i < items.Len(); i++ {
		item, err := items.Index(i)
		if err != nil {
			return nil, nil, err
		}
		fields := make([]quickjs.Value, 6)
		for at := range fields {
			fields[at], err = item.Index(at)
			if err != nil {
				return nil, nil, err
			}
		}
		name, kind := fields[0].String(), fields[1].String()
		var expected BoundUnit
		switch kind {
		case "const", "function":
			expected, err = bindings.Bind(name)
		case "statement":
			expected, err = bindings.Statement(name)
		case "excerpt":
			expected, err = bindings.Excerpt(name)
		case "module":
			expected, err = bindings.Module(name)
		default:
			return nil, nil, fmt.Errorf("unknown actual bound unit kind %q", kind)
		}
		if err != nil {
			return nil, nil, err
		}
		if fields[2].Int() != expected.Line || fields[3].String() != expected.Digest || fields[4].String() != expected.Code || fields[5].Int() != expected.Prefix {
			return nil, nil, fmt.Errorf("Go source binding disagrees with actual producer unit %q", name)
		}
		out[name] = BoundReceipt{Kind: kind, Line: expected.Line, SHA256: expected.Digest}
		units[name] = expected
	}
	return out, units, nil
}

func verifyNativeSource(source Source, commit string) error {
	if source.Commit != commit || (commit != "working tree" && !objectID.MatchString(commit)) {
		return fmt.Errorf("source commit mismatch %q", source.File)
	}
	if err := validateFile(source.File); err != nil {
		return err
	}
	_, err := checkedSource(commit, source.File, source.Blob, []byte(source.Text))
	return err
}

// resolveCommittedSpec validates the exact actual module's enrollment and
// derives its module paths and named mutation bytes from that module. A
// caller cannot replace source/module/mutant material behind the signed pin.
func (h *nativeHost) resolveCommittedSpec(in *NativeCaseInput) error {
	p := in.pinned
	cases, err := h.spec.Get("cases")
	if err != nil || !cases.IsArray() {
		return fmt.Errorf("committed spec lacks cases")
	}
	caseNames, err := objectNames(cases)
	if err != nil || !exactNames(caseNames, p.entry.Scenarios) {
		return fmt.Errorf("actual spec scenarios disagree with signed enrollment")
	}
	mutants, err := h.spec.Get("mutants")
	if err != nil || !mutants.IsArray() {
		return fmt.Errorf("committed spec lacks mutants")
	}
	mutantNames, err := objectNames(mutants)
	if err != nil || !exactNames(mutantNames, p.entry.Faults) {
		return fmt.Errorf("actual spec faults disagree with signed enrollment")
	}
	modules, err := h.spec.Get("modules")
	if err != nil {
		return err
	}
	in.Modules = map[string]Source{}
	for _, name := range modules.Keys() {
		file, err := modules.Get(name)
		if err != nil || !file.IsString() {
			return fmt.Errorf("invalid declared module %q", name)
		}
		source, err := regularSource(h.ctx, p.repo, p.commit, file.String())
		if err != nil {
			return err
		}
		in.Modules[name] = source
	}
	if in.mutantName == "" {
		return nil
	}
	m, err := h.actualMutant(in.mutantName)
	if err != nil {
		return err
	}
	if m.hasCases && !contains(m.cases, in.Case) {
		return fmt.Errorf("mutant %q does not enroll scenario %q", m.edit.Name, in.Case)
	}
	in.Edit = &m.edit
	h.mutantSays = m.says
	return nil
}

type actualMutant struct {
	edit     Edit
	cases    []string
	hasCases bool
	says     string
}

// This reads the actual reviewed module's mutation declaration, not a
// caller-authored reconstruction. Used for preflight and each campaign case.
func (h *nativeHost) actualMutant(want string) (actualMutant, error) {
	mutants, err := h.spec.Get("mutants")
	if err != nil || !mutants.IsArray() {
		return actualMutant{}, fmt.Errorf("actual mutants missing")
	}
	for i := 0; i < mutants.Len(); i++ {
		m, err := mutants.Index(i)
		if err != nil {
			return actualMutant{}, err
		}
		name, err := m.Get("name")
		if err != nil {
			return actualMutant{}, err
		}
		if name.String() != want {
			continue
		}
		out := actualMutant{edit: Edit{Name: want}}
		edits, err := m.Get("edits")
		if err != nil || !edits.IsArray() {
			return actualMutant{}, fmt.Errorf("actual mutant edits invalid")
		}
		target, err := m.Get("in")
		if err != nil {
			return actualMutant{}, err
		}
		if !target.IsUndefined() {
			if !target.IsString() {
				return actualMutant{}, fmt.Errorf("invalid mutant target")
			}
			out.edit.In = target.String()
		}
		for j := 0; j < edits.Len(); j++ {
			pair, err := edits.Index(j)
			if err != nil || !pair.IsArray() || pair.Len() != 2 {
				return actualMutant{}, fmt.Errorf("invalid actual mutant edit")
			}
			from, err := pair.Index(0)
			if err != nil {
				return actualMutant{}, err
			}
			to, err := pair.Index(1)
			if err != nil || !from.IsString() || !to.IsString() {
				return actualMutant{}, fmt.Errorf("non-string actual mutant edit")
			}
			out.edit.Edits = append(out.edit.Edits, [2]string{from.String(), to.String()})
		}
		applicable, err := m.Get("cases")
		if err != nil {
			return actualMutant{}, err
		}
		if !applicable.IsUndefined() {
			if !applicable.IsArray() {
				return actualMutant{}, fmt.Errorf("invalid mutant scenario selection")
			}
			out.hasCases = true
			for j := 0; j < applicable.Len(); j++ {
				v, err := applicable.Index(j)
				if err != nil || !v.IsString() {
					return actualMutant{}, fmt.Errorf("invalid mutant scenario name")
				}
				out.cases = append(out.cases, v.String())
			}
		}
		says, err := m.Get("says")
		if err != nil {
			return actualMutant{}, err
		}
		if says.Bool() {
			if !says.IsString() {
				return actualMutant{}, fmt.Errorf("invalid mutant violation condition")
			}
			out.says = says.String()
		}
		return out, nil
	}
	return actualMutant{}, fmt.Errorf("named actual mutant %q not found", want)
}

func objectNames(arr quickjs.Value) ([]string, error) {
	out := make([]string, 0, arr.Len())
	for i := 0; i < arr.Len(); i++ {
		one, err := arr.Index(i)
		if err != nil {
			return nil, err
		}
		name, err := one.Get("name")
		if err != nil || !name.IsString() {
			return nil, fmt.Errorf("non-string actual enrollment name")
		}
		out = append(out, name.String())
	}
	return out, nil
}

func (h *nativeHost) subjectNames() ([]string, error) {
	subjects, err := h.spec.Get("subject")
	if err != nil || !subjects.IsArray() {
		return nil, fmt.Errorf("actual proof subjects missing")
	}
	var out []string
	for i := 0; i < subjects.Len(); i++ {
		name, err := subjects.Index(i)
		if err != nil || !name.IsString() {
			return nil, fmt.Errorf("invalid actual proof subject")
		}
		out = append(out, name.String())
	}
	return out, nil
}
