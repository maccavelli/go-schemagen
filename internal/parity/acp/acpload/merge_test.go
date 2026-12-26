package acpload

import (
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

func mustMerge(t *testing.T, stableMeta *Meta, stableSchema *load.Schema, unstableMeta *Meta, unstableSchema *load.Schema) (*Meta, *load.Schema) {
	t.Helper()
	meta, schema, _, err := MergeStableAndUnstable(stableMeta, stableSchema, unstableMeta, unstableSchema)
	if err != nil {
		t.Fatalf("MergeStableAndUnstable returned error: %v", err)
	}
	if meta == nil {
		t.Fatalf("MergeStableAndUnstable returned nil meta")
	}
	if schema == nil {
		t.Fatalf("MergeStableAndUnstable returned nil schema")
	}
	return meta, schema
}

func testMergeUnstableOnlyMethodAddsUnstablePrefixedRootType(t *testing.T) {
	stableMeta := &Meta{Version: 1}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{}}

	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"foo": "unstable/foo"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
		},
	}}

	combinedMeta, combinedSchema := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	if combinedMeta.AgentMethods["foo"] != "unstable/foo" {
		t.Fatalf("combined meta missing unstable method: got %q", combinedMeta.AgentMethods["foo"])
	}
	if combinedSchema.Defs["UnstableFooRequest"] == nil {
		t.Fatalf("expected UnstableFooRequest definition to be added")
	}
	if _, ok := combinedSchema.Defs["FooRequest"]; ok {
		t.Fatalf("did not expect FooRequest to be present in merged defs")
	}
	if got := Method(combinedSchema.Defs["UnstableFooRequest"]); got != "unstable/foo" {
		t.Fatalf("Method(UnstableFooRequest) mismatch: got %q", got)
	}
	if got := Side(combinedSchema.Defs["UnstableFooRequest"]); got != "agent" {
		t.Fatalf("Side(UnstableFooRequest) mismatch: got %q", got)
	}
}
func testMergeAllowsOmittedUnstableVersion(t *testing.T) {
	stableMeta := &Meta{Version: 2}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{}}

	unstableMeta := &Meta{AgentMethods: map[string]string{"foo": "unstable/foo"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
		},
	}}

	combinedMeta, _ := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	if combinedMeta.Version != stableMeta.Version {
		t.Fatalf("expected merged version %d, got %d", stableMeta.Version, combinedMeta.Version)
	}
	if combinedMeta.AgentMethods["foo"] != "unstable/foo" {
		t.Fatalf("combined meta missing unstable method: got %q", combinedMeta.AgentMethods["foo"])
	}
}
func testMergeTransitiveRefRewritingWhenReferencedTypeIsNewOrChanged(t *testing.T) {
	stableMeta := &Meta{Version: 1}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooParams": {Description: "stable params", Type: "object"},
	}}

	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"foo": "unstable/foo"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
			Properties: map[string]*load.Definition{
				"params": ref("FooParams"),
			},
		},
		"FooParams": {Description: "unstable params", Type: "object"},
	}}

	_, combinedSchema := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	if combinedSchema.Defs["UnstableFooParams"] == nil {
		t.Fatalf("expected UnstableFooParams definition to be added")
	}
	unstableReq := combinedSchema.Defs["UnstableFooRequest"]
	if unstableReq == nil {
		t.Fatalf("expected UnstableFooRequest definition to be added")
	}
	if unstableReq.Properties == nil || unstableReq.Properties["params"] == nil {
		t.Fatalf("expected UnstableFooRequest to have params property")
	}
	if got := unstableReq.Properties["params"].Ref; got != "#/$defs/UnstableFooParams" {
		t.Fatalf("expected params ref rewritten to UnstableFooParams; got %q", got)
	}
	// Ensure we didn't mutate the unstable input schema in-place.
	if got := unstableSchema.Defs["FooRequest"].Properties["params"].Ref; got != "#/$defs/FooParams" {
		t.Fatalf("expected unstable input schema refs to remain unchanged; got %q", got)
	}
}
func testMergeTraversesUnchangedIntermediariesToReachChangedDescendants(t *testing.T) {
	stableMeta := &Meta{Version: 1}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"Wrapper": {
			Type: "object",
			Properties: map[string]*load.Definition{
				"leaf": ref("Leaf"),
			},
		},
		"Leaf": {Description: "stable leaf", Type: "object"},
	}}

	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"foo": "unstable/foo"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
			Properties: map[string]*load.Definition{
				"wrapper": ref("Wrapper"),
			},
		},
		// Intentionally unchanged relative to stable.
		"Wrapper": {
			Type: "object",
			Properties: map[string]*load.Definition{
				"leaf": ref("Leaf"),
			},
		},
		// Changed descendant reachable only through unchanged Wrapper.
		"Leaf": {Description: "unstable leaf", Type: "object"},
	}}

	_, combinedSchema := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	unstableReq := combinedSchema.Defs["UnstableFooRequest"]
	if unstableReq == nil {
		t.Fatalf("expected UnstableFooRequest definition to be added")
	}
	if got := unstableReq.Properties["wrapper"].Ref; got != "#/$defs/UnstableWrapper" {
		t.Fatalf("expected wrapper ref rewritten to UnstableWrapper; got %q", got)
	}

	unstableWrapper := combinedSchema.Defs["UnstableWrapper"]
	if unstableWrapper == nil {
		t.Fatalf("expected UnstableWrapper definition to be added")
	}
	if got := unstableWrapper.Properties["leaf"].Ref; got != "#/$defs/UnstableLeaf" {
		t.Fatalf("expected leaf ref rewritten to UnstableLeaf; got %q", got)
	}

	if combinedSchema.Defs["UnstableLeaf"] == nil {
		t.Fatalf("expected UnstableLeaf definition to be added")
	}
}
func testMergeNoDuplicationForIdenticalReferencedTypes(t *testing.T) {
	stableMeta := &Meta{Version: 1}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"Shared": {Description: "shared", Type: "object"},
	}}

	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"foo": "unstable/foo"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
			Properties: map[string]*load.Definition{
				"shared": ref("Shared"),
			},
		},
		// Identical to stable; should not be duplicated.
		"Shared": {Description: "shared", Type: "object"},
	}}

	_, combinedSchema := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	if combinedSchema.Defs["UnstableFooRequest"] == nil {
		t.Fatalf("expected UnstableFooRequest definition to be added")
	}
	if combinedSchema.Defs["UnstableShared"] != nil {
		t.Fatalf("did not expect UnstableShared to be created for identical definition")
	}
	unstableReq := combinedSchema.Defs["UnstableFooRequest"]
	if unstableReq.Properties == nil || unstableReq.Properties["shared"] == nil {
		t.Fatalf("expected UnstableFooRequest to have shared property")
	}
	if got := unstableReq.Properties["shared"].Ref; got != "#/$defs/Shared" {
		t.Fatalf("expected shared ref to remain pointing at stable Shared; got %q", got)
	}
}
func testMergeXMethodXSideClearedOnUnstableCopyWhenXMethodIsStableWireMethod(t *testing.T) {
	stableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"stableThing": "stable/method"}}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"StableThingRequest": {
			Description: "stable StableThingRequest",
			Type:        "object",
			Extensions:  Link("agent", "stable/method"),
		},
	}}

	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"foo": "unstable/foo"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
			Properties: map[string]*load.Definition{
				"stable": ref("StableThingRequest"),
			},
		},
		// Changed relative to stable, so it will be duplicated.
		"StableThingRequest": {
			Description: "unstable StableThingRequest",
			Type:        "object",
			Extensions:  Link("agent", "stable/method"),
		},
	}}

	_, combinedSchema := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	unstableCopy := combinedSchema.Defs["UnstableStableThingRequest"]
	if unstableCopy == nil {
		t.Fatalf("expected UnstableStableThingRequest definition to be added")
	}
	if Method(unstableCopy) != "" {
		t.Fatalf("expected Method(UnstableStableThingRequest) to be cleared; got %q", Method(unstableCopy))
	}
	if Side(unstableCopy) != "" {
		t.Fatalf("expected Side(UnstableStableThingRequest) to be cleared; got %q", Side(unstableCopy))
	}
	// The stable definition should keep its RPC markers.
	if got := Method(stableSchema.Defs["StableThingRequest"]); got != "stable/method" {
		t.Fatalf("expected stable StableThingRequest to retain XMethod; got %q", got)
	}

	unstableReq := combinedSchema.Defs["UnstableFooRequest"]
	if unstableReq == nil {
		t.Fatalf("expected UnstableFooRequest definition to be added")
	}
	if got := unstableReq.Properties["stable"].Ref; got != "#/$defs/UnstableStableThingRequest" {
		t.Fatalf("expected ref rewritten to UnstableStableThingRequest; got %q", got)
	}
}
func testMergePromotesChangedSharedDefsAndPullsInNewDependencies(t *testing.T) {
	stableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"session_new": "session/new"}}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"NewSessionResponse": {
			Type:       "object",
			Extensions: Link("agent", "session/new"),
			Properties: map[string]*load.Definition{
				"sessionId": {Type: "string"},
			},
		},
	}}

	unstableMeta := &Meta{Version: 1}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"NewSessionResponse": {
			Type:       "object",
			Extensions: Link("agent", "session/new"),
			Properties: map[string]*load.Definition{
				"sessionId": {Type: "string"},
				"models":    ref("SessionModelState"),
			},
		},
		"SessionModelState": {
			Type: "object",
			Properties: map[string]*load.Definition{
				"currentModelId": {Type: "string"},
			},
		},
	}}

	_, combinedSchema := mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	merged := combinedSchema.Defs["NewSessionResponse"]
	if merged == nil {
		t.Fatalf("expected NewSessionResponse to exist")
	}
	if merged.Properties == nil || merged.Properties["models"] == nil {
		t.Fatalf("expected promoted NewSessionResponse to contain models")
	}
	if got := merged.Properties["models"].Ref; got != "#/$defs/SessionModelState" {
		t.Fatalf("expected models ref to SessionModelState; got %q", got)
	}
	if combinedSchema.Defs["SessionModelState"] == nil {
		t.Fatalf("expected SessionModelState dependency to be copied from unstable")
	}
}
func testMergeStableDefsAreNotMutated(t *testing.T) {
	stableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"stable": "stable/method"}}
	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"foo": "unstable/foo"}}

	stableParams := &load.Definition{Description: "stable params", Type: "object"}
	stableReq := &load.Definition{
		Type:       "object",
		Extensions: Link("agent", "stable/method"),
		Properties: map[string]*load.Definition{
			"params": ref("FooParams"),
		},
	}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooParams":     stableParams,
		"StableRequest": stableReq,
	}}

	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"FooRequest": {
			Type:       "object",
			Extensions: Link("agent", "unstable/foo"),
			Properties: map[string]*load.Definition{
				"params": ref("FooParams"),
			},
		},
		"FooParams": {Description: "unstable params", Type: "object"},
	}}

	_, _ = mustMerge(t, stableMeta, stableSchema, unstableMeta, unstableSchema)

	if got := stableSchema.Defs["FooParams"].Description; got != "stable params" {
		t.Fatalf("expected stable FooParams description to remain unchanged; got %q", got)
	}
	if got := stableSchema.Defs["StableRequest"].Properties["params"].Ref; got != "#/$defs/FooParams" {
		t.Fatalf("expected stable StableRequest refs to remain unchanged; got %q", got)
	}
	if got := stableMeta.AgentMethods["stable"]; got != "stable/method" {
		t.Fatalf("expected stable meta to remain unchanged; got %q", got)
	}
}

func TestMergeStableAndUnstable(t *testing.T) {
	t.Run("unstable-only method adds unstable-prefixed root type", testMergeUnstableOnlyMethodAddsUnstablePrefixedRootType)
	t.Run("allows omitted unstable version", testMergeAllowsOmittedUnstableVersion)
	t.Run("transitive ref rewriting when referenced type is new or changed", testMergeTransitiveRefRewritingWhenReferencedTypeIsNewOrChanged)
	t.Run("traverses unchanged intermediaries to reach changed descendants", testMergeTraversesUnchangedIntermediariesToReachChangedDescendants)
	t.Run("no duplication for identical referenced types", testMergeNoDuplicationForIdenticalReferencedTypes)
	t.Run("x-method/x-side cleared on unstable copy when x-method is stable wire method", testMergeXMethodXSideClearedOnUnstableCopyWhenXMethodIsStableWireMethod)
	t.Run("promotes changed shared defs and pulls in new dependencies", testMergePromotesChangedSharedDefsAndPullsInNewDependencies)
	t.Run("stable defs are not mutated", testMergeStableDefsAreNotMutated)
}

func ref(defName string) *load.Definition {
	return &load.Definition{Ref: "#/$defs/" + defName}
}
