package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed web/*
var webFS embed.FS

// go:embed public/*
var publicFS embed.FS

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

var (
	port        = envInt("PORT", 3000)
	dbURL       = os.Getenv("DATABASE_URL")
	authSecret  = os.Getenv("AUTH_SECRET")
	corsOrigins = envComma("CORS_ORIGINS", "")
)

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envComma(key string, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// ---------------------------------------------------------------------------
// Database
// ---------------------------------------------------------------------------

var (
	dbPool   *pgxpool.Pool
	dbMu     sync.Mutex
	dbOnce   sync.Once
	dbInitErr error
)

func initDB() {
	dbOnce.Do(func() {
		dbMu.Lock()
		defer dbMu.Unlock()

		if dbURL == "" {
			dbInitErr = fmt.Errorf("DATABASE_URL not configured")
			return
		}

		poolConfig, err := pgxpool.ParseConfig(dbURL)
		if err != nil {
			dbInitErr = fmt.Errorf("parse DATABASE_URL: %w", err)
			return
		}

		poolConfig.MaxConns = 10
		poolConfig.MinConns = 2
		poolConfig.HealthCheckPeriod = 30 * time.Second

		dbPool, err = pgxpool.NewWithConfig(context.Background(), poolConfig)
		if err != nil {
			dbInitErr = fmt.Errorf("connect database: %w", err)
			return
		}

		if err := dbPool.Ping(ctx); err != nil {
			dbInitErr = fmt.Errorf("ping database: %w", err)
			dbPool.Close()
			dbPool = nil
			return
		}
	})
}

func getDB() (*pgxpool.Pool, error) {
	initDB()
	if dbInitErr != nil {
		return nil, dbInitErr
	}
	return dbPool, nil
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = fmt.Sprintf("%d", time.Now().UnixNano())
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		allowed := false
		for _, o := range strings.Split(corsOrigins, ",") {
			o = strings.TrimSpace(o)
			if o == origin {
				allowed = true
				break
			}
		}

		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------------
// Error responses
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string, requestID string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// ---------------------------------------------------------------------------
// Health endpoints
// ---------------------------------------------------------------------------

func livezHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func healthzHandler(w http.ResponseWriter, r *http.Request) {
	db, err := getDB()
	if err != nil {
		if dbURL == "" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":     "not_configured",
				"error":      "DATABASE_URL not configured",
				"request_id": requestIDFromContext(r),
			})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status":     "unreachable",
			"error":      err.Error(),
			"request_id": requestIDFromContext(r),
		})
		return
	}

	if err := db.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status":     "unreachable",
			"error":      err.Error(),
			"request_id": requestIDFromContext(r),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":     "connected",
		"request_id": requestIDFromContext(r),
	})
}

// ---------------------------------------------------------------------------
// Static file serving
// ---------------------------------------------------------------------------

func serveIndex(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path != "/" && !strings.HasPrefix(path, "/web/") && !strings.HasPrefix(path, "/public/") {
		http.NotFound(w, r)
		return
	}

	if path == "/" {
		f, err := webFS.Open("web/index.html")
		if err != nil {
			http.Error(w, "index not found", http.StatusNotFound)
			return
		}
		defer f.Close()

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.Copy(w, f)
		return
	}

	if strings.HasPrefix(path, "/web/") {
		name := strings.TrimPrefix(path, "/web/")
		f, err := webFS.Open("web/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()

		w.Header().Set("Content-Type", mimeFor(name))
		io.Copy(w, f)
		return
	}

	if strings.HasPrefix(path, "/public/") {
		name := strings.TrimPrefix(path, "/public/")
		f, err := publicFS.Open("public/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()

		w.Header().Set("Content-Type", mimeFor(name))
		io.Copy(w, f)
		return
	}

	http.NotFound(w, r)
}

func mimeFor(name string) string {
	if strings.HasSuffix(name, ".html") {
		return "text/html; charset=utf-8"
	}
	if strings.HasSuffix(name, ".css") {
		return "text/css; charset=utf-8"
	}
	if strings.HasSuffix(name, ".js") {
		return "application/javascript; charset=utf-8"
	}
	if strings.HasSuffix(name, ".json") {
		return "application/json; charset=utf-8"
	}
	return "application/octet-stream"
}

// ---------------------------------------------------------------------------
// API handlers
// ---------------------------------------------------------------------------

func withDB(handler func(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		db, err := getDB()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "Database not available", requestIDFromContext(r))
			return
		}
		handler(w, r, db)
	})
}

func overviewHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	row := db.QueryRow(ctx, "SELECT version()")
	var version string
	if err := row.Scan(&version); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get version", requestIDFromContext(r))
		return
	}

	var schemaCount int
	db.QueryRow(ctx, `
		SELECT COUNT(*) FROM information_schema.schemata
		WHERE schema_name NOT IN ('pg_catalog', 'information_schema')
	`).Scan(&schemaCount)

	var tableCount int
	db.QueryRow(ctx, `
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
		AND table_type = 'BASE TABLE'
	`).Scan(&tableCount)

	var rowEstimate int64
	db.QueryRow(ctx, `
		SELECT COALESCE(SUM(n_live_tup), 0) FROM pg_stat_user_tables
	`).Scan(&rowEstimate)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"version":        version,
		"schema_count":   schemaCount,
		"table_count":    tableCount,
		"row_estimate":   rowEstimate,
		"request_id":     requestIDFromContext(r),
	})
}

func schemasHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	rows, err := db.Query(ctx, `
		SELECT schema_name FROM information_schema.schemata
		WHERE schema_name NOT IN ('pg_catalog', 'information_schema')
		ORDER BY schema_name
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list schemas", requestIDFromContext(r))
		return
	}
	defer rows.Close()

	schemas := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			continue
		}
		schemas = append(schemas, name)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"schemas":      schemas,
		"request_id":   requestIDFromContext(r),
	})
}

func tablesHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	if schema == "" {
		writeError(w, http.StatusBadRequest, "schema parameter required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) {
		writeError(w, http.StatusBadRequest, "Invalid schema name", requestIDFromContext(r))
		return
	}

	rows, err := db.Query(ctx, `
		SELECT table_name, table_schema
		FROM information_schema.tables
		WHERE table_schema = $1
		AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`, schema)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list tables", requestIDFromContext(r))
		return
	}
	defer rows.Close()

	tables := []map[string]string{}
	for rows.Next() {
		var name, tblSchema string
		if err := rows.Scan(&name, &tblSchema); err != nil {
			continue
		}
		tables = append(tables, map[string]string{
			"name":     name,
			"schema":   tblSchema,
		})
	}

	for i := range tables {
		var estimate, size int64
		db.QueryRow(ctx, `
			SELECT COALESCE(n_live_tup, 0), COALESCE(pg_total_relation_size($1 || '.' || $2::text), 0)
		`, tables[i]["schema"], tables[i]["name"]).Scan(&estimate, &size)
		tables[i]["estimate_rows"] = strconv.FormatInt(estimate, 10)
		tables[i]["size_bytes"] = strconv.FormatInt(size, 10)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"tables":    tables,
		"schema":    schema,
		"request_id": requestIDFromContext(r),
	})
}

func tableHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")

	if schema == "" || table == "" {
		writeError(w, http.StatusBadRequest, "schema and table parameters required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) || !isValidIdentifier(table) {
		writeError(w, http.StatusBadRequest, "Invalid schema or table name", requestIDFromContext(r))
		return
	}

	rows, err := db.Query(ctx, `
		SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position
	`, schema, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get column metadata", requestIDFromContext(r))
		return
	}
	defer rows.Close()

	columns := []map[string]interface{}{}
	for rows.Next() {
		var name, dataType, isNullable, defaultVal string
		if err := rows.Scan(&name, &dataType, &isNullable, &defaultVal); err != nil {
			continue
		}
		columns = append(columns, map[string]interface{}{
			"name":        name,
			"data_type":   dataType,
			"is_nullable": isNullable == "YES",
			"default":     defaultVal,
		})
	}

	pkRows, err := db.Query(ctx, `
		SELECT kcu.column_name, kcu.ordinal_position
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		ON tc.constraint_name = kcu.constraint_name
		AND tc.table_schema = kcu.table_schema
		WHERE tc.table_schema = $1 AND tc.table_name = $2
		AND tc.constraint_type = 'PRIMARY KEY'
		ORDER BY kcu.ordinal_position
	`, schema, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get primary key", requestIDFromContext(r))
		return
	}
	defer pkRows.Close()

	pkColumns := []string{}
	for pkRows.Next() {
		var col string
		var pos int
		if err := pkRows.Scan(&col, &pos); err != nil {
			continue
		}
		pkColumns = append(pkColumns, col)
	}

	hasPK := len(pkColumns) > 0

	var rowCount int64
	db.QueryRow(ctx, `
		SELECT COALESCE(n_live_tup, 0) FROM pg_stat_user_tables
		WHERE schemaname = $1 AND relname = $2
	`, schema, table).Scan(&rowCount)

	var sizeBytes int64
	db.QueryRow(ctx, `
		SELECT COALESCE(pg_total_relation_size($1 || '.' || $2::text), 0)
	`, schema, table).Scan(&sizeBytes)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"schema":           schema,
		"table":            table,
		"columns":          columns,
		"primary_key":      pkColumns,
		"has_primary_key":  hasPK,
		"row_count":        rowCount,
		"size_bytes":       sizeBytes,
		"request_id":       requestIDFromContext(r),
	})
}

// ---------------------------------------------------------------------------
// Rows CRUD
// ---------------------------------------------------------------------------

func rowsListHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")
	search := r.URL.Query().Get("search")
	filterCol := r.URL.Query().Get("filter_column")
	filterVal := r.URL.Query().Get("filter_value")
	pageStr := r.URL.Query().Get("page")
	pageSizeStr := r.URL.Query().Get("page_size")

	if schema == "" || table == "" {
		writeError(w, http.StatusBadRequest, "schema and table required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) || !isValidIdentifier(table) {
		writeError(w, http.StatusBadRequest, "Invalid schema or table name", requestIDFromContext(r))
		return
	}

	cols, err := getColumns(db, schema, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), requestIDFromContext(r))
		return
	}
	if len(cols) == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"columns":   []string{},
			"rows":      []map[string]interface{}{},
			"total":     0,
			"page":      1,
			"page_size": 100,
			"request_id": requestIDFromContext(r),
		})
		return
	}

	page := 1
	if p := parseIntOrZero(pageStr); p > 0 {
		page = p
	}

	pageSize := 100
	if ps := parseIntOrZero(pageSizeStr); ps > 0 && ps <= 500 {
		pageSize = ps
	}

	whereClauses := []string{}
	args := []interface{}{}
	argPos := 1

	if search != "" {
		for _, col := range cols {
			colName, _ := col["name"].(string)
			if !isValidIdentifier(colName) {
				continue
			}
			whereClauses = append(whereClauses, fmt.Sprintf("(LOWER(%s) LIKE LOWER($%d))", quoteIdentifier(colName), argPos))
			args = append(args, "%"+search+"%")
			argPos++
		}
	}

	if filterCol != "" && filterVal != "" {
		if isValidIdentifier(filterCol) {
			whereClauses = append(whereClauses, fmt.Sprintf("%s = $%d", quoteIdentifier(filterCol), argPos))
			args = append(args, filterVal)
			argPos++
		}
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " OR ")
	}

	var total int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM %s.%s %s", quoteIdentifier(schema), quoteIdentifier(table), whereSQL)
	db.QueryRow(ctx, countSQL, args...).Scan(&total)

	offset := (page - 1) * pageSize
	rowSQL := fmt.Sprintf("SELECT * FROM %s.%s %s LIMIT $%d OFFSET $%d",
		quoteIdentifier(schema), quoteIdentifier(table), whereSQL, argPos, argPos+1)
	args = append(args, pageSize, offset)

	rows, err := db.Query(ctx, rowSQL, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch rows", requestIDFromContext(r))
		return
	}
	defer rows.Close()

	rowsData := []map[string]interface{}{}
	colsList := []string{}
	for rows.Next() {
		values := rows.RawValues()
		if len(values) == 0 {
			continue
		}
		if len(rowsData) == 0 {
			for _, col := range rows.FieldDescriptions() {
				colsList = append(colsList, col.Name)
			}
		}
		row := make(map[string]interface{})
		for i, val := range values {
			if i < len(colsList) {
				row[colsList[i]] = val
			}
		}
		rowsData = append(rowsData, row)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"columns":   colsList,
		"rows":      rowsData,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
		"request_id": requestIDFromContext(r),
	})
}

func insertRowHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")

	if schema == "" || table == "" {
		writeError(w, http.StatusBadRequest, "schema and table required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) || !isValidIdentifier(table) {
		writeError(w, http.StatusBadRequest, "Invalid schema or table name", requestIDFromContext(r))
		return
	}

	var input map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body", requestIDFromContext(r))
		return
	}

	cols, err := getColumns(db, schema, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), requestIDFromContext(r))
		return
	}

	pkCols, hasPK := getPKColumns(db, schema, table)
	if !hasPK {
		writeError(w, http.StatusBadRequest, "Table has no primary key", requestIDFromContext(r))
		return
	}

	colNames := []string{}
	values := []interface{}{}
	argPos := 1

	for _, col := range cols {
		colName, _ := col["name"].(string)
		if !isValidIdentifier(colName) {
			continue
		}

		isPK := false
		for _, pk := range pkCols {
			if pk == colName {
				isPK = true
				break
			}
		}
		if isPK {
			continue
		}

		val, exists := input[colName]
		if !exists || val == nil {
			colInfo, _ := findColumn(cols, colName)
			if colInfo != nil {
				if defaultVal, ok := colInfo["default"].(string); ok && defaultVal != "" {
					continue
				}
				if nullable, ok := colInfo["is_nullable"].(bool); ok && nullable {
					continue
				}
			}
			writeError(w, http.StatusBadRequest, fmt.Sprintf("Missing value for column: %s", colName), requestIDFromContext(r))
			return
		}

		colNames = append(colNames, quoteIdentifier(colName))
		values = append(values, val)
		argPos++
	}

	if len(colNames) == 0 {
		writeError(w, http.StatusBadRequest, "No columns to insert", requestIDFromContext(r))
		return
	}

	sql := fmt.Sprintf("INSERT INTO %s.%s (%s) VALUES (%s) RETURNING *",
		quoteIdentifier(schema), quoteIdentifier(table),
		strings.Join(colNames, ", "),
		placeholderList(len(values)))

	rows, err := db.Query(ctx, sql, values...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Insert failed: %v", err), requestIDFromContext(r))
		return
	}
	defer rows.Close()

	if !rows.Next() {
		writeError(w, http.StatusInternalServerError, "Insert returned no rows", requestIDFromContext(r))
		return
	}

	result := make(map[string]interface{})
	fields := rows.FieldDescriptions()
	valuesList := rows.RawValues()
	for i, val := range valuesList {
		if i < len(fields) {
			result[fields[i].Name] = val
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"row":        result,
		"request_id": requestIDFromContext(r),
	})
}

func updateRowHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")

	if schema == "" || table == "" {
		writeError(w, http.StatusBadRequest, "schema and table required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) || !isValidIdentifier(table) {
		writeError(w, http.StatusBadRequest, "Invalid schema or table name", requestIDFromContext(r))
		return
	}

	var input map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body", requestIDFromContext(r))
		return
	}

	cols, err := getColumns(db, schema, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), requestIDFromContext(r))
		return
	}

	pkCols, hasPK := getPKColumns(db, schema, table)
	if !hasPK {
		writeError(w, http.StatusBadRequest, "Table has no primary key", requestIDFromContext(r))
		return
	}

	for _, pk := range pkCols {
		if _, exists := input[pk]; !exists {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("Missing primary key value: %s", pk), requestIDFromContext(r))
			return
		}
	}

	setClauses := []string{}
	args := []interface{}{}
	argPos := 1

	for _, col := range cols {
		colName, _ := col["name"].(string)
		if !isValidIdentifier(colName) {
			continue
		}

		isPK := false
		for _, pk := range pkCols {
			if pk == colName {
				isPK = true
				break
			}
		}
		if isPK {
			continue
		}

		val, exists := input[colName]
		if !exists {
			continue
		}

		setClauses = append(setClauses, fmt.Sprintf("%s = $%d", quoteIdentifier(colName), argPos))
		args = append(args, val)
		argPos++
	}

	if len(setClauses) == 0 {
		writeError(w, http.StatusBadRequest, "No columns to update", requestIDFromContext(r))
		return
	}

	whereClauses := []string{}
	for _, pk := range pkCols {
		whereClauses = append(whereClauses, fmt.Sprintf("%s = $%d", quoteIdentifier(pk), argPos))
		args = append(args, input[pk])
		argPos++
	}

	sql := fmt.Sprintf("UPDATE %s.%s SET %s WHERE %s RETURNING *",
		quoteIdentifier(schema), quoteIdentifier(table),
		strings.Join(setClauses, ", "),
		strings.Join(whereClauses, " AND "))

	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Update failed: %v", err), requestIDFromContext(r))
		return
	}
	defer rows.Close()

	if !rows.Next() {
		writeError(w, http.StatusNotFound, "Row not found or no changes", requestIDFromContext(r))
		return
	}

	result := make(map[string]interface{})
	fields := rows.FieldDescriptions()
	valuesList := rows.RawValues()
	for i, val := range valuesList {
		if i < len(fields) {
			result[fields[i].Name] = val
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"row":        result,
		"request_id": requestIDFromContext(r),
	})
}

func deleteRowHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")

	if schema == "" || table == "" {
		writeError(w, http.StatusBadRequest, "schema and table required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) || !isValidIdentifier(table) {
		writeError(w, http.StatusBadRequest, "Invalid schema or table name", requestIDFromContext(r))
		return
	}

	var input map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body", requestIDFromContext(r))
		return
	}

	pkCols, hasPK := getPKColumns(db, schema, table)
	if !hasPK {
		writeError(w, http.StatusBadRequest, "Table has no primary key", requestIDFromContext(r))
		return
	}

	for _, pk := range pkCols {
		if _, exists := input[pk]; !exists {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("Missing primary key value: %s", pk), requestIDFromContext(r))
			return
		}
	}

	whereClauses := []string{}
	args := []interface{}{}
	argPos := 1

	for _, pk := range pkCols {
		whereClauses = append(whereClauses, fmt.Sprintf("%s = $%d", quoteIdentifier(pk), argPos))
		args = append(args, input[pk])
		argPos++
	}

	sql := fmt.Sprintf("DELETE FROM %s.%s WHERE %s",
		quoteIdentifier(schema), quoteIdentifier(table),
		strings.Join(whereClauses, " AND "))

	result, err := db.Exec(ctx, sql, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Delete failed: %v", err), requestIDFromContext(r))
		return
	}

	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Row not found", requestIDFromContext(r))
		return
	}

	if result.RowsAffected() > 1 {
		writeError(w, http.StatusInternalServerError, "Delete affected more than one row", requestIDFromContext(r))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"deleted":    result.RowsAffected(),
		"request_id": requestIDFromContext(r),
	})
}

// ---------------------------------------------------------------------------
// Export CSV
// ---------------------------------------------------------------------------

func exportHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")
	search := r.URL.Query().Get("search")
	pageSizeStr := r.URL.Query().Get("page_size")

	if schema == "" || table == "" {
		writeError(w, http.StatusBadRequest, "schema and table required", requestIDFromContext(r))
		return
	}

	if !isValidIdentifier(schema) || !isValidIdentifier(table) {
		writeError(w, http.StatusBadRequest, "Invalid schema or table name", requestIDFromContext(r))
		return
	}

	cols, err := getColumns(db, schema, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), requestIDFromContext(r))
		return
	}
	if len(cols) == 0 {
		writeError(w, http.StatusBadRequest, "Table has no columns", requestIDFromContext(r))
		return
	}

	for _, col := range cols {
		colName, _ := col["name"].(string)
		if !isValidIdentifier(colName) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid column name: %s", colName), requestIDFromContext(r))
			return
		}
	}

	maxRows := 10000
	if ps := parseIntOrZero(pageSizeStr); ps > 0 && ps <= 50000 {
		maxRows = ps
	}

	whereClauses := []string{}
	args := []interface{}{}
	argPos := 1

	if search != "" {
		for _, col := range cols {
			colName, _ := col["name"].(string)
			if !isValidIdentifier(colName) {
				continue
			}
			whereClauses = append(whereClauses, fmt.Sprintf("(LOWER(%s) LIKE LOWER($%d))", quoteIdentifier(colName), argPos))
			args = append(args, "%"+search+"%")
			argPos++
		}
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " OR ")
	}

	rowSQL := fmt.Sprintf("SELECT * FROM %s.%s %s LIMIT $%d",
		quoteIdentifier(schema), quoteIdentifier(table), whereSQL, argPos)
	args = append(args, maxRows)

	rows, err := db.Query(ctx, rowSQL, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch rows for export", requestIDFromContext(r))
		return
	}
	defer rows.Close()

	var buf strings.Builder
	for _, col := range cols {
		if colName, ok := col["name"].(string); ok {
			if buf.Len() > 0 {
				buf.WriteString(",")
			}
			buf.WriteString(escapeCSV(colName))
		}
	}
	buf.WriteString("\n")

	count := 0
	for rows.Next() {
		values := rows.RawValues()
		for i, val := range values {
			if i > 0 {
				buf.WriteString(",")
			}
			if val == nil {
				buf.WriteString("")
			} else {
				buf.WriteString(escapeCSV(fmt.Sprintf("%v", val)))
			}
		}
		buf.WriteString("\n")
		count++
	}

	if count == 0 {
		writeError(w, http.StatusBadRequest, "No rows to export", requestIDFromContext(r))
		return
	}

	filename := sanitizeFilename(fmt.Sprintf("%s_%s.csv", schema, table))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(buf.String()))
}

func escapeCSV(s string) string {
	s = strings.ReplaceAll(s, "\"", "\"\"")
	if strings.ContainsAny(s, ",\"\n\r") {
		s = "\"" + s + "\""
	}
	return s
}

func sanitizeFilename(name string) string {
	var sb strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			sb.WriteRune(r)
		}
	}
	if sb.Len() == 0 {
		return "export.csv"
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// Query Console
// ---------------------------------------------------------------------------

func queryHandler(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	var input struct {
		Query string `json:"query"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body", requestIDFromContext(r))
		return
	}

	query := strings.TrimSpace(input.Query)
	if query == "" {
		writeError(w, http.StatusBadRequest, "Query is empty", requestIDFromContext(r))
		return
	}

	if len(query) > 10000 {
		writeError(w, http.StatusBadRequest, "Query too long (max 10000 characters)", requestIDFromContext(r))
		return
	}

	if strings.Contains(query, ";") {
		trimmed := strings.TrimSpace(query)
		if strings.Count(trimmed, ";") > 1 || (len(trimmed) > 0 && trimmed[len(trimmed)-1] != ';') {
			writeError(w, http.StatusBadRequest, "Multiple statements not allowed", requestIDFromContext(r))
			return
		}
	}

	upper := strings.ToUpper(strings.TrimSpace(query))

	blocked := []string{
		"INSERT", "UPDATE", "DELETE", "DROP", "ALTER", "TRUNCATE",
		"CREATE", "REPLACE", "GRANT", "REVOKE", "VACUUM", "ANALYZE",
	}
	for _, keyword := range blocked {
		if strings.Contains(upper, keyword) {
			writeError(w, http.StatusForbidden, fmt.Sprintf("Query type '%s' not allowed", keyword), requestIDFromContext(r))
			return
		}
	}

	if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") && !strings.HasPrefix(upper, "EXPLAIN") {
		writeError(w, http.StatusForbidden, "Only SELECT, WITH, and EXPLAIN queries allowed", requestIDFromContext(r))
		return
	}

	tx, err := db.BeginTx(ctx, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to begin transaction", requestIDFromContext(r))
		return
	}
	defer tx.Rollback(ctx)

	limitedQuery := limitQuery(query, 10000)
	rows, err := tx.Query(ctx, limitedQuery)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Query failed: %v", err), requestIDFromContext(r))
		return
	}
	defer rows.Close()

	columns := []string{}
	for _, fd := range rows.FieldDescriptions() {
		columns = append(columns, fd.Name)
	}

	rowsData := []map[string]interface{}{}
	for rows.Next() {
		vals := rows.RawValues()
		row := make(map[string]interface{})
		for i, v := range vals {
			if i < len(columns) {
				row[columns[i]] = v
			}
		}
		rowsData = append(rowsData, row)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"columns":    columns,
		"rows":       rowsData,
		"row_count":  len(rowsData),
		"request_id": requestIDFromContext(r),
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func getColumns(db *pgxpool.Pool, schema, table string) ([]map[string]interface{}, error) {
	rows, err := db.Query(ctx, `
		SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position
	`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []map[string]interface{}
	for rows.Next() {
		var name, dataType, isNullable, defaultVal string
		if err := rows.Scan(&name, &dataType, &isNullable, &defaultVal); err != nil {
			continue
		}
		cols = append(cols, map[string]interface{}{
			"name":        name,
			"data_type":   dataType,
			"is_nullable": isNullable == "YES",
			"default":     defaultVal,
		})
	}
	return cols, nil
}

func getPKColumns(db *pgxpool.Pool, schema, table string) ([]string, bool) {
	rows, err := db.Query(ctx, `
		SELECT kcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		ON tc.constraint_name = kcu.constraint_name
		AND tc.table_schema = kcu.table_schema
		WHERE tc.table_schema = $1 AND tc.table_name = $2
		AND tc.constraint_type = 'PRIMARY KEY'
		ORDER BY kcu.ordinal_position
	`, schema, table)
	if err != nil {
		return nil, false
	}
	defer rows.Close()

	var pk []string
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err != nil {
			continue
		}
		pk = append(pk, col)
	}
	return pk, len(pk) > 0
}

func findColumn(cols []map[string]interface{}, name string) (map[string]interface{}, bool) {
	for _, c := range cols {
		if colName, ok := c["name"].(string); ok && colName == name {
			return c, true
		}
	}
	return nil, false
}

func placeholderList(n int) string {
	if n == 0 {
		return ""
	}
	parts := make([]string, n)
	for i := 0; i < n; i++ {
		parts[i] = fmt.Sprintf("$%d", i+1)
	}
	return strings.Join(parts, ", ")
}

func limitQuery(query string, maxRows int) string {
	upper := strings.ToUpper(query)
	if strings.HasPrefix(upper, "EXPLAIN") {
		return query
	}
	if strings.Contains(upper, "LIMIT") {
		return query
	}
	return query + fmt.Sprintf(" LIMIT %d", maxRows)
}

func requestIDFromContext(r *http.Request) string {
	if rid := r.Header.Get("X-Request-ID"); rid != "" {
		return rid
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// ---------------------------------------------------------------------------
// Identifier validation
// ---------------------------------------------------------------------------

func isValidIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_') {
				return false
			}
		} else {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
				return false
			}
		}
	}
	return true
}

func quoteIdentifier(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// ---------------------------------------------------------------------------
// Context
// ---------------------------------------------------------------------------

var ctx = context.Background()

// ---------------------------------------------------------------------------
// Main
// ---------------------------------------------------------------------------

func main() {
	if f, err := os.Open(".env"); err == nil {
		defer f.Close()
		data, _ := io.ReadAll(f)
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				os.Setenv(parts[0], parts[1])
			}
		}
	}

	initDB()
	if dbInitErr != nil {
		log.Printf("Warning: Database not available: %v", dbInitErr)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/livez", livezHandler)
	mux.HandleFunc("/healthz", healthzHandler)

	mux.Handle("/api/overview", withDB(overviewHandler))
	mux.Handle("/api/schemas", withDB(schemasHandler))
	mux.Handle("/api/tables", withDB(tablesHandler))
	mux.Handle("/api/table", withDB(tableHandler))
	mux.Handle("/api/rows", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			withDB(rowsListHandler).ServeHTTP(w, r)
		case "POST":
			withDB(insertRowHandler).ServeHTTP(w, r)
		case "PUT":
			withDB(updateRowHandler).ServeHTTP(w, r)
		case "DELETE":
			withDB(deleteRowHandler).ServeHTTP(w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "Method not allowed", requestIDFromContext(r))
		}
	}))
	mux.Handle("/api/export", withDB(exportHandler))
	mux.Handle("/api/query", withDB(queryHandler))

	mux.HandleFunc("/", serveIndex)
	mux.HandleFunc("/manus-routes.json", func(w http.ResponseWriter, r *http.Request) {
		f, err := webFS.Open("web/manus-routes.json")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		io.Copy(w, f)
	})

	final := requestID(corsMiddleware(mux))

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	log.Printf("NeonOps starting on %s", addr)
	if dbURL != "" {
		log.Printf("Database: configured (not exposed to clients)")
	} else {
		log.Printf("Database: not configured")
	}

	if err := http.ListenAndServe(addr, final); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func parseIntOrZero(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
