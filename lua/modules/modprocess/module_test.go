package modprocess

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LucasAVasco/falcula/internal/testutil"
	"github.com/LucasAVasco/falcula/internal/testutil/testruntime"
	"github.com/LucasAVasco/falcula/service/iface"

	lua "github.com/yuin/gopher-lua"
)

func TestGetProcessCommandFromLuaValue(t *testing.T) {
	L := lua.NewState()
	defer L.Close()
	if err := L.DoString(`list = { "echo", "a", dir = "/tmp" }; bad_dir = { "echo", dir = 1 }`); err != nil {
		t.Fatal(err)
	}

	shell, err := getProcessCommandFromLuaValue(lua.LString("echo hi"))
	if err != nil || !shell.Shell || len(shell.Command) != 1 || shell.Command[0] != "echo hi" {
		t.Errorf("string command = %+v, %v", shell, err)
	}

	list, err := getProcessCommandFromLuaValue(L.GetGlobal("list"))
	if err != nil || list.Shell || len(list.Command) != 2 || list.Dir != "/tmp" {
		t.Errorf("list command = %+v, %v", list, err)
	}

	if cmd, err := getProcessCommandFromLuaValue(lua.LNil); cmd != nil || err != nil {
		t.Errorf("nil command = %+v, %v; want no command", cmd, err)
	}

	for name, value := range map[string]lua.LValue{"number": lua.LNumber(1), "non string dir": L.GetGlobal("bad_dir")} {
		if _, err := getProcessCommandFromLuaValue(value); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestProvider_RunsItsCommandsAsServices(t *testing.T) {
	testutil.RequireShell(t)
	dir := t.TempDir()

	r := testruntime.New(t, nil, nil)
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"process": testruntime.Configure(r, New())})
	L.SetGlobal("dir", lua.LString(dir))

	var svc any
	L.SetGlobal("capture", L.NewFunction(func(L *lua.LState) int {
		svc = L.CheckUserData(1).Value
		return 0
	}))

	err := L.DoString(`
		local process = require("process")
		local provider = process.Provider:new("web", "touch prepared", { "touch", "started", dir = dir })
		assert(provider:get_name() == "web")
		capture(provider:new_service({ start_disabled = false }))
	`)
	if err != nil {
		t.Fatal(err)
	}

	// The service runs the prepare command in the current directory and the main command in its own directory
	t.Chdir(dir)
	runService(t, svc)

	for _, file := range []string{"prepared", "started"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Errorf("the command that creates '%s' did not run: %v", file, err)
		}
	}
}

func TestProvider_InvalidArguments_RaiseErrors(t *testing.T) {
	r := testruntime.New(t, nil, nil)
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"process": testruntime.Configure(r, New())})

	for _, code := range []string{
		`require("process").Provider:new("x", 1, nil)`,
		`require("process").Provider:new("x", nil, true)`,
		`require("process").Provider:new("x", nil, nil, { service_opts = "bad" })`,
		`local p = require("process").Provider:new("x"); p.get_name()`,
	} {
		if err := L.DoString(code); err == nil {
			t.Errorf("%s: expected an error", code)
		}
	}
}

func TestProvider_ServiceFile_IsRelativeToTheScript(t *testing.T) {
	dir := t.TempDir()
	r := testruntime.New(t, nil, nil)
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"process": testruntime.Configure(r, New())})

	var services []any
	L.SetGlobal("capture", L.NewFunction(func(L *lua.LState) int {
		services = append(services, L.CheckUserData(1).Value)
		return 0
	}))

	script := testutil.WriteFile(t, filepath.Join(dir, "main.lua"), `
		local process = require("process")
		local provider = process.Provider:new("web", nil, "true")
		capture(provider:new_service({ file = "src/main.go" }))
		capture(provider:new_service({ file = "/abs/file" }))
		capture(provider:new_service())
	`)
	if err := L.DoFile(script); err != nil {
		t.Fatal(err)
	}

	want := []string{filepath.Join(dir, "src", "main.go"), "/abs/file", ""}
	for i, svc := range services {
		owner, ok := svc.(iface.FileOwner)
		if !ok {
			t.Fatalf("service %d (%T) does not implement iface.FileOwner", i, svc)
		}
		if got := owner.GetFile(); got != want[i] {
			t.Errorf("service %d file = %q, want %q", i, got, want[i])
		}
	}
}

func TestProvider_CwdRelativeToScriptAndOverriddenByServiceOrCommand(t *testing.T) {
	testutil.RequireShell(t)
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	overrideDir := filepath.Join(dir, "override")
	cmdDir := filepath.Join(dir, "cmd")
	for _, d := range []string{subDir, overrideDir, cmdDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	r := testruntime.New(t, nil, nil)
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"process": testruntime.Configure(r, New())})
	L.SetGlobal("cmd_dir", lua.LString(cmdDir))

	var services []any
	L.SetGlobal("capture", L.NewFunction(func(L *lua.LState) int {
		services = append(services, L.CheckUserData(1).Value)
		return 0
	}))

	script := testutil.WriteFile(t, filepath.Join(dir, "main.lua"), `
		local process = require("process")
		local provider = process.Provider:new("web", "touch from_prepare", { "touch", "from_main", dir = cmd_dir }, { cwd = "sub" })
		capture(provider:new_service())
		capture(provider:new_service({ cwd = "override" }))
	`)
	if err := L.DoFile(script); err != nil {
		t.Fatal(err)
	}

	runService(t, services[0])
	runService(t, services[1])

	for _, path := range []string{
		filepath.Join(subDir, "from_prepare"),
		filepath.Join(overrideDir, "from_prepare"),
		filepath.Join(cmdDir, "from_main"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected file '%s' to be created: %v", path, err)
		}
	}
}

func TestDirectNewServiceAndList(t *testing.T) {
	testutil.RequireShell(t)
	dir := t.TempDir()
	subDir := filepath.Join(dir, "api")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	r := testruntime.New(t, nil, nil)
	L := testutil.NewLuaState(t, map[string]testutil.ModuleLoader{"process": testruntime.Configure(r, New())})

	var services []any
	L.SetGlobal("capture", L.NewFunction(func(L *lua.LState) int {
		services = append(services, L.CheckUserData(1).Value)
		return 0
	}))

	script := testutil.WriteFile(t, filepath.Join(dir, "main.lua"), `
		local process = require("process")
		local svc = process.new_service("api", "touch prep", "touch run", {
			cwd = "api",
			file = "api/main.go",
		})
		capture(svc)

		local disabled = process.new_service("disabled_svc", nil, "true", { start_disabled = true })
		capture(disabled)

		local list = process.new_service_list({
			{ "one", nil, "touch one", { cwd = "api" } },
			{ "two", "touch two_prep", "touch two_run", { cwd = "api" } },
		})
		assert(#list == 2)
		capture(list[1])
		capture(list[2])

		local ok, err = pcall(process.new_service_list, { 123 })
		assert(not ok and tostring(err):find("must be a table"), tostring(err))
	`)
	if err := L.DoFile(script); err != nil {
		t.Fatal(err)
	}

	// Verify metadata on direct services
	direct := services[0].(iface.Service)
	if direct.GetName() != "api" || direct.GetOpts().StartDisabled {
		t.Fatalf("direct service name=%q opts=%+v", direct.GetName(), direct.GetOpts())
	}
	if got, want := services[0].(iface.FileOwner).GetFile(), filepath.Join(dir, "api", "main.go"); got != want {
		t.Errorf("direct service file = %q, want %q", got, want)
	}
	disabledSvc := services[1].(iface.Service)
	if disabledSvc.GetName() != "disabled_svc" || !disabledSvc.GetOpts().StartDisabled {
		t.Fatalf("disabled service name=%q opts=%+v", disabledSvc.GetName(), disabledSvc.GetOpts())
	}

	for _, svc := range []*any{&services[0], &services[2], &services[3]} {
		runService(t, *svc)
	}

	for _, file := range []string{"prep", "run", "one", "two_prep", "two_run"} {
		if _, err := os.Stat(filepath.Join(subDir, file)); err != nil {
			t.Errorf("expected '%s' to be created in api/: %v", file, err)
		}
	}
}
