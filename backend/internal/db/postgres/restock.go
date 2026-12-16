package postgres

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"

	"gorm.io/gorm"
)

func preloadRestockItems(gdb *gorm.DB) *gorm.DB {
	return gdb.Preload("Items", func(tx *gorm.DB) *gorm.DB {
		return tx.Order("position ASC, id ASC")
	})
}

func (b *Backend) CreateRestock(ctx context.Context, r *models.Restock) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if r.CreatedAt == 0 {
		r.CreatedAt = uint64(time.Now().Unix())
	}

	rec := RestockFromDomain(r)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetRestock(ctx context.Context, id string) (*models.Restock, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec RestockModel
	if err := preloadRestockItems(gdb).Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateRestock(ctx context.Context, r *models.Restock) error {
	rec := RestockFromDomain(r)

	return b.WithTransaction(ctx, func(txCtx context.Context) error {
		gdb, cancel := b.conn(txCtx)
		defer cancel()

		res := gdb.Model(&RestockModel{}).
			Where("id = ? AND deleted_at IS NULL", rec.ID).
			Updates(map[string]any{
				"type":            rec.Type,
				"state":           rec.State,
				"total_cost_ht":   rec.TotalCostHT,
				"total_cost_ttc":  rec.TotalCostTTC,
				"created_at":      rec.CreatedAt,
				"created_by":      rec.CreatedBy,
				"created_by_name": rec.CreatedByName,
				"driver_id":       rec.DriverID,
				"driver_name":     rec.DriverName,
				"deleted_at":      rec.DeletedAt,
				"deleted_by":      rec.DeletedBy,
			})
		if res.Error != nil {
			return translateErr(res.Error)
		}
		if res.RowsAffected == 0 {
			return db.ErrNotFound
		}

		if err := gdb.Where("restock_id = ?", rec.ID).Delete(&RestockItemModel{}).Error; err != nil {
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

func (b *Backend) MarkDeleteRestock(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&RestockModel{}).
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

func (b *Backend) UnMarkDeleteRestock(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&RestockModel{}).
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

func (b *Backend) RestoreRestock(ctx context.Context, id string) error {
	return b.UnMarkDeleteRestock(ctx, id)
}

func (b *Backend) DeleteRestock(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&RestockModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetDeletedRestocks(ctx context.Context, page uint64, size uint64) ([]*models.Restock, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(
		preloadRestockItems(gdb.Model(&RestockModel{}).Where("deleted_at IS NOT NULL")).
			Order("deleted_at DESC, id ASC"),
		page, size,
	)

	var recs []RestockModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Restock, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedRestocks(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&RestockModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetRestocks(ctx context.Context, accountID string, page uint64, size uint64) ([]*models.Restock, error) {
	accUID, err := parseUUID(accountID)
	if err != nil {
		return []*models.Restock{}, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(
		preloadRestockItems(gdb.Model(&RestockModel{})).
			Where("created_by = ? AND deleted_at IS NULL", accUID).
			Order("created_at DESC, id DESC"),
		page, size,
	)

	var recs []RestockModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Restock, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountRestocks(ctx context.Context, accountID string) (uint64, error) {
	accUID, err := parseUUID(accountID)
	if err != nil {
		return 0, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&RestockModel{}).Where("created_by = ? AND deleted_at IS NULL", accUID).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetAllRestocks(ctx context.Context, page uint64, size uint64, state *autogen.RestockState) ([]*models.Restock, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := preloadRestockItems(gdb.Model(&RestockModel{})).Where("deleted_at IS NULL")
	if state != nil {
		q = q.Where("state = ?", string(*state))
	}
	q = applyPagination(q.Order("created_at DESC, id DESC"), page, size)

	var recs []RestockModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Restock, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAllRestocks(ctx context.Context, state *autogen.RestockState) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := gdb.Model(&RestockModel{}).Where("deleted_at IS NULL")
	if state != nil {
		q = q.Where("state = ?", string(*state))
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
