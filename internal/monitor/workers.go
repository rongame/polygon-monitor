package monitor

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/blockchain"
	"polygon-address-monitor/internal/telegram"
	"polygon-address-monitor/pkg/logger"
)

// NewTransactionWorkerPool creates a new transaction worker pool
func NewTransactionWorkerPool(workerCount int, core *CoreService, logger *logger.Logger) *TransactionWorkerPool {
	if workerCount <= 0 {
		workerCount = 4 // Default worker count
	}
	
	return &TransactionWorkerPool{
		core:        core,
		workerCount: workerCount,
		txChannel:   make(chan *TransactionJob, workerCount*10), // Buffer for jobs
		workers:     make([]*TransactionWorker, 0, workerCount),
		logger:      logger,
		stats: &WorkerPoolStats{
			LastUpdate: time.Now(),
		},
	}
}

// Start starts the transaction worker pool
func (p *TransactionWorkerPool) Start(ctx context.Context) error {
	p.ctx, p.cancel = context.WithCancel(ctx)
	
	// Start workers
	for i := 0; i < p.workerCount; i++ {
		worker := &TransactionWorker{
			id:         i,
			core:       p.core,
			jobChannel: p.txChannel,
			logger:     p.logger,
		}
		
		p.workers = append(p.workers, worker)
		go worker.Start(p.ctx)
	}
	
	p.logger.Info("Transaction worker pool started", "workers", p.workerCount)
	return nil
}

// Stop stops the transaction worker pool
func (p *TransactionWorkerPool) Stop() {
	if p.cancel != nil {
		p.cancel()
	}
	
	close(p.txChannel)
	p.logger.Info("Transaction worker pool stopped")
}

// QueueTransaction queues a transaction for processing
func (p *TransactionWorkerPool) QueueTransaction(job *TransactionJob) {
	select {
	case p.txChannel <- job:
		p.stats.ProcessedJobs++
	default:
		// Channel is full, log warning
		p.logger.Warn("Transaction worker pool queue is full, dropping job",
			"tx_hash", job.Transaction.Hash.Hex())
	}
}

// GetActiveWorkers returns the number of active workers
func (p *TransactionWorkerPool) GetActiveWorkers() int {
	return len(p.workers)
}

// GetStats returns worker pool statistics
func (p *TransactionWorkerPool) GetStats() *WorkerPoolStats {
	p.stats.ActiveWorkers = len(p.workers)
	p.stats.QueuedJobs = len(p.txChannel)
	p.stats.LastUpdate = time.Now()
	return p.stats
}

// Start starts a transaction worker
func (w *TransactionWorker) Start(ctx context.Context) {
	w.logger.Debug("Transaction worker started", "worker_id", w.id)
	
	for {
		select {
		case <-ctx.Done():
			w.logger.Debug("Transaction worker stopped", "worker_id", w.id, "processed", w.processed)
			return
		case job, ok := <-w.jobChannel:
			if !ok {
				w.logger.Debug("Transaction worker channel closed", "worker_id", w.id)
				return
			}
			
			if err := w.processTransaction(ctx, job); err != nil {
				w.logger.Error("Failed to process transaction",
					"worker_id", w.id,
					"tx_hash", job.Transaction.Hash.Hex(),
					"error", err)
				
				// Increment error count in core stats
				w.core.mu.Lock()
				w.core.stats.ErrorCount++
				w.core.mu.Unlock()
			}
			
			w.processed++
		}
	}
}

// processTransaction processes a single transaction job
func (w *TransactionWorker) processTransaction(ctx context.Context, job *TransactionJob) error {
	start := time.Now()
	
	// Create monitoring event
	event := &MonitoringEvent{
		Type:        "transaction",
		Address:     job.MatchedAddress,
		Transaction: job.Transaction,
		Timestamp:   job.Timestamp,
		Metadata: map[string]interface{}{
			"addressType":     job.AddressType,
			"isTokenTransfer": job.Transaction.IsTokenTransfer,
			"successful":      job.Transaction.IsSuccessful(),
			"processingTime":  time.Since(start).String(),
		},
	}
	
	// Call event handlers
	w.core.mu.RLock()
	eventHandlers := make([]EventHandler, len(w.core.eventHandlers))
	copy(eventHandlers, w.core.eventHandlers)
	w.core.mu.RUnlock()
	
	for _, handler := range eventHandlers {
		if err := handler(ctx, event); err != nil {
			w.logger.Error("Event handler error",
				"worker_id", w.id,
				"tx_hash", job.Transaction.Hash.Hex(),
				"error", err)
		}
	}
	
	// Check if we should trigger an alert
	if w.shouldTriggerAlert(job.Transaction) {
		alert := w.createAlert(job.Transaction, job.MatchedAddress, job.AddressType)
		
		w.core.mu.Lock()
		w.core.stats.TransactionsMatched++
		w.core.mu.Unlock()
		
		// Process alert
		if err := w.processAlert(ctx, alert); err != nil {
			return fmt.Errorf("failed to process alert: %w", err)
		}
	}
	
	return nil
}

// shouldTriggerAlert determines if an alert should be triggered for a transaction
func (w *TransactionWorker) shouldTriggerAlert(tx *blockchain.Transaction) bool {
	// Only alert on successful transactions
	if !tx.IsSuccessful() {
		return false
	}
	
	// For token transfers, always alert (can be refined later)
	if tx.IsTokenTransfer {
		return true
	}
	
	// For native MATIC transfers, check threshold
	if tx.Value != nil {
		// Convert threshold from config to wei
		thresholdWei := new(big.Float).Mul(
			big.NewFloat(w.core.config.Monitor.AlertThreshold),
			big.NewFloat(1e18),
		)
		thresholdInt, _ := thresholdWei.Int(nil)
		
		return tx.Value.Cmp(thresholdInt) >= 0
	}
	
	return false
}

// createAlert creates an alert for a transaction
func (w *TransactionWorker) createAlert(tx *blockchain.Transaction, address common.Address, addressType string) *Alert {
	alertType := "transaction_detected"
	severity := "info"
	
	var message string
	if tx.IsTokenTransfer {
		message = fmt.Sprintf("Token transfer detected involving monitored address %s", address.Hex())
		if tx.TokenSymbol != "" {
			formatted := tx.TokenValueFormatted()
			message = fmt.Sprintf("%s %s transfer involving %s",
				formatted.String(), tx.TokenSymbol, address.Hex())
		}
	} else {
		ethValue := tx.ValueInEther()
		message = fmt.Sprintf("%.6f MATIC transfer involving %s", ethValue, address.Hex())
		
		// Determine severity based on value
		if ethValue.Cmp(big.NewFloat(10000)) >= 0 {
			severity = "critical"
		} else if ethValue.Cmp(big.NewFloat(1000)) >= 0 {
			severity = "high"
		} else if ethValue.Cmp(big.NewFloat(100)) >= 0 {
			severity = "medium"
		}
	}
	
	return &Alert{
		Type:        alertType,
		Message:     message,
		Address:     address,
		Transaction: tx,
		Block:       tx.BlockNumber,
		Timestamp:   time.Now(),
		Severity:    severity,
		Metadata: map[string]interface{}{
			"addressType":     addressType,
			"transactionHash": tx.Hash.Hex(),
			"blockNumber":     tx.BlockNumber,
			"direction":       w.getTransactionDirection(tx, address, addressType),
		},
	}
}

// getTransactionDirection determines if the transaction is incoming or outgoing
func (w *TransactionWorker) getTransactionDirection(tx *blockchain.Transaction, address common.Address, addressType string) string {
	switch addressType {
	case "from", "token_from":
		return "outgoing"
	case "to", "token_to":
		return "incoming"
	default:
		return "unknown"
	}
}

// processAlert processes an alert (sends notifications, calls handlers, etc.)
func (w *TransactionWorker) processAlert(ctx context.Context, alert *Alert) error {
	// Call alert handlers
	w.core.mu.RLock()
	alertHandlers := make([]AlertHandler, len(w.core.alertHandlers))
	copy(alertHandlers, w.core.alertHandlers)
	w.core.mu.RUnlock()
	
	for _, handler := range alertHandlers {
		if err := handler(ctx, alert); err != nil {
			w.logger.Error("Alert handler error",
				"worker_id", w.id,
				"alert_type", alert.Type,
				"error", err)
		}
	}
	
	// Send Telegram notification if service is available
	if w.core.telegramSvc != nil {
		if err := w.sendTelegramNotification(ctx, alert); err != nil {
			w.core.mu.Lock()
			w.core.stats.NotificationsFailed++
			w.core.mu.Unlock()
			
			w.logger.Error("Failed to send Telegram notification",
				"worker_id", w.id,
				"alert_type", alert.Type,
				"error", err)
		} else {
			w.core.mu.Lock()
			w.core.stats.NotificationsSent++
			w.core.mu.Unlock()
		}
	}
	
	return nil
}

// sendTelegramNotification sends a notification via Telegram
func (w *TransactionWorker) sendTelegramNotification(ctx context.Context, alert *Alert) error {
	// Create notification data based on transaction type and direction
	var messageType telegram.MessageType
	direction := alert.Metadata["direction"].(string)
	
	if direction == "incoming" {
		messageType = telegram.MessageTypeTransactionIn
	} else {
		messageType = telegram.MessageTypeTransactionOut
	}
	
	// Prepare data for formatting
	data := map[string]interface{}{
		"TransactionHash":  alert.Transaction.Hash.Hex(),
		"BlockNumber":      alert.Block,
		"From":            alert.Transaction.From.Hex(),
		"MonitoredAddress": alert.Address.Hex(),
		"Timestamp":       alert.Timestamp.Format("2006-01-02 15:04:05"),
		"Severity":        alert.Severity,
		"Direction":       direction,
	}
	
	// Add transaction-specific data
	if alert.Transaction.IsTokenTransfer {
		data["TokenType"] = "Token"
		data["Amount"] = alert.Transaction.TokenValueFormatted().String()
		data["Symbol"] = alert.Transaction.TokenSymbol
		data["TokenAddress"] = ""
		if alert.Transaction.TokenContract != nil {
			data["TokenAddress"] = alert.Transaction.TokenContract.Hex()
		}
		if alert.Transaction.TokenTo != nil {
			data["To"] = alert.Transaction.TokenTo.Hex()
		}
	} else {
		data["TokenType"] = "MATIC"
		data["Amount"] = alert.Transaction.ValueInEther().String()
		data["Symbol"] = "MATIC"
		if alert.Transaction.To != nil {
			data["To"] = alert.Transaction.To.Hex()
		} else {
			data["To"] = ""
		}
	}
	
	// Create notification request
	req := &telegram.NotificationRequest{
		MessageType: messageType,
		Data:        data,
		Level:       w.severityToLevel(alert.Severity),
	}
	
	// Send notification
	_, err := w.core.telegramSvc.SendNotification(ctx, req)
	return err
}

// severityToLevel converts alert severity to Telegram notification level
func (w *TransactionWorker) severityToLevel(severity string) telegram.NotificationLevel {
	switch severity {
	case "critical":
		return telegram.LevelHigh
	case "high":
		return telegram.LevelHigh
	case "medium":
		return telegram.LevelMedium
	default:
		return telegram.LevelLow
	}
}

// NewEventWorkerPool creates a new event worker pool
func NewEventWorkerPool(workerCount int, core *CoreService, logger *logger.Logger) *EventWorkerPool {
	if workerCount <= 0 {
		workerCount = 2 // Default worker count for events
	}
	
	return &EventWorkerPool{
		core:         core,
		workerCount:  workerCount,
		eventChannel: make(chan *EventJob, workerCount*5), // Smaller buffer for events
		workers:      make([]*EventWorker, 0, workerCount),
		logger:       logger,
	}
}

// Start starts the event worker pool
func (p *EventWorkerPool) Start(ctx context.Context) error {
	p.ctx, p.cancel = context.WithCancel(ctx)
	
	// Start workers
	for i := 0; i < p.workerCount; i++ {
		worker := &EventWorker{
			id:         i,
			core:       p.core,
			jobChannel: p.eventChannel,
			logger:     p.logger,
		}
		
		p.workers = append(p.workers, worker)
		go worker.Start(p.ctx)
	}
	
	p.logger.Info("Event worker pool started", "workers", p.workerCount)
	return nil
}

// Stop stops the event worker pool
func (p *EventWorkerPool) Stop() {
	if p.cancel != nil {
		p.cancel()
	}
	
	close(p.eventChannel)
	p.logger.Info("Event worker pool stopped")
}

// QueueEvent queues an event for processing
func (p *EventWorkerPool) QueueEvent(event *MonitoringEvent) {
	job := &EventJob{
		Event:     event,
		Timestamp: time.Now(),
	}
	
	select {
	case p.eventChannel <- job:
		// Event queued successfully
	default:
		// Channel is full, log warning
		p.logger.Warn("Event worker pool queue is full, dropping event",
			"event_type", event.Type)
	}
}

// GetActiveWorkers returns the number of active workers
func (p *EventWorkerPool) GetActiveWorkers() int {
	return len(p.workers)
}

// Start starts an event worker
func (w *EventWorker) Start(ctx context.Context) {
	w.logger.Debug("Event worker started", "worker_id", w.id)
	
	for {
		select {
		case <-ctx.Done():
			w.logger.Debug("Event worker stopped", "worker_id", w.id, "processed", w.processed)
			return
		case job, ok := <-w.jobChannel:
			if !ok {
				w.logger.Debug("Event worker channel closed", "worker_id", w.id)
				return
			}
			
			if err := w.processEvent(ctx, job); err != nil {
				w.logger.Error("Failed to process event",
					"worker_id", w.id,
					"event_type", job.Event.Type,
					"error", err)
				
				// Increment error count in core stats
				w.core.mu.Lock()
				w.core.stats.ErrorCount++
				w.core.mu.Unlock()
			}
			
			w.processed++
		}
	}
}

// processEvent processes a single monitoring event
func (w *EventWorker) processEvent(ctx context.Context, job *EventJob) error {
	// Call event handlers
	w.core.mu.RLock()
	eventHandlers := make([]EventHandler, len(w.core.eventHandlers))
	copy(eventHandlers, w.core.eventHandlers)
	w.core.mu.RUnlock()
	
	for _, handler := range eventHandlers {
		if err := handler(ctx, job.Event); err != nil {
			w.logger.Error("Event handler error",
				"worker_id", w.id,
				"event_type", job.Event.Type,
				"error", err)
		}
	}
	
	return nil
}