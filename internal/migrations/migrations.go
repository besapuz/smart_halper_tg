package migrations

import (
	"database/sql"
	"embed"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/sirupsen/logrus"
)

//go:embed *.sql
var migrationsFS embed.FS

// MigrationManager управляет миграциями базы данных
type MigrationManager struct {
	db      *sql.DB
	migrate *migrate.Migrate
}

// NewMigrationManager создает новый менеджер миграций
func NewMigrationManager(db *sql.DB) (*MigrationManager, error) {
	// Создаем источник миграций из встроенных файлов
	src, err := iofs.New(migrationsFS, ".")
	if err != nil {
		return nil, fmt.Errorf("failed to create migration source: %w", err)
	}

	// Создаем драйвер для PostgreSQL
	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to create database driver: %w", err)
	}

	// Создаем экземпляр migrate
	m, err := migrate.NewWithInstance("iofs", src, "postgres", driver)
	if err != nil {
		return nil, fmt.Errorf("failed to create migrate instance: %w", err)
	}

	return &MigrationManager{
		db:      db,
		migrate: m,
	}, nil
}

// Up применяет все доступные миграции
func (mm *MigrationManager) Up() error {
	logrus.Info("Applying database migrations...")

	err := mm.migrate.Up()
	if err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("failed to apply migrations: %w", err)
	}

	if err == migrate.ErrNoChange {
		logrus.Info("No new migrations to apply")
	} else {
		logrus.Info("Migrations applied successfully")
	}

	return nil
}

// Down откатывает последнюю миграцию
func (mm *MigrationManager) Down() error {
	logrus.Info("Rolling back last migration...")

	err := mm.migrate.Down()
	if err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("failed to rollback migration: %w", err)
	}

	if err == migrate.ErrNoChange {
		logrus.Info("No migrations to rollback")
	} else {
		logrus.Info("Migration rolled back successfully")
	}

	return nil
}

// Force устанавливает версию миграции (используется для восстановления)
func (mm *MigrationManager) Force(version int) error {
	logrus.Infof("Forcing migration version to %d", version)

	err := mm.migrate.Force(version)
	if err != nil {
		return fmt.Errorf("failed to force migration version: %w", err)
	}

	return nil
}

// Version возвращает текущую версию миграций
func (mm *MigrationManager) Version() (uint, bool, error) {
	return mm.migrate.Version()
}

// Close закрывает миграции
func (mm *MigrationManager) Close() error {
	srcErr, dbErr := mm.migrate.Close()

	if srcErr != nil {
		return fmt.Errorf("error closing source: %w", srcErr)
	}
	if dbErr != nil {
		return fmt.Errorf("error closing database: %w", dbErr)
	}

	return nil
}
