package postgres

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func preloadTransactionItems(gdb *gorm.DB) *gorm.DB {
	return gdb.Preload("Items", func(tx *gorm.DB) *gorm.DB {
		return tx.Order("position ASC, id ASC")
	})
}

func (b *Backend) CreateTransaction(ctx context.Context, tx *models.Transaction) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if tx.CreatedAt == 0 {
		tx.CreatedAt = uint64(time.Now().Unix())
	}

	rec, err := TransactionFromDomain(tx)
	if err != nil {
		return err
	}
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetTransaction(ctx context.Context, id string) (*models.Transaction, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec TransactionModel
	if err := preloadTransactionItems(gdb).Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateTransaction(ctx context.Context, tx *models.Transaction) error {
	rec, err := TransactionFromDomain(tx)
	if err != nil {
		return err
	}

	return b.WithTransaction(ctx, func(txCtx context.Context) error {
		gdb, cancel := b.conn(txCtx)
		defer cancel()

		res := gdb.Model(&TransactionModel{}).
			Where("id = ? AND deleted_at IS NULL", rec.ID).
			Updates(map[string]any{
				"account_id":             rec.AccountID,
				"account_name":           rec.AccountName,
				"account_nick_name":      rec.AccountNickName,
				"account_google_picture": rec.AccountGooglePicture,
				"state":                  rec.State,
				"total_cost":             rec.TotalCost,
				"is_remote":              rec.IsRemote,
				"created_at":             rec.CreatedAt,
				"deleted_at":             rec.DeletedAt,
				"deleted_by":             rec.DeletedBy,
			})
		if res.Error != nil {
			return translateErr(res.Error)
		}
		if res.RowsAffected == 0 {
			return db.ErrNotFound
		}

		if err := gdb.Where("transaction_id = ?", rec.ID).Delete(&TransactionItemModel{}).Error; err != nil {
			return translateErr(err)
		}
		if len(rec.Items) > 0 {
			if err := gdb.Create(&rec.Items).Error; err != nil {
				return translateErr(err)
			}
		}
		return nil
	})
}

func (b *Backend) MarkDeleteTransaction(ctx context.Context, id, by string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}
	byUID, err := parseUUID(by)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&TransactionModel{}).
		Where("id = ?", uid).
		Updates(map[string]any{
			"deleted_at": time.Now().Unix(),
			"deleted_by": byUID,
		})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) UnMarkDeleteTransaction(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&TransactionModel{}).
		Where("id = ?", uid).
		Updates(map[string]any{
			"deleted_at": nil,
			"deleted_by": nil,
		})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) RestoreTransaction(ctx context.Context, id string) error {
	return b.UnMarkDeleteTransaction(ctx, id)
}

func (b *Backend) DeleteTransaction(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&TransactionModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetDeletedTransactions(ctx context.Context, page uint64, size uint64) ([]*models.Transaction, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(
		preloadTransactionItems(gdb.Model(&TransactionModel{}).Where("deleted_at IS NOT NULL")).
			Order("deleted_at DESC, id ASC"),
		page, size,
	)

	var recs []TransactionModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Transaction, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedTransactions(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&TransactionModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetTransactions(ctx context.Context, accountID string, page uint64, size uint64, state string) ([]*models.Transaction, error) {
	accUID, err := parseUUID(accountID)
	if err != nil {
		return []*models.Transaction{}, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := preloadTransactionItems(gdb.Model(&TransactionModel{})).
		Where("account_id = ? AND deleted_at IS NULL", accUID)
	if state != "" {
		q = q.Where("state = ?", state)
	}
	q = applyPagination(q.Order("created_at DESC, id DESC"), page, size)

	var recs []TransactionModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Transaction, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountTransactions(ctx context.Context, accountID string, state string) (uint64, error) {
	accUID, err := parseUUID(accountID)
	if err != nil {
		return 0, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := gdb.Model(&TransactionModel{}).Where("account_id = ? AND deleted_at IS NULL", accUID)
	if state != "" {
		q = q.Where("state = ?", state)
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

// allTransactionsQuery keeps the result list and pagination count scoped to the exact same transactions.
func (b *Backend) allTransactionsQuery(gdb *gorm.DB, state string, hideCanceled bool, name string, hideRemotes bool, startTime int, endTime int, itemID string) (*gorm.DB, bool) {
	q := gdb.Model(&TransactionModel{}).Where("transactions.deleted_at IS NULL")

	if state != "" {
		q = q.Where("transactions.state = ?", state)
	}

	if name != "" {
		pattern := ilikeContains(name)
		q = q.Where(`(transactions.account_name ILIKE ? ESCAPE '\' OR transactions.account_nick_name ILIKE ? ESCAPE '\')`, pattern, pattern)
	}

	if hideRemotes {
		// IS DISTINCT FROM true includes false as well as NULL legacy rows.
		q = q.Where("transactions.is_remote IS DISTINCT FROM true")
	}

	if startTime > 0 {
		q = q.Where("transactions.created_at >= ?", startTime)
	}
	if endTime > 0 {
		q = q.Where("transactions.created_at <= ?", endTime)
	}

	if itemID != "" || hideCanceled {
		sub := gdb.Session(&gorm.Session{NewDB: true}).
			Table("transaction_items").
			Select("1").
			Where("transaction_items.transaction_id = transactions.id")

		if itemID != "" {
			parsedItemID, err := uuid.Parse(itemID)
			if err != nil {
				return q, false
			}
			sub = sub.Where("transaction_items.item_id = ?", parsedItemID)
		}
		if hideCanceled {
			sub = sub.Where("transaction_items.state <> ?", string(autogen.TransactionItemCanceled))
		}
		q = q.Where("EXISTS (?)", sub)
	}

	return q, true
}

func (b *Backend) GetAllTransactions(ctx context.Context, page uint64, size uint64, transactionState string, hideCanceled bool, name string, hideRemotes bool, startTime int, endTime int, itemID string) ([]*models.Transaction, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q, valid := b.allTransactionsQuery(gdb, transactionState, hideCanceled, name, hideRemotes, startTime, endTime, itemID)
	if !valid {
		return []*models.Transaction{}, nil
	}

	q = applyPagination(preloadTransactionItems(q).Order("transactions.created_at DESC, transactions.id DESC"), page, size)

	var recs []TransactionModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Transaction, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAllTransactions(ctx context.Context, transactionState string, hideCanceled bool, name string, hideRemotes bool, startTime int, endTime int, itemID string) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q, valid := b.allTransactionsQuery(gdb, transactionState, hideCanceled, name, hideRemotes, startTime, endTime, itemID)
	if !valid {
		return 0, nil
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetAllActiveTransactionsItems(ctx context.Context, name string) ([]autogen.TransactionItem, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	args := []any{string(autogen.TransactionStarted), string(autogen.TransactionItemStarted)}
	nameClause := ""
	if name != "" {
		nameClause = ` AND ti.item_name ILIKE ? ESCAPE '\'`
		args = append(args, ilikeContains(name))
	}

	sqlQuery := `
WITH active_items AS (
	SELECT ti.*
	FROM transaction_items ti
	INNER JOIN transactions t ON t.id = ti.transaction_id
	WHERE t.deleted_at IS NULL
	  AND t.state = ?
	  AND ti.state = ?` + nameClause + `
),
agg AS (
	SELECT
		item_id,
		MIN(id) AS first_id,
		SUM(item_amount) AS total_amount,
		SUM(item_already_done) AS already_done
	FROM active_items
	GROUP BY item_id
)
SELECT
	ai.id,
	ai.transaction_id,
	ai.position,
	ai.item_id,
	ai.item_name,
	ai.picture_uri,
	ai.state,
	agg.total_amount AS item_amount,
	agg.already_done AS item_already_done,
	ai.unit_cost,
	ai.total_cost,
	ai.is_menu,
	ai.menu_categories,
	ai.menu_items,
	ai.picked_categories_items
FROM agg
INNER JOIN active_items ai ON ai.id = agg.first_id
ORDER BY agg.total_amount DESC, ai.item_name ASC`

	var recs []TransactionItemModel
	if err := gdb.Raw(sqlQuery, args...).Scan(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]autogen.TransactionItem, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}
