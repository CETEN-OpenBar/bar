package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"

	"gorm.io/gorm"
)

func (b *Backend) CreateAccount(ctx context.Context, acc *models.Account) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if acc.CreatedAt == 0 {
		acc.CreatedAt = time.Now().Unix()
	}

	rec := AccountFromDomain(acc)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetAccount(ctx context.Context, id string) (*models.Account, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec AccountModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateAccount(ctx context.Context, acc *models.Account) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := AccountFromDomain(acc)
	res := gdb.Model(&AccountModel{}).
		Where("id = ? AND deleted_at IS NULL", rec.ID).
		Select("*").
		Updates(&rec)
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) MarkDeleteAccount(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&AccountModel{}).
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

func (b *Backend) UnMarkDeleteAccount(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&AccountModel{}).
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

func (b *Backend) RestoreAccount(ctx context.Context, id string) error {
	return b.UnMarkDeleteAccount(ctx, id)
}

func (b *Backend) DeleteAccount(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&AccountModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func applyAccountSearch(q *gorm.DB, query string) *gorm.DB {
	if query == "" {
		return q
	}
	pattern := ilikeContains(query)
	return q.Where(
		`(first_name ILIKE ? ESCAPE '\' OR last_name ILIKE ? ESCAPE '\' OR email_address ILIKE ? ESCAPE '\' OR (first_name || ' ' || last_name) ILIKE ? ESCAPE '\')`,
		pattern, pattern, pattern, pattern,
	)
}

func (b *Backend) GetDeletedAccounts(ctx context.Context, page uint64, size uint64, query string) ([]*models.Account, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyAccountSearch(gdb.Model(&AccountModel{}).Where("deleted_at IS NOT NULL"), query)
	q = applyPagination(q.Order("deleted_at DESC, id ASC"), page, size)

	var recs []AccountModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Account, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedAccounts(ctx context.Context, query string) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	q := applyAccountSearch(gdb.Model(&AccountModel{}).Where("deleted_at IS NOT NULL"), query)
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) accountsQuery(gdb *gorm.DB, role, priceRole, query string) *gorm.DB {
	q := gdb.Model(&AccountModel{}).Where("deleted_at IS NULL")
	q = applyAccountSearch(q, query)
	if priceRole != "" {
		q = q.Where("price_role = ?", priceRole)
	}
	if role != "" {
		q = q.Where("role = ?", role)
	}
	return q
}

func (b *Backend) GetAccounts(ctx context.Context, role string, priceRole string, page uint64, size uint64, query string) ([]*models.Account, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(b.accountsQuery(gdb, role, priceRole, query).Order("created_at ASC, id ASC"), page, size)

	var recs []AccountModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Account, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAccounts(ctx context.Context, role string, priceRole string, query string) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := b.accountsQuery(gdb, role, priceRole, query).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetAccountByCard(ctx context.Context, card string) (*models.Account, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec AccountModel
	if err := gdb.Where("card_id = ? AND deleted_at IS NULL", card).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) GetAccountByGoogle(ctx context.Context, googleID string) (*models.Account, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec AccountModel
	if err := gdb.Where("google_id = ? AND deleted_at IS NULL", googleID).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) GetAccountByEmail(ctx context.Context, email string) (*models.Account, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec AccountModel
	if err := gdb.Where("email_address = ? AND deleted_at IS NULL", email).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}
