package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sirupsen/logrus"
)

const accountChangesChannel = "account_changes"

// ListenAccountChanges opens a dedicated PostgreSQL connection listening on the
// account_changes NOTIFY channel and invokes onChange for each modified account UUID.
// It automatically reconnects with backoff until ctx is canceled.
func (b *Backend) ListenAccountChanges(ctx context.Context, onChange func(accountID uuid.UUID)) error {
	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		err := b.listenOnce(ctx, onChange)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		logrus.WithError(err).Warnf("PostgreSQL LISTEN(%s) disconnected, reconnecting in %s", accountChangesChannel, backoff)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (b *Backend) listenOnce(ctx context.Context, onChange func(accountID uuid.UUID)) error {
	conn, err := pgx.Connect(ctx, b.opts.DSN)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	if _, err := conn.Exec(ctx, "LISTEN "+accountChangesChannel); err != nil {
		return err
	}

	for {
		notification, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}

		accountID, err := uuid.Parse(notification.Payload)
		if err != nil {
			logrus.WithError(err).WithField("payload", notification.Payload).Warn("Invalid UUID in account_changes notification")
			continue
		}

		onChange(accountID)
	}
}
