// Package sync оркестрирует pull/push между локальным хранилищем и удалённым сервером.
package sync

import (
	"fmt"

	"github.com/tkalexx/gophkeeper/internal/client/api"
	"github.com/tkalexx/gophkeeper/internal/client/local"
)

// Service синхронизирует локальный vault с сервером.
type Service struct {
	store  *local.Store
	client *api.Client
}

// New создаёт sync Service.
func New(store *local.Store, client *api.Client) *Service {
	return &Service{store: store, client: client}
}

// Result суммирует результат одного прогона синхронизации.
type Result struct {
	Pulled    int
	Pushed    int
	Conflicts []string
	Revision  int64
}

// Run отправляет локальные dirty-изменения, затем забирает удалённые обновления.
// При конфликте после последующего pull побеждает версия сервера.
func (s *Service) Run() (*Result, error) {
	sess, err := s.store.LoadSession()
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	s.client.SetToken(sess.Token)

	dirty, err := s.store.DirtyItems()
	if err != nil {
		return nil, err
	}
	var pushItems []api.PushItem
	for _, it := range dirty {
		pushItems = append(pushItems, api.PushItem{
			ID:               it.ID,
			Type:             it.Type,
			Payload:          it.Payload,
			Nonce:            it.Nonce,
			Deleted:          it.Deleted,
			ExpectedRevision: it.ExpectedRevision,
		})
	}

	// Pull всегда с ревизии до push: конфликтующие записи попадут в ответ
	// и ApplyRemote сбросит локальный dirty.
	since := sess.LastRevision

	res := &Result{}
	if len(pushItems) > 0 {
		pushResp, err := s.client.Push(pushItems)
		if err != nil {
			return nil, fmt.Errorf("push: %w", err)
		}
		res.Pushed = len(pushResp.Items)
		res.Conflicts = pushResp.Conflicts
		for _, it := range pushResp.Items {
			if err := s.store.ApplyRemote(it); err != nil {
				return nil, err
			}
		}
	}

	pull, err := s.client.Pull(since)
	if err != nil {
		return nil, fmt.Errorf("pull: %w", err)
	}
	for _, it := range pull.Items {
		if err := s.store.ApplyRemote(it); err != nil {
			return nil, err
		}
	}
	res.Pulled = len(pull.Items)
	res.Revision = pull.LatestRevision
	if err := s.store.SetLastRevision(pull.LatestRevision); err != nil {
		return nil, err
	}
	return res, nil
}
