package main

import (
	"flag"
)

// MigrationFlags содержит флаги для управления миграциями
type MigrationFlags struct {
	MigrateUp    bool
	MigrateDown  bool
	ForceVersion int
}

// ParseFlags парсит флаги командной строки
func ParseFlags() *MigrationFlags {
	flags := &MigrationFlags{}

	flag.BoolVar(&flags.MigrateUp, "migrate-up", false, "Run database migrations up")
	flag.BoolVar(&flags.MigrateDown, "migrate-down", false, "Rollback last migration")
	flag.IntVar(&flags.ForceVersion, "force-version", -1, "Force migration version")

	flag.Parse()

	return flags
}
