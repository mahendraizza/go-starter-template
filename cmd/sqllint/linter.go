package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	pganalyze "github.com/pganalyze/pg_query_go/v6"
	pg_query "github.com/wasilibs/go-pgquery"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	RuleParseError   = "parse-error"
	RuleNoSelectStar = "no-select-star"
	RuleRequireWhere = "require-where"
)

// Violation merepresentasikan satu pelanggaran aturan lint pada berkas SQL.
type Violation struct {
	File    string
	Line    int
	Rule    string
	Message string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s", v.File, v.Line, v.Rule, v.Message)
}

// LintPaths memindai daftar berkas atau direktori untuk berkas .sql dan
// memeriksa setiap berkas secara deterministik.
func LintPaths(paths []string) ([]Violation, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}

	files, err := collectSQLFiles(paths)
	if err != nil {
		return nil, err
	}

	var violations []Violation
	for _, file := range files {
		fileViolations, err := LintFile(file)
		if err != nil {
			return nil, err
		}
		violations = append(violations, fileViolations...)
	}
	return violations, nil
}

// LintFile membaca satu berkas .sql dan menjalankan pemeriksaan AST PostgreSQL.
func LintFile(path string) ([]Violation, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return LintSQL(path, string(raw)), nil
}

// LintSQL mem-parse teks SQL menjadi AST PostgreSQL 17 menggunakan
// wasilibs/go-pgquery dan memeriksa seluruh aturan lint.
func LintSQL(filename, sqlText string) []Violation {
	tree, err := pg_query.Parse(sqlText)
	if err != nil {
		line := 1
		if pos := cursorPosFromError(err); pos > 0 {
			line = byteOffsetToLine(sqlText, pos-1)
		}
		return []Violation{{
			File:    filename,
			Line:    line,
			Rule:    RuleParseError,
			Message: fmt.Sprintf("failed to parse SQL: %v", err),
		}}
	}

	var violations []Violation
	for _, rawStmt := range tree.GetStmts() {
		fallbackOffset := int(rawStmt.GetStmtLocation())
		walkProto(rawStmt.GetStmt(), func(msg proto.Message) bool {
			switch node := msg.(type) {
			case *pganalyze.ResTarget:
				baseLoc := node.GetLocation()
				if baseLoc < 0 {
					baseLoc = int32(fallbackOffset)
				}
				for _, starOffset := range findDisallowedStarsInTarget(node, baseLoc) {
					violations = append(violations, Violation{
						File:    filename,
						Line:    byteOffsetToLine(sqlText, int(starOffset)),
						Rule:    RuleNoSelectStar,
						Message: `wildcard "*" in result target is forbidden; list columns explicitly (only count(*) is allowed)`,
					})
				}
			case *pganalyze.UpdateStmt:
				if node.GetWhereClause() == nil {
					offset := updateStmtOffset(node, fallbackOffset)
					violations = append(violations, Violation{
						File:    filename,
						Line:    byteOffsetToLine(sqlText, offset),
						Rule:    RuleRequireWhere,
						Message: "UPDATE statement without WHERE clause is forbidden",
					})
				}
			case *pganalyze.DeleteStmt:
				if node.GetWhereClause() == nil {
					offset := deleteStmtOffset(node, fallbackOffset)
					violations = append(violations, Violation{
						File:    filename,
						Line:    byteOffsetToLine(sqlText, offset),
						Rule:    RuleRequireWhere,
						Message: "DELETE statement without WHERE clause is forbidden",
					})
				}
			}
			return true
		})
	}
	return violations
}

func findDisallowedStarsInTarget(rt *pganalyze.ResTarget, baseLoc int32) []int32 {
	var offsets []int32
	for _, ind := range rt.GetIndirection() {
		collectDisallowedStars(ind, baseLoc, &offsets)
	}
	if rt.GetVal() != nil {
		collectDisallowedStars(rt.GetVal(), baseLoc, &offsets)
	}
	return offsets
}

func collectDisallowedStars(msg proto.Message, currentLoc int32, out *[]int32) {
	if msg == nil {
		return
	}
	refl := msg.ProtoReflect()
	if !refl.IsValid() {
		return
	}

	if loc := nodeLocation(msg); loc > 0 {
		currentLoc = loc
	}

	switch node := msg.(type) {
	case *pganalyze.ResTarget,
		*pganalyze.SelectStmt,
		*pganalyze.InsertStmt,
		*pganalyze.UpdateStmt,
		*pganalyze.DeleteStmt,
		*pganalyze.MergeStmt,
		*pganalyze.CommonTableExpr:
		// Statement dan ResTarget bersarang dikunjungi tersendiri oleh walkProto utama.
		return

	case *pganalyze.FuncCall:
		if isCountFunc(node) {
			// Pengecualian khusus count(*): agg_star maupun argumen bintang langsung diizinkan,
			// tetapi ekspresi bersarang non-bintang, FILTER, ORDER BY, dan OVER tetap diperiksa.
			for _, arg := range node.GetArgs() {
				if isDirectStarArg(arg) {
					continue
				}
				collectDisallowedStars(arg, currentLoc, out)
			}
			for _, ord := range node.GetAggOrder() {
				collectDisallowedStars(ord, currentLoc, out)
			}
			if node.GetAggFilter() != nil {
				collectDisallowedStars(node.GetAggFilter(), currentLoc, out)
			}
			if node.GetOver() != nil {
				collectDisallowedStars(node.GetOver(), currentLoc, out)
			}
			return
		}
		if node.GetAggStar() {
			*out = append(*out, currentLoc)
		}

	case *pganalyze.A_Star:
		*out = append(*out, currentLoc)
		return
	}

	fields := refl.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if !refl.Has(fd) || fd.Kind() != protoreflect.MessageKind || fd.IsMap() {
			continue
		}
		val := refl.Get(fd)
		if fd.IsList() {
			list := val.List()
			for j := 0; j < list.Len(); j++ {
				collectDisallowedStars(list.Get(j).Message().Interface(), currentLoc, out)
			}
			continue
		}
		collectDisallowedStars(val.Message().Interface(), currentLoc, out)
	}
}

func isCountFunc(fc *pganalyze.FuncCall) bool {
	names := fc.GetFuncname()
	if len(names) == 0 {
		return false
	}
	last := names[len(names)-1].GetString_()
	return last != nil && strings.EqualFold(last.GetSval(), "count")
}

func isDirectStarArg(arg *pganalyze.Node) bool {
	if arg == nil {
		return false
	}
	if arg.GetAStar() != nil {
		return true
	}
	colRef := arg.GetColumnRef()
	if colRef == nil {
		return false
	}
	fields := colRef.GetFields()
	return len(fields) > 0 && fields[len(fields)-1].GetAStar() != nil
}

func nodeLocation(msg proto.Message) int32 {
	switch n := msg.(type) {
	case *pganalyze.ResTarget:
		return n.GetLocation()
	case *pganalyze.ColumnRef:
		return n.GetLocation()
	case *pganalyze.FuncCall:
		return n.GetLocation()
	case *pganalyze.A_Expr:
		return n.GetLocation()
	case *pganalyze.TypeCast:
		return n.GetLocation()
	case *pganalyze.CoalesceExpr:
		return n.GetLocation()
	case *pganalyze.CaseExpr:
		return n.GetLocation()
	default:
		return -1
	}
}

func updateStmtOffset(stmt *pganalyze.UpdateStmt, fallback int) int {
	if rel := stmt.GetRelation(); rel != nil && rel.GetLocation() > 0 {
		return int(rel.GetLocation())
	}
	if wc := stmt.GetWithClause(); wc != nil && wc.GetLocation() > 0 {
		return int(wc.GetLocation())
	}
	return fallback
}

func deleteStmtOffset(stmt *pganalyze.DeleteStmt, fallback int) int {
	if rel := stmt.GetRelation(); rel != nil && rel.GetLocation() > 0 {
		return int(rel.GetLocation())
	}
	if wc := stmt.GetWithClause(); wc != nil && wc.GetLocation() > 0 {
		return int(wc.GetLocation())
	}
	return fallback
}

func walkProto(msg proto.Message, visit func(proto.Message) bool) {
	if msg == nil {
		return
	}
	refl := msg.ProtoReflect()
	if !refl.IsValid() {
		return
	}
	if !visit(msg) {
		return
	}

	fields := refl.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if !refl.Has(fd) || fd.Kind() != protoreflect.MessageKind || fd.IsMap() {
			continue
		}
		val := refl.Get(fd)
		if fd.IsList() {
			list := val.List()
			for j := 0; j < list.Len(); j++ {
				walkProto(list.Get(j).Message().Interface(), visit)
			}
			continue
		}
		walkProto(val.Message().Interface(), visit)
	}
}

func collectSQLFiles(roots []string) ([]string, error) {
	seen := make(map[string]struct{})
	var files []string

	for _, root := range roots {
		cleanRoot := filepath.Clean(root)
		info, err := os.Stat(cleanRoot)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", root, err)
		}
		if !info.IsDir() {
			if strings.EqualFold(filepath.Ext(cleanRoot), ".sql") {
				if _, ok := seen[cleanRoot]; !ok {
					seen[cleanRoot] = struct{}{}
					files = append(files, cleanRoot)
				}
			}
			continue
		}

		err = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if path != cleanRoot && shouldSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(d.Name()), ".sql") {
				if _, ok := seen[path]; !ok {
					seen[path] = struct{}{}
					files = append(files, path)
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", root, err)
		}
	}

	slices.Sort(files)
	return files, nil
}

func shouldSkipDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "vendor", "node_modules", "testdata", "bin", "dist":
		return true
	default:
		return false
	}
}

func cursorPosFromError(err error) int {
	if err == nil {
		return 0
	}
	rv := reflect.Indirect(reflect.ValueOf(err))
	if !rv.IsValid() || rv.Kind() != reflect.Struct {
		return 0
	}
	field := rv.FieldByName("Cursorpos")
	if !field.IsValid() || !field.CanInt() {
		return 0
	}
	return int(field.Int())
}

func byteOffsetToLine(src string, offset int) int {
	if offset <= 0 {
		return 1
	}
	if offset > len(src) {
		offset = len(src)
	}
	return 1 + strings.Count(src[:offset], "\n")
}
