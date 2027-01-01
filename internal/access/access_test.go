package access

import "testing"

func TestNewViewer(t *testing.T) {
	scopes := []Scope{{ID: RootScope}, {"a", RootScope}, {"b", "a"}}
	rules := []Rule{
		{RootScope, "editor", Edit}, {RootScope, "viewer", Read},
		{"a", "viewer", None},
		{"b", "viewer", Manage},
	}
	tests := []struct {
		name  string
		roles []string
		want  map[string]Level
	}{
		{"ohne Rolle", nil, map[string]Level{RootScope: None, "a": None, "b": None}},
		{"Vererbung über mehrere Ebenen", []string{"editor"}, map[string]Level{RootScope: Edit, "a": Edit, "b": Edit}},
		{"nächste Regel gewinnt, auch bei Entzug", []string{"viewer"}, map[string]Level{RootScope: Read, "a": None, "b": Manage}},
		{"höchste Stufe über Rollen", []string{"viewer", "editor"}, map[string]Level{RootScope: Edit, "a": Edit, "b": Manage}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewViewer("u", Grants{RoleIDs: tt.roles, Scopes: scopes, Rules: rules})
			for scope, want := range tt.want {
				if got := v.Level(scope); got != want {
					t.Errorf("%s: %d, erwartet %d", scope, got, want)
				}
			}
		})
	}
}

func TestZeroViewerHasNoAccess(t *testing.T) {
	var v Viewer
	ids, all := v.ReadableScopes()
	if v.Can(RootScope, Read) || all || len(ids) != 0 {
		t.Fatal("der Nullwert darf nichts lesen")
	}
}

func TestCyclicScopesTerminate(t *testing.T) {
	v := NewViewer("u", Grants{RoleIDs: []string{"r"}, Scopes: []Scope{{"a", "b"}, {"b", "a"}}})
	if v.Can("a", Read) {
		t.Fatal("kein Recht erwartet")
	}
}
