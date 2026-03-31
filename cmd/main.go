package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/besapuz/smart_halper_telegram/internal/bot"
	"github.com/besapuz/smart_halper_telegram/internal/clients/gigachat"
	"github.com/besapuz/smart_halper_telegram/internal/clients/salutespeech"
	"github.com/besapuz/smart_halper_telegram/internal/config"
	storage "github.com/besapuz/smart_halper_telegram/internal/starage"
	"github.com/sirupsen/logrus"
)

func main() {
	// Парсим флаги командной строки для управления миграциями
	flags := ParseFlags()

	// Загружаем конфигурацию
	cfg, err := config.Load()
	if err != nil {
		logrus.Fatalf("Failed to load config: %v", err)
	}

	// Создаем конфигурацию для БД
	dbConfig := &storage.Config{
		Host:     cfg.DBHost,
		Port:     cfg.DBPort,
		User:     cfg.DBUser,
		Password: cfg.DBPassword,
		DBName:   cfg.DBName,
		SSLMode:  cfg.DBSSLMode,
	}

	// Если указаны флаги миграций, выполняем их и выходим
	if flags.MigrateUp || flags.MigrateDown || flags.ForceVersion != -1 {
		storage, err := storage.NewWithMigrations(dbConfig, false)
		if err != nil {
			logrus.Fatalf("Failed to connect to database: %v", err)
		}
		defer storage.Close()

		if flags.MigrateUp {
			logrus.Info("Running migrations up...")
			if err := storage.RunMigrations(); err != nil {
				logrus.Fatalf("Failed to run migrations: %v", err)
			}
			logrus.Info("Migrations completed successfully")
			return
		}

		if flags.MigrateDown {
			logrus.Info("Rolling back last migration...")
			if err := storage.RollbackLastMigration(); err != nil {
				logrus.Fatalf("Failed to rollback migration: %v", err)
			}
			logrus.Info("Migration rolled back successfully")
			return
		}

		if flags.ForceVersion != -1 {
			logrus.Infof("Forcing migration version to %d...", flags.ForceVersion)
			if err := storage.ForceMigrationVersion(flags.ForceVersion); err != nil {
				logrus.Fatalf("Failed to force migration version: %v", err)
			}
			logrus.Info("Migration version forced successfully")
			return
		}
	}

	// Инициализируем хранилище с автоматическим применением миграций
	db, err := storage.New(dbConfig)
	if err != nil {
		logrus.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Инициализируем клиенты
	saluteClient := salutespeech.New(cfg.SaluteSpeechURL, cfg.SaluteSpeechKey, cfg.SaluteSpeechSecret)
	gigaClient := gigachat.New(cfg.GigaChatURL, cfg.GigaChatAuthURL, cfg.GigaChatClientID, cfg.GigaChatClientSecret)

	// Создаем бота
	telegramBot, err := bot.New(cfg.TelegramToken, db, saluteClient, gigaClient, cfg.PollingInterval)
	if err != nil {
		logrus.Fatalf("Failed to create bot: %v", err)
	}

	// Запускаем бота
	go telegramBot.Start()

	logrus.Info("Bot is running... Press Ctrl+C to stop")

	// Ожидаем сигнал завершения
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logrus.Info("Shutting down...")
	telegramBot.Stop()
}
