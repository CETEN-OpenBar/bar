package api

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/models"
	"bar/internal/webhook"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/sirupsen/logrus"
)

// PATCH /restocks/{restock_id}
func (s *Server) UpdateRestock(c echo.Context, restockId autogen.UUID) error {
	usr, err := MustGetAdmin(c)
	if err != nil {
		return nil
	}

	var body autogen.UpdateRestockJSONRequestBody
	if err := c.Bind(&body); err != nil {
		logrus.Error(err)
		return Error400(c)
	}

	var restock *models.Restock
	var oldState autogen.RestockState

	err = s.DBackend.WithTransaction(c.Request().Context(), func(ctx context.Context) error {
		var err error
		restock, err = s.DBackend.GetRestock(ctx, restockId.String())
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				_ = ErrorRestockNotFound(c)
				return err
			}
			logrus.Error(err)
			_ = Error500(c)
			return err
		}
		if restock.State == autogen.RestockFinished {
			_ = Error400(c)
			return errors.New("restock already finished")
		}

		restock.Items = []autogen.RestockItem{}
		restock.TotalCostHt = body.TotalCostHt
		restock.TotalCostTtc = body.TotalCostTtc
		restock.Type = body.Type
		restock.CreatedAt = uint64(time.Now().Unix())

		oldState = restock.State
		if restock.State != autogen.RestockFinished {
			restock.State = body.State // Cannot go from finished to anything else
		}

		for _, newRestockItem := range body.Items {
			restockItem := autogen.RestockItem{
				AmountOfBundle:  newRestockItem.AmountOfBundle,
				AmountPerBundle: newRestockItem.AmountPerBundle,
				BundleCostHt:    newRestockItem.BundleCostHt,
				BundleCostTtc:   newRestockItem.BundleCostTtc,
				ItemId:          newRestockItem.ItemId,
				Tva:             newRestockItem.Tva,
				ItemName:        newRestockItem.ItemName,
			}

			item, err := s.DBackend.GetItem(ctx, restockItem.ItemId.String())
			if err != nil {
				if errors.Is(err, db.ErrNotFound) {
					_ = ErrorItemNotFound(c)
					return err
				}
				logrus.Error(err)
				_ = Error500(c)
				return err
			}
			restockItem.ItemPictureUri = item.PictureUri

			restock.Items = append(restock.Items, restockItem)

			if oldState != autogen.RestockFinished && body.State == autogen.RestockFinished {
				category, err := s.DBackend.GetCategory(ctx, item.CategoryId.String())
				if err != nil {
					if errors.Is(err, db.ErrNotFound) {
						category = &models.Category{
							Category: autogen.Category{
								Id:           uuid.Nil,
								Name:         "Autres",
								SpecialPrice: false,
							},
						}
					} else {
						logrus.Error(err)
						_ = Error500(c)
						return err
					}
				}
				item = UpdateItem(item, category, restockItem)
				err = s.DBackend.UpdateItem(ctx, item)
				if err != nil {
					logrus.Error(err)
					_ = Error500(c)
					return err
				}
				logrus.WithField("restock", restock.Id.String()).WithField("by", usr.Name()).Info("Items updated")
			}
		}

		err = s.DBackend.UpdateRestock(ctx, restock)
		if err != nil {
			logrus.Error(err)
			_ = Error500(c)
			return err
		}

		return nil
	})
	if err != nil {
		if !c.Response().Committed {
			return Error500(c)
		}
		return nil
	}

	if oldState != autogen.RestockFinished && body.State == autogen.RestockFinished && restock.Type == autogen.RestockViennoiserie {
		err := webhook.SendDiscordWebhook(*restock)
		if err != nil {
			logrus.Errorf("Error sending webhook: %v\n", err)
		}
	}

	if oldState == body.State {
		return nil
	}

	logrus.WithField("restock", restock.Id.String()).WithField("by", usr.Name()).Info("Patch restock")
	return nil
}
