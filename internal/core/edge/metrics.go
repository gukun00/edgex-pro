package edge

// GetSharedSources returns information about shared data sources.
func (e *Engine) GetSharedSources() []SharedSourceInfo {
	e.indexMu.RLock()
	defer e.indexMu.RUnlock()

	var result []SharedSourceInfo
	for source, rules := range e.ruleIndex {
		info := SharedSourceInfo{
			SourceID:        source,
			Subscribers:     make([]string, len(rules)),
			SubscriberCount: len(rules),
		}
		copy(info.Subscribers, rules)
		result = append(result, info)
	}
	return result
}

// GetMetrics returns runtime metrics for the edge engine.
func (e *Engine) GetMetrics() Metrics {
	e.statsMu.RLock()
	defer e.statsMu.RUnlock()
	e.mu.RLock()
	ruleCount := len(e.rules)
	e.mu.RUnlock()
	e.indexMu.RLock()
	sourceCount := len(e.ruleIndex)
	e.indexMu.RUnlock()
	e.cacheMu.RLock()
	cacheSize := len(e.valueCache)
	e.cacheMu.RUnlock()

	return Metrics{
		WorkerPoolSize:    cap(e.workerPool),
		WorkerPoolUsage:   len(e.workerPool),
		RuleCount:         ruleCount,
		SharedSourceCount: sourceCount,
		CacheSize:         cacheSize,
		RulesTriggered:    e.rulesTriggered,
		RulesExecuted:     e.rulesExecuted,
		RulesDropped:      e.rulesDropped,
	}
}
