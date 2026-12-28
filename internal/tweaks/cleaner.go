package tweaks

// CleanOption 描述一个可勾选的清理项。
type CleanOption struct {
	ID      string
	Label   string
	Desc    string
	Default bool
}

// CleanGroup 是一组相关的清理项，对应界面中的一个小节。
type CleanGroup struct {
	Title   string
	Options []CleanOption
}

// CleanGroups 返回界面展示的清理分组和全部清理项。
func CleanGroups() []CleanGroup {
	return []CleanGroup{
		{
			Title: "系统",
			Options: []CleanOption{
				{ID: "system.recycle_bin", Label: "清空回收站", Default: true, Desc: "清空所有驱动器上的回收站"},
				{ID: "system.temp_files", Label: "临时文件", Default: true, Desc: "用户临时目录与系统临时目录（Temp / SystemTemp）中的内容"},
				{ID: "system.update_cache", Label: "Windows 更新缓存", Desc: "Windows 更新已下载的安装包缓存"},
				{ID: "system.clipboard", Label: "剪贴板", Default: true, Desc: "清空当前剪贴板内容"},
				{ID: "system.memory_dumps", Label: "内存转储", Default: true, Desc: "系统崩溃转储和用户崩溃转储文件"},
				{ID: "system.chkdsk", Label: "CHKDSK 文件碎片", Default: true, Desc: "磁盘检查留下的 *.chk 文件"},
				{ID: "system.logs", Label: "Windows 日志文件", Default: true, Desc: "Windows 日志目录与系统日志目录中可删除的日志"},
				{ID: "system.etl", Label: "Windows 事件跟踪日志", Default: false, Desc: "Windows 日志目录与 USOShared 中的 *.etl 跟踪日志"},
				{ID: "system.wer", Label: "Windows 错误报告", Default: false, Desc: "Windows 错误报告的归档、队列与临时文件"},
				{ID: "system.dns", Label: "DNS 缓存", Default: false, Desc: "刷新系统 DNS 解析缓存"},
				{ID: "system.start_menu_shortcuts", Label: "开始菜单快捷方式", Default: false, Desc: "开始菜单中目标已不存在的快捷方式"},
				{ID: "system.desktop_shortcuts", Label: "桌面快捷方式", Desc: "桌面中目标已不存在的快捷方式"},
				{ID: "system.driver_logs", Label: "驱动程序安装日志文件", Desc: "setupapi 驱动安装日志"},
				{ID: "system.delivery_optimization", Label: "Windows 交付优化文件", Desc: "交付优化缓存文件"},
				{ID: "system.notifications", Label: "Windows 通知", Desc: "通知区域缓存目录中的图片文件"},
				{ID: "system.network_usage", Label: "网络数据使用情况", Desc: "系统目录 sru 中的网络数据使用记录文件"},
				{ID: "system.network_cache", Label: "Windows 网络缓存", Default: true, Desc: "CryptnetUrlCache 中的 Windows 网络缓存"},
			},
		},
		{
			Title: "高级",
			Options: []CleanOption{
				{ID: "adv.event_logs", Label: "Windows 事件日志", Desc: "清空 Application、System、Security 事件日志（需要管理员权限）"},
				{ID: "adv.prefetch", Label: "过期预读数据", Desc: "30 天未使用的 Prefetch 预读文件"},
				{ID: "adv.menu_order", Label: "菜单排序缓存", Desc: "Windows 开始菜单的排序缓存"},
				{ID: "adv.tray_notify", Label: "托盘通知缓存", Desc: "通知区域图标历史记录"},
				{ID: "adv.window_pos", Label: "窗口位置缓存", Desc: "资源管理器记住的窗口位置和文件夹视图"},
				{ID: "adv.env_path", Label: "系统环境路径", Desc: "PATH 中指向不存在文件夹的条目"},
				{ID: "adv.user_assist", Label: "用户协助历史", Desc: "系统记录的程序使用历史"},
				{ID: "adv.iis_logs", Label: "IIS 日志文件", Desc: "IIS 站点日志目录中的文件"},
			},
		},
		{
			Title: "下载文件",
			Options: []CleanOption{
				{ID: "downloads.apps", Label: "应用/程序", Desc: "下载文件夹顶层的安装包和可执行文件（不进入子文件夹）"},
				{ID: "downloads.archives", Label: "已压缩文件", Desc: "下载文件夹顶层的压缩包和镜像文件（不进入子文件夹）"},
				{ID: "downloads.images", Label: "图片/图像", Desc: "下载文件夹顶层的图片文件（不进入子文件夹）"},
				{ID: "downloads.media", Label: "音频/视频", Desc: "下载文件夹顶层的音视频文件（不进入子文件夹）"},
				{ID: "downloads.documents", Label: "文档", Desc: "下载文件夹顶层的文档文件（不进入子文件夹）"},
				{ID: "downloads.other", Label: "其他", Desc: "下载文件夹顶层中不属于以上类型的文件（不进入子文件夹）"},
			},
		},
	}
}

// CleanSelected 按清理项 ID 依次执行清理，并按清理项汇总结果。
func CleanSelected(ids []string) CleanupResult {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	var result CleanupResult
	for _, group := range CleanGroups() {
		for _, opt := range group.Options {
			if !selected[opt.ID] {
				continue
			}
			out := runCleanOption(opt.ID)
			result.Categories = append(result.Categories, CleanupCategory{
				ID:        opt.ID,
				Name:      group.Title + " · " + opt.Label,
				Freed:     out.freed,
				Removed:   out.removed,
				Failed:    out.failed,
				Scheduled: out.scheduled,
				Note:      out.note,
			})
		}
	}
	return result
}
