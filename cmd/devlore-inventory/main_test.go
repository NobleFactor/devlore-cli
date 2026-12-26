// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// framework is the import path of pkg/op in these tests.
const framework = "example.com/module/pkg/op"

// region HELPER FUNCTIONS

// announcing lists the folders of a tree that announce a package.
//
// Parameters:
//   - `t`: the test, which ends when a file can't be written.
//   - `files`: the text of each file, by its path in the tree.
//
// Returns:
//   - `[]string`: the folders' paths in the tree, with slashes.
//   - `error`: what findAnnouncingPackages failed with.
func announcing(t *testing.T, files map[string]string) ([]string, error) {

	t.Helper()

	root := t.TempDir()
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	output := filepath.Join(root, "inventory", "inventory.gen.go")
	folders, err := findAnnouncingPackages([]string{root}, output, framework)
	for i, folder := range folders {
		name, relErr := filepath.Rel(root, folder)
		if relErr != nil {
			t.Fatal(relErr)
		}
		folders[i] = filepath.ToSlash(name)
	}
	return folders, err
}

// checkStartUp compares the packages that announce themselves when a program starts with the expected ones.
//
// Parameters:
//   - `t`: the test, which fails for each package that differs.
//   - `files`: the text of each file, by its path in the tree.
//   - `want`: the folders' paths of the packages that announce themselves.
func checkStartUp(t *testing.T, files map[string]string, want []string) {

	t.Helper()

	got, err := announcing(t, files)
	if err != nil {
		t.Error(err)
	}
	for _, name := range slices.Sorted(slices.Values(slices.Concat(got, want))) {
		if slices.Contains(got, name) != slices.Contains(want, name) {
			t.Errorf("%s: found is %t, want %t", name, slices.Contains(got, name), slices.Contains(want, name))
		}
	}
}

// startUpSource wraps code into a file that can use pkg/op, and a package elsewhere that the inventory doesn't read.
//
// Parameters:
//   - `code`: the code.
//
// Returns:
//   - `string`: the file's text.
func startUpSource(code string) string {

	return "package sample\n\nimport (\n\t\"example.com/elsewhere\"\n\t\"" + framework + "\"\n)\n\n" + code + "\n"
}

// endregion

// --- findAnnouncingPackages ---

// TestFindAnnouncingPackages_FollowsStartUp proves that a package counts when it can announce itself at a start.
//
// Naming a function that announces isn't enough, because Go calls none for it. A listed package that never announces
// itself can break the build: Go refuses a package that imports the inventory and stands in it.
func TestFindAnnouncingPackages_FollowsStartUp(t *testing.T) {

	const register = "func register() any { op.AnnounceProvider(nil); return nil }"
	const kind = "type kind struct{}\n\nfunc (kind) register() { op.AnnounceProvider(nil) }"
	var want []string
	files := map[string]string{}
	for name, c := range map[string]struct {
		body     string
		announce bool
	}{
		// The package's variables get their values first, then Go runs the package's init functions.
		"call_in_conversion": {"var _ = any(register())\n\n" + register, true},
		"call_in_group":      {"var _, _ = 1, register()\n\n" + register, true},
		"call_in_target": {"var all = map[any]bool{}\n\nfunc init() { all[register()] = true }\n\n" +
			register, true},
		"call_in_value":      {"var _ = register()\n\n" + register, true},
		"call_of_literal":    {"var _ = func() any { op.AnnounceProvider(nil); return nil }()", true},
		"call_of_two_values": {"var a, b = both()\n\nfunc both() (any, any) { return op.AnnounceProvider, nil }", true},
		"call_with_mistake":  {"func init() { run(1, 2) }\n\nfunc run(int) { register() }\n\n" + register, true},
		"constant_mistaken":  {"const none\n\nfunc init() { println(none); register() }\n\n" + register, true},
		"second_init":        {"func init() {}\n\nfunc init() { register() }\n\n" + register, true},

		// A call can go through any name of the package's own.
		"through_alias":     {"func init() { other{}.register() }\n\ntype other = kind\n\n" + kind, true},
		"through_embedded":  {"func init() { elsewhere.Run(outer{}) }\n\ntype outer struct{ kind }\n\n" + kind, true},
		"through_embedding": {"func init() { outer{}.register() }\n\ntype outer struct{ kind }\n\n" + kind, true},
		"through_field": {"func init() { all[0].run() }\n\n" +
			"var all = []struct{ run func() any }{{register}}\n\n" + register, true},
		"through_functions": {"func init() { first() }\n\nfunc first() { second() }\n\n" +
			"func second() { register() }\n\n" + register, true},
		"through_generic": {"func init() { run[kind]() }\n\n" +
			"func run[T interface{ register() }]() { var t T; t.register() }\n\n" + kind, true},
		"through_generic_type": {"func init() { box[int]{}.run() }\n\ntype box[T any] struct{}\n\n" +
			"func (box[T]) run() { op.AnnounceProvider(nil) }", true},
		"through_interface": {"func init() { var r interface{ register() } = kind{}; r.register() }\n\n" + kind, true},
		"through_local":     {"func init() { f := op.AnnounceProvider; f(nil) }", true},
		"through_locals":    {"func init() { f := op.AnnounceProvider; g := func() { f(nil) }; g() }", true},
		"through_method":    {"func init() { new(kind).register() }\n\n" + kind, true},
		"through_result": {"func init() { chosen()(nil) }\n\n" +
			"func chosen() func(any) { return op.AnnounceProvider }", true},
		"through_setter": {"var f func(any)\n\nfunc init() { set(); f(nil) }\n\n" +
			"func set() { f = op.AnnounceProvider }", true},
		"through_shared_type": {"var one = kind{}\n\nfunc init() { elsewhere.Run(one) }\n\n" + kind, true},

		// Another package may call what it gets.
		"handed_in_literal": {"func init() { elsewhere.Run(func() { op.AnnounceProvider(nil) }) }", true},
		"handed_on":         {"func init() { elsewhere.Run(op.AnnounceProvider) }", true},
		"handed_to_field":   {"func init() { elsewhere.Hook = op.AnnounceProvider }", true},

		// Nothing calls these.
		"dropped":           {"var _ = op.AnnounceProvider", false},
		"dropped_beside":    {"func init() { _, n := op.AnnounceProvider, 1; println(n) }", false},
		"dropped_converted": {"type f func(any)\n\nvar _ = f(op.AnnounceProvider)", false},
		"dropped_in_group":  {"var _, _ = op.AnnounceProvider, elsewhere.New()", false},
		"dropped_in_init":   {"func init() { _ = op.AnnounceProvider }", false},
		"dropped_in_list": {"var _ = append([]any{op.AnnounceProvider}, func() { register() })\n\n" +
			register, false},
		"dropped_later":     {"func init() { f := op.AnnounceProvider; _ = f }", false},
		"dropped_with_type": {"func init() { var _ any = op.AnnounceProvider }", false},
		"guarded_type":      {"var _ interface{ register() } = (*kind)(nil)\n\n" + kind, false},
		"method_init":       {"type own struct{}\n\nfunc (own) init() { op.AnnounceProvider(nil) }", false},
		"unused_function":   {register, false},
		"unused_local_type": {"func init() { type local struct{ kind } }\n\n" + kind, false},
		"unused_method":     {"func init() {}\n\n" + kind, false},
		"unused_variable":   {"var f = op.AnnounceProvider\n\nfunc run() { f(nil) }", false},
	} {
		files[name+"/a.go"] = startUpSource(c.body)
		if c.announce {
			want = append(want, name)
		}
	}

	// The call and what leads to it can be in two files.
	files["two_files/a.go"] = "package sample\n\nfunc init() { register() }\n"
	files["two_files/b.go"] = "package sample\n\nimport \"" + framework + "\"\n\n" + register + "\n"
	want = append(want, "two_files")
	checkStartUp(t, files, want)
}

// TestFindAnnouncingPackages_FollowsValues proves that a package counts when anybody can call what announces it.
//
// Go doesn't tell which methods an interface or another package calls. So each method of a value counts there.
func TestFindAnnouncingPackages_FollowsValues(t *testing.T) {

	const code = `

type holder struct{ r runner }

type kind struct{}

type maker struct{}

type runner interface{ register() }

func (kind) register() { op.AnnounceProvider(nil) }

func (maker) Make() kind { return kind{} }

func pair() (kind, error) { return kind{}, nil }`

	var want []string
	files := map[string]string{}
	for name, start := range map[string]string{
		// The package itself calls the method, by its name or through an interface.
		"appended":         "func init() { append([]runner{}, kind{})[0].register() }",
		"as_argument":      "func init() { run(kind{}) }\n\nfunc run(r runner) { r.register() }",
		"as_field":         "func init() { holder{kind{}}.r.register() }",
		"as_field_by_name": "func init() { holder{r: kind{}}.r.register() }",
		"as_field_in_list": "func init() { []*holder{{kind{}}}[0].r.register() }",
		"as_field_later":   "func init() { h := holder{}; h.r = kind{}; h.r.register() }",
		"as_key":           "func init() { for r := range map[runner]bool{kind{}: true} { r.register() } }",
		"as_key_later": "func init() { all[kind{}]++; for r := range all { r.register() } }\n\n" +
			"var all = map[runner]int{}",
		"as_last_arguments": "func init() { run(1, kind{}) }\n\nfunc run(_ int, all ...runner) { all[0].register() }",
		"as_type_argument":  "func init() { run[kind]() }\n\nfunc run[T runner]() { var t T; t.register() }",
		"as_type_argument_of_method": "func init() { new(maker).run[kind](elsewhere.New()) }\n\n" +
			"func (*maker) run[T runner, U any](U) { var t T; t.register() }",
		"as_type_argument_of_two": "func init() { run[kind](elsewhere.New()) }\n\n" +
			"func run[T runner, U any](U) { var t T; t.register() }",
		"by_expression": "func init() { kind.register(kind{}) }",
		"by_inference":  "func init() { run(kind{}) }\n\nfunc run[T runner](t T) { t.register() }",
		"by_value":      "func init() { f := kind{}.register; f() }",
		"converted":     "func init() { any(kind{}).(runner).register() }",
		"inferred_in_vain": "func init() { run([]kind{{}}, elsewhere.New()) }\n\n" +
			"func run[T runner](all []T, _ int) { all[0].register() }",
		"later":             "func init() { var r runner; r = kind{}; r.register() }",
		"panicked":          "func init() { defer func() { recover().(runner).register() }(); panic(kind{}) }",
		"ranged":            "func init() { var r runner; for _, r = range []kind{{}} { r.register() } }",
		"returned":          "func init() { made().register() }\n\nfunc made() runner { return kind{} }",
		"returned_by_name":  "func init() { made().register() }\n\nfunc made() (r runner) { r = kind{}; return }",
		"returned_in_pair":  "func init() { var r runner; r, _ = pair(); r.register() }",
		"returned_on_spot":  "func init() { func() runner { return kind{} }().register() }",
		"sent":              "func init() { c := make(chan runner, 1); c <- kind{}; (<-c).register() }",
		"through_embedding": "func init() { var r runner = &outer{}; r.register() }\n\ntype outer struct{ kind }",
		"through_generics": "func init() { box[kind]{}.run() }\n\ntype box[T runner] struct{ t T }\n\n" +
			"func (b box[T]) run() { b.t.register() }",
		"with_declared_type": "var r runner = kind{}\n\nfunc init() { r.register() }",

		// Another package can call it, because it gets the value, or something that leads to one.
		"handed":              "func init() { elsewhere.Run(kind{}) }",
		"handed_box":          "func init() { elsewhere.Box[kind]{}.Run() }",
		"handed_box_declared": "var box elsewhere.Box[*kind]\n\nfunc init() { box.Run() }",
		"handed_box_embedded": "func init() { box{}.Run() }\n\ntype box struct{ elsewhere.Box[kind] }",
		"handed_box_local":    "func init() { type own struct{ kind }; elsewhere.Box[own]{}.Run() }",
		"handed_box_of_two":   "func init() { elsewhere.Pair[int, kind]{}.Run() }",
		"handed_channel":      "func init() { elsewhere.Queue <- kind{} }",
		"handed_function":     "func init() { elsewhere.Run(pair) }",
		"handed_in_field":     "func init() { elsewhere.Table{Row: kind{}}.Run() }",
		"handed_in_list":      "func init() { elsewhere.Run([]kind{{}}) }",
		"handed_in_map":       "func init() { elsewhere.Run(map[string]*kind{}) }",
		"handed_key":          "func init() { elsewhere.Table{kind{}: true}.Run() }",
		"handed_key_by_name":  "var one = kind{}\n\nfunc init() { elsewhere.Table{one: true}.Run() }",
		"handed_key_later":    "func init() { elsewhere.Default[kind{}] = true }",
		"handed_keys":         "func init() { elsewhere.Run(map[kind]bool{}) }",
		"handed_later":        "func init() { elsewhere.Default = kind{} }",
		"handed_maker":        "func init() { elsewhere.Run(maker{}) }",
		"handed_result":       "func init() { made().Run() }\n\nfunc made() elsewhere.Runner { return kind{} }",
		"handed_taker":        "func init() { elsewhere.Run(func(kind) {}) }",
		"handed_type":         "func init() { elsewhere.Run[kind]() }",
		"handed_types":        "func init() { elsewhere.Run[int, kind]() }",
		"handed_under_alias":  "func init() { var r own = kind{}; r.Run() }\n\ntype own = elsewhere.Runner",
		"handed_under_name":   "func init() { var r own = kind{}; r.Run() }\n\ntype own elsewhere.Runner",
		"handed_variable":     "func init() { var r elsewhere.Runner = kind{}; r.Run() }",
	} {
		files[name+"/a.go"] = startUpSource(start + code)
		want = append(want, name)
	}
	checkStartUp(t, files, want)
}

// TestFindAnnouncingPackages_DoubtsTypes proves that each method counts when a value's type depends on another package.
//
// Go's type checker gives up the type of the whole expression then, although its parts say which type it can be.
func TestFindAnnouncingPackages_DoubtsTypes(t *testing.T) {

	const code = `

type box[T any] struct{}

type boxes[T any] []T

type couple[T, U any] struct{}

type kind int

type list []kind

type own elsewhere.Type

func (box[T]) register() { op.AnnounceProvider(nil) }

func (boxes[T]) register() { op.AnnounceProvider(nil) }

func (couple[T, U]) register() { op.AnnounceProvider(nil) }

func (kind) register() { op.AnnounceProvider(nil) }

func (own) register() { op.AnnounceProvider(nil) }

func made[T any]() kind { return 1 }`

	var want []string
	files := map[string]string{}
	for name, start := range map[string]string{
		"added":           "func init() { (kind(1) + elsewhere.Size).register() }",
		"added_to_other":  "func init() { (elsewhere.Size + kind(1)).register() }",
		"appended":        "func init() { append(list{}, elsewhere.All()...)[0].register() }",
		"asserted":        "func init() { elsewhere.New().(kind).register() }",
		"box_of_other":    "func init() { box[elsewhere.Type]{}.register() }",
		"boxes_of_other":  "func init() { boxes[elsewhere.Type]{}.register() }",
		"converted":       "func init() { kind(elsewhere.Size).register() }",
		"converted_first": "var one = kind(elsewhere.Size)\n\nfunc init() { one.register() }",
		"couple_of_other": "func init() { couple[int, elsewhere.Type]{}.register() }",
		"cut":             "var one own\n\nfunc init() { one[:1].register() }",
		"in_array":        "var all [elsewhere.Size]kind\n\nfunc init() { all[0].register() }",
		"in_array_in_field": "func init() { page{}.all[0].register() }\n\n" +
			"type page struct{ all [elsewhere.Size]*kind }",
		"in_list":        "func init() { for _, k := range list(elsewhere.All()) { k.register() } }",
		"made_for_other": "func init() { made[elsewhere.Type]().register() }",
		"negated":        "var one own\n\nfunc init() { (-one).register() }",
		"repeated":       "func init() { high.register() }\n\nconst (\n\tlow = kind(elsewhere.Size + iota)\n\thigh\n)",
	} {
		files[name+"/a.go"] = startUpSource(start + code)
		want = append(want, name)
	}
	checkStartUp(t, files, want)
}

// TestFindAnnouncingPackages_TellsMethodsApart proves that the call of one method doesn't lead to the others.
//
// The value can come from anywhere in the package, as long as its type stays known. A name in another package, or that
// of a field, leads nowhere either.
func TestFindAnnouncingPackages_TellsMethodsApart(t *testing.T) {

	const code = `

type Kind struct{}

type box[T any] struct{ t T }

type holder struct{ k Kind }

type namer interface{ name() string }

func (Kind) name() string { return "" }

func (Kind) register() { op.AnnounceProvider(nil) }

func (b box[T]) get() T { return b.t }

func Register() { op.AnnounceProvider(nil) }

func made() Kind { return Kind{} }

func pair() (Kind, error) { return Kind{}, nil }`

	files := map[string]string{}
	for name, start := range map[string]string{
		"appended":          "func init() { all := append([]Kind{}, Kind{}); all[0].name() }",
		"as_argument":       "func init() { run(Kind{}) }\n\nfunc run(k Kind) { k.name() }",
		"as_arguments":      "func init() { run(pair()) }\n\nfunc run(k Kind, _ error) { k.name() }",
		"as_field":          "func init() { h := holder{Kind{}}; h.k = Kind{}; h.k.name() }",
		"as_field_by_name":  "func init() { h := holder{k: Kind{}}; h.k.name() }",
		"as_index":          "var all = map[Kind]bool{}\n\nfunc init() { println(all[Kind{}]) }",
		"as_key":            "func init() { for k := range map[Kind]bool{{}: true} { k.name() } }",
		"by_value":          "func init() { elsewhere.Run(Kind{}.name) }",
		"called":            "func init() { _ = Kind{}.name() }",
		"compared":          "func init() { if made() == (Kind{}) { return } }",
		"compared_to_other": "func init() { if small := made() < elsewhere.Size; small { return } }",
		"counted":           "var all [3]Kind\n\nfunc init() { println(len(all), cap(all[:])) }",
		"deferred":          "func init() { defer Kind{}.name(); go made().name() }",
		"dereferenced":      "func init() { k := &Kind{}; (*k).name() }",
		"dropped":           "func init() { _ = Kind{}; var _ namer = made(); made() }",
		"embedded":          "func init() { outer{}.name() }\n\ntype outer struct{ Kind }",
		"field_name":        "func init() { elsewhere.Table{Kind: true, Register: true}.Run() }",
		"in_box":            "func init() { println(box[int]{1}.get(), Kind{}.name()) }",
		"in_closure":        "func init() { k := made(); func() { k.name() }() }",
		"in_list":           "func init() { for _, k := range []Kind{{}} { k.name() } }",
		"in_map":            "var all = map[string]Kind{\"a\": {}}\n\nfunc init() { all[\"a\"].name() }",
		"in_pair":           "func init() { k, err := pair(); println(k.name(), err) }",
		"in_pointer_list":   "func init() { []*Kind{{}}[0].name() }",
		"other_element": "func init() { all[Kind{}].Write(Kind{}.name()) }\n\n" +
			"var all map[Kind]elsewhere.Writer",
		"other_field": "func init() { p := page{}; p.w.Write(p.name()) }\n\n" +
			"type page struct { Kind; w elsewhere.Writer }",
		"other_name": "func init() { elsewhere.Register(); elsewhere.Kind{}.Run() }",
		"other_result": "func init() { reader(Kind{}).Read() }\n\n" +
			"func reader(k Kind) elsewhere.Reader { return elsewhere.NewReader(k.name()) }",
		"renamed":         "func init() { own(Kind{}).run() }\n\ntype own Kind\n\nfunc (own) run() {}",
		"returned":        "func init() { made().name() }",
		"returned_inside": "func init() { run() }\n\nfunc run() any { return func() Kind { return Kind{} }().name() }",
		"sent":            "func init() { c := make(chan Kind, 1); c <- Kind{}; (<-c).name() }",
		"switched":        "func init() { switch made() { case Kind{}: } }",
		"unused":          "var n namer = Kind{}\n\nfunc init() { Kind{}.name() }",
		"unused_result":   "var n namer = made()\n\nfunc init() { println() }",
		"variable":        "var one = Kind{}\n\nfunc init() { one.name() }",
		"variadic":        "func init() { run(Kind{}, Kind{}) }\n\nfunc run(all ...Kind) { all[0].name() }",
		"variadic_spread": "func init() { run([]Kind{{}}...) }\n\nfunc run(all ...Kind) { all[0].name() }",
	} {
		files[name+"/a.go"] = startUpSource(start + code)
	}

	// Go's type checker knows what unsafe does.
	files["measured/a.go"] = startUpSource("func init() { println(size) }" + code)
	files["measured/b.go"] = "package sample\n\nimport \"unsafe\"\n\nvar size = unsafe.Sizeof(Kind{})\n"
	checkStartUp(t, files, nil)
}

// TestFindAnnouncingPackages_KnowsEveryName proves that a package counts by whatever name it calls pkg/op.
//
// The names of the functions say nothing by themselves, because a package can use them for something else.
func TestFindAnnouncingPackages_KnowsEveryName(t *testing.T) {

	const quoted = `"` + framework + `"`
	const announce = "func init() { op.AnnounceProvider(nil) }"
	source := func(imported, body string) string {
		return "package sample\n\nimport " + imported + "\n\n" + body + "\n"
	}
	got, err := announcing(t, map[string]string{
		// These announce a package.
		"by_argument/a.go": source(quoted, "func init() { elsewhere([]any{unknown{op.AnnounceProvider}}) }"),
		"by_dot/a.go":      source(". "+quoted, "func init() { AnnounceProvider(nil) }"),
		"by_name/a.go":     source("framework "+quoted, "func init() { framework.AnnounceResource(nil) }"),
		"by_quotes/a.go":   source("`"+framework+"`", announce),
		"by_variable/a.go": source(quoted, "var announce = (op.AnnounceProvider)\n\nfunc init() { announce(nil) }"),
		"plain/a.go":       source(quoted, announce),
		"plain/go.mod/a":   "This folder makes no module.",
		"plain/b.go":       source(quoted, "func init() { op.AnnounceResource(nil) }"),

		// These don't.
		"another_op/a.go":  source(`"example.com/other/op"`, announce),
		"another_use/a.go": source(quoted, "func init() { op.Announced(nil) }"),
		"comment/a.go":     source(quoted, "// op.AnnounceProvider(nil)\nconst quote = `op.AnnounceProvider`"),
		"own_field/a.go": source(". "+quoted, "type T struct{ AnnounceProvider bool }\n\n"+
			"var _ = T{AnnounceProvider: true}"),
		"own_function/a.go": source("_ "+quoted, "func AnnounceProvider() {}\n\nfunc init() { AnnounceProvider() }"),
		"own_method/a.go": source(". "+quoted, "type T struct{}\n\nfunc (T) AnnounceProvider() {}\n\n"+
			"func init() { T{}.AnnounceProvider() }"),
		"own_variable/a.go": source(quoted, "type T struct{ AnnounceProvider func() }\n\n"+
			"func f(op T) { op.AnnounceProvider() }\n\nfunc init() { f(T{func() {}}) }"),

		// Go builds no package from these, or none that another package can import.
		"hidden/_a.go":      source(quoted, announce),
		"module/a.go":       source(quoted, announce),
		"module/go.mod":     "module example.com/another\n",
		"plain/.old/a.go":   source(quoted, announce),
		"plain/_old/a.go":   source(quoted, announce),
		"program/a.go":      strings.Replace(source(quoted, announce), "package sample", "package main", 1),
		"tagged/a.go":       "//go:build ignore\n\n" + source(quoted, announce),
		"tested/a_test.go":  source(quoted, announce),
		"tool/a.go":         "package sample\n",
		"tool/generator.go": "//go:build ignore\n\npackage main\n\nimport " + quoted + "\n\n" + announce + "\n",

		"plain/testdata/a.go": "package broken {",
		"vendor/another/a.go": source(quoted, announce),
	})

	want := []string{"by_argument", "by_dot", "by_name", "by_quotes", "by_variable", "plain"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v with the error %v, want %v", got, err, want)
	}
}

// TestFindAnnouncingPackages_LeavesOutLostProvider proves that star's code doesn't count once its provider is gone.
//
// What a person or another generator wrote always counts.
func TestFindAnnouncingPackages_LeavesOutLostProvider(t *testing.T) {

	const other = "// Code generated by schema-gen; DO NOT EDIT.\n\n"
	const star = gosource.StarMark + "\n\n"
	const announces = "package gen\n\nimport \"" + framework + "\"\n\nfunc init() { op.AnnounceProvider(nil) }\n"
	got, err := announcing(t, map[string]string{
		"by_hand/gen/announce.go":     announces,
		"foreign/gen/schema.gen.go":   other + announces,
		"kept/gen/provider.gen.go":    star + announces,
		"kept/provider.go":            "package kept\n",
		"moved/gen/provider.gen.go":   star + announces,
		"moved/schema.gen.go":         other + "package moved\n",
		"other/announce/other.gen.go": star + announces,

		"lost/action_names.gen.go":     star + "package lost\n",
		"lost/gen/provider.gen.go":     star + announces,
		"lost/provider_test.go":        "package lost\n",
		"lost/tool.go":                 "//go:build ignore\n\npackage main\n",
		"lost_broken/gen/thing.gen.go": star + "package gen {\n",
		"lost_wholly/gen/thing.gen.go": star + announces,
	})

	want := []string{"by_hand/gen", "foreign/gen", "kept/gen", "moved/gen", "other/announce"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v with the error %v, want %v", got, err, want)
	}
}

// TestFindAnnouncingPackages_StopsAtUnreadableCode proves that no package gets lost because of an error in its code.
//
// It names each error, also when it has found out about the package before. The inventory itself may have an error,
// because the program writes that file again.
func TestFindAnnouncingPackages_StopsAtUnreadableCode(t *testing.T) {

	const announces = "package sample\n\nimport \"" + framework + "\"\n\nfunc init() { op.AnnounceProvider(nil) }\n"
	const broken = "package sample\n\nfunc init( {\n"
	for name, c := range map[string]struct{ text, beside, want string }{
		"command/z.go":               {strings.Replace(broken, "sample", "main", 1), "package main\n", ":3:12: "},
		"provider/gen/empty.gen.go":  {"", announces, ":1:1: "},
		"provider/gen/marked.gen.go": {gosource.StarMark + "\n\n" + broken, announces, ":5:12: "},
		"provider/z.go":              {broken, announces, ":3:12: "},
		"provider/z_windows.go":      {broken, announces, ":3:12: "},
	} {
		beside := filepath.ToSlash(filepath.Dir(name)) + "/a.go"
		got, err := announcing(t, map[string]string{
			"provider/provider.go": "package sample\n",
			beside:                 c.beside,
			name:                   c.text,
		})
		if want := filepath.FromSlash(name) + c.want; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("found %v with the error %v, want an error with %q", got, err, want)
		}
	}

	if got, err := announcing(t, map[string]string{"inventory/inventory.gen.go": broken}); err != nil || len(got) > 0 {
		t.Errorf("with a broken inventory, found %v with the error %v, want neither", got, err)
	}

	missing := filepath.Join(t.TempDir(), "missing")
	if got, err := findAnnouncingPackages([]string{missing}, "", framework); err == nil {
		t.Errorf("in a folder that isn't there, found %v without an error", got)
	}
}
