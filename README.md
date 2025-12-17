# UIC Weekly Report Helper

一個 Telegram Bot，用於協助透過 Google Sheets 管理週報。使用者可以透過 Telegram 指令查看專案列表、選擇專案、檢視描述與詳細內容，並快速寫入工作日誌。

## 功能特色

- 透過 Telegram Bot 與 Google Sheets 整合
- 支援多使用者同時操作（每位使用者獨立的專案選擇狀態）
- 自動產生週日期區間標記（如 `[12/16~12/20]`）
- 支援模糊搜尋專案名稱

## 指令列表

| 指令 | 說明 |
|------|------|
| `/project` | 列出所有專案 |
| `/select <關鍵字>` | 選擇專案（支援模糊搜尋） |
| `/current` | 查看目前選擇的專案 |
| `/describe` | 查看當前專案的描述 |
| `/detail` | 查看當前專案的詳細內容/日報 |
| `/write <內容>` | 寫入工作日誌到當前專案 |

## 安裝與設定

### 前置需求

- Go 1.24+
- Telegram Bot Token（透過 [@BotFather](https://t.me/BotFather) 取得）
- Google Cloud 專案並啟用 Google Sheets API
- Google Service Account 憑證（credentials.json）

### 1. 下載專案

```bash
git clone <repository-url>
cd uic_weekly_report_helper
```

### 2. 設定 Google Sheets API

1. 前往 [Google Cloud Console](https://console.cloud.google.com/)
2. 建立專案或選擇現有專案
3. 啟用 **Google Sheets API**
4. 建立 Service Account 並下載 JSON 憑證
5. 將憑證檔案命名為 `credentials.json` 並放置於專案根目錄
6. 將 Service Account 的 Email(JSON憑證裡面有) 加入 Google Sheets 的共用權限（至少需要編輯權限）

### 3. 設定 config.ini

複製或建立 `config.ini` 檔案：

```ini
[telegram]
token = YOUR_TELEGRAM_BOT_TOKEN

[google]
spreadsheet_id = YOUR_SPREADSHEET_ID
sheet_name = YOUR_SHEET_NAME
credentials = credentials.json

[columns]
project = B
describe = E
detail = L
start_row = 4
```

**參數說明：**

| 參數 | 說明 |
|------|------|
| `token` | Telegram Bot Token |
| `spreadsheet_id` | Google Sheets 的 ID（從網址中取得，見下方說明） |
| `sheet_name` | 工作表（分頁）名稱 |
| `credentials` | Service Account 憑證檔案路徑 |
| `project` | 專案名稱所在的欄位 |
| `describe` | 專案描述所在的欄位 |
| `detail` | 詳細內容/日報所在的欄位 |
| `start_row` | 資料起始列（跳過標題列） |

**如何取得 spreadsheet_id：**

從 Google Sheets 網址中擷取，ID 位於 `/d/` 和 `/edit` 之間：

```
https://docs.google.com/spreadsheets/d/1AbCdEfGhIjKlMnOpQrStUvWxYz1234567890/edit#gid=0
                                       └────────────────────────────────────┘
                                                    這段就是 spreadsheet_id
```

範例：
- 網址：`https://docs.google.com/spreadsheets/d/1AbCdEfGhIjKlMnOpQrStUvWxYz1234567890/edit#gid=0`
- spreadsheet_id：`1AbCdEfGhIjKlMnOpQrStUvWxYz1234567890`

### 4. 編譯與執行

```bash
# 安裝依賴
go mod download

# 編譯
go build -o mybot

# 執行
./mybot
```

## 部署到 Google Compute Engine (GCE)

將 Bot 部署到 GCE 虛擬機，讓它 24 小時運行。

### 1. 編譯 Linux 版本

在本機（Mac/Windows）執行交叉編譯：

```bash
GOOS=linux GOARCH=amd64 go build -o mybot
```

### 2. 建立 GCE 虛擬機

1. 前往 [Google Cloud Console](https://console.cloud.google.com/)
2. 左側選單找 **Compute Engine** → **VM 執行個體**
3. 點擊 **建立執行個體**
4. 設定（免費額度配置）：
   - **名稱**：`telegram-bot-vm`（或自訂）
   - **區域**：`us-central1`（愛荷華）或 `us-west1`（奧勒岡）
   - **機器類型**：`e2-micro`（2 vCPU，1 GB 記憶體）
   - **開機磁碟**：Debian Linux，磁碟大小改為 **30 GB**（標準永久磁碟）
5. 點擊 **建立**

### 3. 上傳檔案到虛擬機

1. 等待 VM 狀態變成綠色勾勾
2. 在列表最右邊點擊 **SSH** 按鈕，開啟終端機視窗
3. 點擊右上角 **齒輪圖示 ⚙️** → **上傳檔案**
4. 上傳以下檔案：
   - `mybot`（編譯好的執行檔）
   - `credentials.json`（Google 憑證）
   - `config.ini`（設定檔）

### 4. 執行程式

在 SSH 視窗中依序執行：

```bash
# 給予執行權限
chmod +x mybot

# 測試執行（看到 "Authorized on account..." 表示成功）
./mybot

# 按 Ctrl+C 停止測試
```

讓程式在背景持續執行：

```bash
nohup ./mybot > bot.log 2>&1 &
```

### 5. 確認運行狀態

```bash
ps aux | grep mybot
```

如果看到包含 `./mybot` 的輸出，表示部署成功！

### 更新程式

當需要更新程式時：

```bash
# 1. 在本機重新編譯
GOOS=linux GOARCH=amd64 go build -o mybot

# 2. SSH 連進 GCE，終止舊程式
pkill mybot

# 3. 上傳新的 mybot 檔案（透過 SSH 視窗的上傳功能）

# 4. 重新執行
chmod +x mybot
nohup ./mybot > bot.log 2>&1 &
```

## 使用範例

```
使用者: /project
Bot: 📂 專案列表：
     • ProjectA
     • ProjectB
     • ProjectC

     💡 請輸入 /select <專案名> 來鎖定

使用者: /select ProjectA
Bot: ✅ 已鎖定專案：ProjectA
     現在可以使用 /describe, /detail, /write 指令了。

使用者: /write 完成首頁切版
Bot: ✅ 已寫入 ProjectA
```

## 依賴套件

- [telegram-bot-api](https://github.com/go-telegram-bot-api/telegram-bot-api) - Telegram Bot SDK
- [google.golang.org/api](https://pkg.go.dev/google.golang.org/api) - Google APIs Client Library
- [gopkg.in/ini.v1](https://github.com/go-ini/ini) - INI 設定檔解析

## License

MIT License
