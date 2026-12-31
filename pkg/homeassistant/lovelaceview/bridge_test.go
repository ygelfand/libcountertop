package lovelaceview

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

const page = `
var calls = [], bus = [], observers = [], frames = [], stored = {}, docked = [];
var localStorage = { setItem(k, v) { stored[k] = JSON.parse(v); } };
function CustomEvent(type, init) { this.type = type; this.detail = init.detail; }
function MutationObserver(f) { this.f = f; }
MutationObserver.prototype.observe = function () { observers.push(this.f); };
function mutate() { observers.slice().forEach((f) => f()); }
var customElements = { whenDefined: () => Promise.resolve() };
function requestAnimationFrame(f) { frames.push(f); }
function nextFrame() { var due = frames; frames = []; due.forEach((f) => f()); }
function shadow(matches) {
	return {
		children: [],
		querySelectorAll: (s) => (matches[s] ? matches[s]() : []),
		querySelector: (s) => (matches[s] ? matches[s]()[0] || null : null),
		appendChild(c) {
			var list = this.children;
			list.push(c);
			c.isConnected = true;
		},
	};
}
function element(name, matches) { return { localName: name, shadowRoot: shadow(matches) }; }
var root = {
	style: {
		props: {},
		setProperty(k, v, p) { this.props[k] = v + (p ? " !" + p : ""); },
		removeProperty(k) { delete this.props[k]; },
	},
};
var ha = null, panel = null, view = null;
function openPanel() {
	var hui = element("hui-root", {});
	view = hui.shadowRoot;
	panel = element("ha-panel-lovelace", { "hui-root": () => [hui] });
	mutate();
}
function dashboardOpens() {
	var main = element("home-assistant-main", { "partial-panel-resolver > *": () => (panel ? [panel] : []) });
	ha = element("home-assistant", { "home-assistant-main": () => [main] });
	ha.dispatchEvent = (e) => { if (e.type === "hass-dock-sidebar") docked.push(e.detail.dock); };
	openPanel();
}
var document = {
	documentElement: root,
	querySelectorAll: (s) => (s === "html" ? [root] : s === "home-assistant" && ha ? [ha] : []),
	querySelector: (s) => (s === "home-assistant" ? ha : null),
	createElement: (tag) => ({ tag }),
};
function setTimeout(f) { f(); }
var window = {
	countertopAuth(s) { calls.push(JSON.parse(s)); },
	externalBus(m) { bus.push(m); },
};
`

func loadBridge(t *testing.T) *goja.Runtime {
	t.Helper()
	return loadBridgeWith(t, "")
}

func loadBridgeWith(t *testing.T, before string) *goja.Runtime {
	t.Helper()
	vm := goja.New()
	if _, err := vm.RunString(page + before); err != nil {
		t.Fatalf("fake page: %v", err)
	}
	if _, err := vm.RunString(bridge); err != nil {
		t.Fatalf("bridge.js: %v", err)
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

const header = `[view.children.map((s) => s.media), root.style.props["--header-height"] || null]`

func TestBridgeAsksTheDeviceForSignIn(t *testing.T) {
	vm := loadBridge(t)
	do(
		t,
		vm,
		`window.externalApp.getExternalAuth(JSON.stringify({callback: "externalAuthSetToken"}))`,
	)
	do(
		t,
		vm,
		`window.externalApp.revokeExternalAuth(JSON.stringify({callback: "externalAuthRevokeToken"}))`,
	)
	want := `[{"kind":"get","callback":"externalAuthSetToken"},{"kind":"revoke","callback":"externalAuthRevokeToken"}]`
	if got := run(t, vm, "calls"); got != want {
		t.Errorf("binding calls %s, want %s", got, want)
	}
}

func TestBridgeOffersNoExtraAppFeatures(t *testing.T) {
	vm := loadBridge(t)
	do(t, vm, `window.externalApp.externalBus(JSON.stringify({id: 7, type: "config/get"}))`)
	var answers []struct {
		ID      int            `json:"id"`
		Type    string         `json:"type"`
		Success bool           `json:"success"`
		Result  map[string]any `json:"result"`
	}
	if err := json.Unmarshal([]byte(run(t, vm, "bus")), &answers); err != nil {
		t.Fatal(err)
	}
	if len(answers) == 0 || answers[0].ID != 7 || answers[0].Type != "result" ||
		!answers[0].Success {
		t.Fatalf("answers %+v", answers)
	}
	for _, feature := range []string{"hasSettingsScreen", "hasAssist", "canCommissionMatter", "canWriteTag"} {
		if on, ok := answers[0].Result[feature].(bool); !ok || on {
			t.Errorf("%s = %v", feature, answers[0].Result[feature])
		}
	}
}

func TestBridgeHidesTheHeaderOnceTheDashboardOpens(t *testing.T) {
	vm := loadBridge(t)
	do(t, vm, "dashboardOpens(); mutate(); mutate();")
	if got := run(t, vm, header); got != `[["all"],"0px !important"]` {
		t.Fatalf("header styles and height %s", got)
	}
	css := run(t, vm, "view.children[0].textContent")
	if !strings.Contains(css, ".header{display:none") {
		t.Errorf("style %s", css)
	}
}

func TestBridgeHidesTheHeaderOfEveryNewPanel(t *testing.T) {
	vm := loadBridge(t)
	do(t, vm, "dashboardOpens(); var first = view;")
	do(t, vm, "openPanel();")
	if got := run(
		t,
		vm,
		"[first.children.length, view.children.length, first === view]",
	); got != "[1,1,false]" {
		t.Errorf("first panel, new panel styles and sameness: %s", got)
	}
}

func TestBridgeWithTheHeaderOnKeepsIt(t *testing.T) {
	vm := loadBridgeWith(t, "window.countertopHeader = true;")
	do(t, vm, "dashboardOpens();")
	if got := run(t, vm, header); got != `[["not all"],null]` {
		t.Errorf("header styles and height: %s", got)
	}
}

func TestBridgeHidesTheSidebarByDefault(t *testing.T) {
	vm := loadBridge(t)
	if got := run(t, vm, "stored.dockedSidebar"); got != `"always_hidden"` {
		t.Errorf("dockedSidebar stored as %s", got)
	}
}

func TestBridgeWithTheSidebarOnDocksIt(t *testing.T) {
	vm := loadBridgeWith(t, "window.countertopSidebar = true;")
	if got := run(t, vm, "stored.dockedSidebar"); got != `"docked"` {
		t.Errorf("dockedSidebar stored as %s", got)
	}
}

func TestBridgeHidesBothWhileResting(t *testing.T) {
	vm := loadBridgeWith(t, "window.countertopHeader = true; window.countertopSidebar = true;")
	do(t, vm, "dashboardOpens();")
	do(t, vm, "window.countertopResting(true);")
	if got := run(t, vm, header); got != `[["all"],"0px !important"]` {
		t.Errorf("resting: header styles and height %s", got)
	}
	do(t, vm, "window.countertopResting(false);")
	if got := run(t, vm, header); got != `[["not all"],null]` {
		t.Errorf("awake: header styles and height %s", got)
	}
	if got := run(t, vm, "docked"); got != `["always_hidden","docked"]` {
		t.Errorf("sidebar resting then awake: %s", got)
	}
}

func TestBridgeWithBothOffKeepsThemHiddenWhenWaking(t *testing.T) {
	vm := loadBridge(t)
	do(t, vm, "dashboardOpens();")
	do(t, vm, "window.countertopResting(true); window.countertopResting(false);")
	if got := run(t, vm, header); got != `[["all"],"0px !important"]` {
		t.Errorf("header styles and height %s", got)
	}
	if got := run(t, vm, "docked"); got != "[]" {
		t.Errorf("sidebar changed with it off: %s", got)
	}
}
