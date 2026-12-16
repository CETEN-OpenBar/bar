package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"
)

func (b *Backend) CreateCarouselText(ctx context.Context, ct *models.CarouselText) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if ct.CreatedAt == 0 {
		ct.CreatedAt = time.Now().Unix()
	}

	rec := CarouselTextFromDomain(ct)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetCarouselText(ctx context.Context, id string) (*models.CarouselText, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec CarouselTextModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateCarouselText(ctx context.Context, ct *models.CarouselText) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := CarouselTextFromDomain(ct)
	res := gdb.Model(&CarouselTextModel{}).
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

func (b *Backend) MarkDeleteCarouselText(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&CarouselTextModel{}).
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

func (b *Backend) UnMarkDeleteCarouselText(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&CarouselTextModel{}).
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

func (b *Backend) RestoreCarouselText(ctx context.Context, id string) error {
	return b.UnMarkDeleteCarouselText(ctx, id)
}

func (b *Backend) DeleteCarouselText(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&CarouselTextModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetAllCarouselTexts(ctx context.Context) ([]*models.CarouselText, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var recs []CarouselTextModel
	if err := gdb.Where("deleted_at IS NULL").Order("created_at ASC, id ASC").Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.CarouselText, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) GetDeletedCarouselTexts(ctx context.Context, page uint64, size uint64) ([]*models.CarouselText, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&CarouselTextModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []CarouselTextModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.CarouselText, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedCarouselTexts(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&CarouselTextModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
