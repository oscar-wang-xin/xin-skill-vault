package xinhelper

import (
	"database/sql"
	"time"
)

// promptPinTimeLayout 与主程序 vault 一致：定宽纳秒，字符串顺序即时间顺序。
const promptPinTimeLayout = "2006-01-02T15:04:05.000000000Z"

// LoadPromptPins 读「提示词卡片置顶」表（与主程序共用同一个 vault.db）。
//
// 表不存在 / 打不开的时候返回空 map —— 置顶读不到不该让浮窗列表挂掉。
func LoadPromptPins(conn *sql.DB) map[string]string {
	out := map[string]string{}
	if conn == nil {
		return out
	}
	rows, err := conn.Query("SELECT prompt_id, created_at FROM prompt_pins")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return out
		}
		out[id] = at
	}
	// rows.Scan 出错会立刻返回，但迭代中途出错（比如读到一半连接断了）只有
	// rows.Err() 能看见：那时已经读到的置顶照用，剩下的当作没有 —— 置顶读不到
	// 不该让浮窗列表挂掉。
	if err := rows.Err(); err != nil {
		Debugf("LoadPromptPins: 迭代中途出错，只用已读到的置顶: %v", err)
	}
	return out
}

// SetPromptPin 置顶 / 取消置顶一条提示词（写 vault.db 的 prompt_pins，与主程序同一份数据）。
//
// 可以多条置顶；置顶时间用定宽 UTC 纳秒字符串，重复置顶会刷新时间、把它重新推到最前。
func SetPromptPin(conn *sql.DB, id string, pinned bool) error {
	if pinned {
		now := time.Now().UTC().Format(promptPinTimeLayout)
		_, err := conn.Exec(`
INSERT INTO prompt_pins (prompt_id, created_at) VALUES (?, ?)
ON CONFLICT(prompt_id) DO UPDATE SET created_at = excluded.created_at`, id, now)
		return err
	}
	_, err := conn.Exec("DELETE FROM prompt_pins WHERE prompt_id = ?", id)
	return err
}
