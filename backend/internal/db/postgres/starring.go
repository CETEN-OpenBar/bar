package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"

	"gorm.io/gorm"
)

func (b *Backend) CreateStarring(ctx context.Context, starring *models.Starring) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := StarringFromDomain(starring)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetStarring(ctx context.Context, id string) (*models.Starring, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec StarringModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateStarring(ctx context.Context, starring *models.Starring) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := StarringFromDomain(starring)
	res := gdb.Model(&StarringModel{}).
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

func (b *Backend) MarkDeleteStarring(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&StarringModel{}).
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

func (b *Backend) UnMarkDeleteStarring(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&StarringModel{}).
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

func (b *Backend) RestoreStarring(ctx context.Context, id string) error {
	return b.UnMarkDeleteStarring(ctx, id)
}

func (b *Backend) DeleteStarring(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&StarringModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetDeletedStarrings(ctx context.Context, page uint64, size uint64) ([]*models.Starring, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&StarringModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []StarringModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Starring, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedStarrings(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&StarringModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func starringsBaseQuery(gdb *gorm.DB, startAt, endAt uint64) *gorm.DB {
	return gdb.Model(&StarringModel{}).
		Where("deleted_at IS NULL AND issued_at >= ? AND issued_at <= ?", clampU64ToI64(startAt), clampU64ToI64(endAt))
}

func (b *Backend) GetStarrings(ctx context.Context, account string, page uint64, size uint64, startAt, endAt uint64) ([]*models.Starring, error) {
	accUID, err := parseUUID(account)
	if err != nil {
		return []*models.Starring{}, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(
		starringsBaseQuery(gdb, startAt, endAt).
			Where("account_id = ?", accUID).
			Order("issued_at DESC, id DESC"),
		page, size,
	)

	var recs []StarringModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Starring, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountStarrings(ctx context.Context, account string, startAt, endAt uint64) (uint64, error) {
	accUID, err := parseUUID(account)
	if err != nil {
		return 0, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := starringsBaseQuery(gdb, startAt, endAt).Where("account_id = ?", accUID).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func (b *Backend) GetAllStarrings(ctx context.Context, page uint64, size uint64, name string, startAt, endAt uint64) ([]*models.Starring, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := starringsBaseQuery(gdb, startAt, endAt)
	if name != "" {
		q = q.Where(`account_name ILIKE ? ESCAPE '\'`, ilikeContains(name))
	}
	q = applyPagination(q.Order("issued_at DESC, id DESC"), page, size)

	var recs []StarringModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Starring, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAllStarrings(ctx context.Context, name string, startAt, endAt uint64) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := starringsBaseQuery(gdb, startAt, endAt)
	if name != "" {
		q = q.Where(`account_name ILIKE ? ESCAPE '\'`, ilikeContains(name))
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
