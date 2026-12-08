package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The empty screen shows what it was given and keeps what the screen adds: the
// searches made before are still reachable under the message.
func TestStateEmptyKeepsTheScreensOwnContent(t *testing.T) {
	tt := ui.NewTester(func() {
		stateEmpty(emptyState{
			Title:  "还没有结果",
			Detail: "输入关键词搜索,或从“源管理”添加一个漫画源。",
			Extra:  func() { ui.Text("旧的搜索") },
		})
	}, 600, 400)
	tt.Frame()
	for _, want := range []string{"还没有结果", "输入关键词搜索,或从“源管理”添加一个漫画源。", "旧的搜索"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("%q is not on the empty screen", want)
		}
	}
}

// A failure with an action: the button is there and pressing it does the work,
// which is what makes the state different from one line of red text.
func TestStateErrorOffersTheWayBack(t *testing.T) {
	pressed := 0
	tt := ui.NewTester(func() {
		stateError("网络超时,请稍后重试",
			stateAction{Label: "重试", Do: func() { pressed++ }},
			stateAction{Label: "换个源", Do: func() { pressed += 10 }},
		)
	}, 600, 400)
	tt.Frame()
	if _, ok := tt.Find("网络超时,请稍后重试"); !ok {
		t.Fatal("the failure is not shown")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	if pressed != 1 {
		t.Fatalf("the first action ran %d times", pressed)
	}
}

// The skeleton is what keeps a slow screen's shape: it is more than a spinner
// and a sentence, and it draws without content.
func TestStateSkeletonsDrawMoreThanALine(t *testing.T) {
	made := func(view func()) int {
		tt := ui.NewTester(view, 900, 700)
		tt.Frame()
		return tt.Stats().Made
	}
	line := made(func() { stateLoading("正在搜索…") })
	for name, view := range map[string]func(){
		"grid":  stateSkeletonGrid,
		"rows":  func() { stateSkeletonRows(6) },
		"panel": stateSkeletonPanel,
	} {
		if got := made(view); got <= line {
			t.Fatalf("%s made %d nodes, a one-line loading state made %d", name, got, line)
		}
	}
}

// One switch puts every screen back on the one-line state, so a screen whose
// skeleton is the wrong size can step back without a build per screen.
func TestLegacyStatesShowTheLineInstead(t *testing.T) {
	modern := &App{}
	tt := ui.NewTester(func() { modern.stateLoadingView(stateSkeletonGrid, "正在搜索…") }, 700, 500)
	tt.Frame()
	if _, ok := tt.Find("正在搜索…"); ok {
		t.Fatal("the skeleton still prints the loading line")
	}

	legacy := &App{legacyStates: true}
	tt = ui.NewTester(func() { legacy.stateLoadingView(stateSkeletonGrid, "正在搜索…") }, 700, 500)
	tt.Frame()
	if _, ok := tt.Find("正在搜索…"); !ok {
		t.Fatal("the fallback does not show the loading line")
	}
}
