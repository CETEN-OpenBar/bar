package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

func (b *Backend) CreateCashMovement(ctx context.Context, cm *models.CashMovement) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if cm.CreatedAt == 0 {
		cm.CreatedAt = uint64(time.Now().Unix())
	}

	rec := CashMovementFromDomain(cm)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetCashMovement(ctx context.Context, id string) (*models.CashMovement, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec CashMovementModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateCashMovement(ctx context.Context, cm *models.CashMovement) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := CashMovementFromDomain(cm)
	res := gdb.Model(&CashMovementModel{}).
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

func (b *Backend) MarkDeleteCashMovement(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&CashMovementModel{}).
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

func (b *Backend) UnMarkDeleteCashMovement(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&CashMovementModel{}).
		Where("id = ?", uid).
		Updates(map[string]any{
			"deleted_at":      nil,
			"deleted_by":      nil,
			"deleted_by_name": nil,
		})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) RestoreCashMovement(ctx context.Context, id string) error {
	return b.UnMarkDeleteCashMovement(ctx, id)
}

func (b *Backend) DeleteCashMovement(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&CashMovementModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetLatestCashMovement(ctx context.Context) (*models.CashMovement, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec CashMovementModel
	err := gdb.Where("deleted_at IS NULL").Order("created_at DESC, id DESC").First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &models.CashMovement{}, nil
		}
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) GetDeletedCashMovements(ctx context.Context, page uint64, size uint64) ([]*models.CashMovement, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&CashMovementModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []CashMovementModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.CashMovement, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedCashMovements(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&CashMovementModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func cashMovementsSearchQuery(gdb *gorm.DB, search string) *gorm.DB {
	q := gdb.Model(&CashMovementModel{}).Where("deleted_at IS NULL")
	if search != "" {
		pattern := ilikeContains(search)
		q = q.Where(`(created_by_name ILIKE ? ESCAPE '\' OR reason ILIKE ? ESCAPE '\')`, pattern, pattern)
	}
	return q
}

func (b *Backend) GetAllCashMovements(ctx context.Context, page uint64, size uint64, search string) ([]*models.CashMovement, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(cashMovementsSearchQuery(gdb, search).Order("created_at DESC, id DESC"), page, size)

	var recs []CashMovementModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.CashMovement, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAllCashMovements(ctx context.Context, search string) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := cashMovementsSearchQuery(gdb, search).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
