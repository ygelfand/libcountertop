package webview

import (
	"testing"

	"github.com/dop251/goja"
)

const page = `
var heard = {}, keys = [], clock = 0;
var document = {
	activeElement: null,
	addEventListener(kind, f) { heard[kind] = f; },
};
var performance = { now: () => clock };
function setTimeout(f) { f(); }
function field(tag, type) {
	return { tag, tagName: tag, getAttribute: (a) => (a === "type" ? type : null), blur() { document.activeElement = null; heard.focusout(); } };
}
function inside(el) { return { tagName: "HA-TEXTFIELD", shadowRoot: { activeElement: el } }; }
function touch(at) { clock = at; heard.pointerdown(); }
function focus(el, at) { clock = at; document.activeElement = el; heard.focusin(); }
function blur() { document.activeElement = null; heard.focusout(); }
var window = {
	countertopKeyboard(s) { keys.push(s); },
	addEventListener() {},
};
`

func load(t *testing.T) *goja.Runtime {
	t.Helper()
	vm := goja.New()
	if _, err := vm.RunString(page); err != nil {
		t.Fatalf("fake page: %v", err)
	}
	if _, err := vm.RunString(keyboard); err != nil {
		t.Fatalf("keyboard.js: %v", err)
	}
	return vm
}

func run(t *testing.T, vm *goja.Runtime, js string) string {
	t.Helper()
	v, err := vm.RunString("JSON.stringify(" + js + ")")
	if err != nil {
		t.Fatalf("%s: %v", js, err)
	}
	return v.String()
}

func do(t *testing.T, vm *goja.Runtime, js string) {
	t.Helper()
	if _, err := vm.RunString(js); err != nil {
		t.Fatalf("%s: %v", js, err)
	}
}

func TestAsksForTheKeyboardWhenATouchFocusesAField(t *testing.T) {
	vm := load(t)
	do(t, vm, `touch(100); focus(inside(field("INPUT", "text")), 300);`)
	do(t, vm, `blur(); touch(5000); focus(field("TEXTAREA", null), 5200); blur();`)
	if got := run(t, vm, "keys"); got != `["1","0","1","0"]` {
		t.Errorf("keyboard asks %s", got)
	}
}

func TestLeavesTheKeyboardDownForFieldsFocusedWithoutATouch(t *testing.T) {
	vm := load(t)
	do(t, vm, `touch(100); focus(field("INPUT", "search"), 3000);`)
	if got := run(t, vm, "keys"); got != `[]` {
		t.Errorf("keyboard asks %s", got)
	}
}

func TestKeepsTheKeyboardMovingBetweenFields(t *testing.T) {
	vm := load(t)
	do(t, vm, `touch(100); focus(field("INPUT", "text"), 200);`)
	do(
		t,
		vm,
		`document.activeElement = field("INPUT", "number"); heard.focusout(); clock = 9000; heard.focusin();`,
	)
	if got := run(t, vm, "keys"); got != `["1"]` {
		t.Errorf("keyboard asks %s", got)
	}
}

func TestIgnoresFieldsThatTakeNoText(t *testing.T) {
	vm := load(t)
	do(t, vm, `touch(100); focus(field("INPUT", "checkbox"), 200);`)
	do(t, vm, `var off = field("INPUT", "text"); off.readOnly = true; focus(off, 250);`)
	if got := run(t, vm, "keys"); got != `[]` {
		t.Errorf("keyboard asks %s", got)
	}
}

func TestHidesByBlurringTheField(t *testing.T) {
	vm := load(t)
	do(t, vm, `touch(100); focus(inside(field("INPUT", "text")), 200);`)
	do(
		t,
		vm,
		`var host = document.activeElement; host.shadowRoot.activeElement.blur = function () { host.shadowRoot.activeElement = null; document.activeElement = null; heard.focusout(); }; window.countertopHide();`,
	)
	if got := run(t, vm, "keys"); got != `["1","0"]` {
		t.Errorf("keyboard asks %s", got)
	}
}
