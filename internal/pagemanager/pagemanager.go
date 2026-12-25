package pagemanager

import (
	"fmt"
	"math"
	"os"
	"sync"
	"syscall"
)

type PageManager struct {
	file      *os.File
	pageCount uint64
	mu        sync.RWMutex
}

func Open(path string) (_ *PageManager, err error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, fmt.Errorf("lock database: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("database must be a regular file")
	}

	size := info.Size()
	if size == 0 {
		// Reserve pages 0 and 1 for the superblocks.
		size = 2 * PageSize
		if err := file.Truncate(size); err != nil {
			return nil, err
		}
	}
	if size < 2*PageSize || size%PageSize != 0 {
		return nil, fmt.Errorf("invalid database file size: %d", size)
	}

	return &PageManager{file: file, pageCount: uint64(size / PageSize)}, nil
}

func (pm *PageManager) Read(id PageID) (*Page, error) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	offset, err := pm.offset(id)
	if err != nil {
		return nil, err
	}

	page := new(Page)
	if _, err := pm.file.ReadAt(page[:], offset); err != nil {
		return nil, fmt.Errorf("read page %d: %w", id, err)
	}
	if err := page.Validate(id); err != nil {
		return nil, err
	}
	return page, nil
}

func (pm *PageManager) Write(page *Page) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if page == nil {
		return fmt.Errorf("cannot write a nil page")
	}
	id := page.ID()
	offset, err := pm.offset(id)
	if err != nil {
		return err
	}

	page.UpdateChecksum()
	if err := page.Validate(id); err != nil {
		return err
	}
	if _, err := pm.file.WriteAt(page[:], offset); err != nil {
		return fmt.Errorf("write page %d: %w", id, err)
	}
	return nil
}

func (pm *PageManager) Allocate() (PageID, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.pageCount >= math.MaxInt64/PageSize {
		return 0, fmt.Errorf("database size limit reached")
	}
	id := PageID(pm.pageCount)
	if err := pm.file.Truncate(int64(pm.pageCount+1) * PageSize); err != nil {
		return 0, fmt.Errorf("allocate page %d: %w", id, err)
	}
	pm.pageCount++
	return id, nil
}

func (pm *PageManager) Sync() error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.file.Sync()
}

func (pm *PageManager) Close() error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.file.Close()
}

// Callers must hold the PageManager lock while checking the current page count.
func (pm *PageManager) offset(id PageID) (int64, error) {
	if id < 2 || uint64(id) >= pm.pageCount {
		return 0, fmt.Errorf("page %d is outside the allocated data pages", id)
	}
	return int64(id) * PageSize, nil
}
