package feature

import (
	"fmt"

	"github.com/helix-bedrock/helix-data/worldgentable"
)

// RuleOrder is the order BDS runs feature rules in within a placement pass.
type RuleOrder struct {
	// rank is each listed rule's place in the order, by identifier.
	rank map[string]int
}

// LoadRuleOrder reads the order from helix-data's worldgen.json.
func LoadRuleOrder() (RuleOrder, error) {
	var doc struct {
		// Rules are the feature rule identifiers in the order they run.
		Rules []string `json:"rules"`
	}
	if err := worldgentable.Decode(worldgentable.TableFeatureRuleOrder, &doc); err != nil {
		return RuleOrder{}, fmt.Errorf("worldgen: feature rule order: %w", err)
	}
	rank := make(map[string]int, len(doc.Rules))
	for i, id := range doc.Rules {
		rank[id] = i
	}
	return RuleOrder{rank: rank}, nil
}

// Rank returns the place of rule id in the order. Rules BDS's list does not
// have (add-on packs) all rank after the listed ones.
func (o RuleOrder) Rank(id string) int {
	if i, ok := o.rank[id]; ok {
		return i
	}
	return len(o.rank)
}
