package esoscommon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"ragflow/internal/common"
	"ragflow/internal/engine/types"
)

var queryStringOperators = map[string]bool{"AND": true, "OR": true, "NOT": true}

// VectorFieldSpec describes how a particular engine renders a dense/knn vector
// mapping property. Elasticsearch and OpenSearch use different mapping syntax,
// so the shared builders must be told which flavour to emit instead of
// hardcoding one engine's syntax (which silently breaks the other engine).
type VectorFieldSpec struct {
	Type         string // "dense_vector" (Elasticsearch) | "knn_vector" (OpenSearch)
	DimsKey      string // "dims" (Elasticsearch) | "dimension" (OpenSearch)
	SimKey       string // "similarity" (Elasticsearch) | "space_type" (OpenSearch)
	SimValue     string // "cosine" | "cosinesimil"
	IndexKnnbool bool   // OpenSearch sets settings.index.knn=true
}

var ESVectorField = VectorFieldSpec{
	Type:     "dense_vector",
	DimsKey:  "dims",
	SimKey:   "similarity",
	SimValue: "cosine",
}

var OSVectorField = VectorFieldSpec{
	Type:         "knn_vector",
	DimsKey:      "dimension",
	SimKey:       "space_type",
	SimValue:     "cosinesimil",
	IndexKnnbool: true,
}

func BuildQueryStringQuery(matchText *types.MatchTextExpr) map[string]interface{} {
	if matchText == nil {
		return nil
	}

	minimumShouldMatch := "0%"
	if matchText.ExtraOptions != nil {
		if msm, ok := matchText.ExtraOptions["minimum_should_match"].(float64); ok {
			minimumShouldMatch = common.FormatMinimumShouldMatchPercent(msm)
		}
	}

	fields := matchText.Fields
	if fields == nil || len(fields) == 0 {
		fields = []string{"title_tks^10", "title_sm_tks^5", "important_kwd^30", "important_tks^20", "question_tks^20", "content_ltks^2", "content_sm_ltks"}
	}

	boost := 1.0
	if matchText.ExtraOptions != nil {
		if b, ok := matchText.ExtraOptions["boost"].(float64); ok {
			boost = b
		}
	}

	return map[string]interface{}{
		"query_string": map[string]interface{}{
			"fields":               fields,
			"type":                 "best_fields",
			"query":                LowerCaseQueryText(matchText.MatchingText),
			"minimum_should_match": minimumShouldMatch,
			"boost":                boost,
		},
	}
}

// BuildRankFeatureQuery builds rank_feature clauses for learning-to-rank.
//
// emitPagerankRankFeature selects the engine flavour:
//   - Elasticsearch emits a top-level rank_feature clause for pagerank_fea and
//     then passes "" to CalculateScores, so pagerank is counted exactly once.
//   - OpenSearch keeps pagerank scoring in the secondary CalculateScores path
//     (it passes common.PAGERANK_FLD there) and must NOT also emit a
//     rank_feature boost here, otherwise pagerank is counted twice.
func BuildRankFeatureQuery(rankFeature map[string]float64, emitPagerankRankFeature bool) []map[string]interface{} {
	if rankFeature == nil || len(rankFeature) == 0 {
		return nil
	}

	// Sort keys for deterministic query order (Go map iteration is randomized)
	keys := make([]string, 0, len(rankFeature))
	for k := range rankFeature {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var queries []map[string]interface{}
	for _, fld := range keys {
		if fld == common.PAGERANK_FLD && !emitPagerankRankFeature {
			// OpenSearch scores pagerank via CalculateScores only; skip the
			// rank_feature boost to avoid double counting.
			continue
		}
		sc := rankFeature[fld]
		field := fmt.Sprintf("%s.%s", common.TAG_FLD, fld)
		if fld == common.PAGERANK_FLD {
			// pagerank_fea is a top-level rank_feature field (the "*_fea" dynamic
			// template), not one key inside the tag_feas map.
			field = common.PAGERANK_FLD
		}
		queries = append(queries, map[string]interface{}{
			"rank_feature": map[string]interface{}{
				"field":  field,
				"linear": map[string]interface{}{},
				"boost":  sc,
			},
		})
	}
	return queries
}

func CalculateScores(chunks []map[string]interface{}, scoreColumn, pagerankField string) []map[string]interface{} {
	for i := range chunks {
		score := 0.0
		if scoreVal, ok := chunks[i][scoreColumn]; ok {
			if f, ok := ToFloat64(scoreVal); ok {
				score += f
			}
		}
		if pagerankField != "" {
			if prVal, ok := chunks[i][pagerankField]; ok {
				if f, ok := ToFloat64(prVal); ok {
					score += f
				}
			}
		}
		chunks[i]["_score"] = score
	}
	return chunks
}

func ConditionTermsList(value interface{}) ([]interface{}, bool) {
	items, ok := value.([]interface{})
	if ok {
		return items, true
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	if rv.Type().Elem().Kind() == reflect.Uint8 {
		// []byte is a scalar blob, not a list of ids/keywords.
		return nil, false
	}
	out := make([]interface{}, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out = append(out, rv.Index(i).Interface())
	}
	return out, true
}

func CopyFields(m map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		result[k] = v
	}
	return result
}

func FormatOrderedTagFeas(v any) (json.RawMessage, bool) {
	if v == nil {
		return nil, false
	}
	if raw, ok := v.(json.RawMessage); ok {
		return raw, true
	}
	if marshaler, ok := v.(json.Marshaler); ok {
		b, err := marshaler.MarshalJSON()
		if err == nil {
			return json.RawMessage(b), true
		}
	}
	type kv struct {
		k string
		v int
	}
	var kvs []kv
	roundScore := func(f float64) int {
		if f < 0 {
			return int(f - 0.5)
		}
		return int(f + 0.5)
	}

	switch m := v.(type) {
	case map[string]int:
		kvs = make([]kv, 0, len(m))
		for k, val := range m {
			kvs = append(kvs, kv{k, val})
		}
	case map[string]float64:
		kvs = make([]kv, 0, len(m))
		for k, val := range m {
			kvs = append(kvs, kv{k, roundScore(val)})
		}
	case map[string]any:
		kvs = make([]kv, 0, len(m))
		for k, val := range m {
			switch score := val.(type) {
			case int:
				kvs = append(kvs, kv{k, score})
			case float64:
				kvs = append(kvs, kv{k, roundScore(score)})
			case int64:
				kvs = append(kvs, kv{k, int(score)})
			case json.Number:
				if f, err := score.Float64(); err == nil {
					kvs = append(kvs, kv{k, roundScore(f)})
				}
			}
		}
	default:
		return nil, false
	}

	if len(kvs) == 0 {
		return json.RawMessage("{}"), true
	}

	sort.Slice(kvs, func(i, j int) bool {
		if kvs[i].v != kvs[j].v {
			return kvs[i].v > kvs[j].v
		}
		return kvs[i].k < kvs[j].k
	})

	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, item := range kvs {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(item.k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.WriteString(strconv.Itoa(item.v))
	}
	buf.WriteByte('}')
	return json.RawMessage(buf.Bytes()), true
}

func GetChunkScore(chunk map[string]interface{}) float64 {
	if v, ok := chunk["_score"].(float64); ok {
		return v
	}
	if v, ok := chunk["SCORE"].(float64); ok {
		return v
	}
	if v, ok := chunk["SIMILARITY"].(float64); ok {
		return v
	}
	return 0.0
}

func IsASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func IsLatinKeyword(keyword string) bool {
	for _, r := range keyword {
		if !unicode.In(r, unicode.Latin) {
			return false
		}
	}
	return keyword != ""
}

func LowerCaseQueryText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	inQuote := false
	escaped := false
	for i := 0; i < len(text); {
		c := text[i]
		if escaped {
			b.WriteByte(c)
			escaped = false
			i++
			continue
		}
		switch {
		case c == '\\':
			b.WriteByte(c)
			escaped = true
			i++
		case c == '"':
			inQuote = !inQuote
			b.WriteByte(c)
			i++
		case IsASCIILetter(c):
			j := i
			for j < len(text) && IsASCIILetter(text[j]) {
				j++
			}
			word := text[i:j]
			if !inQuote && queryStringOperators[word] {
				b.WriteString(word)
			} else {
				b.WriteString(strings.ToLower(word))
			}
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

func ParseOrderByExpr(orderBy *types.OrderByExpr) []map[string]interface{} {
	if orderBy == nil || len(orderBy.Fields) == 0 {
		return nil
	}

	var result []map[string]interface{}
	for _, field := range orderBy.Fields {
		direction := "asc"
		if field.Type == types.SortDesc {
			direction = "desc"
		}

		// The logical id is supplied by _id, which Elasticsearch cannot sort
		// on by default. The stored id can be sorted when the caller explicitly
		// requests it for an index that maps id as a keyword.
		if field.Field == "id" && !field.Stored {
			continue
		}

		// Special handling for page_num_int and top_int
		if field.Field == "page_num_int" || field.Field == "top_int" {
			result = append(result, map[string]interface{}{
				field.Field: map[string]interface{}{
					"order":         direction,
					"unmapped_type": "float",
					"mode":          "avg",
					"numeric_type":  "double",
				},
			})
		} else if strings.HasSuffix(field.Field, "_int") || strings.HasSuffix(field.Field, "_flt") {
			// Fields ending with _int or _flt
			result = append(result, map[string]interface{}{
				field.Field: map[string]interface{}{
					"order":         direction,
					"unmapped_type": "float",
				},
			})
		} else if field.Field == "_score" || field.Field == "score" {
			result = append(result, map[string]interface{}{
				"_score": direction,
			})
		} else {
			// Default: unmapped_type = keyword
			result = append(result, map[string]interface{}{
				field.Field: map[string]interface{}{
					"order":         direction,
					"unmapped_type": "keyword",
				},
			})
		}
	}

	return result
}

func SortByFields(chunks []map[string]interface{}, expr *types.OrderByExpr) []map[string]interface{} {
	if expr == nil || len(expr.Fields) == 0 {
		return chunks
	}
	sort.SliceStable(chunks, func(i, j int) bool {
		for _, field := range expr.Fields {
			vi, oki := chunks[i][field.Field]
			vj, okj := chunks[j][field.Field]
			if !oki || !okj {
				// Missing field sorts before a present one.
				if !oki && !okj {
					continue
				}
				return !oki
			}
			// Compare the two values and derive a stable equality key. The raw
			// interface{} equality test below would panic on uncomparable types
			// ([]interface{}, map from ES source), so the equality check always
			// runs on string forms instead.
			var less bool
			var keyI, keyJ string
			if fi, ei := ToFloat64(vi); ei {
				if fj, ej := ToFloat64(vj); ej {
					less = fi < fj
				} else {
					less = false // numeric before non-numeric
				}
				keyI, keyJ = fmt.Sprintf("%v", vi), fmt.Sprintf("%v", vj)
			} else {
				si, siOk := vi.(string)
				sj, sjOk := vj.(string)
				if siOk && sjOk {
					less = si < sj
					keyI, keyJ = si, sj
				} else {
					keyI, keyJ = fmt.Sprintf("%v", vi), fmt.Sprintf("%v", vj)
					less = keyI < keyJ
				}
			}
			if keyI != keyJ {
				if field.Type == types.SortDesc {
					return !less
				}
				return less
			}
		}
		return false
	})
	return chunks
}

func MergeRegexpHits(perIndex [][]map[string]interface{}, maxResults int, sortExpr *types.OrderByExpr) []map[string]interface{} {
	if sortExpr != nil && len(sortExpr.Fields) > 0 {
		merged := make([]map[string]interface{}, 0, maxResults)
		for _, chunks := range perIndex {
			merged = append(merged, chunks...)
		}
		merged = SortByFields(merged, sortExpr)
		if len(merged) > maxResults {
			merged = merged[:maxResults]
		}
		return merged
	}
	merged := make([]map[string]interface{}, 0, maxResults)
	for i := 0; len(merged) < maxResults; i++ {
		advanced := false
		for _, chunks := range perIndex {
			if i >= len(chunks) {
				continue
			}
			advanced = true
			merged = append(merged, chunks[i])
			if len(merged) == maxResults {
				return merged
			}
		}
		if !advanced {
			break
		}
	}
	return merged
}

func SortByScore(chunks []map[string]interface{}, limit int) []map[string]interface{} {
	if len(chunks) == 0 {
		return chunks
	}

	// Stable: the reference does not re-sort at all, so ties keep the order ES
	// returned them in.
	sort.SliceStable(chunks, func(i, j int) bool {
		scoreI := GetChunkScore(chunks[i])
		scoreJ := GetChunkScore(chunks[j])
		return scoreI > scoreJ
	})

	// Limit
	if len(chunks) > limit && limit > 0 {
		chunks = chunks[:limit]
	}

	return chunks
}

func SortValuesEqual(a, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ToFloat64(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	}
	return 0, false
}
