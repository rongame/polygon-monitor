-- Sample data for testing the address monitoring system
-- These are example addresses for development and testing purposes

INSERT INTO fish (address, name, chain, is_active) VALUES
('0x0d500B1d8E8eF31E21C99d1Db9A6444d3ADf1270', 'Wrapped MATIC Token', 'polygon', TRUE),
('0x1BFD67037B42Cf73acF2047067bd4F2C47D9BfD6', 'Wrapped BTC on Polygon', 'polygon', TRUE),
('0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174', 'USD Coin on Polygon', 'polygon', TRUE),
('0x8f3Cf7ad23Cd3CaDbD9735AFf958023239c6A063', 'DAI Stablecoin on Polygon', 'polygon', TRUE),
('0x7ceB23fD6bC0adD59E62ac25578270cFf1b9f619', 'Wrapped Ethereum', 'polygon', TRUE),
('0xc2132D05D31c914a87C6611C10748AEb04B58e8F', 'Tether USD on Polygon', 'polygon', TRUE),
('0x53E0bca35eC356BD5ddDFebbD1Fc0fD03FaBad39', 'ChainLink Token', 'polygon', TRUE),
('0x0b3F868E0BE5597D5DB7fEB59E1CADBb0fdDa50a', 'Sushi Token', 'polygon', TRUE),
('0x831753DD7087CaC61aB5644b308642cc1c33Dc13', 'Quickswap Token', 'polygon', TRUE),
('0x85955046DF4668e1DD369D2DE9f3AEB98DD2A369', 'DeFiPulse Index', 'polygon', TRUE),

-- Some inactive addresses for testing filtering
('0x1111111111111111111111111111111111111111', 'Test Address 1', 'polygon', FALSE),
('0x2222222222222222222222222222222222222222', 'Test Address 2', 'polygon', FALSE),

-- Some Ethereum addresses for testing chain filtering
('0xA0b86a33E6411BF83bA4C1a1a6Bde4c3bc8eD86B', 'Ethereum Test Address 1', 'ethereum', TRUE),
('0xB0b86a33E6411BF83bA4C1a1a6Bde4c3bc8eD86B', 'Ethereum Test Address 2', 'ethereum', TRUE)

ON DUPLICATE KEY UPDATE
    name = VALUES(name),
    is_active = VALUES(is_active),
    updated_at = CURRENT_TIMESTAMP;