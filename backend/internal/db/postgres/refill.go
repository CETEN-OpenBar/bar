package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"math"
	"time"

	"gorm.io/gorm"
)

func clampU64ToI64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

func (b *Backend) CreateRefill(ctx context.Context, refill *models.Refill) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if refill.CreatedAt == 0 {
		refill.CreatedAt = time.Now().Unix()
	}

	rec := RefillFromDomain(refill)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetRefill(ctx context.Context, id string) (*models.Refill, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec RefillModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateRefill(ctx context.Context, refill *models.Refill) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := RefillFromDomain(refill)
	res := gdb.Model(&RefillModel{}).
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

func (b *Backend) MarkDeleteRefill(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&RefillModel{}).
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

func (b *Backend) UnMarkDeleteRefill(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&RefillModel{}).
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

func (b *Backend) RestoreRefill(ctx context.Context, id string) error {
	return b.UnMarkDeleteRefill(ctx, id)
}

func (b *Backend) DeleteRefill(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&RefillModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetDeletedRefills(ctx context.Context, page uint64, size uint64) ([]*models.Refill, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&RefillModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []RefillModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Refill, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedRefills(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&RefillModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func refillsBaseQuery(gdb *gorm.DB, startAt, endAt uint64) *gorm.DB {
	return gdb.Model(&RefillModel{}).
		Where("deleted_at IS NULL AND issued_at >= ? AND issued_at <= ?", clampU64ToI64(startAt), clampU64ToI64(endAt))
}

func (b *Backend) GetRefills(ctx context.Context, account string, page uint64, size uint64, startAt, endAt uint64) ([]*models.Refill, error) {
	accUID, err := parseUUID(account)
	if err != nil {
		return []*models.Refill{}, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(
		refillsBaseQuery(gdb, startAt, endAt).
			Where("account_id = ?", accUID).
			Order("created_at DESC, id DESC"),
		page, size,
	)

	var recs []RefillModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Refill, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountRefills(ctx context.Context, account string, startAt, endAt uint64) (uint64, error) {
	accUID, err := parseUUID(account)
	if err != nil {
		return 0, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := refillsBaseQuery(gdb, startAt, endAt).Where("account_id = ?", accUID).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetAllRefills(ctx context.Context, page uint64, size uint64, startAt, endAt uint64) ([]*models.Refill, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(refillsBaseQuery(gdb, startAt, endAt).Order("created_at DESC, id DESC"), page, size)

	var recs []RefillModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Refill, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAllRefills(ctx context.Context, startAt, endAt uint64) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := refillsBaseQuery(gdb, startAt, endAt).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
