package postgres

import (
	"bar/autogen"
	"bar/internal/models"
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

// JSONB wraps an arbitrary JSON-serializable Go value for PostgreSQL JSONB columns.
type JSONB[T any] struct {
	Data  T
	Valid bool
}

func newJSONBPtr[T any](v *T) JSONB[T] {
	if v == nil {
		return JSONB[T]{}
	}
	return JSONB[T]{Data: *v, Valid: true}
}

func (j JSONB[T]) toPtr() *T {
	if !j.Valid {
		return nil
	}
	v := j.Data
	return &v
}

func (j JSONB[T]) Value() (driver.Value, error) {
	if !j.Valid {
		return nil, nil
	}
	b, err := json.Marshal(j.Data)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (j *JSONB[T]) Scan(src any) error {
	if src == nil {
		var zero T
		j.Data = zero
		j.Valid = false
		return nil
	}
	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("jsonb: unsupported scan type %T", src)
	}
	if len(data) == 0 {
		var zero T
		j.Data = zero
		j.Valid = false
		return nil
	}
	if err := json.Unmarshal(data, &j.Data); err != nil {
		return err
	}
	j.Valid = true
	return nil
}

// AccountModel is the GORM persistence model for accounts.
type AccountModel struct {
	ID            uuid.UUID                           `gorm:"type:uuid;primaryKey;column:id"`
	Balance       int64                               `gorm:"type:bigint;not null;default:0;column:balance"`
	Points        int64                               `gorm:"type:bigint;not null;default:0;column:points"`
	CardID        *string                             `gorm:"type:text;column:card_id"`
	CardPin       string                              `gorm:"type:text;not null;default:'';column:card_pin"`
	EmailAddress  string                              `gorm:"type:text;not null;default:'';column:email_address"`
	FirstName     string                              `gorm:"type:text;not null;default:'';column:first_name"`
	LastName      string                              `gorm:"type:text;not null;default:'';column:last_name"`
	Nickname      *string                             `gorm:"type:text;column:nickname"`
	GoogleID      *string                             `gorm:"type:text;column:google_id"`
	GooglePicture *string                             `gorm:"type:text;column:google_picture"`
	Password      *string                             `gorm:"type:text;column:password"`
	PriceRole     string                              `gorm:"type:text;not null;column:price_role"`
	Role          string                              `gorm:"type:text;not null;column:role"`
	State         string                              `gorm:"type:text;not null;column:state"`
	Restrictions  JSONB[[]autogen.AccountRestrictions] `gorm:"type:jsonb;column:restrictions"`
	WantsToStaff  bool                                `gorm:"type:boolean;not null;default:false;column:wants_to_staff"`
	CreatedAt     int64                               `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt     *int64                              `gorm:"type:bigint;column:deleted_at"`
	DeletedBy     *uuid.UUID                          `gorm:"type:uuid;column:deleted_by"`
}

func (AccountModel) TableName() string { return "accounts" }

func AccountFromDomain(a *models.Account) AccountModel {
	var restrictions JSONB[[]autogen.AccountRestrictions]
	if a.Restrictions != nil {
		restrictions = JSONB[[]autogen.AccountRestrictions]{Data: a.Restrictions, Valid: true}
	}
	return AccountModel{
		ID:            a.Id,
		Balance:       a.Balance,
		Points:        a.Points,
		CardID:        a.CardId,
		CardPin:       a.CardPin,
		EmailAddress:  a.EmailAddress,
		FirstName:     a.FirstName,
		LastName:      a.LastName,
		Nickname:      a.Nickname,
		GoogleID:      a.GoogleId,
		GooglePicture: a.GooglePicture,
		Password:      a.Password,
		PriceRole:     string(a.PriceRole),
		Role:          string(a.Role),
		State:         string(a.State),
		Restrictions:  restrictions,
		WantsToStaff:  a.WantsToStaff,
		CreatedAt:     a.CreatedAt,
		DeletedAt:     u64ToI64Ptr(a.DeletedAt),
		DeletedBy:     a.DeletedBy,
	}
}

func (m *AccountModel) ToDomain() *models.Account {
	var restrictions []autogen.AccountRestrictions
	if m.Restrictions.Valid {
		restrictions = m.Restrictions.Data
	}
	return &models.Account{
		Account: autogen.Account{
			Id:            m.ID,
			Balance:       m.Balance,
			Points:        m.Points,
			CardId:        m.CardID,
			CardPin:       m.CardPin,
			EmailAddress:  m.EmailAddress,
			FirstName:     m.FirstName,
			LastName:      m.LastName,
			Nickname:      m.Nickname,
			GoogleId:      m.GoogleID,
			GooglePicture: m.GooglePicture,
			Password:      m.Password,
			PriceRole:     autogen.AccountPriceRole(m.PriceRole),
			Role:          autogen.AccountRole(m.Role),
			State:         autogen.AccountState(m.State),
			Restrictions:  restrictions,
			WantsToStaff:  m.WantsToStaff,
			DeletedAt:     i64ToU64Ptr(m.DeletedAt),
			DeletedBy:     m.DeletedBy,
		},
		CreatedAt: m.CreatedAt,
	}
}

// CategoryModel is the GORM persistence model for categories.
type CategoryModel struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	Name         string     `gorm:"type:text;not null;column:name"`
	PictureURI   string     `gorm:"type:text;not null;default:'';column:picture_uri"`
	Position     int64      `gorm:"type:bigint;not null;default:0;column:position"`
	Hidden       bool       `gorm:"type:boolean;not null;default:false;column:hidden"`
	SpecialPrice bool       `gorm:"type:boolean;not null;default:false;column:special_price"`
	CreatedAt    int64      `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt    *int64     `gorm:"type:bigint;column:deleted_at"`
	DeletedBy    *uuid.UUID `gorm:"type:uuid;column:deleted_by"`
}

func (CategoryModel) TableName() string { return "categories" }

func CategoryFromDomain(c *models.Category) CategoryModel {
	return CategoryModel{
		ID:           c.Id,
		Name:         c.Name,
		PictureURI:   c.PictureUri,
		Position:     int64(c.Position),
		Hidden:       c.Hidden,
		SpecialPrice: c.SpecialPrice,
		CreatedAt:    c.CreatedAt,
		DeletedAt:    u64ToI64Ptr(c.DeletedAt),
		DeletedBy:    c.DeletedBy,
	}
}

func (m *CategoryModel) ToDomain() *models.Category {
	return &models.Category{
		Category: autogen.Category{
			Id:           m.ID,
			Name:         m.Name,
			PictureUri:   m.PictureURI,
			Position:     uint64(m.Position),
			Hidden:       m.Hidden,
			SpecialPrice: m.SpecialPrice,
			DeletedAt:    i64ToU64Ptr(m.DeletedAt),
			DeletedBy:    m.DeletedBy,
		},
		CreatedAt: m.CreatedAt,
	}
}

// ItemModel is the GORM persistence model for items.
type ItemModel struct {
	ID              uuid.UUID                     `gorm:"type:uuid;primaryKey;column:id"`
	CategoryID      uuid.UUID                     `gorm:"type:uuid;not null;column:category_id"`
	Name            string                        `gorm:"type:text;not null;column:name"`
	PictureURI      string                        `gorm:"type:text;not null;default:'';column:picture_uri"`
	State           string                        `gorm:"type:text;not null;column:state"`
	AmountLeft      int64                         `gorm:"type:bigint;not null;default:0;column:amount_left"`
	OptimalAmount   int64                         `gorm:"type:bigint;not null;default:0;column:optimal_amount"`
	AmountPerBundle *int64                        `gorm:"type:bigint;column:amount_per_bundle"`
	BuyLimit        *int64                        `gorm:"type:bigint;column:buy_limit"`
	AvailableFrom   *int64                        `gorm:"type:bigint;column:available_from"`
	AvailableUntil  *int64                        `gorm:"type:bigint;column:available_until"`
	Fournisseur     *string                       `gorm:"type:text;column:fournisseur"`
	RefBundle       *string                       `gorm:"type:text;column:ref_bundle"`
	LastTVA         *int64                        `gorm:"type:bigint;column:last_tva"`
	Promotion       *int64                        `gorm:"type:bigint;column:promotion"`
	PromotionEndsAt *int64                        `gorm:"type:bigint;column:promotion_ends_at"`
	PriceCeten      int64                         `gorm:"type:bigint;not null;default:0;column:price_ceten"`
	PriceCoutant    int64                         `gorm:"type:bigint;not null;default:0;column:price_coutant"`
	PriceExterne    int64                         `gorm:"type:bigint;not null;default:0;column:price_externe"`
	PriceMenu       int64                         `gorm:"type:bigint;not null;default:0;column:price_menu"`
	PricePrivilegie int64                         `gorm:"type:bigint;not null;default:0;column:price_privilegies"`
	PriceStaffBar   int64                         `gorm:"type:bigint;not null;default:0;column:price_staff_bar"`
	IsMenu          bool                          `gorm:"type:boolean;not null;default:false;column:is_menu"`
	MenuCategories  JSONB[[]autogen.MenuCategory] `gorm:"type:jsonb;column:menu_categories"`
	MenuItems       JSONB[[]autogen.MenuItem]     `gorm:"type:jsonb;column:menu_items"`
	CreatedAt       int64                         `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt       *int64                        `gorm:"type:bigint;column:deleted_at"`
	DeletedBy       *uuid.UUID                    `gorm:"type:uuid;column:deleted_by"`
}

func (ItemModel) TableName() string { return "items" }

func ItemFromDomain(i *models.Item) ItemModel {
	var fournisseur *string
	if i.Fournisseur != nil {
		s := string(*i.Fournisseur)
		fournisseur = &s
	}
	return ItemModel{
		ID:              i.Id,
		CategoryID:      i.CategoryId,
		Name:            i.Name,
		PictureURI:      i.PictureUri,
		State:           string(i.State),
		AmountLeft:      int64(i.AmountLeft),
		OptimalAmount:   int64(i.OptimalAmount),
		AmountPerBundle: u64ToI64Ptr(i.AmountPerBundle),
		BuyLimit:        u64ToI64Ptr(i.BuyLimit),
		AvailableFrom:   u64ToI64Ptr(i.AvailableFrom),
		AvailableUntil:  u64ToI64Ptr(i.AvailableUntil),
		Fournisseur:     fournisseur,
		RefBundle:       i.RefBundle,
		LastTVA:         u64ToI64Ptr(i.LastTva),
		Promotion:       u64ToI64Ptr(i.Promotion),
		PromotionEndsAt: u64ToI64Ptr(i.PromotionEndsAt),
		PriceCeten:      int64(i.Prices.Ceten),
		PriceCoutant:    int64(i.Prices.Coutant),
		PriceExterne:    int64(i.Prices.Externe),
		PriceMenu:       int64(i.Prices.Menu),
		PricePrivilegie: int64(i.Prices.Privilegies),
		PriceStaffBar:   int64(i.Prices.StaffBar),
		IsMenu:          i.IsMenu,
		MenuCategories:  newJSONBPtr(i.MenuCategories),
		MenuItems:       newJSONBPtr(i.MenuItems),
		CreatedAt:       i.CreatedAt,
		DeletedAt:       u64ToI64Ptr(i.DeletedAt),
		DeletedBy:       i.DeletedBy,
	}
}

func (m *ItemModel) ToDomain() *models.Item {
	var fournisseur *autogen.Fournisseur
	if m.Fournisseur != nil {
		f := autogen.Fournisseur(*m.Fournisseur)
		fournisseur = &f
	}
	return &models.Item{
		Item: autogen.Item{
			Id:              m.ID,
			CategoryId:      m.CategoryID,
			Name:            m.Name,
			PictureUri:      m.PictureURI,
			State:           autogen.ItemState(m.State),
			AmountLeft:      uint64(m.AmountLeft),
			OptimalAmount:   uint64(m.OptimalAmount),
			AmountPerBundle: i64ToU64Ptr(m.AmountPerBundle),
			BuyLimit:        i64ToU64Ptr(m.BuyLimit),
			AvailableFrom:   i64ToU64Ptr(m.AvailableFrom),
			AvailableUntil:  i64ToU64Ptr(m.AvailableUntil),
			Fournisseur:     fournisseur,
			RefBundle:       m.RefBundle,
			LastTva:         i64ToU64Ptr(m.LastTVA),
			Promotion:       i64ToU64Ptr(m.Promotion),
			PromotionEndsAt: i64ToU64Ptr(m.PromotionEndsAt),
			Prices: autogen.ItemPrices{
				Ceten:       uint64(m.PriceCeten),
				Coutant:     uint64(m.PriceCoutant),
				Externe:     uint64(m.PriceExterne),
				Menu:        uint64(m.PriceMenu),
				Privilegies: uint64(m.PricePrivilegie),
				StaffBar:    uint64(m.PriceStaffBar),
			},
			IsMenu:         m.IsMenu,
			MenuCategories: m.MenuCategories.toPtr(),
			MenuItems:      m.MenuItems.toPtr(),
			DeletedAt:      i64ToU64Ptr(m.DeletedAt),
			DeletedBy:      m.DeletedBy,
		},
		CreatedAt: m.CreatedAt,
	}
}

// CarouselImageModel is the GORM persistence model for carousel_images.
type CarouselImageModel struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	ImageURL  string     `gorm:"type:text;not null;column:image_url"`
	CreatedAt int64      `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt *int64     `gorm:"type:bigint;column:deleted_at"`
	DeletedBy *uuid.UUID `gorm:"type:uuid;column:deleted_by"`
}

func (CarouselImageModel) TableName() string { return "carousel_images" }

func CarouselImageFromDomain(c *models.CarouselImage) CarouselImageModel {
	return CarouselImageModel{
		ID:        c.Id,
		ImageURL:  c.ImageUrl,
		CreatedAt: c.CreatedAt,
		DeletedAt: u64ToI64Ptr(c.DeletedAt),
		DeletedBy: c.DeletedBy,
	}
}

func (m *CarouselImageModel) ToDomain() *models.CarouselImage {
	return &models.CarouselImage{
		CarouselImage: autogen.CarouselImage{
			Id:        m.ID,
			ImageUrl:  m.ImageURL,
			DeletedAt: i64ToU64Ptr(m.DeletedAt),
			DeletedBy: m.DeletedBy,
		},
		CreatedAt: m.CreatedAt,
	}
}

// CarouselTextModel is the GORM persistence model for carousel_texts.
type CarouselTextModel struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	Text      string     `gorm:"type:text;not null;column:text"`
	Color     string     `gorm:"type:text;not null;column:color"`
	CreatedAt int64      `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt *int64     `gorm:"type:bigint;column:deleted_at"`
	DeletedBy *uuid.UUID `gorm:"type:uuid;column:deleted_by"`
}

func (CarouselTextModel) TableName() string { return "carousel_texts" }

func CarouselTextFromDomain(c *models.CarouselText) CarouselTextModel {
	return CarouselTextModel{
		ID:        c.Id,
		Text:      c.Text,
		Color:     c.Color,
		CreatedAt: c.CreatedAt,
		DeletedAt: u64ToI64Ptr(c.DeletedAt),
		DeletedBy: c.DeletedBy,
	}
}

func (m *CarouselTextModel) ToDomain() *models.CarouselText {
	return &models.CarouselText{
		CarouselText: autogen.CarouselText{
			Id:        m.ID,
			Text:      m.Text,
			Color:     m.Color,
			DeletedAt: i64ToU64Ptr(m.DeletedAt),
			DeletedBy: m.DeletedBy,
		},
		CreatedAt: m.CreatedAt,
	}
}

// CashMovementModel is the GORM persistence model for cash_movements.
type CashMovementModel struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	Amount        int64      `gorm:"type:bigint;not null;column:amount"`
	OldAmount     int64      `gorm:"type:bigint;not null;column:old_amount"`
	Reason        string     `gorm:"type:text;not null;column:reason"`
	CreatedAt     int64      `gorm:"type:bigint;not null;column:created_at"`
	CreatedBy     uuid.UUID  `gorm:"type:uuid;not null;column:created_by"`
	CreatedByName string     `gorm:"type:text;not null;column:created_by_name"`
	DeletedAt     *int64     `gorm:"type:bigint;column:deleted_at"`
	DeletedBy     *uuid.UUID `gorm:"type:uuid;column:deleted_by"`
	DeletedByName *string    `gorm:"type:text;column:deleted_by_name"`
}

func (CashMovementModel) TableName() string { return "cash_movements" }

func CashMovementFromDomain(cm *models.CashMovement) CashMovementModel {
	return CashMovementModel{
		ID:            cm.Id,
		Amount:        cm.Amount,
		OldAmount:     cm.OldAmount,
		Reason:        cm.Reason,
		CreatedAt:     int64(cm.CreatedAt),
		CreatedBy:     cm.CreatedBy,
		CreatedByName: cm.CreatedByName,
		DeletedAt:     u64ToI64Ptr(cm.DeletedAt),
		DeletedBy:     cm.DeletedBy,
		DeletedByName: cm.DeletedByName,
	}
}

func (m *CashMovementModel) ToDomain() *models.CashMovement {
	return &models.CashMovement{
		CashMovement: autogen.CashMovement{
			Id:            m.ID,
			Amount:        m.Amount,
			OldAmount:     m.OldAmount,
			Reason:        m.Reason,
			CreatedAt:     uint64(m.CreatedAt),
			CreatedBy:     m.CreatedBy,
			CreatedByName: m.CreatedByName,
			DeletedAt:     i64ToU64Ptr(m.DeletedAt),
			DeletedBy:     m.DeletedBy,
			DeletedByName: m.DeletedByName,
		},
	}
}

// RefillModel is the GORM persistence model for refills.
type RefillModel struct {
	ID                   uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	AccountID            uuid.UUID  `gorm:"type:uuid;not null;column:account_id"`
	AccountName          string     `gorm:"type:text;not null;column:account_name"`
	AccountGooglePicture *string    `gorm:"type:text;column:account_google_picture"`
	Amount               int64      `gorm:"type:bigint;not null;column:amount"`
	Type                 string     `gorm:"type:text;not null;column:type"`
	State                string     `gorm:"type:text;not null;column:state"`
	IssuedAt             int64      `gorm:"type:bigint;not null;column:issued_at"`
	IssuedBy             uuid.UUID  `gorm:"type:uuid;not null;column:issued_by"`
	IssuedByName         string     `gorm:"type:text;not null;column:issued_by_name"`
	CanceledBy           *uuid.UUID `gorm:"type:uuid;column:canceled_by"`
	CanceledByName       *string    `gorm:"type:text;column:canceled_by_name"`
	CreatedAt            int64      `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt            *int64     `gorm:"type:bigint;column:deleted_at"`
	DeletedBy            *uuid.UUID `gorm:"type:uuid;column:deleted_by"`
}

func (RefillModel) TableName() string { return "refills" }

func RefillFromDomain(r *models.Refill) RefillModel {
	return RefillModel{
		ID:                   r.Id,
		AccountID:            r.AccountId,
		AccountName:          r.AccountName,
		AccountGooglePicture: r.AccountGooglePicture,
		Amount:               r.Amount,
		Type:                 string(r.Type),
		State:                string(r.State),
		IssuedAt:             int64(r.IssuedAt),
		IssuedBy:             r.IssuedBy,
		IssuedByName:         r.IssuedByName,
		CanceledBy:           r.CanceledBy,
		CanceledByName:       r.CanceledByName,
		CreatedAt:            r.CreatedAt,
		DeletedAt:            u64ToI64Ptr(r.DeletedAt),
		DeletedBy:            r.DeletedBy,
	}
}

func (m *RefillModel) ToDomain() *models.Refill {
	return &models.Refill{
		Refill: autogen.Refill{
			Id:                   m.ID,
			AccountId:            m.AccountID,
			AccountName:          m.AccountName,
			AccountGooglePicture: m.AccountGooglePicture,
			Amount:               m.Amount,
			Type:                 autogen.RefillType(m.Type),
			State:                autogen.RefillState(m.State),
			IssuedAt:             uint64(m.IssuedAt),
			IssuedBy:             m.IssuedBy,
			IssuedByName:         m.IssuedByName,
			CanceledBy:           m.CanceledBy,
			CanceledByName:       m.CanceledByName,
			DeletedAt:            i64ToU64Ptr(m.DeletedAt),
			DeletedBy:            m.DeletedBy,
		},
		CreatedAt: m.CreatedAt,
	}
}

// RemoteRefillModel is the GORM persistence model for remote_refills.
type RemoteRefillModel struct {
	ID                   uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	AccountID            uuid.UUID  `gorm:"type:uuid;not null;column:account_id"`
	AccountName          string     `gorm:"type:text;not null;column:account_name"`
	AccountGooglePicture *string    `gorm:"type:text;column:account_google_picture"`
	Amount               int32      `gorm:"type:integer;not null;column:amount"`
	CheckoutIntentID     *int32     `gorm:"type:integer;column:checkout_intent_id"`
	OrderID              *int32     `gorm:"type:integer;column:order_id"`
	RefillID             *uuid.UUID `gorm:"type:uuid;column:refill_id"`
	State                string     `gorm:"type:text;not null;column:state"`
	CreatedAt            int64      `gorm:"type:bigint;not null;column:created_at"`
}

func (RemoteRefillModel) TableName() string { return "remote_refills" }

func RemoteRefillFromDomain(r *models.RemoteRefill) RemoteRefillModel {
	return RemoteRefillModel{
		ID:                   r.Id,
		AccountID:            r.AccountId,
		AccountName:          r.AccountName,
		AccountGooglePicture: r.AccountGooglePicture,
		Amount:               r.Amount,
		CheckoutIntentID:     r.CheckoutIntentId,
		OrderID:              r.OrderId,
		RefillID:             r.RefillId,
		State:                string(r.State),
		CreatedAt:            int64(r.CreatedAt),
	}
}

func (m *RemoteRefillModel) ToDomain() *models.RemoteRefill {
	return &models.RemoteRefill{
		RemoteRefill: autogen.RemoteRefill{
			Id:                   m.ID,
			AccountId:            m.AccountID,
			AccountName:          m.AccountName,
			AccountGooglePicture: m.AccountGooglePicture,
			Amount:               m.Amount,
			CheckoutIntentId:     m.CheckoutIntentID,
			OrderId:              m.OrderID,
			RefillId:             m.RefillID,
			State:                autogen.RemoteRefillState(m.State),
			CreatedAt:            uint64(m.CreatedAt),
		},
	}
}

// StarringModel is the GORM persistence model for starrings.
type StarringModel struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;column:id"`
	AccountID      uuid.UUID  `gorm:"type:uuid;not null;column:account_id"`
	AccountName    string     `gorm:"type:text;not null;column:account_name"`
	Amount         int64      `gorm:"type:bigint;not null;column:amount"`
	State          string     `gorm:"type:text;not null;column:state"`
	IssuedAt       int64      `gorm:"type:bigint;not null;column:issued_at"`
	IssuedBy       uuid.UUID  `gorm:"type:uuid;not null;column:issued_by"`
	IssuedByName   string     `gorm:"type:text;not null;column:issued_by_name"`
	CanceledBy     *uuid.UUID `gorm:"type:uuid;column:canceled_by"`
	CanceledByName *string    `gorm:"type:text;column:canceled_by_name"`
	DeletedAt      *int64     `gorm:"type:bigint;column:deleted_at"`
	DeletedBy      *uuid.UUID `gorm:"type:uuid;column:deleted_by"`
}

func (StarringModel) TableName() string { return "starrings" }

func StarringFromDomain(s *models.Starring) StarringModel {
	return StarringModel{
		ID:             s.Id,
		AccountID:      s.AccountId,
		AccountName:    s.AccountName,
		Amount:         s.Amount,
		State:          string(s.State),
		IssuedAt:       int64(s.IssuedAt),
		IssuedBy:       s.IssuedBy,
		IssuedByName:   s.IssuedByName,
		CanceledBy:     s.CanceledBy,
		CanceledByName: s.CanceledByName,
		DeletedAt:      u64ToI64Ptr(s.DeletedAt),
		DeletedBy:      s.DeletedBy,
	}
}

func (m *StarringModel) ToDomain() *models.Starring {
	return &models.Starring{
		Starring: autogen.Starring{
			Id:             m.ID,
			AccountId:      m.AccountID,
			AccountName:    m.AccountName,
			Amount:         m.Amount,
			State:          autogen.StarringState(m.State),
			IssuedAt:       uint64(m.IssuedAt),
			IssuedBy:       m.IssuedBy,
			IssuedByName:   m.IssuedByName,
			CanceledBy:     m.CanceledBy,
			CanceledByName: m.CanceledByName,
			DeletedAt:      i64ToU64Ptr(m.DeletedAt),
			DeletedBy:      m.DeletedBy,
		},
	}
}

// TransactionModel is the GORM persistence model for transactions.
type TransactionModel struct {
	ID                   uuid.UUID              `gorm:"type:uuid;primaryKey;column:id"`
	AccountID            uuid.UUID              `gorm:"type:uuid;not null;column:account_id"`
	AccountName          string                 `gorm:"type:text;not null;column:account_name"`
	AccountNickName      *string                `gorm:"type:text;column:account_nick_name"`
	AccountGooglePicture *string                `gorm:"type:text;column:account_google_picture"`
	State                string                 `gorm:"type:text;not null;column:state"`
	TotalCost            int64                  `gorm:"type:bigint;not null;default:0;column:total_cost"`
	IsRemote             *bool                  `gorm:"type:boolean;column:is_remote"`
	CreatedAt            int64                  `gorm:"type:bigint;not null;column:created_at"`
	DeletedAt            *int64                 `gorm:"type:bigint;column:deleted_at"`
	DeletedBy            *uuid.UUID             `gorm:"type:uuid;column:deleted_by"`
	Items                []TransactionItemModel `gorm:"foreignKey:TransactionID;references:ID;constraint:OnDelete:CASCADE"`
}

func (TransactionModel) TableName() string { return "transactions" }

// TransactionItemModel is the normalized child table for transaction line items.
type TransactionItemModel struct {
	ID                    int64                            `gorm:"primaryKey;autoIncrement;column:id"`
	TransactionID         uuid.UUID                        `gorm:"type:uuid;not null;column:transaction_id"`
	Position              int                              `gorm:"type:integer;not null;default:0;column:position"`
	ItemID                uuid.UUID                        `gorm:"type:uuid;not null;column:item_id"`
	ItemName              string                           `gorm:"type:text;not null;column:item_name"`
	PictureURI            string                           `gorm:"type:text;not null;default:'';column:picture_uri"`
	State                 string                           `gorm:"type:text;not null;column:state"`
	ItemAmount            int64                            `gorm:"type:bigint;not null;default:0;column:item_amount"`
	ItemAlreadyDone       int64                            `gorm:"type:bigint;not null;default:0;column:item_already_done"`
	UnitCost              int64                            `gorm:"type:bigint;not null;default:0;column:unit_cost"`
	TotalCost             int64                            `gorm:"type:bigint;not null;default:0;column:total_cost"`
	IsMenu                bool                             `gorm:"type:boolean;not null;default:false;column:is_menu"`
	MenuCategories        JSONB[[]autogen.MenuCategory]    `gorm:"type:jsonb;column:menu_categories"`
	MenuItems             JSONB[[]autogen.MenuItem]        `gorm:"type:jsonb;column:menu_items"`
	PickedCategoriesItems JSONB[[]autogen.TransactionItem] `gorm:"type:jsonb;column:picked_categories_items"`
}

func (TransactionItemModel) TableName() string { return "transaction_items" }

func TransactionFromDomain(t *models.Transaction) (TransactionModel, error) {
	accID, err := uuid.Parse(t.AccountId)
	if err != nil {
		return TransactionModel{}, fmt.Errorf("invalid transaction account_id %q: %w", t.AccountId, err)
	}
	items := make([]TransactionItemModel, len(t.Items))
	for idx, it := range t.Items {
		items[idx] = TransactionItemModel{
			TransactionID:         t.Id,
			Position:              idx,
			ItemID:                it.ItemId,
			ItemName:              it.ItemName,
			PictureURI:            it.PictureUri,
			State:                 string(it.State),
			ItemAmount:            int64(it.ItemAmount),
			ItemAlreadyDone:       int64(it.ItemAlreadyDone),
			UnitCost:              int64(it.UnitCost),
			TotalCost:             int64(it.TotalCost),
			IsMenu:                it.IsMenu,
			MenuCategories:        newJSONBPtr(it.MenuCategories),
			MenuItems:             newJSONBPtr(it.MenuItems),
			PickedCategoriesItems: newJSONBPtr(it.PickedCategoriesItems),
		}
	}
	return TransactionModel{
		ID:                   t.Id,
		AccountID:            accID,
		AccountName:          t.AccountName,
		AccountNickName:      t.AccountNickName,
		AccountGooglePicture: t.AccountGooglePicture,
		State:                string(t.State),
		TotalCost:            int64(t.TotalCost),
		IsRemote:             t.IsRemote,
		CreatedAt:            int64(t.CreatedAt),
		DeletedAt:            u64ToI64Ptr(t.DeletedAt),
		DeletedBy:            t.DeletedBy,
		Items:                items,
	}, nil
}

func (m *TransactionItemModel) ToDomain() autogen.TransactionItem {
	return autogen.TransactionItem{
		ItemId:                m.ItemID,
		ItemName:              m.ItemName,
		PictureUri:            m.PictureURI,
		State:                 autogen.TransactionItemState(m.State),
		ItemAmount:            uint64(m.ItemAmount),
		ItemAlreadyDone:       uint64(m.ItemAlreadyDone),
		UnitCost:              uint64(m.UnitCost),
		TotalCost:             uint64(m.TotalCost),
		IsMenu:                m.IsMenu,
		MenuCategories:        m.MenuCategories.toPtr(),
		MenuItems:             m.MenuItems.toPtr(),
		PickedCategoriesItems: m.PickedCategoriesItems.toPtr(),
	}
}

func (m *TransactionModel) ToDomain() *models.Transaction {
	items := make([]autogen.TransactionItem, len(m.Items))
	for i := range m.Items {
		items[i] = m.Items[i].ToDomain()
	}
	return &models.Transaction{
		Transaction: autogen.Transaction{
			Id:                   m.ID,
			AccountId:            m.AccountID.String(),
			AccountName:          m.AccountName,
			AccountNickName:      m.AccountNickName,
			AccountGooglePicture: m.AccountGooglePicture,
			State:                autogen.TransactionState(m.State),
			TotalCost:            uint64(m.TotalCost),
			IsRemote:             m.IsRemote,
			CreatedAt:            uint64(m.CreatedAt),
			DeletedAt:            i64ToU64Ptr(m.DeletedAt),
			DeletedBy:            m.DeletedBy,
			Items:                items,
		},
	}
}

// RestockModel is the GORM persistence model for restocks.
type RestockModel struct {
	ID            uuid.UUID          `gorm:"type:uuid;primaryKey;column:id"`
	Type          string             `gorm:"type:text;not null;column:type"`
	State         string             `gorm:"type:text;not null;default:'';column:state"`
	TotalCostHT   int64              `gorm:"type:bigint;not null;default:0;column:total_cost_ht"`
	TotalCostTTC  int64              `gorm:"type:bigint;not null;default:0;column:total_cost_ttc"`
	CreatedAt     int64              `gorm:"type:bigint;not null;column:created_at"`
	CreatedBy     uuid.UUID          `gorm:"type:uuid;not null;column:created_by"`
	CreatedByName string             `gorm:"type:text;not null;column:created_by_name"`
	DriverID      *uuid.UUID         `gorm:"type:uuid;column:driver_id"`
	DriverName    *string            `gorm:"type:text;column:driver_name"`
	DeletedAt     *int64             `gorm:"type:bigint;column:deleted_at"`
	DeletedBy     *uuid.UUID         `gorm:"type:uuid;column:deleted_by"`
	Items         []RestockItemModel `gorm:"foreignKey:RestockID;references:ID;constraint:OnDelete:CASCADE"`
}

func (RestockModel) TableName() string { return "restocks" }

// RestockItemModel is the normalized child table for restock line items.
type RestockItemModel struct {
	ID              int64     `gorm:"primaryKey;autoIncrement;column:id"`
	RestockID       uuid.UUID `gorm:"type:uuid;not null;column:restock_id"`
	Position        int       `gorm:"type:integer;not null;default:0;column:position"`
	ItemID          uuid.UUID `gorm:"type:uuid;not null;column:item_id"`
	ItemName        string    `gorm:"type:text;not null;column:item_name"`
	ItemPictureURI  string    `gorm:"type:text;not null;default:'';column:item_picture_uri"`
	AmountOfBundle  int64     `gorm:"type:bigint;not null;default:0;column:amount_of_bundle"`
	AmountPerBundle int64     `gorm:"type:bigint;not null;default:0;column:amount_per_bundle"`
	BundleCostHT    int64     `gorm:"type:bigint;not null;default:0;column:bundle_cost_ht"`
	BundleCostTTC   int64     `gorm:"type:bigint;not null;default:0;column:bundle_cost_ttc"`
	TVA             int64     `gorm:"type:bigint;not null;default:0;column:tva"`
}

func (RestockItemModel) TableName() string { return "restock_items" }

func RestockFromDomain(r *models.Restock) RestockModel {
	items := make([]RestockItemModel, len(r.Items))
	for idx, it := range r.Items {
		items[idx] = RestockItemModel{
			RestockID:       r.Id,
			Position:        idx,
			ItemID:          it.ItemId,
			ItemName:        it.ItemName,
			ItemPictureURI:  it.ItemPictureUri,
			AmountOfBundle:  int64(it.AmountOfBundle),
			AmountPerBundle: int64(it.AmountPerBundle),
			BundleCostHT:    int64(it.BundleCostHt),
			BundleCostTTC:   int64(it.BundleCostTtc),
			TVA:             int64(it.Tva),
		}
	}
	return RestockModel{
		ID:            r.Id,
		Type:          string(r.Type),
		State:         string(r.State),
		TotalCostHT:   int64(r.TotalCostHt),
		TotalCostTTC:  int64(r.TotalCostTtc),
		CreatedAt:     int64(r.CreatedAt),
		CreatedBy:     r.CreatedBy,
		CreatedByName: r.CreatedByName,
		DriverID:      r.DriverId,
		DriverName:    r.DriverName,
		DeletedAt:     u64ToI64Ptr(r.DeletedAt),
		DeletedBy:     r.DeletedBy,
		Items:         items,
	}
}

func (m *RestockModel) ToDomain() *models.Restock {
	items := make([]autogen.RestockItem, len(m.Items))
	for i, it := range m.Items {
		items[i] = autogen.RestockItem{
			ItemId:          it.ItemID,
			ItemName:        it.ItemName,
			ItemPictureUri:  it.ItemPictureURI,
			AmountOfBundle:  uint64(it.AmountOfBundle),
			AmountPerBundle: uint64(it.AmountPerBundle),
			BundleCostHt:    uint64(it.BundleCostHT),
			BundleCostTtc:   uint64(it.BundleCostTTC),
			Tva:             uint64(it.TVA),
		}
	}
	return &models.Restock{
		Restock: autogen.Restock{
			Id:            m.ID,
			Type:          autogen.RestockType(m.Type),
			State:         autogen.RestockState(m.State),
			TotalCostHt:   uint64(m.TotalCostHT),
			TotalCostTtc:  uint64(m.TotalCostTTC),
			CreatedAt:     uint64(m.CreatedAt),
			CreatedBy:     m.CreatedBy,
			CreatedByName: m.CreatedByName,
			DriverId:      m.DriverID,
			DriverName:    m.DriverName,
			DeletedAt:     i64ToU64Ptr(m.DeletedAt),
			DeletedBy:     m.DeletedBy,
			Items:         items,
		},
	}
}
