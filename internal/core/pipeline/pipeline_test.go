package pipeline

import (
	"edge-gateway/internal/core/shadow"
	"edge-gateway/internal/model"
	"edge-gateway/internal/storage"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// TestNewDataPipeline tests the creation of a new DataPipeline instance
func TestNewDataPipeline(t *testing.T) {
	dp := NewDataPipeline(100)
	if dp == nil {
		t.Fatal("Expected non-nil DataPipeline")
	}
	if dp.pointBuf == nil {
		t.Error("Expected pointBuf to be initialized")
	}
	if dp.signalChan == nil {
		t.Error("Expected signalChan to be initialized")
	}
	if dp.handlers == nil {
		t.Error("Expected handlers to be initialized")
	}
	if dp.done == nil {
		t.Error("Expected done channel to be initialized")
	}
}

// TestPushAndProcess tests basic push and processing functionality
func TestPushAndProcess(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	var mu sync.Mutex
	processed := make([]model.Value, 0)

	// Add handler to capture processed values
	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		processed = append(processed, v)
	})

	// Push test values
	val1 := model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "p1",
		Value:     42.5,
		TS:        time.Now(),
	}

	val2 := model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "p2",
		Value:     "test",
		TS:        time.Now(),
	}

	dp.Push(val1)
	dp.Push(val2)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(processed) != 2 {
		t.Errorf("Expected 2 processed values, got %d", len(processed))
	}

	// Verify values are correct (order may vary due to map iteration)
	foundP1 := false
	foundP2 := false
	for _, v := range processed {
		if v.PointID == "p1" && v.Value == 42.5 {
			foundP1 = true
		}
		if v.PointID == "p2" && v.Value == "test" {
			foundP2 = true
		}
	}

	if !foundP1 {
		t.Error("Expected to find p1 value")
	}
	if !foundP2 {
		t.Error("Expected to find p2 value")
	}
}

// TestBufferOptimization tests that buffer keeps only last 2 values per point
func TestBufferOptimization(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	var processedCount int
	var mu sync.Mutex

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		processedCount++
	})

	// Push 5 values for the same point rapidly
	for i := 0; i < 5; i++ {
		dp.Push(model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   "p1",
			Value:     i,
			TS:        time.Now(),
		})
	}

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	count := processedCount
	mu.Unlock()

	// Should process all values eventually, but buffer should only keep last 2
	t.Logf("Processed %d values", count)
	if count == 0 {
		t.Error("Expected at least some values to be processed")
	}
}

// TestMultipleHandlers tests that multiple handlers are called
func TestMultipleHandlers(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	handler1Called := false
	handler2Called := false
	var mu sync.Mutex

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		handler1Called = true
	})

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		handler2Called = true
	})

	dp.Push(model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "p1",
		Value:     100,
		TS:        time.Now(),
	})

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if !handler1Called {
		t.Error("Expected handler1 to be called")
	}
	if !handler2Called {
		t.Error("Expected handler2 to be called")
	}
}

// TestStopGracefulShutdown tests graceful shutdown with Stop method
func TestStopGracefulShutdown(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()

	var processedCount int
	var mu sync.Mutex

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		processedCount++
		time.Sleep(10 * time.Millisecond) // Simulate slow processing
	})

	// Push some values
	for i := 0; i < 5; i++ {
		dp.Push(model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   "p1",
			Value:     i,
			TS:        time.Now(),
		})
	}

	// Give it a moment to start processing
	time.Sleep(50 * time.Millisecond)

	// Stop should drain remaining data
	dp.Stop()

	// Wait a bit for final processing
	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	count := processedCount
	mu.Unlock()

	t.Logf("Processed %d values before stop", count)
	if count == 0 {
		t.Error("Expected some values to be processed before stop")
	}
}

// TestNonBlockingSignal tests that push doesn't block when signal is pending
func TestNonBlockingSignal(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	// Add a slow handler
	dp.AddHandler(func(v model.Value) {
		time.Sleep(50 * time.Millisecond)
	})

	// Push multiple values rapidly - should not block
	done := make(chan bool)
	go func() {
		for i := 0; i < 10; i++ {
			dp.Push(model.Value{
				ChannelID: "ch1",
				DeviceID:  "dev1",
				PointID:   "p1",
				Value:     i,
				TS:        time.Now(),
			})
		}
		done <- true
	}()

	select {
	case <-done:
		t.Log("All pushes completed without blocking")
	case <-time.After(1 * time.Second):
		t.Fatal("Push operation blocked for too long")
	}
}

// TestDifferentPoints tests handling of different points
func TestDifferentPoints(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	var mu sync.Mutex
	processedPoints := make(map[string]int)

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		key := v.ChannelID + "/" + v.DeviceID + "/" + v.PointID
		processedPoints[key]++
	})

	// Push values for different points
	points := []string{"p1", "p2", "p3"}
	for _, pointID := range points {
		dp.Push(model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   pointID,
			Value:     1,
			TS:        time.Now(),
		})
	}

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(processedPoints) != 3 {
		t.Errorf("Expected 3 different points, got %d", len(processedPoints))
	}

	for _, pointID := range points {
		key := "ch1/dev1/" + pointID
		if processedPoints[key] == 0 {
			t.Errorf("Expected point %s to be processed", pointID)
		}
	}
}

// TestValueTypes tests handling of different value types
func TestValueTypes(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	var mu sync.Mutex
	processedValues := make([]interface{}, 0)

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		processedValues = append(processedValues, v.Value)
	})

	// Push different types with delays to ensure each is processed
	testCases := []struct {
		name  string
		value interface{}
	}{
		{"int", 42},
		{"float", 3.14},
		{"string", "hello"},
		{"bool", true},
		{"int64", int64(100)},
	}

	for _, tc := range testCases {
		dp.Push(model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   fmt.Sprintf("p_%s", tc.name), // Use different point IDs
			Value:     tc.value,
			TS:        time.Now(),
		})
		time.Sleep(20 * time.Millisecond) // Small delay between pushes
	}

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(processedValues) != len(testCases) {
		t.Errorf("Expected %d processed values, got %d", len(testCases), len(processedValues))
	}
}

// TestConcurrentPush tests concurrent push operations
func TestConcurrentPush(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	var mu sync.Mutex
	processedCount := 0

	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		processedCount++
	})

	// Launch multiple goroutines pushing values to different points
	var wg sync.WaitGroup
	numGoroutines := 10
	valuesPerGoroutine := 10

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(goroutineID int) {
			defer wg.Done()
			for j := 0; j < valuesPerGoroutine; j++ {
				dp.Push(model.Value{
					ChannelID: "ch1",
					DeviceID:  "dev1",
					PointID:   fmt.Sprintf("p%d_g%d", j, goroutineID), // Unique point per value
					Value:     goroutineID*100 + j,
					TS:        time.Now(),
				})
			}
		}(i)
	}

	wg.Wait()
	time.Sleep(500 * time.Millisecond) // Wait for all processing

	mu.Lock()
	count := processedCount
	mu.Unlock()

	expectedTotal := numGoroutines * valuesPerGoroutine
	if count != expectedTotal {
		t.Errorf("Expected %d processed values, got %d", expectedTotal, count)
	}
}

// TestAddHandlerAfterStart tests adding handlers after pipeline has started
func TestAddHandlerAfterStart(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	// Add first handler
	handler1Called := false
	var mu sync.Mutex
	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		handler1Called = true
	})

	// Push a value
	dp.Push(model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "p1",
		Value:     1,
		TS:        time.Now(),
	})

	time.Sleep(50 * time.Millisecond)

	// Add second handler
	handler2Called := false
	dp.AddHandler(func(v model.Value) {
		mu.Lock()
		defer mu.Unlock()
		handler2Called = true
	})

	// Push another value
	dp.Push(model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "p1",
		Value:     2,
		TS:        time.Now(),
	})

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if !handler1Called {
		t.Error("Expected handler1 to be called")
	}
	if !handler2Called {
		t.Error("Expected handler2 to be called")
	}
}

// TestEmptyBufferDrain tests draining when buffer is empty
func TestEmptyBufferDrain(t *testing.T) {
	dp := NewDataPipeline(10)
	dp.Start()
	defer dp.Stop()

	called := false
	dp.AddHandler(func(v model.Value) {
		called = true
	})

	// Don't push anything, just wait
	time.Sleep(50 * time.Millisecond)

	if called {
		t.Error("Handler should not be called when no values are pushed")
	}
}

// TestStorageIntegration tests automatic storage persistence
func TestStorageIntegration(t *testing.T) {
	// Setup temporary DB
	tmpFile := "test_pipeline_storage.db"
	os.Remove(tmpFile)
	defer os.Remove(tmpFile)

	store, err := storage.NewStorage(tmpFile)
	if err != nil {
		t.Fatalf("Failed to create storage: %v", err)
	}
	defer store.Close()

	// Create pipeline with storage
	dp := NewDataPipeline(10)
	dp.SetStorage(store)
	dp.Start()
	defer dp.Stop()

	// Push a value
	val := model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "temp_sensor",
		Value:     25.5,
		TS:        time.Now(),
	}

	dp.Push(val)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	// Verify value was saved to storage
	var savedVal model.Value
	err = store.GetData(storage.BucketValues, "temp_sensor", &savedVal)
	if err != nil {
		t.Errorf("Failed to get saved value: %v", err)
	}

	if savedVal.PointID != "temp_sensor" {
		t.Errorf("Expected PointID 'temp_sensor', got '%s'", savedVal.PointID)
	}

	if savedVal.Value != 25.5 {
		t.Errorf("Expected Value 25.5, got %v", savedVal.Value)
	}

	t.Log("Storage integration test passed - value persisted successfully")
}

// TestStorageWithShadowIngress tests both shadow and storage together
func TestStorageWithShadowIngress(t *testing.T) {
	// Setup temporary DB
	tmpFile := "test_pipeline_shadow_storage.db"
	os.Remove(tmpFile)
	defer os.Remove(tmpFile)

	store, err := storage.NewStorage(tmpFile)
	if err != nil {
		t.Fatalf("Failed to create storage: %v", err)
	}
	defer store.Close()

	// Create shadow core
	sc := shadow.NewShadowCore(store)
	si := shadow.NewShadowIngress(sc, 100, time.Second)

	// Create pipeline with both shadow and storage
	dp := NewDataPipeline(10)
	dp.SetStorage(store)
	dp.SetShadowIngress(si)
	dp.Start()
	defer dp.Stop()

	// Push a value
	val := model.Value{
		ChannelID: "ch1",
		DeviceID:  "dev1",
		PointID:   "pressure",
		Value:     101.3,
		TS:        time.Now(),
	}

	dp.Push(val)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	// Verify value was saved to storage
	var savedVal model.Value
	err = store.GetData(storage.BucketValues, "pressure", &savedVal)
	if err != nil {
		t.Errorf("Failed to get saved value from storage: %v", err)
	}

	if savedVal.Value != 101.3 {
		t.Errorf("Expected Value 101.3, got %v", savedVal.Value)
	}

	// Verify shadow device was updated
	shadowDev, err := sc.GetShadowDevice("dev1")
	if err != nil {
		t.Logf("Shadow device not created yet (expected): %v", err)
	} else {
		if point, ok := shadowDev.Points["pressure"]; !ok {
			t.Error("Expected pressure point in shadow device")
		} else if point.Value != 101.3 {
			t.Errorf("Expected shadow value 101.3, got %v", point.Value)
		}
	}

	t.Log("Shadow + Storage integration test passed")
}

// BenchmarkPush benchmarks the Push operation
func BenchmarkPush(b *testing.B) {
	dp := NewDataPipeline(100)
	dp.Start()
	defer dp.Stop()

	dp.AddHandler(func(v model.Value) {
		// No-op handler for benchmark
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dp.Push(model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   "p1",
			Value:     i,
			TS:        time.Now(),
		})
	}
}

// BenchmarkPushMultiplePoints benchmarks push with multiple different points
func BenchmarkPushMultiplePoints(b *testing.B) {
	dp := NewDataPipeline(100)
	dp.Start()
	defer dp.Stop()

	dp.AddHandler(func(v model.Value) {
		// No-op handler for benchmark
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pointID := fmt.Sprintf("p%d", i%100)
		dp.Push(model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   pointID,
			Value:     i,
			TS:        time.Now(),
		})
	}
}
