package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/atotto/clipboard"
	"github.com/joho/godotenv"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const url = "https://translate.api.cloud.yandex.net/translate/v2/translate"

type textjsonTranslate struct {
	FolderID           string `json:"folderId"`
	Text               string `json:"texts"`
	TargetLanguageCode string `json:"targetLanguageCode"`
}

type outputYandex struct {
	Text                 string `json:"text"`
	DetectedLanguageCode string `json:"detectedLanguageCode"`
}

type outputjsonTranslate struct {
	Translations []outputYandex `json:"translations"`
}

type App struct {
	ctx            context.Context
	mu             sync.RWMutex
	originalText   string
	translatedText string
}

func NewApp() *App {
	return &App{
		originalText:   "Выделите текст...",
		translatedText: "Перевод",
	}
}

func (a *App) GetOriginal() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.originalText
}

func (a *App) GetTranslated() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.translatedText
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	log.Println("✅ Приложение запущено!")

	err := godotenv.Load()
	if err != nil {
		log.Println("⚠️ .env не найден")
	}

	go a.runClipBoard()
}

func (a *App) translate(text string) (string, error) {
	folderID := os.Getenv("FOLDER_ID")
	secretKey := os.Getenv("API_KEY")

	log.Printf("🔑 Используем FOLDER_ID=%s, API_KEY=***%s", folderID, secretKey[len(secretKey)-4:]) // последние 4 символа

	if text == "" {
		return "", errors.New("Введеный текст пустой")
	}

	var inputTranslate = textjsonTranslate{
		FolderID:           folderID,
		Text:               text,
		TargetLanguageCode: "ru",
	}

	jsonData, err := json.Marshal(inputTranslate)
	if err != nil {
		log.Printf("❌ Ошибка маршалинга JSON: %v", err)
		return "", errors.New("Ошибка записи в json")
	}

	log.Printf("📡 Отправляем запрос к Yandex API: %s", string(jsonData))

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Printf("❌ Ошибка создания запроса: %v", err)
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Api-Key "+secretKey)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("❌ Ошибка HTTP-запроса: %v", err)
		return "", errors.New("Ошибка Post запроса")
	}
	defer resp.Body.Close()

	log.Printf("📡 Получен ответ: статус %d", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("📡 Тело ошибки: %s", string(body))
		return "", fmt.Errorf("API error: %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	log.Printf("📥 Получен ответ от API: %s", string(body))

	var outputTranslate outputjsonTranslate

	err = json.Unmarshal(body, &outputTranslate)
	if err != nil {
		log.Printf("❌ Ошибка разбора JSON: %v", err)
		return "", fmt.Errorf("ошибка JSON: %v", err)
	}

	if len(outputTranslate.Translations) == 0 {
		log.Println("❌ API вернул пустой перевод")
		return "", errors.New("no translations returned")
	}
	log.Printf("✅ Перевод готов: %s", outputTranslate.Translations[0].Text)
	return outputTranslate.Translations[0].Text, nil
}

func (a *App) runClipBoard() {
	var lastTextClipBoard string
	log.Println("🔄 Наблюдатель буфера запущен")

	for {
		time.Sleep(2 * time.Second)
		log.Println("⏳ Проверка буфера...")

		textClipBoard, err := clipboard.ReadAll()
		if err != nil {
			log.Printf("❌ Ошибка чтения буфера: %v", err)
			continue
		}

		log.Printf("📋 Буфер: [%s]", textClipBoard)

		if textClipBoard == "" || textClipBoard == lastTextClipBoard || len(textClipBoard) >= 1000 {
			log.Println("⏭ Пропускаем: пусто или дубль")
			continue
		}

		lastTextClipBoard = textClipBoard
		log.Println("✅ Новый текст найден! Отправляем на перевод...")

		// ----
		a.mu.Lock()
		a.originalText = textClipBoard
		a.translatedText = "Переводим..."
		a.mu.Unlock()

		// Переводим в фоне
		runtime.EventsEmit(a.ctx, "update")

		// Переводим в фоне
		go func(t string) {
			result, err := a.translate(t)
			if err != nil {
				log.Printf("❌ Ошибка перевода: %v", err)
				result = "❌ Ошибка перевода"
			}

			a.mu.Lock()
			a.translatedText = result
			a.mu.Unlock()

			// 👇 Отправляем событие после завершения перевода
			runtime.EventsEmit(a.ctx, "update")
		}(textClipBoard)
	}
}

//go:embed assets

var assets embed.FS

func main() {
	logFile, err := os.OpenFile("debug.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err == nil {
		// Выводим логи и в файл, и в консоль (если есть)
		log.SetOutput(io.MultiWriter(logFile, os.Stdout))
	} else {
		// Если не получилось — хотя бы в файл
		log.SetOutput(logFile)
	}
	defer logFile.Close()

	log.Println("🔧 Запуск приложения...")

	app := NewApp()

	err = wails.Run(&options.App{
		Title:  "Lookupper",
		Width:  500,
		Height: 300,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 255},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
