package model

import (
	"sync"

	"k8s.io/klog"

	"github.com/joyrex2001/kubedock/internal/model/types"
)

// Store keeps the records of the database outside of the process, so that
// a restarted kubedock can restore them (--instance-id).
type Store interface {
	// SaveContainer stores the given container.
	SaveContainer(*types.Container) error
	// DeleteContainer removes the stored record of the given container.
	DeleteContainer(*types.Container) error
	// StateChanged is called when a network, volume or image changed.
	StateChanged() error
}

var (
	storeMu sync.RWMutex
	store   Store
)

// SetStore makes the database write every change of a container, network,
// volume or image to the given store; nil stops it.
func (in *Database) SetStore(s Store) {
	storeMu.Lock()
	defer storeMu.Unlock()
	store = s
}

// persist writes the change of the given record to the store, if one is
// set. An error is logged, and does not fail the change: the in-memory
// database stays the source of truth of the running process.
func (in *Database) persist(table string, rec interface{}, deleted bool) {
	storeMu.RLock()
	s := store
	storeMu.RUnlock()
	if s == nil {
		return
	}
	var err error
	switch table {
	case "container":
		tainr := rec.(*types.Container)
		if deleted {
			err = s.DeleteContainer(tainr)
		} else {
			err = s.SaveContainer(tainr)
		}
	case "network", "volume", "image":
		err = s.StateChanged()
	}
	if err != nil {
		klog.Errorf("error storing %s record: %s", table, err)
	}
}
