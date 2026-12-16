package postgres

import (
	"bar/internal/db"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/sirupsen/logrus"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type txContextKey struct{}

// Backend implements db.DBackend backed by PostgreSQL and GORM.
type Backend struct {
	db   *gorm.DB
	opts *db.DatabaseOptions
}

var _ db.DBackend = (*Backend)(nil)

// NewPostgresBackend creates a new PostgreSQL database backend.
func NewPostgresBackend(opts *db.DatabaseOptions) *Backend {
	return &Backend{
		opts: opts,
	}
}

// DB exposes the underlying *gorm.DB for migration utilities and integration tests.
func (b *Backend) DB() *gorm.DB {
	return b.db
}

// Connect opens the PostgreSQL connection pool and runs schema migrations.
func (b *Backend) Connect() error {
	logLevel := gormlogger.Warn
	if logrus.GetLevel() >= logrus.DebugLevel {
		logLevel = gormlogger.Info
	}

	gormCfg := &gorm.Config{
		Logger: gormlogger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags),
			gormlogger.Config{
				SlowThreshold:             200 * time.Millisecond,
				LogLevel:                  logLevel,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false,
			},
		),
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
	}

	gdb, err := gorm.Open(gormpg.Open(b.opts.DSN), gormCfg)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}

	sqlDB, err := gdb.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}

	if b.opts.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(b.opts.MaxOpenConns)
	}
	if b.opts.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(b.opts.MaxIdleConns)
	}
	if b.opts.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(b.opts.ConnMaxLifetime)
	}

	pingCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}

	b.db = gdb

	if err := b.Migrate(); err != nil {
		return fmt.Errorf("migrate postgres schema: %w", err)
	}

	return nil
}

// Disconnect closes the underlying PostgreSQL connection pool.
func (b *Backend) Disconnect() error {
	if b.db == nil {
		return nil
	}
	sqlDB, err := b.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// WithTransaction executes fn inside a PostgreSQL transaction.
// Nested calls reuse the existing transaction from ctx.
func (b *Backend) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := context.WithValue(ctx, txContextKey{}, tx)
		return fn(txCtx)
	})
}

func (b *Backend) conn(ctx context.Context) (*gorm.DB, context.CancelFunc) {
	if tx, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok && tx != nil {
		return tx.WithContext(ctx), func() {}
	}
	if b.opts != nil && b.opts.QueryTimeout > 0 {
		tctx, cancel := context.WithTimeout(ctx, b.opts.QueryTimeout)
		return b.db.WithContext(tctx), cancel
	}
	return b.db.WithContext(ctx), func() {}
}

func translateErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return db.ErrConflict
	}
	return err
}

func parseUUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, db.ErrNotFound
	}
	return id, nil
}

func ilikeContains(q string) string {
	escaper := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + escaper.Replace(q) + "%"
}

func applyPagination(q *gorm.DB, page, size uint64) *gorm.DB {
	if size == 0 {
		return q
	}
	return q.Offset(int(page * size)).Limit(int(size))
}

func u64ToI64Ptr(v *uint64) *int64 {
	if v == nil {
		return nil
	}
	out := int64(*v)
	return &out
}

func i64ToU64Ptr(v *int64) *uint64 {
	if v == nil {
		return nil
	}
	out := uint64(*v)
	return &out
}

func secondsSinceUTCMidnight() int64 {
	now := time.Now()
	return int64(now.Sub(now.Truncate(24 * time.Hour)).Seconds())
}
