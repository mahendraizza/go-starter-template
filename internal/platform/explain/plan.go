// Package explain mengevaluasi keluaran PostgreSQL `EXPLAIN (FORMAT JSON)` dan
// menolak Seq Scan pada tabel besar, termasuk yang tersembunyi di dalam node
// anak mana pun.
package explain

import (
	"encoding/json"
	"fmt"
)

// SeqScan menggambarkan satu node `Seq Scan` pada pohon rencana.
type SeqScan struct {
	Schema   string
	Relation string
	Alias    string
}

// QualifiedName mengembalikan nama relasi yang layak dicetak. PostgreSQL tidak
// selalu menyertakan nama schema pada EXPLAIN bila relasi dapat diresolusi.
func QualifiedName(schema, relation string) string {
	if schema == "" {
		return relation
	}
	return schema + "." + relation
}

type planNode struct {
	NodeType     string     `json:"Node Type"`
	Schema       string     `json:"Schema"`
	RelationName string     `json:"Relation Name"`
	Alias        string     `json:"Alias"`
	Plans        []planNode `json:"Plans"`
}

type explainEntry struct {
	Plan planNode `json:"Plan"`
}

// WalkSeqScans menelusuri seluruh pohon rencana secara rekursif, termasuk
// node di dalam `Plans` milik node mana pun, dan mengembalikan setiap
// `Seq Scan` dalam urutan pre-order yang deterministik.
func WalkSeqScans(raw []byte) ([]SeqScan, error) {
	var entries []explainEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("decode explain json: %w", err)
	}

	var scans []SeqScan
	var walk func(node planNode)
	walk = func(node planNode) {
		if node.NodeType == "Seq Scan" || node.NodeType == "Parallel Seq Scan" {
			scans = append(scans, SeqScan{
				Schema:   node.Schema,
				Relation: node.RelationName,
				Alias:    node.Alias,
			})
		}
		for _, child := range node.Plans {
			walk(child)
		}
	}
	for _, entry := range entries {
		walk(entry.Plan)
	}
	return scans, nil
}
