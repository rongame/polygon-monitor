-- Create fish table for address monitoring
-- This table stores blockchain addresses that need to be monitored

CREATE TABLE IF NOT EXISTS fish (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    address VARCHAR(42) NOT NULL COMMENT 'Blockchain address (0x...)',
    name VARCHAR(255) DEFAULT NULL COMMENT 'Human readable name for the address',
    chain VARCHAR(50) NOT NULL DEFAULT 'polygon' COMMENT 'Blockchain network (polygon, ethereum, etc.)',
    is_active BOOLEAN DEFAULT TRUE COMMENT 'Whether this address should be monitored',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP COMMENT 'Record creation time',
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Record last update time',
    
    -- Indexes for performance
    UNIQUE KEY uk_address_chain (address, chain),
    INDEX idx_address (address),
    INDEX idx_chain (chain),
    INDEX idx_active (is_active),
    INDEX idx_chain_active (chain, is_active),
    INDEX idx_created_at (created_at),
    INDEX idx_updated_at (updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Table storing blockchain addresses for monitoring';