// Package pipeline implements the data pipeline for collected device data.
// It provides buffering, batch processing, and distribution to multiple handlers.
package pipeline

import (
	"edge-gateway/internal/core/shadow"
	"edge-gateway/internal/model"
	"edge-gateway/internal/storage"
	"fmt"
	"sync"
)

// DataPipeline handles the flow of collected data
type DataPipeline struct {
	mu            sync.Mutex
	pointBuf      map[string][]model.Value
	signalChan    chan struct{}
	handlers      []func(model.Value)
	shadowIngress *shadow.ShadowIngress
	storage       *storage.Storage // Optional storage for persistence
	done          chan struct{}    // Signal for graceful shutdown
}

// NewDataPipeline creates a new DataPipeline instance
func NewDataPipeline(bufferSize int) *DataPipeline {
	return &DataPipeline{
		pointBuf:   make(map[string][]model.Value),
		signalChan: make(chan struct{}, 1), // Non-blocking signal with size 1
		handlers:   make([]func(model.Value), 0),
		done:       make(chan struct{}),
	}
}

// SetStorage sets the storage backend for automatic value persistence
func (dp *DataPipeline) SetStorage(s *storage.Storage) {
	dp.mu.Lock()
	defer dp.mu.Unlock()
	dp.storage = s
}

// AddHandler registers a handler function to process values
func (dp *DataPipeline) AddHandler(h func(model.Value)) {
	dp.handlers = append(dp.handlers, h)
}

// SetShadowIngress sets the shadow ingress for data ingestion
func (dp *DataPipeline) SetShadowIngress(si *shadow.ShadowIngress) {
	dp.mu.Lock()
	defer dp.mu.Unlock()
	dp.shadowIngress = si
}

// Start starts the pipeline processing goroutine
func (dp *DataPipeline) Start() {
	go func() {
		for {
			select {
			case <-dp.signalChan:
				dp.drainAndProcess()
			case <-dp.done:
				// Drain remaining data before exit
				dp.drainAndProcess()
				return
			}
		}
	}()
}

// Push adds a value to the pipeline for processing
func (dp *DataPipeline) Push(val model.Value) {
	// Unique key for the point: ChannelID/DeviceID/PointID
	key := val.ChannelID + "/" + val.DeviceID + "/" + val.PointID

	dp.mu.Lock()
	buf := dp.pointBuf[key]

	// Optimization: Keep only current and last (Max 2 items)
	// If buffer is full (>=2), drop the oldest (index 0) to make room
	if len(buf) >= 2 {
		buf = buf[1:]
	}
	buf = append(buf, val)
	dp.pointBuf[key] = buf
	dp.mu.Unlock()

	// Notify the processor
	select {
	case dp.signalChan <- struct{}{}:
	default:
		// Signal already pending, processor will pick up the new data
	}
}

// drainAndProcess drains all buffered data and processes it
func (dp *DataPipeline) drainAndProcess() {
	dp.mu.Lock()
	if len(dp.pointBuf) == 0 {
		dp.mu.Unlock()
		return
	}

	// Drain all data from the buffer
	// We copy the map content to a slice to minimize lock holding time
	// Note: Global order is not strictly preserved across different points,
	// but per-point order is preserved.
	var batch []model.Value
	for k, buf := range dp.pointBuf {
		batch = append(batch, buf...)
		delete(dp.pointBuf, k)
	}
	dp.mu.Unlock()

	// Process the batch
	for _, val := range batch {
		dp.process(val)
	}
}

// process handles a single value through the pipeline
func (dp *DataPipeline) process(val model.Value) {
	// Debug log for hr101
	if val.PointID == "hr101" {
		fmt.Printf("[Pipeline DEBUG] ========== Processing hr101 ==========\n")
		fmt.Printf("[Pipeline DEBUG] DeviceID=%s, ChannelID=%s, Value=%v, Quality=%s, TS=%v\n",
			val.DeviceID, val.ChannelID, val.Value, val.Quality, val.TS)
		fmt.Printf("[Pipeline DEBUG] ShadowIngress is %v\n", dp.shadowIngress != nil)
		if dp.shadowIngress != nil {
			fmt.Printf("[Pipeline DEBUG] ShadowIngress buffer size: %d\n", dp.shadowIngress.GetBufferSize())
		}
	}

	dp.mu.Lock()
	handlers := make([]func(model.Value), len(dp.handlers))
	copy(handlers, dp.handlers)
	shadowIngress := dp.shadowIngress
	dp.mu.Unlock()

	// Push to Shadow Ingress first (if enabled)
	if shadowIngress != nil {
		if err := shadowIngress.Ingest(val); err != nil {
			// Log error but continue processing
			// Shadow device is an enhancement, not critical path
			if val.PointID == "hr101" {
				fmt.Printf("[Pipeline DEBUG] ❌ Failed to push hr101 to ShadowIngress: %v\n", err)
			}
		} else {
			if val.PointID == "hr101" {
				fmt.Printf("[Pipeline DEBUG] ✅ Successfully pushed hr101 to ShadowIngress\n")
			}
		}
	} else {
		if val.PointID == "hr101" {
			fmt.Printf("[Pipeline DEBUG] ❌ ShadowIngress is nil for hr101!\n")
		}
	}

	// Save to storage (if enabled)
	if dp.storage != nil {
		if err := dp.storage.SaveValue(val); err != nil {
			// Log error but continue processing
			// Storage is important but should not block pipeline
			if val.PointID == "hr101" {
				fmt.Printf("[Pipeline DEBUG] Failed to save hr101 to storage: %v\n", err)
			}
		} else {
			if val.PointID == "hr101" {
				fmt.Printf("[Pipeline DEBUG] ✅ Saved hr101 to boltdb (values bucket)\n")
			}
		}
	} else {
		if val.PointID == "hr101" {
			fmt.Printf("[Pipeline DEBUG]  Storage is nil for hr101!\n")
		}
	}

	// Save to storage (if enabled)
	if dp.storage != nil {
		if err := dp.storage.SaveValue(val); err != nil {
			// Log error but continue processing
			// Storage is important but should not block pipeline
		}
	}

	// Notify all handlers
	for _, h := range handlers {
		h(val)
	}
}

// Stop gracefully stops the pipeline processing
// It signals the worker goroutine to stop and waits for it to finish
func (dp *DataPipeline) Stop() {
	close(dp.done)
}
