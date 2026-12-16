package postgres

import (
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"
)

func (b *Backend) CreateCarouselImage(ctx context.Context, ci *models.CarouselImage) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if ci.CreatedAt == 0 {
		ci.CreatedAt = time.Now().Unix()
	}

	rec := CarouselImageFromDomain(ci)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetCarouselImage(ctx context.Context, id string) (*models.CarouselImage, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec CarouselImageModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateCarouselImage(ctx context.Context, ci *models.CarouselImage) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := CarouselImageFromDomain(ci)
	res := gdb.Model(&CarouselImageModel{}).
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

func (b *Backend) MarkDeleteCarouselImage(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&CarouselImageModel{}).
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

func (b *Backend) UnMarkDeleteCarouselImage(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&CarouselImageModel{}).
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

func (b *Backend) RestoreCarouselImage(ctx context.Context, id string) error {
	return b.UnMarkDeleteCarouselImage(ctx, id)
}

func (b *Backend) DeleteCarouselImage(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&CarouselImageModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetAllCarouselImages(ctx context.Context) ([]*models.CarouselImage, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var recs []CarouselImageModel
	if err := gdb.Where("deleted_at IS NULL").Order("created_at ASC, id ASC").Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.CarouselImage, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) GetDeletedCarouselImages(ctx context.Context, page uint64, size uint64) ([]*models.CarouselImage, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&CarouselImageModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []CarouselImageModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.CarouselImage, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedCarouselImages(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&CarouselImageModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
