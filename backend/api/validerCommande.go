package api

import (
	"bar/autogen"
	"bar/internal/db"
	"context"
	"errors"

	"github.com/labstack/echo/v4"
	"github.com/sirupsen/logrus"
)

// (PATCH /accounts/{account_id}/transactions/{transaction_id})
func (s *Server) PatchTransactionId(c echo.Context, accountId autogen.UUID, transactionId autogen.UUID, params autogen.PatchTransactionIdParams) error {
	_, err := MustGetAdmin(c)
	if err != nil {
		return nil
	}

	// Get transaction from database
	transaction, err := s.DBackend.GetTransaction(c.Request().Context(), transactionId.String())
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return ErrorTransactionNotFound(c)
		}
		logrus.Error(err)
		return Error500(c)
	}

	account, err := s.DBackend.GetAccount(c.Request().Context(), transaction.AccountId)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return ErrorAccNotFound(c)
		}
		logrus.Error(err)
		return Error500(c)
	}

	oldState := transaction.State

	if oldState == params.State {
		return Error400(c)
	}

	if oldState != autogen.TransactionCanceled && params.State == autogen.TransactionCanceled {
		transaction.State = params.State
		err = s.DBackend.WithTransaction(c.Request().Context(), func(ctx context.Context) error {

			// update account balance
			account.Points += int64(transaction.TotalCost)
			err = s.DBackend.UpdateAccount(ctx, account)
			if err != nil {
				logrus.Error(err)
				return errors.New("failed to update account")
			}

			// update items
			for i, txitem := range transaction.Items {
				if txitem.State == autogen.TransactionItemCanceled {
					continue
				}

				item, err := s.DBackend.GetItem(ctx, txitem.ItemId.String())
				if err != nil {
					continue
				}

				item.AmountLeft += txitem.ItemAmount

				if txitem.IsMenu {
					if item.MenuItems != nil {
						for _, subitem := range *txitem.MenuItems {
							sItem, err := s.DBackend.GetItem(ctx, subitem.Id.String())
							if err != nil {
								continue
							}
							sItem.AmountLeft += subitem.Amount
							err = s.DBackend.UpdateItem(ctx, sItem)
							if err != nil {
								logrus.Error(err)
								return errors.New("failed to update item")
							}
						}
					}

					if txitem.PickedCategoriesItems != nil {
						for _, pickedItem := range *txitem.PickedCategoriesItems {
							pItem, err := s.DBackend.GetItem(ctx, pickedItem.ItemId.String())
							if err != nil {
								continue
							}
							pItem.AmountLeft += pickedItem.ItemAmount
							err = s.DBackend.UpdateItem(ctx, pItem)
							if err != nil {
								logrus.Error(err)
								return errors.New("failed to update item")
							}
						}
					}
				}

				err = s.DBackend.UpdateItem(ctx, item)
				if err != nil {
					logrus.Error(err)
					return errors.New("failed to update item")
				}

				txitem.State = autogen.TransactionItemCanceled
				txitem.TotalCost = 0
				transaction.Items[i] = txitem
			}

			transaction.TotalCost = 0

			err = s.DBackend.UpdateTransaction(ctx, transaction)
			if err != nil {
				logrus.Error(err)
				return errors.New("failed to update transaction")
			}

			return nil
		})
		if err != nil {
			logrus.Error(err)
			return Error500(c)
		}
		logrus.WithField("transaction", transaction.Id.String()).WithField("account", account.Name()).Info("Transaction canceled")
	} else if oldState == autogen.TransactionCanceled && params.State != autogen.TransactionCanceled {
		logrus.Error("Cannot validate a canceled transaction")
		return Error400(c)
	} else {
		transaction.State = params.State
		err = s.DBackend.UpdateTransaction(c.Request().Context(), transaction)
		if err != nil {
			logrus.Error(err)
			return Error500(c)
		}
		logrus.WithField("transaction", transaction.Id.String()).WithField("account", account.Name()).Info("Transaction updated")
	}

	return nil
}

// (PATCH /accounts/{account_id}/transactions/{transaction_id}/{item_id})
func (s *Server) PatchTransactionItemId(c echo.Context, accountId autogen.UUID, transactionId autogen.UUID, itemId autogen.UUID, params autogen.PatchTransactionItemIdParams) error {
	_, err := MustGetAdmin(c)
	if err != nil {
		return nil
	}

	// Get transaction from database
	transaction, err := s.DBackend.GetTransaction(c.Request().Context(), transactionId.String())
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return ErrorTransactionNotFound(c)
		}
		logrus.Error(err)
		return Error500(c)
	}

	account, err := s.DBackend.GetAccount(c.Request().Context(), transaction.AccountId)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return ErrorAccNotFound(c)
		}
		logrus.Error(err)
		return Error500(c)
	}

	if transaction.State == autogen.TransactionFinished {
		return Error400(c)
	}

	var item *autogen.TransactionItem

	for i, titem := range transaction.Items {
		if titem.ItemId == itemId {
			item = &transaction.Items[i]
			break
		}
	}
	if item == nil {
		return ErrorItemNotFound(c)
	}

	oldState := item.State
	oldAmount := item.ItemAmount
	oldCost := item.TotalCost

	if params.State != nil {
		if oldState == *params.State {
			return Error400(c)
		}

		if oldState == autogen.TransactionItemCanceled {
			return Error400(c)
		}

		item.State = *params.State
	}

	err = s.DBackend.WithTransaction(c.Request().Context(), func(ctx context.Context) error {
		origItem, err := s.DBackend.GetItem(ctx, itemId.String())
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				_ = ErrorItemNotFound(c)
				return err
			}
			logrus.Error(err)
			_ = Error500(c)
			return err
		}

		if params.Amount != nil {
			if *params.Amount > oldAmount {
				_ = Error400(c)
				return errors.New("amount exceeds previous amount")
			}
			item.ItemAmount = *params.Amount
			item.TotalCost = *params.Amount * item.UnitCost

			// Calculate transaction total cost
			transaction.TotalCost += item.TotalCost - oldCost

			if item.IsMenu {
				if item.MenuItems != nil {
					for _, subitem := range *item.MenuItems {
						origSubItem, err := s.DBackend.GetItem(ctx, subitem.Id.String())
						if err != nil {
							if errors.Is(err, db.ErrNotFound) {
								continue
							}
							logrus.Error(err)
							return errors.New("failed to get item")
						}
						origSubItem.AmountLeft += subitem.Amount * (oldAmount - item.ItemAmount)
						err = s.DBackend.UpdateItem(ctx, origSubItem)
						if err != nil {
							logrus.Error(err)
							return errors.New("failed to update item")
						}
					}
				}

				if item.PickedCategoriesItems != nil {
					for _, pickedItem := range *item.PickedCategoriesItems {
						pItem, err := s.DBackend.GetItem(ctx, pickedItem.ItemId.String())
						if err != nil {
							continue
						}
						pItem.AmountLeft += pickedItem.ItemAmount * (oldAmount - item.ItemAmount)
						err = s.DBackend.UpdateItem(ctx, pItem)
						if err != nil {
							logrus.Error(err)
							return errors.New("failed to update item")
						}
					}
				}
			}
		}

		if params.AlreadyDone != nil {
			if *params.AlreadyDone > item.ItemAmount {
				_ = Error400(c)
				return errors.New("already_done exceeds item amount")
			}
			item.ItemAlreadyDone = *params.AlreadyDone
			if item.ItemAlreadyDone == item.ItemAmount {
				item.State = autogen.TransactionItemFinished
			}
		}

		if oldState != autogen.TransactionItemCanceled && item.State == autogen.TransactionItemCanceled {
			origItem.AmountLeft += item.ItemAmount
			account.Points += int64(item.TotalCost)
			transaction.TotalCost -= item.TotalCost
			item.TotalCost = 0

			if item.IsMenu {
				if item.MenuItems != nil {
					for _, subitem := range *item.MenuItems {
						origSubItem, err := s.DBackend.GetItem(ctx, subitem.Id.String())
						if err != nil {
							if errors.Is(err, db.ErrNotFound) {
								continue
							}
							logrus.Error(err)
							return errors.New("failed to get item")
						}
						origSubItem.AmountLeft += subitem.Amount
						err = s.DBackend.UpdateItem(ctx, origSubItem)
						if err != nil {
							logrus.Error(err)
							return errors.New("failed to update item")
						}
					}
				}

				if item.PickedCategoriesItems != nil {
					for _, pickedItem := range *item.PickedCategoriesItems {
						pItem, err := s.DBackend.GetItem(ctx, pickedItem.ItemId.String())
						if err != nil {
							continue
						}
						pItem.AmountLeft += pickedItem.ItemAmount
						err = s.DBackend.UpdateItem(ctx, pItem)
						if err != nil {
							logrus.Error(err)
							return errors.New("failed to update item")
						}
					}
				}
			}
		}

		err = s.DBackend.UpdateTransaction(ctx, transaction)
		if err != nil {
			logrus.Error(err)
			return errors.New("failed to update transaction")
		}

		err = s.DBackend.UpdateAccount(ctx, account)
		if err != nil {
			logrus.Error(err)
			return errors.New("failed to update account")
		}

		err = s.DBackend.UpdateItem(ctx, origItem)
		if err != nil {
			logrus.Error(err)
			return errors.New("failed to update item")
		}
		return nil
	})

	if err != nil {
		logrus.Error(err)
		if !c.Response().Committed {
			return Error500(c)
		}
		return nil
	}
	logrus.WithField("transaction", transaction.Id.String()).WithField("account", account.Name()).Info("Transaction updated")
	return nil
}
