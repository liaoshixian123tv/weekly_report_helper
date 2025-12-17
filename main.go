package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
	"gopkg.in/ini.v1"
)

// ========= 設定區 =========
type Config struct {
	TelegramToken string
	SpreadsheetID string
	SheetName     string
	Credentials   string
	ColProject    string
	ColDescribe   string
	ColDetail     string
	StartRow      int
}

var cfg Config

func loadConfig(filename string) error {
	iniCfg, err := ini.Load(filename)
	if err != nil {
		return err
	}

	cfg.TelegramToken = iniCfg.Section("telegram").Key("token").String()
	cfg.SpreadsheetID = iniCfg.Section("google").Key("spreadsheet_id").String()
	cfg.SheetName = iniCfg.Section("google").Key("sheet_name").String()
	cfg.Credentials = iniCfg.Section("google").Key("credentials").String()
	cfg.ColProject = iniCfg.Section("columns").Key("project").String()
	cfg.ColDescribe = iniCfg.Section("columns").Key("describe").String()
	cfg.ColDetail = iniCfg.Section("columns").Key("detail").String()
	cfg.StartRow, _ = iniCfg.Section("columns").Key("start_row").Int()

	return nil
}

// ========= 全域變數與狀態管理 =========
var (
	// 用來儲存使用者的選擇: map[UserID]ProjectName
	userSelections = make(map[int64]string)
	// 讀寫鎖，防止多執行緒同時存取 map 時發生錯誤
	mu sync.RWMutex
)

func main() {
	// 0. 載入設定檔
	if err := loadConfig("config.ini"); err != nil {
		log.Fatalf("無法載入設定檔: %v", err)
	}

	// 1. 初始化
	bot, err := tgbotapi.NewBotAPI(cfg.TelegramToken)
	if err != nil {
		log.Panic(err)
	}
	bot.Debug = true

	ctx := context.Background()
	srv, err := sheets.NewService(ctx, option.WithCredentialsFile(cfg.Credentials))
	if err != nil {
		log.Fatalf("Unable to retrieve Sheets client: %v", err)
	}

	log.Printf("Authorized on account %s", bot.Self.UserName)

	// 2. 監聽訊息
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil {
			continue
		}

		text := update.Message.Text
		chatID := update.Message.Chat.ID

		// 指令路由
		switch {
		case text == "/project":
			// 列出所有專案
			listProjects(bot, srv, chatID)

		case strings.HasPrefix(text, "/select"):
			// 選擇專案
			query := strings.TrimSpace(strings.TrimPrefix(text, "/select"))
			handleSelect(bot, srv, chatID, query)

		case text == "/describe":
			// 查看當前專案描述
			handleContextCommand(bot, srv, chatID, "describe", "")

		case text == "/detail":
			// 查看當前專案日報
			handleContextCommand(bot, srv, chatID, "detail", "")

		case strings.HasPrefix(text, "/write"):
			// 寫入當前專案
			content := strings.TrimSpace(strings.TrimPrefix(text, "/write"))
			if content == "" {
				bot.Send(tgbotapi.NewMessage(chatID, "⚠️ 請輸入內容，例如：/write 完成了首頁切版"))
			} else {
				handleContextCommand(bot, srv, chatID, "write", content)
			}

		case text == "/current":
			// 查看目前選了誰
			showCurrentSelection(bot, chatID)

		default:
			// 可選：如果不符合任何指令，給予提示
			// bot.Send(tgbotapi.NewMessage(chatID, "未知指令，請使用 /project 或 /select"))
		}
	}
}

// ========= 核心功能 =========

// 1. 處理 /select
func handleSelect(bot *tgbotapi.BotAPI, srv *sheets.Service, chatID int64, query string) {
	if query == "" {
		bot.Send(tgbotapi.NewMessage(chatID, "⚠️ 請輸入專案關鍵字，例如：/select ProjectA"))
		return
	}

	// 去 Sheet 找有沒有這個專案
	_, realName := findRowByProject(srv, query)
	if realName == "" {
		bot.Send(tgbotapi.NewMessage(chatID, "❌ 找不到包含 '"+query+"' 的專案"))
		return
	}

	// 寫入記憶體 (State)
	mu.Lock()
	userSelections[chatID] = realName
	mu.Unlock()

	msg := fmt.Sprintf("✅ 已鎖定專案：**%s**\n現在可以使用 /describe, /detail, /write 指令了。", realName)
	bot.Send(tgbotapi.NewMessage(chatID, msg))
}

// 2. 處理依賴上下文的指令 (/describe, /detail, /write)
func handleContextCommand(bot *tgbotapi.BotAPI, srv *sheets.Service, chatID int64, action string, content string) {
	// 取得當前選擇
	mu.RLock()
	projectName, exists := userSelections[chatID]
	mu.RUnlock()

	if !exists {
		bot.Send(tgbotapi.NewMessage(chatID, "⚠️ 你還沒有選擇專案！\n請先輸入 /select <關鍵字>"))
		return
	}

	// 再次確認專案在 Sheet 中的位置 (避免 Sheet 被改過)
	rowIndex, _ := findRowByProject(srv, projectName)
	if rowIndex == -1 {
		bot.Send(tgbotapi.NewMessage(chatID, "❌ 原本選的專案 '"+projectName+"' 似乎被移除了"))
		return
	}

	// 根據動作執行
	switch action {
	case "describe":
		readCellAndReply(bot, srv, chatID, cfg.ColDescribe, rowIndex, "描述", projectName)
	case "detail":
		readCellAndReply(bot, srv, chatID, cfg.ColDetail, rowIndex, "詳細內容", projectName)
	case "write":
		appendLogToProject(bot, srv, chatID, rowIndex, projectName, content)
	}
}

// ========= 輔助邏輯 =========

// 讀取特定格子並回覆
func readCellAndReply(bot *tgbotapi.BotAPI, srv *sheets.Service, chatID int64, col string, row int, title string, projName string) {
	readRange := fmt.Sprintf("%s!%s%d", cfg.SheetName, col, row)
	resp, err := srv.Spreadsheets.Values.Get(cfg.SpreadsheetID, readRange).Do()
	if err != nil {
		bot.Send(tgbotapi.NewMessage(chatID, "讀取失敗"))
		return
	}

	content := "(空白)"
	if len(resp.Values) > 0 && len(resp.Values[0]) > 0 {
		content = fmt.Sprintf("%v", resp.Values[0][0])
	}

	msg := fmt.Sprintf("📂 **%s**\n📄 %s：\n%s", projName, title, content)
	bot.Send(tgbotapi.NewMessage(chatID, msg))
}

// 寫入日報
func appendLogToProject(bot *tgbotapi.BotAPI, srv *sheets.Service, chatID int64, rowIndex int, projName, newContent string) {
	// 1. 讀舊內容
	cellRange := fmt.Sprintf("%s!%s%d", cfg.SheetName, cfg.ColDetail, rowIndex)
	resp, _ := srv.Spreadsheets.Values.Get(cfg.SpreadsheetID, cellRange).Do()

	oldContent := ""
	if len(resp.Values) > 0 && len(resp.Values[0]) > 0 {
		oldContent = fmt.Sprintf("%v", resp.Values[0][0])
	}

	// 2. 組合新內容
	dateStr := getWeekRangeString()
	finalContent := oldContent
	if finalContent != "" {
		finalContent += "\n"
	}
	finalContent += fmt.Sprintf("%s %s", dateStr, newContent)

	// 3. 寫入
	values := &sheets.ValueRange{Values: [][]interface{}{{finalContent}}}
	_, err := srv.Spreadsheets.Values.Update(cfg.SpreadsheetID, cellRange, values).ValueInputOption("RAW").Do()

	if err != nil {
		bot.Send(tgbotapi.NewMessage(chatID, "寫入失敗: "+err.Error()))
	} else {
		bot.Send(tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ 已寫入 **%s**", projName)))
	}
}

// 顯示目前選擇
func showCurrentSelection(bot *tgbotapi.BotAPI, chatID int64) {
	mu.RLock()
	name, ok := userSelections[chatID]
	mu.RUnlock()

	if ok {
		bot.Send(tgbotapi.NewMessage(chatID, "👉 目前鎖定："+name))
	} else {
		bot.Send(tgbotapi.NewMessage(chatID, "🤷‍♂️ 目前沒有選擇任何專案"))
	}
}

// 取得本週日期字串
func getWeekRangeString() string {
	now := time.Now()
	offset := int(time.Monday - now.Weekday())
	if offset > 0 {
		offset = -6
	}
	monday := now.AddDate(0, 0, offset)
	friday := monday.AddDate(0, 0, 4)
	return fmt.Sprintf("[%s~%s]", monday.Format("01/02"), friday.Format("01/02"))
}

// 找專案列號
func findRowByProject(srv *sheets.Service, query string) (int, string) {
	readRange := fmt.Sprintf("%s!%s%d:%s", cfg.SheetName, cfg.ColProject, cfg.StartRow, cfg.ColProject)
	resp, err := srv.Spreadsheets.Values.Get(cfg.SpreadsheetID, readRange).Do()
	if err != nil {
		return -1, ""
	}

	for i, row := range resp.Values {
		if len(row) > 0 {
			projName := fmt.Sprintf("%v", row[0])
			if strings.Contains(strings.ToLower(projName), strings.ToLower(query)) {
				return cfg.StartRow + i, projName
			}
		}
	}
	return -1, ""
}

// 1. 列出所有專案 (/project)
func listProjects(bot *tgbotapi.BotAPI, srv *sheets.Service, chatID int64) {
	// 建立讀取範圍
	readRange := fmt.Sprintf("%s!%s%d:%s", cfg.SheetName, cfg.ColProject, cfg.StartRow, cfg.ColProject)

	// 呼叫 Google API
	resp, err := srv.Spreadsheets.Values.Get(cfg.SpreadsheetID, readRange).Do()
	if err != nil {
		// 【修正點】如果有錯，直接回傳錯誤訊息給 Telegram，這樣我們才知道死在哪
		errorMsg := fmt.Sprintf("❌ 讀取失敗！\n可能原因：\n1. 分頁名稱 '%s' 錯誤\n2. 機器人Email沒有權限\n\n詳細錯誤: %v", cfg.SheetName, err)
		bot.Send(tgbotapi.NewMessage(chatID, errorMsg))
		return
	}

	var sb strings.Builder
	sb.WriteString("📂 專案列表：\n")
	found := false
	for _, row := range resp.Values {
		if len(row) > 0 {
			// 簡單過濾掉空白行
			name := fmt.Sprintf("%v", row[0])
			if name != "" {
				sb.WriteString(fmt.Sprintf("• %s\n", name))
				found = true
			}
		}
	}

	if !found {
		sb.WriteString("(未找到任何專案，請檢查 B 欄是否有資料)")
	} else {
		sb.WriteString("\n💡 請輸入 /select <專案名> 來鎖定")
	}

	bot.Send(tgbotapi.NewMessage(chatID, sb.String()))
}
