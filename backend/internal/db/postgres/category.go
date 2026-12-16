package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"

	"github.com/google/uuid"
)

func (b *Backend) CreateCategory(ctx context.Context, c *models.Category) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if c.CreatedAt == 0 {
		c.CreatedAt = time.Now().Unix()
	}

	rec := CategoryFromDomain(c)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetCategory(ctx context.Context, id string) (*models.Category, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec CategoryModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateCategory(ctx context.Context, c *models.Category) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := CategoryFromDomain(c)
	res := gdb.Model(&CategoryModel{}).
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

func (b *Backend) MarkDeleteCategory(ctx context.Context, id, by string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}
	byUID, err := parseUUID(by)
	if err != nil {
		return err
	}

	return b.WithTransaction(ctx, func(txCtx context.Context) error {
		gdb, cancel := b.conn(txCtx)
		defer cancel()

		res := gdb.Model(&CategoryModel{}).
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

		// Move all items from this category to the "Uncategorized" sentinel UUID.
		if err := gdb.Model(&ItemModel{}).
			Where("category_id = ?", uid).
			Update("category_id", uuid.Nil).Error; err != nil {
			return translateErr(err)
		}

		return nil
	})
}

func (b *Backend) UnMarkDeleteCategory(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&CategoryModel{}).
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

func (b *Backend) RestoreCategory(ctx context.Context, id string) error {
	return b.UnMarkDeleteCategory(ctx, id)
}

func (b *Backend) DeleteCategory(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&CategoryModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetAllCategories(ctx context.Context) ([]*models.Category, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var recs []CategoryModel
	if err := gdb.Where("deleted_at IS NULL").Order("position ASC, created_at ASC, id ASC").Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Category, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) GetDeletedCategories(ctx context.Context, page uint64, size uint64) ([]*models.Category, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&CategoryModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []CategoryModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Category, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedCategories(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&CategoryModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
