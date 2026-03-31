package bot

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/besapuz/smart_halper_telegram/internal/clients/gigachat"
	"github.com/besapuz/smart_halper_telegram/internal/clients/salutespeech"
	"github.com/besapuz/smart_halper_telegram/internal/queue"
	storage "github.com/besapuz/smart_halper_telegram/internal/starage"
	"github.com/sirupsen/logrus"
	tele "gopkg.in/telebot.v3"
)

// Bot представляет Telegram бота
type Bot struct {
	telegram        *tele.Bot
	storage         *storage.Storage
	saluteClient    *salutespeech.Client
	gigaClient      *gigachat.Client
	queue           *queue.Queue
	ctx             context.Context
	cancel          context.CancelFunc
	pollingInterval int
	httpClient      *http.Client
}

// New создает новый экземпляр бота
func New(token string, storage *storage.Storage, saluteClient *salutespeech.Client,
	gigaClient *gigachat.Client, pollingInterval int) (*Bot, error) {

	pref := tele.Settings{
		Token:  token,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	telegram, err := tele.NewBot(pref)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Bot{
		telegram:        telegram,
		storage:         storage,
		saluteClient:    saluteClient,
		gigaClient:      gigaClient,
		queue:           queue.NewQueue(),
		ctx:             ctx,
		cancel:          cancel,
		pollingInterval: pollingInterval,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}, nil
}

// Start запускает бота и регистрирует обработчики
func (b *Bot) Start() {
	b.registerHandlers()
	b.startQueueProcessor()

	logrus.Info("Bot started")
	b.telegram.Start()
}

// Stop останавливает бота
func (b *Bot) Stop() {
	b.cancel()
	logrus.Info("Bot stopped")
}

// registerHandlers регистрирует все обработчики команд и сообщений
func (b *Bot) registerHandlers() {
	b.telegram.Handle("/start", b.handleStart)
	b.telegram.Handle("/list", b.handleList)
	b.telegram.Handle("/get", b.handleGet)
	b.telegram.Handle("/find", b.handleFind)
	b.telegram.Handle("/chat", b.handleChat)
	b.telegram.Handle("/ask", b.handleAsk)
	b.telegram.Handle(tele.OnVoice, b.handleVoice)
	b.telegram.Handle(tele.OnAudio, b.handleAudio)
	b.telegram.Handle(tele.OnText, b.handleText)
}

// handleStart обрабатывает команду /start, регистрирует пользователя
func (b *Bot) handleStart(c tele.Context) error {
	user := &storage.User{
		TelegramID: c.Sender().ID,
		Username:   c.Sender().Username,
		FirstName:  c.Sender().FirstName,
		LastName:   c.Sender().LastName,
	}

	if err := b.storage.CreateUser(user); err != nil {
		logrus.Errorf("Failed to create user: %v", err)
		return c.Send("Ошибка при регистрации")
	}

	return c.Send("Добро пожаловать! Я помогу вам конспектировать встречи.\n\n" +
		"Доступные команды:\n" +
		"/list - список всех встреч\n" +
		"/get <id> - получить транскрипцию встречи\n" +
		"/find <слово> - поиск по ключевым словам\n" +
		"/chat <вопрос> - задать вопрос ИИ-ассистенту\n" +
		"/ask <id> <вопрос> - задать вопрос по конкретной встрече\n\n" +
		"Также вы можете отправить мне аудио или голосовое сообщение для расшифровки.")
}

// handleList обрабатывает команду /list, возвращает список всех встреч пользователя
func (b *Bot) handleList(c tele.Context) error {
	meetings, err := b.storage.GetMeetingsByUser(c.Sender().ID)
	if err != nil {
		logrus.Errorf("Failed to get meetings: %v", err)
		return c.Send("Ошибка при получении списка встреч")
	}

	if len(meetings) == 0 {
		return c.Send("У вас пока нет сохраненных встреч")
	}

	var sb strings.Builder
	sb.WriteString("📋 Список встреч:\n\n")
	for _, m := range meetings {
		date := m.CreatedAt.Format("02.01.2006 15:04")
		summary := m.Summary
		if len(summary) > 100 {
			summary = summary[:100] + "..."
		}
		sb.WriteString(fmt.Sprintf("ID: %d | %s\n%s\n\n", m.ID, date, summary))
	}

	return c.Send(sb.String())
}

// handleGet обрабатывает команду /get, возвращает транскрипцию встречи по ID
func (b *Bot) handleGet(c tele.Context) error {
	args := strings.Fields(c.Text())
	if len(args) < 2 {
		return c.Send("Использование: /get <id>")
	}

	id := 0
	fmt.Sscanf(args[1], "%d", &id)

	meeting, err := b.storage.GetMeetingByID(id, c.Sender().ID)
	if err != nil {
		logrus.Errorf("Failed to get meeting: %v", err)
		return c.Send("Встреча не найдена")
	}

	message := fmt.Sprintf("📝 Встреча от %s\n\nТранскрипция:\n%s",
		meeting.CreatedAt.Format("02.01.2006 15:04"), meeting.Transcription)

	if len(message) > 4096 {
		c.Send(fmt.Sprintf("📝 Встреча от %s\nID: %d", meeting.CreatedAt.Format("02.01.2006 15:04"), meeting.ID))
		chunks := splitMessage(meeting.Transcription, 4096)
		for i, chunk := range chunks {
			prefix := fmt.Sprintf("Транскрипция (часть %d/%d):\n", i+1, len(chunks))
			c.Send(prefix + chunk)
		}
	} else {
		return c.Send(message)
	}

	return nil
}

// handleFind обрабатывает команду /find, ищет встречи по ключевым словам
func (b *Bot) handleFind(c tele.Context) error {
	args := strings.Fields(c.Text())
	if len(args) < 2 {
		return c.Send("Использование: /find <ключевое слово>")
	}

	keyword := strings.Join(args[1:], " ")
	meetings, err := b.storage.SearchMeetingsByKeyword(c.Sender().ID, keyword)
	if err != nil {
		logrus.Errorf("Failed to search meetings: %v", err)
		return c.Send("Ошибка при поиске")
	}

	if len(meetings) == 0 {
		return c.Send("Встречи с таким ключевым словом не найдены")
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🔍 Найдено встреч по запросу \"%s\": %d\n\n", keyword, len(meetings)))
	for _, m := range meetings {
		date := m.CreatedAt.Format("02.01.2006 15:04")
		summary := m.Summary
		if len(summary) > 100 {
			summary = summary[:100] + "..."
		}
		sb.WriteString(fmt.Sprintf("ID: %d | %s\n%s\n\n", m.ID, date, summary))

		if len(sb.String()) > 3000 {
			c.Send(sb.String())
			sb.Reset()
		}
	}

	if sb.Len() > 0 {
		return c.Send(sb.String())
	}

	return nil
}

// handleChat обрабатывает команду /chat, отправляет вопрос в GigaChat
func (b *Bot) handleChat(c tele.Context) error {
	args := strings.Fields(c.Text())
	if len(args) < 2 {
		return c.Send("Использование: /chat <вопрос>")
	}

	question := strings.Join(args[1:], " ")

	msg, _ := c.Bot().Send(c.Chat(), "🤔 Думаю над ответом...")

	response, err := b.gigaClient.Chat(question)
	if err != nil {
		logrus.Errorf("Failed to get response from GigaChat: %v", err)
		b.telegram.Delete(msg)
		return c.Send("❌ Ошибка при обращении к ИИ-ассистенту. Пожалуйста, попробуйте позже.")
	}

	b.telegram.Delete(msg)

	if len(response) > 4096 {
		chunks := splitMessage(response, 4096)
		for _, chunk := range chunks {
			c.Send(chunk)
		}
	} else {
		return c.Send(response)
	}

	return nil
}

// handleAsk обрабатывает команду /ask, задает вопрос по конкретной встрече
func (b *Bot) handleAsk(c tele.Context) error {
	args := strings.Fields(c.Text())
	if len(args) < 3 {
		return c.Send("Использование: /ask <id> <вопрос>\n\nПример: /ask 5 Какие договоренности были по срокам?")
	}

	id := 0
	fmt.Sscanf(args[1], "%d", &id)
	question := strings.Join(args[2:], " ")

	meeting, err := b.storage.GetMeetingByID(id, c.Sender().ID)
	if err != nil {
		logrus.Errorf("Failed to get meeting: %v", err)
		return c.Send("❌ Встреча не найдена")
	}

	msg, _ := c.Bot().Send(c.Chat(), "🤔 Задаю вопрос по встрече...")

	answer, err := b.gigaClient.AskQuestion(meeting.Transcription, question)
	if err != nil {
		logrus.Errorf("Failed to ask question: %v", err)
		b.telegram.Delete(msg)
		return c.Send("❌ Ошибка при получении ответа от ИИ-ассистента")
	}

	b.telegram.Delete(msg)

	message := fmt.Sprintf("❓ Вопрос по встрече #%d:\n%s\n\n📝 Ответ:\n%s", id, question, answer)

	if len(message) > 4096 {
		c.Send(fmt.Sprintf("❓ Вопрос по встрече #%d:\n%s", id, question))
		chunks := splitMessage(answer, 4096)
		for i, chunk := range chunks {
			prefix := fmt.Sprintf("📝 Ответ (часть %d/%d):\n", i+1, len(chunks))
			c.Send(prefix + chunk)
		}
	} else {
		return c.Send(message)
	}

	return nil
}

// handleVoice обрабатывает голосовые сообщения, отправляет их на распознавание
func (b *Bot) handleVoice(c tele.Context) error {
	voice := c.Message().Voice
	if voice == nil {
		return nil
	}

	c.Send("🎙️ Получил голосовое сообщение. Начинаю расшифровку...")

	// Скачиваем файл
	fileData, err := b.downloadFile(voice.FileID)
	if err != nil {
		logrus.Errorf("Failed to download voice file: %v", err)
		return c.Send("❌ Ошибка при загрузке файла")
	}

	// Добавляем задачу в очередь
	task := &queue.Task{
		UserID:    c.Sender().ID,
		FileData:  fileData,
		ChatID:    c.Chat().ID,
		MessageID: c.Message().ID,
		FileName:  fmt.Sprintf("voice_%d.ogg", time.Now().Unix()),
	}

	b.queue.Add(task)

	return c.Send("✅ Файл отправлен на обработку. Это может занять некоторое время...")
}

// handleAudio обрабатывает аудиофайлы, отправляет их на распознавание
func (b *Bot) handleAudio(c tele.Context) error {
	audio := c.Message().Audio
	if audio == nil {
		return nil
	}

	c.Send("🎵 Получил аудиофайл. Начинаю расшифровку...")

	fileData, err := b.downloadFile(audio.FileID)
	if err != nil {
		logrus.Errorf("Failed to download audio file: %v", err)
		return c.Send("❌ Ошибка при загрузке файла")
	}

	task := &queue.Task{
		UserID:    c.Sender().ID,
		FileData:  fileData,
		ChatID:    c.Chat().ID,
		MessageID: c.Message().ID,
		FileName:  fmt.Sprintf("audio_%d.mp3", time.Now().Unix()),
	}

	b.queue.Add(task)

	return c.Send("✅ Аудиофайл отправлен на обработку. Это может занять некоторое время...")
}

// handleText обрабатывает текстовые сообщения, не являющиеся командами
func (b *Bot) handleText(c tele.Context) error {
	if strings.HasPrefix(c.Text(), "/") {
		return nil
	}

	return c.Send("🤖 Я понимаю только команды.\n\nДоступные команды:\n" +
		"/start - начать работу\n" +
		"/list - список встреч\n" +
		"/get <id> - получить транскрипцию\n" +
		"/find <слово> - поиск\n" +
		"/chat <вопрос> - задать вопрос\n" +
		"/ask <id> <вопрос> - спросить по встрече")
}

// downloadFile скачивает файл из Telegram по fileID
func (b *Bot) downloadFile(fileID string) ([]byte, error) {
	// Получаем информацию о файле
	file, err := b.telegram.FileByID(fileID)
	if err != nil {
		return nil, fmt.Errorf("failed to get file info: %w", err)
	}

	// Используем прямой метод получения ссылки на файл
	// В telebot.v3 файлы скачиваются через File.FilePath и базовый URL
	downloadURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s",
		b.telegram.Token, file.FilePath)

	// Скачиваем файл
	resp, err := b.httpClient.Get(downloadURL)
	if err != nil {
		return nil, fmt.Errorf("failed to download file: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status: %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read file data: %w", err)
	}

	return data, nil
}

// startQueueProcessor запускает фоновую обработку очереди задач
func (b *Bot) startQueueProcessor() {
	go func() {
		ticker := time.NewTicker(time.Duration(b.pollingInterval) * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-b.ctx.Done():
				return
			case <-ticker.C:
				b.processTasks()
			}
		}
	}()
}

// processTasks обрабатывает задачи из очереди (распознавание, суммаризация, сохранение)
func (b *Bot) processTasks() {
	tasks := b.queue.GetPendingTasks()

	for _, task := range tasks {
		go func(t *queue.Task) {
			// Получаем транскрипцию
			transcription, err := b.saluteClient.RecognizeSpeech(t.FileData, t.FileName)
			if err != nil {
				logrus.Errorf("Failed to recognize speech: %v", err)
				b.sendErrorMessage(t.ChatID, "Ошибка при распознавании речи")
				b.queue.MarkFailed(t)
				return
			}

			// Получаем краткую выжимку
			summary, err := b.gigaClient.GetSummary(transcription)
			if err != nil {
				logrus.Errorf("Failed to get summary: %v", err)
				summary = "Не удалось создать краткую выжимку"
			}

			// Получаем пользователя
			user, err := b.storage.GetUserByTelegramID(t.UserID)
			if err != nil {
				logrus.Errorf("Failed to get user: %v", err)
				b.sendErrorMessage(t.ChatID, "Ошибка при получении пользователя")
				b.queue.MarkFailed(t)
				return
			}

			// Сохраняем в базу данных
			meeting := &storage.Meeting{
				UserID:        user.ID,
				Transcription: transcription,
				Summary:       summary,
			}

			if err := b.storage.CreateMeeting(meeting); err != nil {
				logrus.Errorf("Failed to save meeting: %v", err)
				b.sendErrorMessage(t.ChatID, "Ошибка при сохранении встречи")
				b.queue.MarkFailed(t)
				return
			}

			// Отправляем результат
			message := fmt.Sprintf("✅ Расшифровка завершена!\n\n📝 Краткая выжимка:\n%s\n\nID встречи: %d\nИспользуйте:\n"+
				"/get %d - для просмотра полной транскрипции\n"+
				"/ask %d <вопрос> - для уточнения деталей",
				summary, meeting.ID, meeting.ID, meeting.ID)

			b.sendMessage(t.ChatID, message)
			b.queue.MarkCompleted(t)
		}(task)
	}
}

// sendMessage отправляет сообщение пользователю с автоматическим разбиением на части
func (b *Bot) sendMessage(chatID int64, text string) {
	chat := &tele.Chat{ID: chatID}

	if len(text) > 4096 {
		chunks := splitMessage(text, 4096)
		for _, chunk := range chunks {
			b.telegram.Send(chat, chunk)
		}
	} else {
		b.telegram.Send(chat, text)
	}
}

// sendErrorMessage отправляет сообщение об ошибке с префиксом
func (b *Bot) sendErrorMessage(chatID int64, text string) {
	chat := &tele.Chat{ID: chatID}
	b.telegram.Send(chat, "❌ "+text)
}

// splitMessage разбивает сообщение на части указанного размера
func splitMessage(text string, chunkSize int) []string {
	if len(text) <= chunkSize {
		return []string{text}
	}

	var chunks []string
	runes := []rune(text)

	for i := 0; i < len(runes); i += chunkSize {
		end := i + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[i:end]))
	}

	return chunks
}
