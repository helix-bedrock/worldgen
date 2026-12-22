package overworld

import "testing"

// The eyeblossom rule draws its x and z with math.random; it was dropped once
// because of that.
func TestEyeblossomRuleRuns(t *testing.T) {
	r := newConfigured(t, nil).rules.byID["minecraft:eyeblossom_feature_rules"]
	if r == nil || r.axes[0].kind != distMolang || r.axes[2].kind != distMolang {
		t.Fatalf("the eyeblossom rule is not read: %+v", r)
	}
}
