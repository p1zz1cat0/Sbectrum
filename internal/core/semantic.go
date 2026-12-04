package core

// Semantic search: an embedding index over scanned source files and `where`.
// The index is machine-local state under .sbectrum/index/ and stays out of git.
// The spec and replay evidence for constants live in docs/SEMANTIC.md.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	chunkMaxLines = 120
	chunkMaxBytes = 6000
	chunkOverlap  = 20
	embedBatch    = 64
	chunksPerFile = 3
	judgeWorkers  = 3
	judgeBudget   = 24000 // Limit state bytes for a 32k-token context.
	docLimit      = 4000  // Reserve doc bytes; source keeps the remaining judgeBudget.
	userAgent     = "sbec-semantic/1"
)

var (
	errNoIndex    = errors.New("no semantic index; run: sbec index build")
	keyEnvPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// sbec:section BEGIN Configuration

// Endpoint defines one remote model. KeyEnv names an environment variable;
// configuration never stores the key value.
type Endpoint struct {
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	KeyEnv   string `json:"key_env"`
}

type JudgeConfig struct {
	Enabled bool `json:"enabled"`
	Endpoint
}

// SemanticConfig maps to "semantic" in ~/.sbectrum/config.toml.
// Missing keys keep their default values.
type SemanticConfig struct {
	UpdateOnSync bool        `json:"update_on_sync"`
	Embedding    Endpoint    `json:"embedding"`
	Judge        JudgeConfig `json:"judge"`
	Depth        int         `json:"depth"`
	MinDepth     int         `json:"min_depth"`
	GapMin       float64     `json:"gap_min"`
	Adaptive     bool        `json:"adaptive"`
	Top          int         `json:"top"`
}

type KeyStatus struct {
	Env    string `json:"env"`
	Source string `json:"source"`
}

func DefaultSemanticConfig() SemanticConfig {
	return SemanticConfig{
		Embedding: Endpoint{KeyEnv: "SBEC_EMBEDDING_API_KEY"},
		Judge: JudgeConfig{Enabled: true, Endpoint: Endpoint{
			KeyEnv: "SBEC_JUDGE_API_KEY"}},
		Depth:    40,
		MinDepth: 5,
		GapMin:   0.02,
		Adaptive: true,
		Top:      5,
	}
}

func LoadSemantic(root string) (SemanticConfig, error) {
	config := DefaultSemanticConfig()
	raw, err := readGlobalConfigMap()
	if err != nil {
		return config, err
	}
	if value, ok := raw["semantic"]; ok {
		// Decode onto defaults so omitted keys stay unchanged.
		if err := decodeConfigValues(value, &config); err != nil {
			return config, fmt.Errorf("invalid config.toml: semantic: %w", err)
		}
	}
	if config.Depth < 1 || config.MinDepth < 1 || config.Top < 1 || config.Top > 50 {
		return config, errors.New("invalid config.toml: semantic.depth and semantic.min_depth must be ≥ 1, semantic.top 1–50")
	}
	for _, endpoint := range []Endpoint{config.Embedding, config.Judge.Endpoint} {
		if err := validateEndpoint(endpoint); err != nil {
			return config, err
		}
	}
	return config, nil
}

func validateEndpoint(endpoint Endpoint) error {
	parsed, err := url.Parse(endpoint.Endpoint)
	if endpoint.Endpoint != "" && (err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.Fragment != "") {
		return errors.New("semantic endpoint must be an HTTP(S) URL without credentials or fragment")
	}
	if endpoint.Model != "" && strings.TrimSpace(endpoint.Model) == "" {
		return errors.New("semantic model must not be blank")
	}
	if !keyEnvPattern.MatchString(endpoint.KeyEnv) {
		return errors.New("semantic key_env must be an environment variable name")
	}
	return nil
}

func (endpoint Endpoint) requireConfigured(which string) error {
	if endpoint.Endpoint == "" {
		return fmt.Errorf("missing %s endpoint; run: sbec index configure %s --endpoint URL", which, which)
	}
	if strings.TrimSpace(endpoint.Model) == "" {
		return fmt.Errorf("missing %s model; run: sbec index configure %s --model NAME", which, which)
	}
	return nil
}

func keyEndpoint(semantic SemanticConfig, which string) (Endpoint, error) {
	switch which {
	case "embedding":
		return semantic.Embedding, nil
	case "judge":
		return semantic.Judge.Endpoint, nil
	}
	return Endpoint{}, fmt.Errorf("unknown key %q: use embedding or judge", which)
}

func updateGlobalTable(keys []string, mutate func(map[string]any)) error {
	raw, err := readGlobalConfigMap()
	if err != nil {
		return err
	}
	table := raw
	for _, key := range keys {
		if table[key] == nil {
			table[key] = map[string]any{}
		}
		next, ok := table[key].(map[string]any)
		if !ok {
			return fmt.Errorf("invalid config.toml: %s must be a table", key)
		}
		table = next
	}
	mutate(table)
	return writeGlobalConfigMap(raw)
}

// SetEndpoint changes one service and keeps all other configuration keys.
func SetEndpoint(root, which string, endpoint, model, keyEnv *string) (Endpoint, error) {
	config, err := LoadSemantic(root)
	if err != nil {
		return Endpoint{}, err
	}
	next, err := keyEndpoint(config, which)
	if err != nil {
		return Endpoint{}, err
	}
	for _, patch := range []struct {
		src, dst *string
	}{{endpoint, &next.Endpoint}, {model, &next.Model}, {keyEnv, &next.KeyEnv}} {
		if patch.src != nil {
			*patch.dst = strings.TrimSpace(*patch.src)
		}
	}
	if err := validateEndpoint(next); err != nil {
		return Endpoint{}, err
	}
	if endpoint == nil && model == nil && keyEnv == nil {
		return next, nil
	}
	if err := updateGlobalTable([]string{"semantic", which}, func(m map[string]any) {
		m["endpoint"], m["model"], m["key_env"] = next.Endpoint, next.Model, next.KeyEnv
	}); err != nil {
		return Endpoint{}, err
	}
	return next, nil
}

// SetIndexSync sets incremental sync updates for all indexed repositories.
func SetIndexSync(root string, enabled bool) error {
	return updateGlobalTable([]string{"semantic"}, func(m map[string]any) { m["update_on_sync"] = enabled })
}

// SetJudge enables or disables the judge in global config.toml.
func SetJudge(root string, enabled bool) error {
	return updateGlobalTable([]string{"semantic", "judge"}, func(m map[string]any) { m["enabled"] = enabled })
}

// updateIndexOnSync updates an existing compatible index when enabled.
func updateIndexOnSync(root string) (*IndexReport, error) {
	raw, err := readGlobalConfigMap()
	if err != nil {
		return nil, err
	}
	semantic, _ := raw["semantic"].(map[string]any)
	if semantic["update_on_sync"] != true {
		return nil, nil
	}
	status, err := GetIndexStatus(root)
	if err != nil || !status.Indexed || len(status.StaleFiles) == 0 && !status.RebuildRequired {
		return nil, err
	}
	if status.RebuildRequired {
		return nil, errors.New("index needs rebuilding; run: sbec index build")
	}
	report, err := UpdateIndex(root, false, nil)
	if err != nil {
		return nil, err
	}
	return &report, nil
}

// sbec:section END Configuration

// sbec:section BEGIN Index Storage

type Chunk struct {
	Path  string `json:"path"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

type chunking struct {
	MaxLines int    `json:"max_lines"`
	MaxBytes int    `json:"max_bytes"`
	Overlap  int    `json:"overlap"`
	Prefix   string `json:"prefix"` // Prefix added before each chunk for embedding.
}

var currentChunking = chunking{MaxLines: chunkMaxLines, MaxBytes: chunkMaxBytes, Overlap: chunkOverlap, Prefix: "path+overview"}

// indexMeta omits timestamps so two builds of the same tree match byte for byte.
type indexMeta struct {
	Endpoint string            `json:"endpoint"`
	Model    string            `json:"model"`
	Dims     int               `json:"dims"`
	Chunking chunking          `json:"chunking"`
	Files    map[string]string `json:"files"`
}

func (m indexMeta) compatible(ep Endpoint) bool {
	return m.Endpoint == ep.Endpoint && m.Model == ep.Model && m.Chunking == currentChunking
}

type semanticIndex struct {
	meta   indexMeta
	chunks []Chunk
	vecs   []float32 // len(chunks) rows of meta.Dims, row-major
}

func (index semanticIndex) row(i int) []float32 {
	return index.vecs[i*index.meta.Dims : (i+1)*index.meta.Dims]
}

func indexPath(root, name string) string {
	return filepath.Join(root, DotDir, "index", name)
}

func loadIndex(root string) (semanticIndex, error) {
	var index semanticIndex
	metaData, err := os.ReadFile(indexPath(root, "meta.json"))
	if errors.Is(err, os.ErrNotExist) {
		return index, errNoIndex
	}
	if err != nil {
		return index, err
	}
	corrupt := func(err error) (semanticIndex, error) {
		return semanticIndex{}, fmt.Errorf("semantic index is corrupt (%v); run: sbec index build", err)
	}
	if err := json.Unmarshal(metaData, &index.meta); err != nil {
		return corrupt(err)
	}
	if data, err := os.ReadFile(indexPath(root, "chunks.json")); err != nil {
		return corrupt(err)
	} else if err := json.Unmarshal(data, &index.chunks); err != nil {
		return corrupt(err)
	}
	embData, err := os.ReadFile(indexPath(root, "emb.npy"))
	if err != nil {
		return corrupt(err)
	}
	rows, dims, vecs, err := decodeNpy(embData)
	if err != nil {
		return corrupt(err)
	}
	if rows != len(index.chunks) || (rows > 0 && dims != index.meta.Dims) {
		return corrupt(fmt.Errorf("%d vectors × %d for %d chunks × %d", rows, dims, len(index.chunks), index.meta.Dims))
	}
	index.vecs = vecs
	return index, nil
}

func saveIndex(root string, index semanticIndex) error {
	if err := os.MkdirAll(filepath.Join(root, DotDir, "index"), 0o755); err != nil {
		return err
	}
	chunks, err := json.Marshal(index.chunks)
	if err != nil {
		return err
	}
	meta, err := json.MarshalIndent(index.meta, "", "  ")
	if err != nil {
		return err
	}
	// Write meta last so a crash between writes reads as corrupt.
	if err := writeAtomic(indexPath(root, "emb.npy"), encodeNpy(len(index.chunks), index.meta.Dims, index.vecs)); err != nil {
		return err
	}
	if err := writeAtomic(indexPath(root, "chunks.json"), chunks); err != nil {
		return err
	}
	return writeAtomic(indexPath(root, "meta.json"), append(meta, '\n'))
}

// encodeNpy writes a little-endian float32 matrix in NumPy .npy v1.0 format.
func encodeNpy(rows, dims int, vecs []float32) []byte {
	header := fmt.Sprintf("{'descr': '<f4', 'fortran_order': False, 'shape': (%d, %d), }", rows, dims)
	// Pad magic (6) + version (2) + length (2) + header + "\n" to a multiple of 64.
	pad := (64 - (10+len(header)+1)%64) % 64
	header += strings.Repeat(" ", pad) + "\n"
	var buffer bytes.Buffer
	buffer.WriteString("\x93NUMPY\x01\x00")
	binary.Write(&buffer, binary.LittleEndian, uint16(len(header)))
	buffer.WriteString(header)
	binary.Write(&buffer, binary.LittleEndian, vecs)
	return buffer.Bytes()
}

func decodeNpy(data []byte) (rows, dims int, vecs []float32, err error) {
	if len(data) < 10 || string(data[:8]) != "\x93NUMPY\x01\x00" {
		return 0, 0, nil, errors.New("emb.npy: not a NumPy v1.0 file")
	}
	end := 10 + int(binary.LittleEndian.Uint16(data[8:10]))
	if end > len(data) {
		return 0, 0, nil, errors.New("emb.npy: truncated header")
	}
	header := string(data[10:end])
	if !strings.Contains(header, "'<f4'") {
		return 0, 0, nil, errors.New("emb.npy: dtype is not little-endian float32")
	}
	_, shape, ok := strings.Cut(header, "'shape': (")
	if !ok {
		return 0, 0, nil, errors.New("emb.npy: missing shape")
	}
	if _, err := fmt.Sscanf(shape, "%d, %d)", &rows, &dims); err != nil {
		return 0, 0, nil, fmt.Errorf("emb.npy: shape: %w", err)
	}
	if rows < 0 || dims < 0 || int64(rows)*int64(dims)*4 > int64(len(data)-end) {
		return 0, 0, nil, errors.New("emb.npy: invalid shape or truncated data")
	}
	vecs = make([]float32, rows*dims)
	if err := binary.Read(bytes.NewReader(data[end:]), binary.LittleEndian, vecs); err != nil {
		return 0, 0, nil, fmt.Errorf("emb.npy: data: %w", err)
	}
	return rows, dims, vecs, nil
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// sbec:section END Index Storage

// sbec:section BEGIN Chunking & HTTP Client

// chunkFile splits a file into overlapping line windows.
// Lines longer than chunkMaxBytes split into byte pieces with the same line number.
func chunkFile(path string, data []byte) []Chunk {
	type line struct {
		number int
		text   string
	}
	var lines []line
	for i, text := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		text = strings.TrimSuffix(text, "\r")
		for len(text) > chunkMaxBytes {
			lines = append(lines, line{i + 1, strings.ToValidUTF8(text[:chunkMaxBytes], "\uFFFD")})
			text = text[chunkMaxBytes:]
		}
		lines = append(lines, line{i + 1, strings.ToValidUTF8(text, "\uFFFD")})
	}
	var chunks []Chunk
	for i := 0; i < len(lines); {
		j, size := i, 0
		var parts []string
		for j < len(lines) && j-i < chunkMaxLines && (j == i || size < chunkMaxBytes) {
			parts = append(parts, lines[j].text)
			size += len(lines[j].text) + 1
			j++
		}
		if text := strings.Join(parts, "\n"); strings.TrimSpace(text) != "" {
			chunks = append(chunks, Chunk{Path: path, Start: lines[i].number, End: lines[j-1].number, Text: text})
		}
		if j >= len(lines) {
			break
		}
		i = max(j-chunkOverlap, i+1)
	}
	return chunks
}

// postJSON sends one JSON request and retries transient errors.
// A 429 response with retry-after above two minutes fails immediately.
func postJSON(ctx context.Context, target, key string, payload, out any, timeout time.Duration) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var last error
	for attempt := range 5 {
		reqCtx, cancel := context.WithTimeout(ctx, timeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, target, bytes.NewReader(body))
		if err != nil {
			cancel()
			return err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		// Set an explicit User-Agent because some proxies reject default agents.
		req.Header.Set("User-Agent", userAgent)
		resp, err := http.DefaultClient.Do(req)
		var data []byte
		if err == nil {
			data, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
		cancel()
		var wait time.Duration
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			last, wait = err, 3*time.Second
		} else if resp.StatusCode/100 == 2 {
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("%s: unreadable response: %w", target, err)
			}
			return nil
		} else {
			last = fmt.Errorf("%s: HTTP %d: %s", target, resp.StatusCode, strings.ToValidUTF8(string(data[:min(len(data), 200)]), ""))
			switch {
			case resp.StatusCode == http.StatusTooManyRequests:
				if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 120 {
					return fmt.Errorf("%s: quota exhausted (retry-after %ds)", target, seconds)
				}
				wait = 15 * time.Second
			case resp.StatusCode >= 500:
				wait = time.Duration(5*(attempt+1)) * time.Second
			default:
				return last
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return fmt.Errorf("retries exhausted: %w", last)
}

func embed(ctx context.Context, endpoint Endpoint, key string, texts []string, inputType string) ([][]float32, error) {
	var response struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	payload := map[string]any{"input": texts, "model": endpoint.Model, "input_type": inputType}
	if err := postJSON(ctx, endpoint.Endpoint, key, payload, &response, 180*time.Second); err != nil {
		return nil, err
	}
	vectors := make([][]float32, len(texts))
	for _, item := range response.Data {
		if item.Index < 0 || item.Index >= len(texts) {
			return nil, fmt.Errorf("%s: embedding index %d out of range", endpoint.Endpoint, item.Index)
		}
		vectors[item.Index] = item.Embedding
	}
	for i, vector := range vectors {
		if len(vector) == 0 || len(vector) != len(vectors[0]) {
			return nil, fmt.Errorf("%s: missing or ragged embedding for input %d", endpoint.Endpoint, i)
		}
	}
	return vectors, nil
}

// sbec:section END Chunking & HTTP Client

// sbec:section BEGIN Index Build & Status

type IndexReport struct {
	Files    int      `json:"files"`
	Chunks   int      `json:"chunks"`
	Embedded []string `json:"embedded"`
	Removed  []string `json:"removed"`
}

type scannedFile struct {
	path   string
	hash   string // Covers prefix and source data so doc edits mark the file stale.
	prefix string // Path and doc overview added before each chunk for embedding.
	data   []byte
}

func scanForIndex(root string) ([]scannedFile, error) {
	config, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	files, err := Scan(root, config)
	if err != nil {
		return nil, err
	}
	scanned := make([]scannedFile, 0, len(files))
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
		if err != nil {
			return nil, err
		}
		prefix := "File: " + file.Path + "\n"
		if overview, _ := fileDoc(root, file.Path); overview != "" {
			prefix += "Overview: " + cutBytes(strings.Join(strings.Fields(overview), " "), docLimit) + "\n"
		}
		prefix += "\n"
		scanned = append(scanned, scannedFile{path: file.Path, hash: hashBytes(append([]byte(prefix), data...)), prefix: prefix, data: data})
	}
	return scanned, nil
}

// UpdateIndex embeds stale scanned files, or all files on full rebuild or service change.
// On a partial batch failure, it saves completed files so the next update resumes.
func UpdateIndex(root string, full bool, progress io.Writer) (IndexReport, error) {
	report := IndexReport{Embedded: []string{}, Removed: []string{}}
	semantic, err := LoadSemantic(root)
	if err != nil {
		return report, err
	}
	if err := semantic.Embedding.requireConfigured("embedding"); err != nil {
		return report, err
	}
	key, err := apiKey(semantic.Embedding.KeyEnv)
	if err != nil {
		return report, err
	}
	files, err := scanForIndex(root)
	if err != nil {
		return report, err
	}
	var prior semanticIndex
	if !full {
		prior, err = loadIndex(root)
		if err != nil && !errors.Is(err, errNoIndex) {
			return report, err
		}
		if !prior.meta.compatible(semantic.Embedding) {
			prior = semanticIndex{}
		}
	}
	priorRows := map[string][]int{}
	for i, chunk := range prior.chunks {
		priorRows[chunk.Path] = append(priorRows[chunk.Path], i)
	}

	type planned struct {
		path, hash   string
		first, count int // Negative first marks a kept file.
	}
	plan := make([]planned, 0, len(files))
	var pending []Chunk
	var pendingTexts []string
	present := make(map[string]bool, len(files))
	for _, file := range files {
		present[file.path] = true
		if prior.meta.Files[file.path] == file.hash {
			plan = append(plan, planned{path: file.path, hash: file.hash, first: -1})
			continue
		}
		chunks := chunkFile(file.path, file.data)
		plan = append(plan, planned{path: file.path, hash: file.hash, first: len(pending), count: len(chunks)})
		for _, chunk := range chunks {
			pending = append(pending, chunk)
			pendingTexts = append(pendingTexts, file.prefix+chunk.Text)
		}
		report.Embedded = append(report.Embedded, file.path)
	}
	for p := range prior.meta.Files {
		if !present[p] {
			report.Removed = append(report.Removed, p)
		}
	}
	slices.Sort(report.Removed)
	if !full && len(report.Embedded) == 0 && len(report.Removed) == 0 && prior.meta.Files != nil {
		report.Files, report.Chunks = len(prior.meta.Files), len(prior.chunks)
		return report, nil
	}
	if _, err := appendGitignore(root, []string{".sbectrum/index/"}); err != nil {
		return report, err
	}

	dims := 0
	if len(prior.chunks) > 0 {
		dims = prior.meta.Dims
	}
	var vectors [][]float32
	var embedErr error
	for start := 0; start < len(pending); start += embedBatch {
		end := min(start+embedBatch, len(pending))
		batch, err := embed(context.Background(), semantic.Embedding, key, pendingTexts[start:end], "document")
		if err == nil && dims != 0 && len(batch[0]) != dims {
			err = fmt.Errorf("embedding size changed from %d to %d; run: sbec index build", dims, len(batch[0]))
		}
		if err != nil {
			embedErr = err
			break
		}
		dims = len(batch[0])
		vectors = append(vectors, batch...)
		if progress != nil {
			fmt.Fprintf(progress, "embedded %d/%d chunks\n", end, len(pending))
		}
	}

	next := semanticIndex{
		meta:   indexMeta{Endpoint: semantic.Embedding.Endpoint, Model: semantic.Embedding.Model, Dims: dims, Chunking: currentChunking, Files: map[string]string{}},
		chunks: []Chunk{},
	}
	for _, item := range plan {
		if item.first < 0 {
			for _, row := range priorRows[item.path] {
				next.chunks = append(next.chunks, prior.chunks[row])
				next.vecs = append(next.vecs, prior.row(row)...)
			}
		} else if item.first+item.count <= len(vectors) {
			for row := item.first; row < item.first+item.count; row++ {
				next.chunks = append(next.chunks, pending[row])
				next.vecs = append(next.vecs, vectors[row]...)
			}
		} else {
			continue // Skip unembedded files; the next update resumes them.
		}
		next.meta.Files[item.path] = item.hash
	}
	if err := saveIndex(root, next); err != nil {
		return report, err
	}
	report.Files, report.Chunks = len(next.meta.Files), len(next.chunks)
	if embedErr != nil {
		return report, fmt.Errorf("%w\nindexed %d of %d files; run: sbec index update to resume", embedErr, len(next.meta.Files), len(files))
	}
	return report, nil
}

// IndexStatus reports index readiness, judge setting, and API key sources.
type IndexStatus struct {
	Services        map[string]Endpoint  `json:"services"`
	RebuildRequired bool                 `json:"rebuild_required"`
	Indexed         bool                 `json:"indexed"`
	Files           int                  `json:"files"`
	Chunks          int                  `json:"chunks"`
	Model           string               `json:"model"`
	StaleFiles      []string             `json:"stale_files"`
	JudgeEnabled    bool                 `json:"judge_enabled"`
	UpdateOnSync    bool                 `json:"update_on_sync"`
	Keys            map[string]KeyStatus `json:"keys"`
}

func GetIndexStatus(root string) (IndexStatus, error) {
	semantic, err := LoadSemantic(root)
	if err != nil {
		return IndexStatus{}, err
	}
	status := IndexStatus{
		Services:     map[string]Endpoint{"embedding": semantic.Embedding, "judge": semantic.Judge.Endpoint},
		StaleFiles:   []string{},
		JudgeEnabled: semantic.Judge.Enabled,
		UpdateOnSync: semantic.UpdateOnSync,
		Keys:         map[string]KeyStatus{},
	}
	for which, ep := range status.Services {
		_, source, err := lookupKey(ep.KeyEnv)
		if err != nil {
			return IndexStatus{}, err
		}
		status.Keys[which] = KeyStatus{Env: ep.KeyEnv, Source: source}
	}
	index, err := loadIndex(root)
	if errors.Is(err, errNoIndex) {
		return status, nil
	}
	if err != nil {
		return IndexStatus{}, err
	}
	if status.StaleFiles, err = staleIndexFiles(root, index.meta); err != nil {
		return IndexStatus{}, err
	}
	status.RebuildRequired = !index.meta.compatible(semantic.Embedding)
	status.Indexed, status.Files, status.Chunks, status.Model = true, len(index.meta.Files), len(index.chunks), index.meta.Model
	return status, nil
}

// staleIndexFiles returns sorted paths that changed, appeared, or disappeared.
func staleIndexFiles(root string, meta indexMeta) ([]string, error) {
	files, err := scanForIndex(root)
	if err != nil {
		return nil, err
	}
	stale, present := []string{}, make(map[string]bool, len(files))
	for _, file := range files {
		present[file.path] = true
		if meta.Files[file.path] != file.hash {
			stale = append(stale, file.path)
		}
	}
	for p := range meta.Files {
		if !present[p] {
			stale = append(stale, p)
		}
	}
	slices.Sort(stale)
	return stale, nil
}

// sbec:section END Index Build & Status

// sbec:section BEGIN Where Ranking & Path Filter

type WhereHit struct {
	Kind   string  `json:"kind"`
	Target string  `json:"target"`
	Rank   int     `json:"rank"`
	Score  float64 `json:"score"`
}

type WhereResult struct {
	Mode  string     `json:"mode"`
	Query string     `json:"query"`
	Stale bool       `json:"stale"`
	Hits  []WhereHit `json:"hits"`
}

type fileCandidate struct {
	path   string
	score  float64
	chunks []int // Best chunks first, at most chunksPerFile.
}

func sortCandidates(items []fileCandidate) {
	slices.SortStableFunc(items, func(a, b fileCandidate) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.path, b.path))
	})
}

// rankFiles scores each file by the best chunk cosine similarity to query.
func rankFiles(index semanticIndex, query []float32) []fileCandidate {
	var querySum float64
	for _, v := range query {
		querySum += float64(v) * float64(v)
	}
	queryNorm := math.Sqrt(querySum) + 1e-9
	sims, order := make([]float64, len(index.chunks)), make([]int, len(index.chunks))
	for i := range index.chunks {
		var dot, rowSum float64
		for k, v := range index.row(i) {
			fv := float64(v)
			dot += fv * float64(query[k])
			rowSum += fv * fv
		}
		sims[i], order[i] = dot/((math.Sqrt(rowSum)+1e-9)*queryNorm), i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(sims[b], sims[a]) })
	byPath := map[string]int{}
	var ranked []fileCandidate
	for _, i := range order {
		p := index.chunks[i].Path
		idx, ok := byPath[p]
		if !ok {
			idx = len(ranked)
			byPath[p] = idx
			ranked = append(ranked, fileCandidate{path: p, score: sims[i]})
		}
		if len(ranked[idx].chunks) < chunksPerFile {
			ranked[idx].chunks = append(ranked[idx].chunks, i)
		}
	}
	sortCandidates(ranked)
	return ranked
}

// wherePathFilter matches repository-relative files, directory trees, or globs.
func wherePathFilter(patterns []string) (func(string) bool, error) {
	cleaned := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if pattern == "" || path.IsAbs(pattern) {
			return nil, fmt.Errorf("--path must be a nonempty repository-relative path or glob: %q", pattern)
		}
		pattern = path.Clean(pattern)
		if pattern == ".." || strings.HasPrefix(pattern, "../") {
			return nil, fmt.Errorf("--path must stay inside the repository: %q", pattern)
		}
		for segment := range strings.SplitSeq(pattern, "/") {
			if _, err := path.Match(segment, ""); err != nil {
				return nil, fmt.Errorf("invalid --path glob %q: %w", pattern, err)
			}
		}
		cleaned = append(cleaned, pattern)
	}
	return func(file string) bool {
		return len(cleaned) == 0 || slices.ContainsFunc(cleaned, func(p string) bool {
			if !strings.ContainsAny(p, `*?[\`) {
				return p == "." || file == p || strings.HasPrefix(file, p+"/")
			}
			return whereGlobMatch(p, file)
		})
	}, nil
}

// whereGlobMatch matches a complete ** segment against zero or more directories.
func whereGlobMatch(pattern, file string) bool {
	parts := strings.Split(file, "/")
	matched := make([]bool, len(parts)+1)
	matched[0] = true
	for segment := range strings.SplitSeq(pattern, "/") {
		next := make([]bool, len(parts)+1)
		for i := range next {
			if segment == "**" {
				next[i] = matched[i] || (i > 0 && next[i-1])
			} else if i > 0 && matched[i-1] {
				next[i], _ = path.Match(segment, parts[i-1])
			}
		}
		matched = next
	}
	return matched[len(parts)]
}

// adaptiveDepth cuts the candidate list at the largest adjacent score drop.
// A drop below gapMin keeps all candidates because the head is flat.
func adaptiveDepth(scores []float64, minDepth int, gapMin float64) int {
	best, at := 0.0, len(scores)
	for i := 0; i+1 < len(scores); i++ {
		if drop := scores[i] - scores[i+1]; drop > best {
			best, at = drop, i+1
		}
	}
	if best < gapMin {
		at = len(scores)
	}
	return min(max(minDepth, at), len(scores))
}

// Where ranks source files by a behavior description.
// Fast mode uses embeddings only; deep mode scores top candidates with the judge.
func Where(root, query string, fast bool, top int, paths ...string) (WhereResult, error) {
	matches, err := wherePathFilter(paths)
	if err != nil {
		return WhereResult{}, err
	}
	semantic, err := LoadSemantic(root)
	if err != nil {
		return WhereResult{}, err
	}
	if top == 0 {
		top = semantic.Top
	}
	if top < 1 || top > 50 {
		return WhereResult{}, errors.New("--top must be 1–50")
	}
	result := WhereResult{Mode: "deep", Query: query, Hits: []WhereHit{}}
	if fast || !semantic.Judge.Enabled {
		result.Mode = "fast"
	}
	index, err := loadIndex(root)
	if err != nil {
		return result, err
	}
	if err := semantic.Embedding.requireConfigured("embedding"); err != nil {
		return result, err
	}
	if !index.meta.compatible(semantic.Embedding) {
		return result, errors.New("embedding service or chunking changed; run: sbec index build")
	}
	embedKey, err := apiKey(semantic.Embedding.KeyEnv)
	if err != nil {
		return result, err
	}
	judgeKey := ""
	if result.Mode == "deep" {
		if err := semantic.Judge.Endpoint.requireConfigured("judge"); err != nil {
			return result, err
		}
		if judgeKey, err = apiKey(semantic.Judge.KeyEnv); err != nil {
			return result, err
		}
	}
	stale, err := staleIndexFiles(root, index.meta)
	if err != nil {
		return result, err
	}
	result.Stale = len(stale) > 0
	if len(index.chunks) == 0 {
		return result, nil
	}
	vectors, err := embed(context.Background(), semantic.Embedding, embedKey, []string{query}, "query")
	if err != nil {
		return result, err
	}
	if len(vectors[0]) != index.meta.Dims {
		return result, fmt.Errorf("query embedding has %d dims, index has %d; run: sbec index build", len(vectors[0]), index.meta.Dims)
	}
	ranked := slices.DeleteFunc(rankFiles(index, vectors[0]), func(c fileCandidate) bool { return !matches(c.path) })
	if len(ranked) == 0 {
		return result, nil
	}
	if result.Mode == "deep" {
		ranked = ranked[:min(max(semantic.Depth, top), len(ranked))]
		depth := len(ranked)
		if semantic.Adaptive {
			scores := make([]float64, len(ranked))
			for i, c := range ranked {
				scores[i] = c.score
			}
			depth = max(adaptiveDepth(scores, semantic.MinDepth, semantic.GapMin), min(top, len(ranked)))
		}
		ranked = ranked[:depth]
		judged, err := judgeFiles(root, semantic.Judge.Endpoint, judgeKey, query, index, ranked)
		if err != nil {
			return result, err
		}
		for i := range ranked {
			ranked[i].score = judged[i]
		}
	}
	for i := range ranked {
		ranked[i].score = math.Round(ranked[i].score*1e4) / 1e4
	}
	sortCandidates(ranked)
	for i, hit := range ranked[:min(top, len(ranked))] {
		result.Hits = append(result.Hits, WhereHit{Kind: "source", Target: hit.path, Rank: i + 1, Score: hit.score})
	}
	return result, nil
}

// sbec:section END Where Ranking & Path Filter

// sbec:section BEGIN Judge Reranking

// The judge locates behavior for implementation questions.
const judgeInstructions = `Determine whether this file implements the behavior described in the search request. Base your judgment on the code, not just related names or wording. Respect any engine, module, or platform explicitly specified in the request.`

var judgeCriteria = map[string]string{
	"true":  "The code implements the requested behavior within the specified scope.",
	"false": "The file is related, but does not implement the requested behavior within that scope.",
}

// judgeFiles scores candidate files concurrently, bounded by judgeWorkers.
// Any error cancels the remaining requests so partial results never pass.
func judgeFiles(root string, endpoint Endpoint, key, query string, index semanticIndex, candidates []fileCandidate) ([]float64, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scores := make([]float64, len(candidates))
	var group sync.WaitGroup
	var once sync.Once
	var firstErr error
	slots := make(chan struct{}, judgeWorkers)
	for i, candidate := range candidates {
		group.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			score, err := judgeFile(ctx, root, endpoint, key, query, index, candidate)
			if err != nil {
				once.Do(func() { firstErr = err; cancel() })
				return
			}
			scores[i] = score
		})
	}
	group.Wait()
	return scores, firstErr
}

func judgeFile(ctx context.Context, root string, endpoint Endpoint, key, query string, index semanticIndex, candidate fileCandidate) (float64, error) {
	state := fmt.Sprintf("Search request:\n%s\n\nCandidate file: %s\n", query, candidate.path)
	if doc := judgeDoc(root, candidate.path); doc != "" {
		state += "File documentation:\n" + doc + "\n\n"
	}
	budget := judgeBudget - len(state)
	sourceRoot, err := os.OpenRoot(root)
	if err != nil {
		return 0, err
	}
	defer sourceRoot.Close()
	data, err := sourceRoot.ReadFile(candidate.path)
	if err != nil {
		return 0, fmt.Errorf("read judge candidate %s: %w", candidate.path, err)
	}
	source := strings.ToValidUTF8(string(data), "\uFFFD")
	if len("Full file:\n")+len(source) > budget && budget < 1024 {
		return 0, errors.New("query and file metadata exceed judge context budget; shorten the query")
	}
	anchors := make([]Chunk, len(candidate.chunks))
	for i, row := range candidate.chunks {
		anchors[i] = index.chunks[row]
	}
	state += judgeSource(source, anchors, budget)
	payload := map[string]any{"model": endpoint.Model, "state": state, "questions": map[string]any{
		"is_fix_site": map[string]any{"type": "noul", "instructions": judgeInstructions, "criteria": judgeCriteria}}}
	var response struct {
		Answers map[string]struct {
			Noul *float64 `json:"noul"`
		} `json:"answers"`
	}
	if err := postJSON(ctx, endpoint.Endpoint, key, payload, &response, 45*time.Second); err != nil {
		return 0, err
	}
	answer, ok := response.Answers["is_fix_site"]
	if !ok || answer.Noul == nil {
		return 0, fmt.Errorf("%s: response has no is_fix_site score", endpoint.Endpoint)
	}
	return *answer.Noul, nil
}

// judgeSource returns the full file or bounded excerpts around best chunks.
func judgeSource(source string, anchors []Chunk, budget int) string {
	if len("Full file:\n")+len(source) <= budget {
		return "Full file:\n" + source
	}
	const header = "Source excerpts (not the full file; boundary lines may be partial):\n"
	offsets := []int{0}
	for i := range len(source) {
		if source[i] == '\n' {
			offsets = append(offsets, i+1)
		}
	}
	centers := make([]int, 0, len(anchors))
	for _, a := range anchors {
		start, end := offsets[min(max(a.Start-1, 0), len(offsets)-1)], len(source)
		if a.End >= 0 && a.End < len(offsets) {
			end = offsets[a.End]
		}
		if a.Text != "" {
			if at := strings.Index(source[start:end], a.Text); at >= 0 {
				start += at
				end = start + len(a.Text)
			}
		}
		centers = append(centers, start+max(0, end-start)/2)
	}
	slices.Sort(centers)
	type window struct{ start, end int }
	windowsAt := func(width int) (merged []window, total int) {
		for _, c := range centers {
			start := max(0, min(c-width/2, len(source)-width))
			end := min(len(source), start+width)
			for start < end && !utf8.RuneStart(source[start]) {
				start++
			}
			for end < len(source) && end > start && !utf8.RuneStart(source[end]) {
				end--
			}
			if n := len(merged); n > 0 && start <= merged[n-1].end {
				merged[n-1].end = max(merged[n-1].end, end)
			} else {
				merged = append(merged, window{start, end})
			}
		}
		for _, w := range merged {
			total += w.end - w.start
		}
		return merged, total
	}
	// Reserve labels, then expand merged windows to fill the remaining budget.
	available := max(0, budget-len(header)-128*len(anchors))
	low, high := available/max(1, len(anchors)), available
	for low < high {
		width := (low + high + 1) / 2
		if _, size := windowsAt(width); size <= available {
			low = width
		} else {
			high = width - 1
		}
	}
	merged, _ := windowsAt(low)
	var out strings.Builder
	out.WriteString(header)
	for _, w := range merged {
		startLine := strings.Count(source[:w.start], "\n") + 1
		endLine := startLine + strings.Count(source[w.start:w.end], "\n")
		fmt.Fprintf(&out, "[lines %d-%d]\n%s\n\n", startLine, endLine, source[w.start:w.end])
	}
	return out.String()
}

// judgeDoc returns overview and notes cut to docLimit bytes.
func judgeDoc(root, path string) string {
	overview, notes := fileDoc(root, path)
	return cutBytes(strings.TrimSpace(overview+"\n\n"+notes), docLimit)
}

func fileDoc(root, path string) (overview, notes string) {
	markdown, err := ReadMarkdown(DocPath(root, path))
	if err != nil {
		return "", ""
	}
	return docText(markdown.Body)
}

// cutBytes cuts text to at most limit bytes on a rune start and appends a marker.
func cutBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit] + "\n[documentation cut]"
}

// sbec:section END Judge Reranking
