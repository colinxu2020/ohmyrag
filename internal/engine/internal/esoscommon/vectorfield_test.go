package esoscommon_test

import (
	"testing"

	"ragflow/internal/engine/internal/esoscommon"
)

// The OpenSearch and Elasticsearch engines render vector mappings differently
// (knn_vector vs dense_vector, dimension vs dims, space_type vs similarity, and
// the index.knn setting). These tests lock the per-engine VectorFieldSpec and
// the parameterized mapping builders so a future change cannot silently collapse
// the two engines onto one flavour again.

func TestESVectorFieldSpec(t *testing.T) {
	vf := esoscommon.ESVectorField
	if vf.Type != "dense_vector" || vf.DimsKey != "dims" ||
		vf.SimKey != "similarity" || vf.SimValue != "cosine" || vf.IndexKnnbool {
		t.Fatalf("ESVectorField wrong: %+v", vf)
	}
}

func TestOSVectorFieldSpec(t *testing.T) {
	vf := esoscommon.OSVectorField
	if vf.Type != "knn_vector" || vf.DimsKey != "dimension" ||
		vf.SimKey != "space_type" || vf.SimValue != "cosinesimil" || !vf.IndexKnnbool {
		t.Fatalf("OSVectorField wrong: %+v", vf)
	}
}

func TestBuildRankFeatureQuery_PagerankToggle(t *testing.T) {
	rf := map[string]float64{"tag_a": 1.0, "pagerank_fea": 2.0}
	// Disabled: must NOT contain a rank_feature clause for pagerank_fea.
	off := esoscommon.BuildRankFeatureQuery(rf, false)
	for _, clause := range off {
		if f, ok := clause["rank_feature"].(map[string]interface{}); ok {
			if f["field"] == "pagerank_fea" {
				t.Error("pagerank clause must be skipped when disabled")
			}
		}
	}
	// Enabled: MUST contain a rank_feature clause for pagerank_fea.
	on := esoscommon.BuildRankFeatureQuery(rf, true)
	found := false
	for _, clause := range on {
		if f, ok := clause["rank_feature"].(map[string]interface{}); ok {
			if f["field"] == "pagerank_fea" {
				found = true
			}
		}
	}
	if !found {
		t.Error("pagerank clause must be present when enabled")
	}
}
