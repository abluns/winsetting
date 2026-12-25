package gui

import (
	"testing"

	"com.aimole/winsetting/internal/params"
	"com.aimole/winsetting/internal/update"
)

func TestUpdateStatusText(t *testing.T) {
	rel := &update.Release{TagName: "v0.1.1226"}
	cases := []struct {
		name  string
		state updateState
		want  string
	}{
		{"idle", updateState{}, "检查更新"},
		{"checking", updateState{checking: true}, "正在检查更新…"},
		{"downloading", updateState{phase: updatePhaseDownload}, "正在下载更新…"},
		{"failed", updateState{err: "boom", checked: true}, "检查更新失败"},
		{"available", updateState{available: true, latest: rel, checked: true}, "发现新版本 0.1.1226，点击下载更新"},
		{"latest", updateState{checked: true}, "已是最新版本"},
	}
	for _, tc := range cases {
		if got := updateStatusText(tc.state); got != tc.want {
			t.Errorf("%s: updateStatusText = %q，期望 %q", tc.name, got, tc.want)
		}
	}
}

func TestUpdateProgress(t *testing.T) {
	states := []updateState{
		{phase: updatePhaseVerify},
		{phase: updatePhaseApply},
		{phase: updatePhaseDownload, cancelling: true},
		{phase: updatePhaseDownload, progress: 512, total: 1024},
	}
	wants := []string{"正在校验 SHA256…", "校验通过，正在关闭并安装…", "正在取消更新…", "正在下载 512 B / 1.0 KB"}
	for i, state := range states {
		if got := updateProgressText(state); got != wants[i] {
			t.Errorf("states[%d] updateProgressText = %q，期望 %q", i, got, wants[i])
		}
	}
	if got := updateProgressValue(updateState{progress: 512, total: 1024}); got != 0.5 {
		t.Errorf("updateProgressValue = %v，期望 0.5", got)
	}
	if got := updateProgressValue(updateState{}); got != 0 {
		t.Errorf("总量未知时进度 = %v，期望 0", got)
	}
}

func TestResolveMirrorFallsBackToDefault(t *testing.T) {
	for _, raw := range []string{"", "   "} {
		got, invalid := resolveMirror(raw)
		if got != params.DefaultMirror || invalid {
			t.Errorf("resolveMirror(%q) = %q, %v，期望默认镜像且不算无效", raw, got, invalid)
		}
	}
	for _, raw := range []string{"not-a-url", "http://insecure.example.com/", "https://a.example.com/,https://b.example.com/"} {
		got, invalid := resolveMirror(raw)
		if got != params.DefaultMirror || !invalid {
			t.Errorf("resolveMirror(%q) = %q, %v，期望回退默认并报告无效", raw, got, invalid)
		}
	}
	if got, invalid := resolveMirror("https://m1.example.com"); got != "https://m1.example.com/" || invalid {
		t.Errorf("resolveMirror 自定义地址 = %q, %v", got, invalid)
	}
}
