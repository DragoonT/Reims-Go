package plugin

import (
	"context"
	"reflect"
	"testing"
)

func TestViewRegistrationEnforcesIDsAndQuotas(t *testing.T) {
	reg := NewRegistry(nil)
	scope := newScope("vendor.views", reg)
	reg.RegisterView(scope, ViewContribution{ID: "first", Location: "settings"})
	reg.RegisterView(scope, ViewContribution{ID: "first", Location: "dialog"})
	reg.RegisterView(scope, ViewContribution{ID: "second", Location: "settings"})
	if views := reg.Views(""); len(views) != 1 || views[0].ID != "first" || views[0].Location != "settings" {
		t.Fatalf("views = %+v", views)
	}
}

func TestViewsRegisterSortFindAndDispose(t *testing.T) {
	reg := NewRegistry(nil)
	manifest := Manifest{
		Schema: 1, ID: "vendor.views", Version: "1.0.0", Name: LocalizedText{EnUS: "Views"},
		Permissions: []string{"ui:slot"},
		Contributes: Contributes{Views: []ViewContribution{
			{ID: "z", Title: LocalizedText{EnUS: "Z"}, Location: "sidebar", Entry: "z.html", Order: 2},
			{ID: "a", Title: LocalizedText{EnUS: "A"}, Location: "sidebar", Entry: "a.html", Order: 1},
			{ID: "tab", Title: LocalizedText{EnUS: "Tab"}, Location: "vm.tab", Entry: "tab.html"},
		}},
	}
	if err := reg.Register(PluginDef{Manifest: manifest, Source: SourceBuiltin, Desired: true}); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(context.Background())
	views := reg.Views("sidebar")
	if len(views) != 2 || views[0].ID != "a" || views[1].ID != "z" {
		t.Fatalf("sidebar views = %+v", views)
	}
	if view, ok := reg.View("vendor.views", "tab"); !ok || view.Location != "vm.tab" {
		t.Fatalf("find tab: %+v, %v", view, ok)
	}
	if err := reg.SetDesired(context.Background(), "vendor.views", false); err != nil {
		t.Fatal(err)
	}
	if got := reg.Views(""); len(got) != 0 {
		t.Fatalf("views were not disposed: %+v", got)
	}
	if err := reg.SetDesired(context.Background(), "vendor.views", true); err != nil {
		t.Fatal(err)
	}
	if got := reg.Views(""); len(got) != 3 {
		t.Fatalf("views were not restored: %+v", got)
	}
	ids := []string{reg.Views("")[0].ID, reg.Views("")[1].ID, reg.Views("")[2].ID}
	if !reflect.DeepEqual(ids, []string{"tab", "a", "z"}) {
		t.Fatalf("view order = %v", ids)
	}
}
