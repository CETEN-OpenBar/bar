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

func (b *Backend) CreateItem(ctx context.Context, item *models.Item) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if item.CreatedAt == 0 {
		item.CreatedAt = time.Now().Unix()
	}

	rec := ItemFromDomain(item)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetItem(ctx context.Context, id string) (*models.Item, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec ItemModel
	if err := gdb.Where("id = ? AND deleted_at IS NULL", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateItem(ctx context.Context, item *models.Item) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := ItemFromDomain(item)
	res := gdb.Model(&ItemModel{}).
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

func (b *Backend) MarkDeleteItem(ctx context.Context, id, by string) error {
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

	res := gdb.Model(&ItemModel{}).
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

func (b *Backend) UnMarkDeleteItem(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&ItemModel{}).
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

func (b *Backend) RestoreItem(ctx context.Context, id string) error {
	return b.UnMarkDeleteItem(ctx, id)
}

func (b *Backend) DeleteItem(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&ItemModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetDeletedItems(ctx context.Context, page uint64, size uint64) ([]*models.Item, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(gdb.Model(&ItemModel{}).Where("deleted_at IS NOT NULL").Order("deleted_at DESC, id ASC"), page, size)

	var recs []ItemModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Item, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountDeletedItems(ctx context.Context) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := gdb.Model(&ItemModel{}).Where("deleted_at IS NOT NULL").Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func applyItemFilters(q *gorm.DB, categoryID, state, name, fournisseur, refBundle string) (*gorm.DB, bool) {
	if state != "" {
		q = q.Where("state = ?", state)
		if state == string(autogen.ItemBuyable) {
			t := secondsSinceUTCMidnight()
			q = q.Where("(available_from IS NULL OR available_from <= ?) AND (available_until IS NULL OR available_until >= ?)", t, t)
		}
	}
	if categoryID != "" {
		uid, err := uuid.Parse(categoryID)
		if err != nil {
			return q, false
		}
		q = q.Where("category_id = ?", uid)
	}
	if name != "" {
		q = q.Where(`name ILIKE ? ESCAPE '\'`, ilikeContains(name))
	}
	if fournisseur != "" {
		q = q.Where("fournisseur = ?", fournisseur)
	}
	if refBundle != "" {
		q = q.Where("ref_bundle = ?", refBundle)
	}
	return q, true
}

func (b *Backend) GetItems(ctx context.Context, categoryID string, page, size uint64, state string, name string, fournisseur string, refBundle string, sort bool) ([]*models.Item, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q, valid := applyItemFilters(gdb.Model(&ItemModel{}).Where("deleted_at IS NULL"), categoryID, state, name, fournisseur, refBundle)
	if !valid {
		return []*models.Item{}, nil
	}

	if sort {
		q = q.Order("CASE WHEN amount_left = 0 THEN 2 ELSE 1 END ASC, created_at ASC, id ASC")
	} else {
		q = q.Order("created_at ASC, id ASC")
	}
	q = applyPagination(q, page, size)

	var recs []ItemModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Item, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountItems(ctx context.Context, categoryID string, state string, name string, fournisseur string, refBundle string) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q, valid := applyItemFilters(gdb.Model(&ItemModel{}).Where("deleted_at IS NULL"), categoryID, state, name, fournisseur, refBundle)
	if !valid {
		return 0, nil
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}

func incoherentItemsBaseQuery(gdb *gorm.DB) *gorm.DB {
	return gdb.Model(&ItemModel{}).
		Where("deleted_at IS NULL").
		Where(
			"((amount_left > 0 AND state <> ?) OR price_ceten = 0 OR price_coutant = 0 OR price_externe = 0 OR price_menu = 0 OR price_privilegies = 0 OR price_staff_bar = 0)",
			string(autogen.ItemBuyable),
		)
}

func (b *Backend) GetIncoherentItems(ctx context.Context, page, size uint64, categoryID string, state string, name string) ([]*models.Item, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q, valid := applyItemFilters(incoherentItemsBaseQuery(gdb), categoryID, state, name, "", "")
	if !valid {
		return []*models.Item{}, nil
	}
	q = applyPagination(q.Order("created_at ASC, id ASC"), page, size)

	var recs []ItemModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.Item, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountIncoherentItems(ctx context.Context, categoryID string, state string, name string) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q, valid := applyItemFilters(incoherentItemsBaseQuery(gdb), categoryID, state, name, "", "")
	if !valid {
		return 0, nil
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
