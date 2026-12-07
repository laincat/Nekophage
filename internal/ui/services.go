package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/laincat/veneracat-core/service"

	"github.com/laincat/nekophage/internal/services"
)

// servicePanel is the state of the service-plugin section of the source
// manager. It is small on purpose: the list is what is installed, and the
// editor edits one account key at a time.
type servicePanel struct {
	rows     []services.Record
	selected string
	key      string
	value    string
	removing string
	busy     string
	errText  string
	notice   string
	// methods is what each service said it offers, filled on demand.
	methods map[string][]service.Method
	// running names the "id/method" call in flight, result its last answer.
	running string
	result  map[string]string
	// payload is the JSON text handed to the method, and resultFull says which
	// answers are shown in full rather than truncated.
	payload    string
	resultFull map[string]bool
	// cancel stops the method that is running, if one is.
	cancel context.CancelFunc
}

// methodLabel is what a method button says: its title when it has one, its
// name otherwise.
func methodLabel(m service.Method) string {
	if strings.TrimSpace(m.Title) != "" {
		return m.Title
	}
	return m.Name
}

// shortResult trims a JSON answer to something a panel can show without
// pushing everything else off the window.
func shortResult(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 240 {
		return text[:240] + "…"
	}
	return text
}

// refreshServices reads the installed services from the profile.
func (a *App) refreshServices() {
	rows, err := services.List(a.core.DataDir())
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.svc.errText = explain(err)
		return
	}
	a.svc.rows = rows
	if a.svc.selected == "" && len(rows) > 0 {
		a.svc.selected = rows[0].ID
	}
	if a.svc.selected != "" {
		found := false
		for _, rec := range rows {
			if rec.ID == a.svc.selected {
				found = true
			}
		}
		if !found {
			a.svc.selected = ""
		}
	}
}

// servicesSection draws the service plugins: what is installed, where to
// install another one, and the account values of the selected one.
func (a *App) servicesSection(t *ui.Theme) {
	p := &a.svc
	ui.Divider()
	ui.Row().Style(s.Padding(8, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Textf("服务插件 %d 个", len(p.rows)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1))
		ui.Button("安装服务包…").Disabled(p.busy != "").Key("service-install").OnClick(func() {
			defer bump()
			a.installServiceFile()
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.errText != "" {
		ui.Text(p.errText).Style(s.Padding(0, 16), s.TextColor(s.RGB(224, 49, 49)), s.FontSize(12)).Selectable()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.notice != "" {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(p.notice).Style(s.Padding(0, 16), s.TextColor(t.TextMuted), s.FontSize(12)).Selectable()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.busy != "" {
		ui.Row().Style(s.Padding(0, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner()
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(p.busy).Style(s.FontSize(12), s.TextColor(t.TextMuted))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(p.rows) == 0 {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("还没有安装服务。服务包是带 service.json 的 zip。").Style(s.Padding(6, 16), s.TextColor(t.TextMuted), s.FontSize(12))
		return
	}
	for _, rec := range p.rows {
		a.serviceRow(t, rec)
		a.serviceMethods(t, rec)
	}
	a.serviceAccountEditor(t)
}

// serviceRow shows one installed service.
func (a *App) serviceRow(t *ui.Theme, rec services.Record) {
	line := serviceLine(rec)
	id := rec.ID
	ui.Row().Style(s.Padding(6, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(rec.Name).Style(s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		ui.Button("方法").Key("service-methods:" + id).OnClick(func() {
			defer bump()
			a.loadServiceMethods(id)
		})
		// TODO(mygo 1.0): this handler changes a.svc.selected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button("账号").Key("service-accounts:" + id).OnClick(func() {
			defer bump()
			a.mu.Lock()
			a.svc.selected = id
			a.mu.Unlock()
		})
		if a.svc.removing == id {
			ui.Spinner()
		} else {
			ui.Button("移除").Key("service-remove:" + id).OnClick(func() {
				defer bump()
				a.removeService(id)
			})
		}
	})
}

// serviceLine is what a row says about a service: identity, requested
// permissions and how many account values exist.
func serviceLine(rec services.Record) string {
	parts := []string{rec.ID, "v" + rec.Version}
	if len(rec.Permissions) > 0 {
		names := make([]string, 0, len(rec.Permissions))
		for _, p := range rec.Permissions {
			names = append(names, string(p))
		}
		parts = append(parts, "权限 "+strings.Join(names, ","))
	} else {
		parts = append(parts, "无权限")
	}
	if rec.Accounts > 0 {
		parts = append(parts, "账号 "+strconv.Itoa(rec.Accounts))
	}
	if rec.Origin != "" {
		parts = append(parts, rec.Origin)
	}
	return strings.Join(parts, " · ")
}

// serviceMethods shows what a service said it offers, once it was asked.
func (a *App) serviceMethods(t *ui.Theme, rec services.Record) {
	p := &a.svc
	methods, asked := p.methods[rec.ID]
	if !asked {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(methods) == 0 {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("该服务没有提供可运行的方法。").Style(s.Padding(0, 32, 6, 16), s.FontSize(11), s.TextColor(t.TextMuted))
		return
	}
	ui.Row().Style(s.Padding(0, 32, 6, 16), s.Gap(6), s.Align(s.Center)).Children(func() {
		// No Key here: MyGo initialises an input's state at construction, so a
		// key set afterwards panics. The binding pointer identifies it.
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.payload in a *ui.Signal and pass it
		inputSig1 := strSignal("field:p.payload", func() string { return p.payload })
		ui.TextInput(inputSig1).OnChange(func() { p.payload = inputSig1.Get() }).Placeholder("参数 JSON（可空）").Style(s.Width(220))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, method := range methods {
			key := rec.ID + "/" + method.Name
			if p.running == key {
				ui.Spinner()
				continue
			}
			method := method
			ui.Button(methodLabel(method)).Key("service-run:" + key).OnClick(func() {
				defer bump()
				a.runServiceMethod(rec.ID, method.Name)
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.running != "" {
			ui.Button("取消").Key("service-cancel").OnClick(func() {
				defer bump()
				if p.cancel != nil {
					p.cancel()
				}
			})
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if result := p.result[rec.ID]; result != "" {
		full := p.resultFull[rec.ID]
		ui.Row().Style(s.Padding(0, 32, 6, 16), s.Gap(6), s.Align(s.Center)).Children(func() {
			if full || len(shortResult(result)) < len(result) {
				// TODO(mygo 1.0): this handler changes p.resultFull, p.resultFull[rec.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(map[bool]string{true: "收起", false: "展开"}[full]).Key("service-result:" + rec.ID).OnClick(func() {
					defer bump()
					if p.resultFull == nil {
						p.resultFull = map[string]bool{}
					}
					p.resultFull[rec.ID] = !full
				})
			}
			if full {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(result).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1)).Selectable()
			} else {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(shortResult(result)).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true), s.Grow(1))
			}
		})
	}
}

// methodPayload reads the argument field: empty means no payload, anything else
// has to be JSON. Sending invalid text would make the service fail with a
// parsing error that says nothing about the field the user typed in.
func methodPayload(text string) (json.RawMessage, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	if !json.Valid([]byte(text)) {
		return nil, errors.New("参数不是合法 JSON")
	}
	return json.RawMessage(text), nil
}

// serviceSupervisor opens, once per window, the supervisor that runs services.
// Keeping one means a service stays compiled between calls and a call can be
// cancelled by interrupting the runtime that is running it.
func (a *App) serviceSupervisor() (*service.Supervisor, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.svcSup != nil {
		return a.svcSup, nil
	}
	sup, err := services.NewSupervisor(a.core.DataDir(), "Nekophage")
	if err != nil {
		return nil, err
	}
	a.svcSup = sup
	a.svcSweep = make(chan struct{})
	go a.sweepServices(sup, a.svcSweep)
	return sup, nil
}

// sweepServices unloads services nobody has used for a while. Core keeps a
// service loaded so a second call is cheap, but a service that stays resident
// keeps its runtime memory with it; the window owns the lifetime and releases
// the idle ones.
func (a *App) sweepServices(sup *service.Supervisor, stop <-chan struct{}) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			sup.Sweep()
		}
	}
}

// closeServiceSupervisor unloads every service; the window calls it when it
// closes so a background script does not outlive the panel.
func (a *App) closeServiceSupervisor() {
	a.mu.Lock()
	sup := a.svcSup
	stop := a.svcSweep
	a.svcSup = nil
	a.svcSweep = nil
	a.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if sup != nil {
		sup.Close()
	}
}

// loadServiceMethods asks a service what it offers.
func (a *App) loadServiceMethods(id string) {
	a.mu.Lock()
	a.svc.busy = "正在询问 " + id + "…"
	a.mu.Unlock()
	go func() {
		owner, done := a.manageContext()
		defer done()
		ctx, cancel := context.WithTimeout(owner, 30*time.Second)
		defer cancel()
		sup, err := a.serviceSupervisor()
		var methods []service.Method
		if err == nil {
			methods, err = sup.Describe(ctx, id)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.svc.busy = ""
			if a.svc.methods == nil {
				a.svc.methods = map[string][]service.Method{}
			}
			if err != nil {
				a.svc.errText = explain(err)
				return
			}
			a.svc.errText = ""
			a.svc.methods[id] = methods
			a.svc.notice = ""
		})
	}()
}

// runServiceMethod runs one method and shows its answer.
func (a *App) runServiceMethod(id, method string) {
	key := id + "/" + method
	a.mu.Lock()
	a.svc.running = key
	a.mu.Unlock()
	payload, payloadErr := methodPayload(a.svc.payload)
	if payloadErr != nil {
		a.svc.running = ""
		a.svc.errText = payloadErr.Error()
		return
	}
	// A method runs while the window is open, not for as long as the app runs:
	// closing the panel cancels it, and the supervisor interrupts the script.
	owner, done := a.manageContext()
	ctx, cancel := context.WithTimeout(owner, 60*time.Second)
	a.mu.Lock()
	a.svc.cancel = cancel
	a.mu.Unlock()
	go func() {
		defer done()
		defer cancel()
		sup, err := a.serviceSupervisor()
		var out []byte
		if err == nil {
			out, err = sup.Call(ctx, id, method, payload)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.svc.running = ""
			a.svc.cancel = nil
			if a.svc.result == nil {
				a.svc.result = map[string]string{}
			}
			if err != nil {
				a.svc.errText = explain(err)
				return
			}
			a.svc.errText = ""
			a.svc.result[id] = string(out)
		})
	}()
}

// serviceAccountEditor edits one account key of the selected service. Values
// are write-only here: the list shows which keys exist, never what they hold.
func (a *App) serviceAccountEditor(t *ui.Theme) {
	p := &a.svc
	ids := make([]string, 0, len(p.rows))
	for _, rec := range p.rows {
		ids = append(ids, rec.ID)
	}
	if p.selected == "" {
		p.selected = ids[0]
	}
	ui.Row().Style(s.Padding(8, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		selectedSig := strSignal("service-selected", func() string { return p.selected })
		keepSignal(selectedSig, func() string { return p.selected })
		ui.Select(selectedSig, ids).Style(s.Width(180)).Label("服务").Disabled(p.busy != "").OnChange(func() {
			p.selected = selectedSig.Get()
			bump()
		})
	})
	ui.Row().Style(s.Padding(0, 16, 8, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.key in a *ui.Signal and pass it
		inputSig2 := strSignal("field:p.key", func() string { return p.key })
		ui.TextInput(inputSig2).OnChange(func() { p.key = inputSig2.Get() }).Placeholder("账号键，如 user").Style(s.Width(180))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.value in a *ui.Signal and pass it
		inputSig3 := strSignal("field:p.value", func() string { return p.value })
		ui.TextInput(inputSig3).OnChange(func() { p.value = inputSig3.Get() }).Placeholder("值").Password(true).Style(s.Grow(1))
		ui.PrimaryButton("保存").Disabled(p.busy != "" || p.selected == "").Key("service-account-save").OnClick(func() {
			defer bump()
			a.saveServiceAccount()
		})
		ui.Button("删除").Disabled(p.busy != "" || p.selected == "").Key("service-account-delete").OnClick(func() {
			defer bump()
			a.deleteServiceAccount()
		})
	})
	keys := a.serviceAccountKeys(p.selected)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(keys) == 0 {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("该服务还没有账号值；secrets 权限只有保存后才会生效。").Style(s.Padding(0, 16, 8, 16), s.FontSize(12), s.TextColor(t.TextMuted))
		return
	}
	// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Textf("已保存的键：%s（值不显示）", strings.Join(keys, "、")).Style(s.Padding(0, 16, 8, 16), s.FontSize(12), s.TextColor(t.TextMuted))
}

// serviceAccountKeys reads the stored key names of one service.
func (a *App) serviceAccountKeys(id string) []string {
	if id == "" {
		return nil
	}
	accounts, err := services.OpenAccounts(a.core.DataDir(), id)
	if err != nil {
		return nil
	}
	keys, err := accounts.Keys()
	if err != nil {
		return nil
	}
	return keys
}

// installServiceFile asks for a package and installs it.
func (a *App) installServiceFile() {
	a.mu.Lock()
	a.svc.start("正在选择服务包…")
	a.mu.Unlock()
	a.manageWin.Update(bump)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.manageWin, Title: "选择服务包",
			Filters: []mygo.FileFilter{{Name: "服务包", Extensions: []string{"zip"}}},
		})
		if err != nil || len(paths) == 0 {
			a.manageWin.Update(func() {
				defer bump()
				a.svc.busy, a.svc.errText = "", ""
			})
			return
		}
		a.manageWin.Update(func() { defer bump(); a.svc.busy = "正在安装服务包…" })
		archive, err := os.ReadFile(paths[0])
		if err == nil {
			sum := sha256.Sum256(archive)
			ctx, cancel := a.manageContext()
			defer cancel()
			ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
			defer cancel()
			var rec *services.Record
			rec, err = services.Install(ctx, a.core.DataDir(), "file:"+baseName(paths[0]), hex.EncodeToString(sum[:]), archive)
			a.manageWin.Update(func() {
				defer bump()
				a.svc.done(err, "")
				if err == nil {
					a.svc.selected = rec.ID
					a.svc.notice = "已安装 " + rec.Name
				}
				a.refreshServices()
			})
			return
		}
		a.manageWin.Update(func() {
			defer bump()
			a.svc.done(err, "")
		})
	}()
}

// removeService uninstalls one service.
func (a *App) removeService(id string) {
	a.mu.Lock()
	a.svc.removing = id
	a.mu.Unlock()
	go func() {
		err := services.Remove(a.core.DataDir(), id)
		a.manageWin.Update(func() {
			defer bump()
			a.svc.removing = ""
			a.refreshServices()
			if err != nil {
				a.svc.errText = explain(err)
				return
			}
			a.svc.notice = "已移除 " + id
			a.svc.errText = ""
		})
	}()
}

// saveServiceAccount stores one account value for the selected service.
func (a *App) saveServiceAccount() {
	id, key, value := a.svc.selected, strings.TrimSpace(a.svc.key), a.svc.value
	if key == "" {
		a.svc.errText = "账号键不能为空"
		return
	}
	a.mu.Lock()
	a.svc.busy = "正在保存账号值…"
	a.mu.Unlock()
	go func() {
		accounts, err := services.OpenAccounts(a.core.DataDir(), id)
		if err == nil {
			owner, done := a.manageContext()
			defer done()
			ctx, cancel := context.WithTimeout(owner, 20*time.Second)
			defer cancel()
			err = accounts.Set(ctx, key, value)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.svc.busy = ""
			if err != nil {
				a.svc.errText = explain(err)
				return
			}
			a.svc.errText = ""
			a.svc.notice = "已保存账号项 " + key
			a.svc.value = ""
			a.refreshServices()
		})
	}()
}

// deleteServiceAccount removes one account value of the selected service.
func (a *App) deleteServiceAccount() {
	id, key := a.svc.selected, strings.TrimSpace(a.svc.key)
	if key == "" {
		a.svc.errText = "账号键不能为空"
		return
	}
	a.mu.Lock()
	a.svc.busy = "正在删除账号值…"
	a.mu.Unlock()
	go func() {
		accounts, err := services.OpenAccounts(a.core.DataDir(), id)
		if err == nil {
			owner, done := a.manageContext()
			defer done()
			ctx, cancel := context.WithTimeout(owner, 20*time.Second)
			defer cancel()
			err = accounts.Remove(ctx, key)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.svc.busy = ""
			if err != nil {
				a.svc.errText = explain(err)
				return
			}
			a.svc.errText = ""
			a.svc.notice = "已删除账号项 " + key
			a.refreshServices()
		})
	}()
}

// start marks what the panel is doing.
func (p *servicePanel) start(what string) {
	p.busy, p.errText, p.notice = what, "", ""
}

// done records the result of one action.
func (p *servicePanel) done(err error, notice string) {
	p.busy = ""
	if err != nil {
		p.errText = explain(err)
		p.notice = ""
		return
	}
	p.errText = ""
	if notice != "" {
		p.notice = notice
	}
}

// baseName is the file name of a path, for an install origin.
func baseName(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}
