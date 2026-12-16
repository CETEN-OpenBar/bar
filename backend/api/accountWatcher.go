package api

import (
	"bar/autogen"
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/sirupsen/logrus"
)

var (
	watcherMu       sync.Mutex
	listeners       = make(map[uuid.UUID][]chan struct{})
	watcherOnce     sync.Once
)

func (s *Server) ensureAccountWatcher() {
	watcherOnce.Do(func() {
		go func() {
			err := s.DBackend.ListenAccountChanges(context.Background(), func(accountID uuid.UUID) {
				watcherMu.Lock()
				chans := append([]chan struct{}(nil), listeners[accountID]...)
				watcherMu.Unlock()

				for _, ch := range chans {
					select {
					case ch <- struct{}{}:
					default:
					}
				}
			})
			if err != nil {
				logrus.WithError(err).Error("Account watcher stopped")
			}
		}()
	})
}

// (GET /account/watch)
func (s *Server) WatchAccount(c echo.Context) error {
	account, err := MustGetUser(c)
	if err != nil {
		return nil
	}

	s.ensureAccountWatcher()

	listener := make(chan struct{}, 1)
	watcherMu.Lock()
	listeners[account.Id] = append(listeners[account.Id], listener)
	watcherMu.Unlock()

	defer func() {
		watcherMu.Lock()
		chans := listeners[account.Id]
		for i, l := range chans {
			if l == listener {
				chans = append(chans[:i], chans[i+1:]...)
				break
			}
		}
		if len(chans) == 0 {
			delete(listeners, account.Id)
		} else {
			listeners[account.Id] = chans
		}
		watcherMu.Unlock()
	}()

	select {
	case <-listener:
	case <-c.Request().Context().Done():
		return nil
	}

	account, err = s.DBackend.GetAccount(c.Request().Context(), account.Id.String())
	if err != nil {
		return err
	}

	r := autogen.WatchAccount200JSONResponse{
		Account: &account.Account,
	}
	return r.VisitWatchAccountResponse(c.Response())
}
