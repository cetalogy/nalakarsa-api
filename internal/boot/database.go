package boot

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"nalakarsa/internal/servicebus"
)

func openDatabase(ctx context.Context, dsn string) (*gorm.DB, *sql.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		DisableAutomaticPing:                     true,
		DisableForeignKeyConstraintWhenMigrating: true,
		IgnoreRelationshipsWhenMigrating:         true,
		Logger: logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			SlowThreshold: 250 * time.Millisecond, LogLevel: logger.Warn,
			IgnoreRecordNotFoundError: true, ParameterizedQueries: true,
		}),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("initialize PostgreSQL driver: %w", err)
	}
	pool, err := db.DB()
	if err != nil {
		return nil, nil, err
	}
	pool.SetMaxOpenConns(15)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(time.Hour)

	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return db, pool, nil
}

func migrateDatabase(ctx context.Context, db *gorm.DB, name string, migrations []func(*gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		statements := []string{
			`SELECT pg_advisory_xact_lock(795273441)`,
			`CREATE TABLE IF NOT EXISTS service_schema_migrations (
				name text PRIMARY KEY, version integer NOT NULL
			)`,
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		var owner string
		var version int
		err := tx.Raw("SELECT name, version FROM service_schema_migrations LIMIT 1").Row().Scan(&owner, &version)
		if err == nil && (owner != name || version < 1 || version > len(migrations)) {
			return fmt.Errorf("database schema is %s version %d, expected %s version 1 through %d", owner, version, name, len(migrations))
		}
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if version == 0 {
			if err := tx.Exec(`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`).Error; err != nil {
				return err
			}
			if err := servicebus.Migrate(tx); err != nil {
				return err
			}
		}
		for i := version; i < len(migrations); i++ {
			if err := migrations[i](tx); err != nil {
				return fmt.Errorf("apply %s schema version %d: %w", name, i+1, err)
			}
			if err := tx.Exec(`
				INSERT INTO service_schema_migrations (name, version) VALUES (?, ?)
				ON CONFLICT (name) DO UPDATE SET version = EXCLUDED.version
			`, name, i+1).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func databaseReady(ctx context.Context, db *gorm.DB, name string, expectedVersion int) error {
	var version int
	if err := db.WithContext(ctx).Raw("SELECT version FROM service_schema_migrations WHERE name = ?", name).Row().Scan(&version); err != nil {
		return fmt.Errorf("check %s schema version: %w", name, err)
	}
	if version != expectedVersion {
		return fmt.Errorf("%s database schema is version %d, expected %d", name, version, expectedVersion)
	}
	return nil
}
