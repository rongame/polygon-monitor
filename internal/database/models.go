package database

import (
	"time"
)

// Address represents a monitored blockchain address
type Address struct {
	ID        int64     `db:"id" json:"id"`
	Address   string    `db:"address" json:"address"`
	Name      *string   `db:"name" json:"name,omitempty"`
	Chain     string    `db:"chain" json:"chain"`
	IsActive  bool      `db:"is_active" json:"is_active"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// FishAddress represents the legacy fish table structure
// This matches the existing `select address from fish where chain="polygon"` query
type FishAddress struct {
	Address string `db:"address" json:"address"`
}

// AddressStats represents monitoring statistics for addresses
type AddressStats struct {
	TotalAddresses    int64 `db:"total_addresses" json:"total_addresses"`
	ActiveAddresses   int64 `db:"active_addresses" json:"active_addresses"`
	PolygonAddresses  int64 `db:"polygon_addresses" json:"polygon_addresses"`
}