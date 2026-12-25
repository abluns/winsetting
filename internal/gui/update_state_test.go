package gui

import (
	"slices"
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

func TestResolveMirrorsFallsBackToDefault(t *testing.T) {
	for _, raw := range []string{"", "   ", "not-a-url", "http://insecure.example.com/"} {
		got, dropped := resolveMirrors(raw)
		if !slices.Equal(got, params.DefaultMirrors()) {
			t.Errorf("resolveMirrors(%q) = %v，期望默认镜像", raw, got)
		}
		if raw == "not-a-url" || raw == "http://insecure.example.com/" {
			if dropped == 0 {
				t.Errorf("resolveMirrors(%q) 应报告无效项", raw)
			}
		}
	}
	custom := "https://m1.example.com/"
	got, dropped := resolveMirrors(custom + ",not-a-url")
	if dropped != 1 || !slices.Equal(got, []string{custom}) {
		t.Errorf("resolveMirrors = %v, dropped=%d", got, dropped)
	}
}
