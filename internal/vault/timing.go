package vault

import (
	"log/slog"
	"time"
)

// slowOpThreshold 超过这个耗时的操作记为 WARN。
// 用户反馈「很慢」时，日志里直接 grep 这一级就能定位是哪一步。
// 测试可缩短，避免为了触发 WARN 真等一秒。
var slowOpThreshold = time.Second

// trackOp 记录一次操作的耗时。
//
// 返回的函数在操作结束时调用一次，附带的键值对会一起写进日志：
//
//	done := trackOp("scan")
//	defer func() { done("total", result.Total) }()
//
// 扫描、市场刷新、备份这类操作没有固定耗时，也不会出现在错误日志里；
// 没有这条记录时，只能靠猜知道卡在哪一步。
func trackOp(name string) func(...any) {
	start := time.Now()
	return func(extra ...any) {
		took := time.Since(start)
		args := make([]any, 0, 4+len(extra))
		args = append(args, "took", took.Round(time.Millisecond))
		args = append(args, extra...)
		if took >= slowOpThreshold {
			slog.Warn(name+" finished", args...)
			return
		}
		slog.Info(name+" finished", args...)
	}
}
