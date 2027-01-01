package sourceproof

import (
	"strings"
	"testing"
)

func TestBindingPreservesExactSourceAndWrapper(t *testing.T) {
	const text = "let state = 0;\nlet initial = make();\nconst names = [\n  '✓',\n];\nasync function run() {\n  await reply();\n  state = 1;\n}\nfunction click() {\n  button.addEventListener('click', () => {\n    run();\n  });\n}\n"
	b, err := NewBindings(Source{File: "app.js", Text: text}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := "async function run() {\n  await reply();\n  state = 1;\n}"
	bound, err := b.Bind("run")
	if err != nil || bound.Code != body || bound.Digest != SHA256([]byte(body)) || bound.Line != 6 ||
		bound.Script != scopeReturn+body+"\n); } })" {
		t.Fatalf("wrong function binding: %+v: %v", bound, err)
	}
	constBody := "const names = [\n  '✓',\n];"
	bound, err = b.Bind("names")
	if err != nil || bound.Code != "[\n  '✓',\n]" || bound.Digest != SHA256([]byte(constBody)) || bound.Line != 3 {
		t.Fatalf("wrong constant binding: %+v: %v", bound, err)
	}
	statement := "  button.addEventListener('click', () => {"
	bound, err = b.Statement(statement)
	if err != nil || bound.Code != statement+"\n    run();\n  });" || bound.Line != 11 {
		t.Fatalf("wrong statement binding: %+v: %v", bound, err)
	}
	quoted := "  await reply();\n  state = 1;"
	bound, err = b.Excerpt(quoted)
	if err != nil || bound.Code != quoted || bound.Line != 7 || bound.Script != scopeAsync+quoted+"\n})(); } })" {
		t.Fatalf("wrong excerpt binding: %+v: %v", bound, err)
	}
	if err := b.CheckDeclaration("state", "0"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Bind("state"); err == nil {
		t.Fatal("accepted mutable declaration without boundary")
	}
	if _, err := b.Bind("missing"); err == nil {
		t.Fatal("resolved nonexistent name")
	}
	if init, err := b.InitialValue("initial"); err != nil || init != scopeReturn+"make()); } })" {
		t.Fatalf("wrong initializer wrapper: %q: %v", init, err)
	}
}

func TestMutationMustMatchExactlyOnceAndRespectModule(t *testing.T) {
	src := Source{File: "app.js", Text: "function f() { return 1; }\n"}
	mod := Source{File: "module.js", Text: "globalThis.Helper = { answer: 1 };\n"}
	edit := &Edit{Name: "wrong answer", In: "Helper", Edits: [][2]string{{"answer: 1", "answer: 2"}}}
	b, err := NewBindings(src, map[string]Source{"Helper": mod}, edit)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Module("Helper")
	if err != nil || got.Code != strings.Replace(mod.Text, "answer: 1", "answer: 2", 1) {
		t.Fatalf("wrong module edit: %+v: %v", got, err)
	}
	f, err := b.Bind("f")
	if err != nil || f.Code != strings.TrimSuffix(src.Text, "\n") {
		t.Fatalf("module edit affected source: %+v: %v", f, err)
	}
	edit.In = "missing"
	if _, err := NewBindings(src, map[string]Source{"Helper": mod}, edit); err == nil {
		t.Fatal("accepted nonexistent mutation module")
	}
	for _, input := range []string{"absent", "one one"} {
		if _, err := ApplyEdit(input, Edit{Name: "fault", Edits: [][2]string{{"one", "two"}}}); err == nil {
			t.Fatalf("accepted nonunique edit of %q", input)
		}
	}
}
