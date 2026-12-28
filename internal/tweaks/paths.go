package tweaks

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"com.aimole/winsetting/internal/winapi"
)

// absDir 返回规范化后的绝对目录路径；空路径或相对路径返回空串，避免误清理当前目录。
func absDir(dir string) string {
	if dir == "" {
		return ""
	}
	clean := filepath.Clean(dir)
	if !filepath.IsAbs(clean) {
		return ""
	}
	return clean
}

func downloadsDir() string {
	fallback := filepath.Join(os.Getenv("USERPROFILE"), "Downloads")
	return absDir(winapi.KnownFolder(windows.FOLDERID_Downloads, fallback))
}

func startMenuShortcutDirs() []string {
	return []string{
		absDir(winapi.KnownFolder(windows.FOLDERID_CommonPrograms, filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs"))),
		absDir(winapi.KnownFolder(windows.FOLDERID_Programs, filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"))),
	}
}

func desktopShortcutDirs() []string {
	return []string{
		absDir(winapi.KnownFolder(windows.FOLDERID_Desktop, filepath.Join(os.Getenv("USERPROFILE"), "Desktop"))),
		absDir(winapi.KnownFolder(windows.FOLDERID_PublicDesktop, filepath.Join(os.Getenv("PUBLIC"), "Desktop"))),
	}
}
