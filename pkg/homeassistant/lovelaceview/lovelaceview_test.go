package lovelaceview

import (
	"encoding/json"
	"strings"
	"testing"
)

func themed(name string) *View {
	return NewView(Options{Name: "test", Theme: func() string { return name }})
}

func TestThemeScriptStoresTheChosenTheme(t *testing.T) {
	for _, name := range []string{"Kitchen", `A "quoted" \ theme`} {
		script := themed(name).themeScript()
		const head, tail = `try { localStorage.setItem("selectedTheme", `, `); } catch (e) {}`
		if !strings.HasPrefix(script, head) || !strings.HasSuffix(script, tail) {
			t.Fatalf("%q: script %s", name, script)
		}
		var stored string
		if err := json.Unmarshal(
			[]byte(strings.TrimSuffix(strings.TrimPrefix(script, head), tail)),
			&stored,
		); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		var chosen struct{ Theme string }
		if err := json.Unmarshal([]byte(stored), &chosen); err != nil || chosen.Theme != name {
			t.Errorf("%q: stored %s", name, stored)
		}
	}
}

func TestThemeScriptClearsForTheDefault(t *testing.T) {
	if got := themed("").themeScript(); !strings.Contains(got, `removeItem("selectedTheme")`) {
		t.Errorf("default theme script %s", got)
	}
}
