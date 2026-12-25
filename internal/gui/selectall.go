package gui

import "github.com/egoist/mygo/ui"

// selectAllCheckbox 用 MyGo 的复选框实现“全选”开关。
// 子项变化通过 isAll 单向同步到复选框显示；只有用户点击复选框
// （OnChange 只由用户操作触发，程序性 Set 不会）才批量写回子项，
// 两条路径分开，避免“取消单个子项 → 全选框变化 → 抹掉其余子项”的反馈环。
//
// isAll 需要读取会跟随子项变化的信号或集合（如 ui.Signal.Get、ui.Set.Len）；
// setAll 执行批量设置；name 是给 MyGo Tester 定位用的可访问名称，
// 可以与显示文本不同。
func selectAllCheckbox(isAll func() bool, setAll func(checked bool), label, name string, disabled func() bool) ui.Element {
	all := ui.NewSignal(isAll())
	ui.Watch(isAll, func(v, _ bool) {
		if all.Peek() != v {
			all.Set(v)
		}
	})
	cb := ui.Checkbox(all, label).
		OnChange(func() { setAll(all.Get()) }).
		Label(name)
	if disabled != nil {
		cb = cb.Disabled(disabled)
	}
	return cb
}
