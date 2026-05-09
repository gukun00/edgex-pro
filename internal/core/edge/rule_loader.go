package edge

import (
	"edge-gateway/internal/model"
	"fmt"
	"log"
)

// LoadRules loads multiple rules into the engine.
func (e *Engine) LoadRules(rules []model.EdgeRule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range rules {
		e.rules[r.ID] = r
	}
	e.rebuildIndex()
	log.Printf("Loaded %d edge computing rules", len(rules))
}

// rebuildIndex rebuilds the shared source index for O(1) rule lookup.
func (e *Engine) rebuildIndex() {
	e.indexMu.Lock()
	defer e.indexMu.Unlock()

	e.ruleIndex = make(map[string][]string)
	for _, rule := range e.rules {
		e.indexRule(rule)
	}
}

// indexRule adds a rule to the shared source index.
func (e *Engine) indexRule(rule model.EdgeRule) {
	// Helper to add key
	addKey := func(cid, did, pid string) {
		key := fmt.Sprintf("%s/%s/%s", cid, did, pid)
		// Check duplicates
		for _, id := range e.ruleIndex[key] {
			if id == rule.ID {
				return
			}
		}
		e.ruleIndex[key] = append(e.ruleIndex[key], rule.ID)
	}

	if len(rule.Sources) > 0 {
		for _, src := range rule.Sources {
			addKey(src.ChannelID, src.DeviceID, src.PointID)
		}
	} else {
		// Legacy
		addKey(rule.Source.ChannelID, rule.Source.DeviceID, rule.Source.PointID)
	}
}

// removeFromIndex removes a rule from the shared source index.
func (e *Engine) removeFromIndex(ruleID string) {
	e.indexMu.Lock()
	defer e.indexMu.Unlock()

	for key, ids := range e.ruleIndex {
		newIDs := make([]string, 0)
		for _, id := range ids {
			if id != ruleID {
				newIDs = append(newIDs, id)
			}
		}
		if len(newIDs) == 0 {
			delete(e.ruleIndex, key)
		} else {
			e.ruleIndex[key] = newIDs
		}
	}
}

// matchRule checks if a value matches any of the rule's sources.
func matchRule(rule model.EdgeRule, val model.Value) bool {
	// New Multi-source match
	if len(rule.Sources) > 0 {
		for _, src := range rule.Sources {
			if matchSource(src, val) {
				return true
			}
		}
		return false
	}
	// Legacy match
	return matchSource(rule.Source, val)
}

// matchSource checks if a value matches a specific source.
func matchSource(src model.RuleSource, val model.Value) bool {
	// If ID is empty, it matches all (wildcard) - but usually we want specific match
	// For now, strict match if ID is provided
	if src.ChannelID != "" && src.ChannelID != val.ChannelID {
		return false
	}
	if src.DeviceID != "" && src.DeviceID != val.DeviceID {
		return false
	}
	if src.PointID != "" && src.PointID != val.PointID {
		return false
	}
	return true
}
