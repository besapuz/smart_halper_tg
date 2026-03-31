package storage

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/besapuz/smart_halper_telegram/internal/migrations"
	_ "github.com/lib/pq"
	"github.com/sirupsen/logrus"
)

// User представляет пользователя бота
type User struct {
	ID         int
	TelegramID int64
	Username   string
	FirstName  string
	LastName   string
	CreatedAt  time.Time
}

// Meeting представляет запись о встрече
type Meeting struct {
	ID            int
	UserID        int
	Transcription string
	Summary       string
	CreatedAt     time.Time
}

// Storage представляет хранилище данных
type Storage struct {
	db       *sql.DB
	migrator *migrations.MigrationManager
}

// Config конфигурация для подключения к БД
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

// New создает новое подключение к базе данных
func New(cfg *Config) (*Storage, error) {
	connStr := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.DBName, cfg.SSLMode)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Проверяем подключение
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	logrus.Info("Connected to database successfully")

	// Инициализируем миграции
	migrator, err := migrations.NewMigrationManager(db)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize migrations: %w", err)
	}

	// Применяем миграции
	if err := migrator.Up(); err != nil {
		return nil, fmt.Errorf("failed to apply migrations: %w", err)
	}

	// Получаем текущую версию
	version, dirty, err := migrator.Version()
	if err == nil {
		logrus.Infof("Database migration version: %d (dirty: %v)", version, dirty)
	}

	return &Storage{
		db:       db,
		migrator: migrator,
	}, nil
}

// NewWithMigrations создает подключение с возможностью управления миграциями
func NewWithMigrations(cfg *Config, runMigrations bool) (*Storage, error) {
	connStr := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.DBName, cfg.SSLMode)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	storage := &Storage{db: db}

	if runMigrations {
		if err := storage.RunMigrations(); err != nil {
			return nil, fmt.Errorf("failed to run migrations: %w", err)
		}
	}

	return storage, nil
}

// RunMigrations запускает миграции
func (s *Storage) RunMigrations() error {
	migrator, err := migrations.NewMigrationManager(s.db)
	if err != nil {
		return fmt.Errorf("failed to initialize migrations: %w", err)
	}

	s.migrator = migrator

	if err := s.migrator.Up(); err != nil {
		return fmt.Errorf("failed to apply migrations: %w", err)
	}

	return nil
}

// RollbackLastMigration откатывает последнюю миграцию
func (s *Storage) RollbackLastMigration() error {
	if s.migrator == nil {
		return fmt.Errorf("migrator not initialized")
	}
	return s.migrator.Down()
}

// ForceMigrationVersion принудительно устанавливает версию
func (s *Storage) ForceMigrationVersion(version int) error {
	if s.migrator == nil {
		return fmt.Errorf("migrator not initialized")
	}
	return s.migrator.Force(version)
}

// GetMigrationVersion возвращает текущую версию миграций
func (s *Storage) GetMigrationVersion() (uint, bool, error) {
	if s.migrator == nil {
		return 0, false, fmt.Errorf("migrator not initialized")
	}
	return s.migrator.Version()
}

// Close закрывает соединение с базой данных
func (s *Storage) Close() error {
	if s.migrator != nil {
		if err := s.migrator.Close(); err != nil {
			logrus.Errorf("Error closing migrator: %v", err)
		}
	}
	return s.db.Close()
}

// CreateUser создает нового пользователя
func (s *Storage) CreateUser(user *User) error {
	query := `
		INSERT INTO users (telegram_id, username, first_name, last_name)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (telegram_id) DO UPDATE SET
			username = EXCLUDED.username,
			first_name = EXCLUDED.first_name,
			last_name = EXCLUDED.last_name
		RETURNING id, created_at`

	err := s.db.QueryRow(query, user.TelegramID, user.Username, user.FirstName, user.LastName).
		Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	return nil
}

// GetUserByTelegramID получает пользователя по Telegram ID
func (s *Storage) GetUserByTelegramID(telegramID int64) (*User, error) {
	user := &User{}
	query := `SELECT id, telegram_id, username, first_name, last_name, created_at 
	          FROM users WHERE telegram_id = $1`

	err := s.db.QueryRow(query, telegramID).Scan(
		&user.ID, &user.TelegramID, &user.Username, &user.FirstName, &user.LastName, &user.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return user, nil
}

// CreateMeeting создает запись о встрече
func (s *Storage) CreateMeeting(meeting *Meeting) error {
	query := `
		INSERT INTO meetings (user_id, transcription, summary)
		VALUES ($1, $2, $3)
		RETURNING id, created_at`

	err := s.db.QueryRow(query, meeting.UserID, meeting.Transcription, meeting.Summary).
		Scan(&meeting.ID, &meeting.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to create meeting: %w", err)
	}

	return nil
}

// GetMeetingsByUser получает список всех встреч пользователя
func (s *Storage) GetMeetingsByUser(telegramID int64) ([]Meeting, error) {
	user, err := s.GetUserByTelegramID(telegramID)
	if err != nil {
		return nil, err
	}

	query := `
		SELECT id, user_id, transcription, summary, created_at
		FROM meetings
		WHERE user_id = $1
		ORDER BY created_at DESC`

	rows, err := s.db.Query(query, user.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to query meetings: %w", err)
	}
	defer rows.Close()

	var meetings []Meeting
	for rows.Next() {
		var m Meeting
		err := rows.Scan(&m.ID, &m.UserID, &m.Transcription, &m.Summary, &m.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan meeting: %w", err)
		}
		meetings = append(meetings, m)
	}

	return meetings, nil
}

// GetMeetingByID получает встречу по ID и проверяет принадлежность пользователю
func (s *Storage) GetMeetingByID(meetingID int, telegramID int64) (*Meeting, error) {
	user, err := s.GetUserByTelegramID(telegramID)
	if err != nil {
		return nil, err
	}

	meeting := &Meeting{}
	query := `
		SELECT id, user_id, transcription, summary, created_at
		FROM meetings
		WHERE id = $1 AND user_id = $2`

	err = s.db.QueryRow(query, meetingID, user.ID).Scan(
		&meeting.ID, &meeting.UserID, &meeting.Transcription, &meeting.Summary, &meeting.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to get meeting: %w", err)
	}

	return meeting, nil
}

// SearchMeetingsByKeyword ищет встречи по ключевому слову с использованием полнотекстового поиска
func (s *Storage) SearchMeetingsByKeyword(telegramID int64, keyword string) ([]Meeting, error) {
	user, err := s.GetUserByTelegramID(telegramID)
	if err != nil {
		return nil, err
	}

	var meetings []Meeting

	// Сначала пробуем полнотекстовый поиск
	query := `
		SELECT id, user_id, transcription, summary, created_at
		FROM search_meetings($1, $2)`

	rows, err := s.db.Query(query, user.ID, keyword)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var m Meeting
			var rank float32
			err := rows.Scan(&m.ID, &m.Transcription, &m.Summary, &m.CreatedAt, &rank)
			if err != nil {
				logrus.Errorf("Failed to scan meeting: %v", err)
				continue
			}
			m.UserID = user.ID
			meetings = append(meetings, m)
		}
	}

	// Если полнотекстовый поиск не дал результатов, пробуем нечеткий поиск
	if len(meetings) == 0 {
		fuzzyQuery := `
			SELECT id, user_id, transcription, summary, created_at
			FROM fuzzy_search_meetings($1, $2)`

		rows, err := s.db.Query(fuzzyQuery, user.ID, keyword)
		if err != nil {
			return nil, fmt.Errorf("failed to search meetings: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var m Meeting
			var similarity float32
			err := rows.Scan(&m.ID, &m.Transcription, &m.Summary, &m.CreatedAt, &similarity)
			if err != nil {
				logrus.Errorf("Failed to scan meeting: %v", err)
				continue
			}
			m.UserID = user.ID
			meetings = append(meetings, m)
		}
	}

	// Если всё еще нет результатов, пробуем простой LIKE (как fallback)
	if len(meetings) == 0 {
		likeQuery := `
			SELECT id, user_id, transcription, summary, created_at
			FROM meetings
			WHERE user_id = $1 
			AND (transcription ILIKE $2 OR summary ILIKE $2)
			ORDER BY created_at DESC
			LIMIT 20`

		searchPattern := "%" + keyword + "%"
		rows, err := s.db.Query(likeQuery, user.ID, searchPattern)
		if err != nil {
			return nil, fmt.Errorf("failed to search meetings: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var m Meeting
			err := rows.Scan(&m.ID, &m.UserID, &m.Transcription, &m.Summary, &m.CreatedAt)
			if err != nil {
				logrus.Errorf("Failed to scan meeting: %v", err)
				continue
			}
			meetings = append(meetings, m)
		}
	}

	return meetings, nil
}
