package pagemanager

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

const (
	PageSize   = 4096
	HeaderSize = 16

	idOffset       = 0
	typeOffset     = 8
	checksumOffset = 12
)

type PageID uint64
type PageType uint32

const (
	Internal PageType = iota + 1
	Leaf
	Overflow
	Freelist
)

var crcTable = crc32.MakeTable(crc32.Castagnoli)

// Page contains a 16-byte header followed by its payload.
type Page [PageSize]byte

func NewPage(id PageID, kind PageType) (*Page, error) {
	if id < 2 {
		return nil, fmt.Errorf("page %d is reserved for superblocks", id)
	}
	if kind < Internal || kind > Freelist {
		return nil, fmt.Errorf("invalid page type: %d", kind)
	}

	page := new(Page)
	binary.LittleEndian.PutUint64(page[idOffset:typeOffset], uint64(id))
	binary.LittleEndian.PutUint32(page[typeOffset:checksumOffset], uint32(kind))
	page.UpdateChecksum()
	return page, nil
}

func DecodePage(data []byte, expectedID PageID) (*Page, error) {
	if len(data) != PageSize {
		return nil, fmt.Errorf("invalid page size: %d", len(data))
	}

	page := new(Page)
	copy(page[:], data)
	if err := page.Validate(expectedID); err != nil {
		return nil, err
	}
	return page, nil
}

func (p *Page) ID() PageID {
	return PageID(binary.LittleEndian.Uint64(p[:typeOffset]))
}

func (p *Page) Type() PageType {
	return PageType(binary.LittleEndian.Uint32(p[typeOffset:checksumOffset]))
}

func (p *Page) Payload() []byte {
	return p[HeaderSize:]
}

// UpdateChecksum must be called after modifying the page and before writing it.
func (p *Page) UpdateChecksum() {
	binary.LittleEndian.PutUint32(p[checksumOffset:HeaderSize], p.checksum())
}

func (p *Page) Validate(expectedID PageID) error {
	if expectedID < 2 || p.ID() != expectedID {
		return fmt.Errorf("invalid page ID: got %d, expected %d", p.ID(), expectedID)
	}
	if p.Type() < Internal || p.Type() > Freelist {
		return fmt.Errorf("invalid page type: %d", p.Type())
	}
	if binary.LittleEndian.Uint32(p[checksumOffset:HeaderSize]) != p.checksum() {
		return fmt.Errorf("checksum mismatch on page %d", expectedID)
	}
	return nil
}

func (p *Page) checksum() uint32 {
	var zero [4]byte
	crc := crc32.Update(0, crcTable, p[:checksumOffset])
	crc = crc32.Update(crc, crcTable, zero[:])
	return crc32.Update(crc, crcTable, p.Payload())
}
