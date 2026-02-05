# TranslateGo

Минималистичный переводчик через буфер обмена для Windows. Разработанный на Go с GUI на HTML/CSS/JS с помощью фреймворка Wails

## Функции
- Автоматический перевод при копировании текста
- Минималистичный интерфейс
- Создания debug.log 

## Установка
1. Скачайте репозиторий
2. Выполните go mod tidy
3. Создайте .env файл где FOLDER_ID=айди вашего каталога на Yandex Cloud, API_KEY=ключ вашего сервисного аккаунта
4. Запустите wails dev для теста или wails build для компилирования .exe файла

## Требования
- Windows 10/11
- [WebView2 Runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/)