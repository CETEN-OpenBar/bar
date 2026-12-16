package postgres

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"time"

	"gorm.io/gorm"
)

func (b *Backend) CreateRemoteRefill(ctx context.Context, refill *models.RemoteRefill) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	if refill.CreatedAt == 0 {
		refill.CreatedAt = uint64(time.Now().Unix())
	}

	rec := RemoteRefillFromDomain(refill)
	return translateErr(gdb.Create(&rec).Error)
}

func (b *Backend) GetRemoteRefill(ctx context.Context, id string) (*models.RemoteRefill, error) {
	uid, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec RemoteRefillModel
	if err := gdb.Where("id = ?", uid).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) UpdateRemoteRefill(ctx context.Context, refill *models.RemoteRefill) error {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	rec := RemoteRefillFromDomain(refill)
	res := gdb.Model(&RemoteRefillModel{}).
		Where("id = ?", rec.ID).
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

func (b *Backend) DeleteRemoteRefill(ctx context.Context, id string) error {
	uid, err := parseUUID(id)
	if err != nil {
		return err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Where("id = ?", uid).Delete(&RemoteRefillModel{})
	if res.Error != nil {
		return translateErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return db.ErrNotFound
	}
	return nil
}

func (b *Backend) GetAllRemoteRefillsWithState(ctx context.Context, state autogen.RemoteRefillState) ([]*models.RemoteRefill, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var recs []RemoteRefillModel
	if err := gdb.Where("state = ?", string(state)).Order("created_at DESC, id DESC").Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.RemoteRefill, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) FindRemoteRefillForAccount(ctx context.Context, accountId string, checkoutIntentId int32) (*models.RemoteRefill, error) {
	accUID, err := parseUUID(accountId)
	if err != nil {
		return nil, err
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var rec RemoteRefillModel
	if err := gdb.Where("account_id = ? AND checkout_intent_id = ?", accUID, checkoutIntentId).First(&rec).Error; err != nil {
		return nil, translateErr(err)
	}
	return rec.ToDomain(), nil
}

func (b *Backend) GetAllPendingRemoteRefillsForAccount(ctx context.Context, accountId string) ([]*models.RemoteRefill, error) {
	accUID, err := parseUUID(accountId)
	if err != nil {
		return []*models.RemoteRefill{}, nil
	}

	gdb, cancel := b.conn(ctx)
	defer cancel()

	var recs []RemoteRefillModel
	if err := gdb.Where("account_id = ? AND state = ?", accUID, string(autogen.RemoteRefillStarted)).
		Order("created_at DESC, id DESC").
		Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.RemoteRefill, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) UpdateRemoteRefillStateAtomic(ctx context.Context, refill *models.RemoteRefill, newState autogen.RemoteRefillState) (bool, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	res := gdb.Model(&RemoteRefillModel{}).
		Where("id = ? AND state = ?", refill.Id, string(refill.State)).
		Update("state", string(newState))
	if res.Error != nil {
		return false, translateErr(res.Error)
	}
	if res.RowsAffected != 1 {
		return false, nil
	}

	refill.State = newState
	return true, nil
}

func remoteRefillsFilterQuery(gdb *gorm.DB, accountName *string, state *autogen.RemoteRefillState, startAt, endAt uint64) *gorm.DB {
	q := gdb.Model(&RemoteRefillModel{}).
		Where("created_at >= ? AND created_at <= ?", clampU64ToI64(startAt), clampU64ToI64(endAt))
	if accountName != nil && *accountName != "" {
		q = q.Where(`account_name ILIKE ? ESCAPE '\'`, ilikeContains(*accountName))
	}
	if state != nil {
		q = q.Where("state = ?", string(*state))
	}
	return q
}

func (b *Backend) GetAllRemoteRefills(ctx context.Context, page uint64, size uint64, accountName *string, state *autogen.RemoteRefillState, startAt, endAt uint64) ([]*models.RemoteRefill, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	q := applyPagination(
		remoteRefillsFilterQuery(gdb, accountName, state, startAt, endAt).Order("created_at DESC, id DESC"),
		page, size,
	)

	var recs []RemoteRefillModel
	if err := q.Find(&recs).Error; err != nil {
		return nil, translateErr(err)
	}

	out := make([]*models.RemoteRefill, len(recs))
	for i := range recs {
		out[i] = recs[i].ToDomain()
	}
	return out, nil
}

func (b *Backend) CountAllRemoteRefills(ctx context.Context, accountName *string, state *autogen.RemoteRefillState, startAt, endAt uint64) (uint64, error) {
	gdb, cancel := b.conn(ctx)
	defer cancel()

	var count int64
	if err := remoteRefillsFilterQuery(gdb, accountName, state, startAt, endAt).Count(&count).Error; err != nil {
		return 0, translateErr(err)
	}
	return uint64(count), nil
}
