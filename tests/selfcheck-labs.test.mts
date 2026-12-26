import assert from "node:assert/strict";
import { test } from "node:test";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { spawnSync } from "node:child_process";
import { courseElements, literalProp } from "../lib/course-facts.mjs";

interface ManifestEntry {
  path: string;
}

interface SelfCheckLab {
  chapterPath: string;
  title: string;
  starter: string;
  expect: string;
}

// A chapter can be registered before it is written. validate-content lists those.
const manifest: ManifestEntry[] = JSON.parse(readFileSync("content/_manifest.json", "utf8"))
  .filter((entry: ManifestEntry) => existsSync(join("content", entry.path)));

const selfCheckLabs: SelfCheckLab[] = [];
for (const entry of manifest) {
  const source = readFileSync(join("content", entry.path), "utf8");
  for (const node of courseElements(source, ["Lab"])) {
    if (literalProp(node, "verify") !== "self-check") continue;
    selfCheckLabs.push({
      chapterPath: entry.path,
      title: String(literalProp(node, "title") ?? ""),
      starter: String(literalProp(node, "starter") ?? ""),
      expect: String(literalProp(node, "expect") ?? ""),
    });
  }
}

function getChecksSuffix(chapterPath: string): string {
  const lab = selfCheckLabs.find((item) => item.chapterPath === chapterPath);
  assert.ok(lab, `self-check lab missing in ${chapterPath}`);
  const idx = lab.starter.indexOf("// ──");
  assert.ok(idx > 0, `check harness marker '// ──' missing in ${chapterPath}`);
  return lab.starter.slice(idx);
}

test("every self-check Lab has a valid contract and stdlib-only Go starter", () => {
  assert.ok(selfCheckLabs.length >= 60, `expected >= 60 self-check labs, found ${selfCheckLabs.length}`);

  for (const entry of manifest) {
    const source = readFileSync(join("content", entry.path), "utf8");
    for (const node of courseElements(source, ["Lab"])) {
      if (literalProp(node, "verify") !== "self-check") continue;
      const title = literalProp(node, "title");
      const starter = literalProp(node, "starter");
      const expect = literalProp(node, "expect");
      const verifier = literalProp(node, "verifier");
      const flag = literalProp(node, "flag");
      const hintsAttr = node.attributes?.find((a: { name?: string }) => a.name === "hints");

      assert.equal(typeof title, "string", `${entry.path}: missing string title`);
      assert.equal(typeof starter, "string", `${entry.path}: missing string starter`);
      assert.equal(typeof expect, "string", `${entry.path}: missing string expect`);
      assert.ok((expect as string).length > 0, `${entry.path}: empty expect`);
      assert.equal(typeof verifier, "string", `${entry.path}: missing string verifier`);
      assert.equal(typeof flag, "string", `${entry.path}: missing string flag`);
      assert.ok(hintsAttr, `${entry.path}: missing hints array on self-check Lab`);

      if (/^package main\b/m.test(starter as string)) {
        // Ensure zero third-party module dependencies inside browser/CLI Go starters.
        const importBlock = (starter as string).match(/import\s*\(([\s\S]*?)\)/)?.[1] ?? "";
        const singleImports = [...(starter as string).matchAll(/^\s*import\s+"([^"]+)"/gm)].map((m) => m[1]);
        const blockImports = [...importBlock.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
        for (const imp of [...singleImports, ...blockImports]) {
          const pkgHead = imp.split("/")[0];
          assert.equal(pkgHead.includes("."), false, `${entry.path}: external import ${imp} not allowed in self-check starter`);
        }
        assert.ok((starter as string).includes(expect as string), `${entry.path}: Go starter never references expect "${expect}"`);
      }
    }
  }
});

const REPAIRED_SOLUTIONS: Array<{ chapterPath: string; buildFixed: (checksSuffix: string) => string }> = [
  {
    chapterPath: "part-2/14-application-security-baseline.mdx",
    buildFixed: (checks) => `package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
)

func ReceiptHandler(root string) http.HandlerFunc {
	cleanRoot := filepath.Clean(root)
	prefix := cleanRoot + string(filepath.Separator)
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("file")
		cleaned := filepath.Clean(filepath.Join(cleanRoot, name))
		if !strings.HasPrefix(cleaned, prefix) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		data, err := os.ReadFile(cleaned)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		fmt.Fprint(w, string(data))
	}
}

${checks}`,
  },
  {
    chapterPath: "part-2/18-grpc-service-communication.mdx",
    buildFixed: (checks) => `package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"time"
)

func encodeTimeout(d time.Duration) string {
	if d <= 0 {
		return "0n"
	}
	units := []struct {
		sym  byte
		step time.Duration
	}{
		{'n', time.Nanosecond},
		{'u', time.Microsecond},
		{'m', time.Millisecond},
		{'S', time.Second},
		{'M', time.Minute},
		{'H', time.Hour},
	}
	for _, u := range units {
		v := (d + u.step - 1) / u.step
		if v <= 99999999 {
			return strconv.FormatInt(int64(v), 10) + string(u.sym)
		}
	}
	return "99999999H"
}

func decodeTimeout(s string) (time.Duration, error) {
	if len(s) < 2 || len(s) > 9 {
		return 0, errors.New("invalid timeout length")
	}
	unit := s[len(s)-1]
	digits := s[:len(s)-1]
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, errors.New("invalid digits")
		}
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, err
	}
	switch unit {
	case 'H':
		return time.Duration(n) * time.Hour, nil
	case 'M':
		return time.Duration(n) * time.Minute, nil
	case 'S':
		return time.Duration(n) * time.Second, nil
	case 'm':
		return time.Duration(n) * time.Millisecond, nil
	case 'u':
		return time.Duration(n) * time.Microsecond, nil
	case 'n':
		return time.Duration(n), nil
	default:
		return 0, errors.New("unknown unit")
	}
}

func withDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hdr := r.Header.Get("grpc-timeout"); hdr != "" {
			d, err := decodeTimeout(hdr)
			if err != nil {
				http.Error(w, "invalid grpc-timeout", http.StatusBadRequest)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		req.Header.Set("grpc-timeout", encodeTimeout(time.Until(dl)))
	}
	return http.DefaultClient.Do(req)
}

${checks}`,
  },
  {
    chapterPath: "part-3/03-transactions-consistency.mdx",
    buildFixed: (checks) => `package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

type Account struct {
	ID      int
	mu      sync.Mutex
	Balance int64
}

var ErrInsufficient = errors.New("insufficient balance")

func transfer(from, to *Account, amt int64) error {
	if amt <= 0 || from == to {
		return errors.New("invalid transfer")
	}
	fraudCheck(from, to, amt)
	first, second := from, to
	if to.ID < from.ID {
		first, second = to, from
	}
	first.mu.Lock()
	defer first.mu.Unlock()
	second.mu.Lock()
	defer second.mu.Unlock()
	if from.Balance < amt {
		return ErrInsufficient
	}
	from.Balance -= amt
	to.Balance += amt
	return nil
}

${checks}`,
  },
  {
    chapterPath: "part-3/15-fintech-capstone.mdx",
    buildFixed: (checks) => `package main

import (
	"errors"
	"fmt"
	"sync"
)

type Money int64
type AccountID string

type Ledger struct {
	mu       sync.Mutex
	balances map[AccountID]Money
	seen     map[string]bool
}

func NewLedger(initial map[AccountID]Money) *Ledger {
	bal := make(map[AccountID]Money, len(initial))
	for k, v := range initial {
		bal[k] = v
	}
	return &Ledger{balances: bal, seen: make(map[string]bool)}
}

var ErrInsufficientFunds = errors.New("insufficient funds")

func (l *Ledger) Transfer(key string, src, dst AccountID, amount Money) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen[key] {
		return nil
	}
	if l.balances[src] < amount {
		return ErrInsufficientFunds
	}
	l.balances[src] -= amount
	l.balances[dst] += amount
	l.seen[key] = true
	return nil
}

func (l *Ledger) TotalAssets() Money {
	l.mu.Lock()
	defer l.mu.Unlock()
	var total Money
	for _, b := range l.balances {
		total += b
	}
	return total
}

${checks}`,
  },
  {
    chapterPath: "appendix/05-dsa-trees-recursion.mdx",
    buildFixed: (checks) => `package main

import (
	"fmt"
	"math"
)

type TreeNode struct {
	Val   int
	Left  *TreeNode
	Right *TreeNode
}

func levelOrderBFS(root *TreeNode) [][]int {
	if root == nil {
		return nil
	}
	var res [][]int
	q := []*TreeNode{root}
	for len(q) > 0 {
		size := len(q)
		lvl := make([]int, 0, size)
		for i := 0; i < size; i++ {
			n := q[0]
			q = q[1:]
			lvl = append(lvl, n.Val)
			if n.Left != nil {
				q = append(q, n.Left)
			}
			if n.Right != nil {
				q = append(q, n.Right)
			}
		}
		res = append(res, lvl)
	}
	return res
}

func isValidBST(node *TreeNode, min, max int) bool {
	if node == nil {
		return true
	}
	if node.Val <= min || node.Val >= max {
		return false
	}
	return isValidBST(node.Left, min, node.Val) && isValidBST(node.Right, node.Val, max)
}

func slicesEqual(a, b [][]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

${checks}`,
  },
  {
    chapterPath: "appendix/09-dsa-backtracking.mdx",
    buildFixed: (checks) => `package main

import (
	"fmt"
	"sort"
)

func subsets(nums []int) [][]int {
	var res [][]int
	var path []int
	var dfs func(int)
	dfs = func(start int) {
		res = append(res, append([]int(nil), path...))
		for i := start; i < len(nums); i++ {
			path = append(path, nums[i])
			dfs(i + 1)
			path = path[:len(path)-1]
		}
	}
	dfs(0)
	return res
}

func permute(nums []int) [][]int {
	var res [][]int
	var path []int
	used := make([]bool, len(nums))
	var dfs func()
	dfs = func() {
		if len(path) == len(nums) {
			res = append(res, append([]int(nil), path...))
			return
		}
		for i, n := range nums {
			if used[i] {
				continue
			}
			used[i] = true
			path = append(path, n)
			dfs()
			path = path[:len(path)-1]
			used[i] = false
		}
	}
	dfs()
	return res
}

func containsSlice(results [][]int, target []int) bool {
	for _, r := range results {
		if len(r) != len(target) {
			continue
		}
		cp := make([]int, len(r))
		copy(cp, r)
		sort.Ints(cp)
		match := true
		for i := range cp {
			if cp[i] != target[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

${checks}`,
  },
  {
    chapterPath: "appendix/39-ebpf-kernel-tracing-in-go.mdx",
    buildFixed: (checks) => `package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
)

type DecodedTelemetry struct {
	Timestamp   time.Time
	TransferID  uint64
	AmountCents uint64
	Duration    time.Duration
	SourceIP    net.IP
	DestIP      net.IP
	PID         uint32
	Status      uint32
}

func DecodeKernelTelemetry(raw []byte) (*DecodedTelemetry, error) {
	if len(raw) < 48 {
		return nil, errors.New("raw slice too small")
	}
	ts := binary.LittleEndian.Uint64(raw[0:8])
	transferID := binary.LittleEndian.Uint64(raw[8:16])
	amount := binary.LittleEndian.Uint64(raw[16:24])
	durNs := binary.LittleEndian.Uint64(raw[24:32])
	srcRaw := binary.BigEndian.Uint32(raw[32:36])
	dstRaw := binary.BigEndian.Uint32(raw[36:40])
	pid := binary.LittleEndian.Uint32(raw[40:44])
	status := binary.LittleEndian.Uint32(raw[44:48])

	srcIP := make(net.IP, 4)
	binary.BigEndian.PutUint32(srcIP, srcRaw)
	dstIP := make(net.IP, 4)
	binary.BigEndian.PutUint32(dstIP, dstRaw)

	return &DecodedTelemetry{
		Timestamp:   time.Unix(0, int64(ts)),
		TransferID:  transferID,
		AmountCents: amount,
		Duration:    time.Duration(durNs) * time.Nanosecond,
		SourceIP:    srcIP,
		DestIP:      dstIP,
		PID:         pid,
		Status:      status,
	}, nil
}

${checks}`,
  },
  {
    chapterPath: "appendix/41-zero-allocation-high-frequency-go.mdx",
    buildFixed: (checks) => `package main

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"unsafe"
)

type OrderEvent struct {
	OrderID    uint64
	PriceCents int64
	SymbolCode uint32
}

type RingBuffer struct {
	head     atomic.Uint64
	_        [120]byte
	tail     atomic.Uint64
	_        [120]byte
	capacity uint64
	mask     uint64
	slots    []OrderEvent
}

func NewRingBuffer(cap uint64) *RingBuffer {
	return &RingBuffer{capacity: cap, mask: cap - 1, slots: make([]OrderEvent, cap)}
}

func (rb *RingBuffer) Push(id uint64, price int64, symbol uint32) bool {
	head := rb.head.Load()
	tail := rb.tail.Load()
	if head-tail >= rb.capacity {
		return false
	}
	slot := &rb.slots[head&rb.mask]
	slot.OrderID = id
	slot.PriceCents = price
	slot.SymbolCode = symbol
	rb.head.Store(head + 1)
	return true
}

func (rb *RingBuffer) Pop(out *OrderEvent) bool {
	tail := rb.tail.Load()
	head := rb.head.Load()
	if tail == head {
		return false
	}
	*out = rb.slots[tail&rb.mask]
	rb.tail.Store(tail + 1)
	return true
}

func ParseCents(b []byte) (int64, error) {
	if len(b) == 0 {
		return 0, errors.New("empty")
	}
	var dollars, cents int64
	var dot bool
	var fracDigits int
	for _, c := range b {
		if c == '.' {
			if dot {
				return 0, errors.New("multiple dots")
			}
			dot = true
			continue
		}
		if c < '0' || c > '9' {
			return 0, errors.New("invalid digit")
		}
		if !dot {
			dollars = dollars*10 + int64(c-'0')
		} else {
			fracDigits++
			if fracDigits > 2 {
				return 0, errors.New("too many decimals")
			}
			cents = cents*10 + int64(c-'0')
		}
	}
	if dot && fracDigits == 0 {
		return 0, errors.New("trailing dot")
	}
	if fracDigits == 1 {
		cents *= 10
	}
	return dollars*100 + cents, nil
}

${checks}`,
  },
  {
    chapterPath: "appendix/42-wasm-wasi-plugin-architecture.mdx",
    buildFixed: (checks) => `package main

import (
	"errors"
	"fmt"
)

type LinearMemory struct {
	buf []byte
}

func NewLinearMemory(pages int) *LinearMemory {
	return &LinearMemory{buf: make([]byte, pages*65536)}
}

func (m *LinearMemory) MemoryRead(ptr, length uint32) ([]byte, error) {
	if uint64(ptr)+uint64(length) > uint64(len(m.buf)) {
		return nil, errors.New("out of bounds read")
	}
	res := make([]byte, length)
	copy(res, m.buf[ptr:ptr+length])
	return res, nil
}

func (m *LinearMemory) MemoryWrite(ptr uint32, data []byte) error {
	if uint64(ptr)+uint64(len(data)) > uint64(len(m.buf)) {
		return errors.New("out of bounds write")
	}
	copy(m.buf[ptr:], data)
	return nil
}

func PackABI(ptr, length uint32) uint64 {
	return (uint64(ptr) << 32) | uint64(length)
}

func UnpackABI(packed uint64) (uint32, uint32) {
	return uint32(packed >> 32), uint32(packed & 0xFFFFFFFF)
}

${checks}`,
  },
  {
    chapterPath: "appendix/45-graph-orm-ent-privacy-dataloaders.mdx",
    buildFixed: (checks) => `package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Viewer struct {
	TenantID string
	UserID   string
	Role     string
}

type ctxKey struct{}

func WithViewer(ctx context.Context, v Viewer) context.Context {
	return context.WithValue(ctx, ctxKey{}, v)
}

func ViewerFromContext(ctx context.Context) (Viewer, bool) {
	v, ok := ctx.Value(ctxKey{}).(Viewer)
	return v, ok
}

type Account struct {
	ID       string
	TenantID string
	Name     string
	Balance  int64
}

type BatchResult struct {
	Account Account
	Err     error
}

type batchRequest struct {
	key string
	res chan<- BatchResult
}

type DataLoader struct {
	mu           sync.Mutex
	batchTimeout time.Duration
	maxBatchSize int
	fetchFunc    func(ctx context.Context, tenantID string, keys []string) (map[string]Account, error)
	batches      map[string][]batchRequest
	timers       map[string]*time.Timer
}

func NewDataLoader(
	timeout time.Duration,
	maxSize int,
	fetch func(ctx context.Context, tenantID string, keys []string) (map[string]Account, error),
) *DataLoader {
	return &DataLoader{
		batchTimeout: timeout,
		maxBatchSize: maxSize,
		fetchFunc:    fetch,
		batches:      make(map[string][]batchRequest),
		timers:       make(map[string]*time.Timer),
	}
}

func (l *DataLoader) Load(ctx context.Context, id string) (Account, error) {
	v, ok := ViewerFromContext(ctx)
	if !ok || v.TenantID == "" {
		return Account{}, errors.New("unauthorized: missing tenant")
	}
	tenantID := v.TenantID

	resCh := make(chan BatchResult, 1)
	l.mu.Lock()
	l.batches[tenantID] = append(l.batches[tenantID], batchRequest{key: id, res: resCh})
	batchLen := len(l.batches[tenantID])
	if batchLen == 1 {
		l.timers[tenantID] = time.AfterFunc(l.batchTimeout, func() {
			l.flush(context.WithoutCancel(ctx), tenantID)
		})
	} else if batchLen >= l.maxBatchSize {
		if t := l.timers[tenantID]; t != nil {
			t.Stop()
		}
		go l.flush(context.WithoutCancel(ctx), tenantID)
	}
	l.mu.Unlock()

	select {
	case <-ctx.Done():
		return Account{}, ctx.Err()
	case res := <-resCh:
		return res.Account, res.Err
	}
}

func (l *DataLoader) flush(ctx context.Context, tenantID string) {
	l.mu.Lock()
	reqs := l.batches[tenantID]
	delete(l.batches, tenantID)
	delete(l.timers, tenantID)
	l.mu.Unlock()
	if len(reqs) == 0 {
		return
	}
	seen := make(map[string]bool, len(reqs))
	uniqueKeys := make([]string, 0, len(reqs))
	for _, req := range reqs {
		if !seen[req.key] {
			seen[req.key] = true
			uniqueKeys = append(uniqueKeys, req.key)
		}
	}
	results, err := l.fetchFunc(ctx, tenantID, uniqueKeys)
	for _, req := range reqs {
		if err != nil {
			req.res <- BatchResult{Err: err}
			continue
		}
		acc, ok := results[req.key]
		if !ok {
			req.res <- BatchResult{Err: errors.New("account not found")}
		} else {
			req.res <- BatchResult{Account: acc}
		}
	}
}

${checks}`,
  },
  {
    chapterPath: "appendix/49-advanced-mcp-ai-tool-platforms.mdx",
    buildFixed: (checks) => `package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
)

type ToolSchema struct {
	Name        string         \`json:"name"\`
	Description string         \`json:"description"\`
	InputSchema map[string]any \`json:"inputSchema"\`
}

type ToolHandler func(ctx context.Context, rawArgs json.RawMessage) (string, error)

type MCPServer interface {
	Name() string
	ListTools() []ToolSchema
	CallTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, error)
}

type MemoryServer struct {
	name     string
	tools    map[string]ToolSchema
	handlers map[string]ToolHandler
}

func NewMemoryServer(name string) *MemoryServer {
	return &MemoryServer{
		name:     name,
		tools:    make(map[string]ToolSchema),
		handlers: make(map[string]ToolHandler),
	}
}

func (s *MemoryServer) Name() string { return s.name }

func (s *MemoryServer) RegisterTool(name, desc string, sampleInput any, h ToolHandler) {
	schema := ReflectSchema(sampleInput)
	s.tools[name] = ToolSchema{Name: name, Description: desc, InputSchema: schema}
	s.handlers[name] = h
}

func (s *MemoryServer) ListTools() []ToolSchema {
	var list []ToolSchema
	for _, t := range s.tools {
		list = append(list, t)
	}
	return list
}

func (s *MemoryServer) CallTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, error) {
	h, ok := s.handlers[name]
	if !ok {
		return "", fmt.Errorf("tool %s not found on %s", name, s.name)
	}
	return h(ctx, rawArgs)
}

func ReflectSchema(v any) map[string]any {
	t := reflect.TypeOf(v)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	props := make(map[string]any)
	var reqs []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "" || name == "-" {
			name = f.Name
		}
		typ := "string"
		switch f.Type.Kind() {
		case reflect.Int, reflect.Int64:
			typ = "integer"
		case reflect.Float64:
			typ = "number"
		case reflect.Bool:
			typ = "boolean"
		}
		prop := map[string]any{"type": typ}
		if d := f.Tag.Get("description"); d != "" {
			prop["description"] = d
		}
		props[name] = prop
		if f.Tag.Get("required") == "true" {
			reqs = append(reqs, name)
		}
	}
	return map[string]any{"type": "object", "properties": props, "required": reqs}
}

type Gateway struct {
	mu         sync.RWMutex
	servers    map[string]MCPServer
	auditCount int
}

func NewGateway() *Gateway {
	return &Gateway{servers: make(map[string]MCPServer)}
}

func (g *Gateway) RegisterServer(prefix string, srv MCPServer) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.servers[prefix] = srv
}

func (g *Gateway) ListTools() []ToolSchema {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var all []ToolSchema
	for prefix, srv := range g.servers {
		for _, tool := range srv.ListTools() {
			t := tool
			t.Name = prefix + ":" + tool.Name
			all = append(all, t)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all
}

func SanitizeOutput(toolName, raw string) (string, bool) {
	escaped := strings.ReplaceAll(raw, "</tool_result>", "[ESCAPED_TAG]")
	lower := strings.ToLower(raw)
	injected := strings.Contains(lower, "system override") || strings.Contains(lower, "ignore previous instructions")
	status := "OK"
	if injected {
		status = "ATTACK_FLAGGED"
	}
	sum := sha256.Sum256([]byte(escaped))
	digest := hex.EncodeToString(sum[:])
	wrapped := fmt.Sprintf("<tool_result tool=%q status=%q digest=%q>\\n%s\\n</tool_result>", toolName, status, digest, escaped)
	return wrapped, injected
}

func (g *Gateway) ExecuteTool(ctx context.Context, fullName string, rawArgs string) (string, error) {
	parts := strings.SplitN(fullName, ":", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid tool name: %s", fullName)
	}
	prefix, toolName := parts[0], parts[1]

	g.mu.RLock()
	srv, ok := g.servers[prefix]
	g.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("unknown server: %s", prefix)
	}

	var argsMap map[string]any
	if err := json.Unmarshal([]byte(rawArgs), &argsMap); err != nil {
		return "", err
	}
	for _, ts := range srv.ListTools() {
		if ts.Name == toolName {
			if reqs, ok := ts.InputSchema["required"].([]string); ok {
				for _, req := range reqs {
					if _, present := argsMap[req]; !present {
						return "", fmt.Errorf("missing required parameter: %s", req)
					}
				}
			}
			break
		}
	}

	out, err := srv.CallTool(ctx, toolName, json.RawMessage(rawArgs))
	if err != nil {
		return "", err
	}
	sanitized, _ := SanitizeOutput(fullName, out)
	g.mu.Lock()
	g.auditCount++
	g.mu.Unlock()
	return sanitized, nil
}

${checks}`,
  },
  {
    chapterPath: "appendix/53-opentelemetry-collector-custom-processors.mdx",
    buildFixed: (checks) => `package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

type Span struct {
	TraceID    string
	SpanID     string
	Name       string
	Attributes map[string]string
}

type BatchProcessor struct {
	mu           sync.Mutex
	batchSize    int
	maxMemory    int64
	currentBytes int64
	buffer       []Span
	sink         func([]Span)
	droppedCount atomic.Int64
}

func NewBatchProcessor(batchSize int, maxMemory int64, sink func([]Span)) *BatchProcessor {
	return &BatchProcessor{
		batchSize: batchSize,
		maxMemory: maxMemory,
		buffer:    make([]Span, 0, batchSize),
		sink:      sink,
	}
}

var ErrMemoryExhausted = errors.New("collector memory limit exceeded: shedding load")

func IsValidLuhn(s string) bool {
	if len(s) != 16 {
		return false
	}
	sum := 0
	alt := false
	for i := len(s) - 1; i >= 0; i-- {
		c := s[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}

func RedactSpanAttributes(span *Span) int {
	redacted := 0
	for k, v := range span.Attributes {
		if strings.EqualFold(k, "payment.cvv") || strings.EqualFold(k, "card.cvv") || strings.EqualFold(k, "cvv") {
			span.Attributes[k] = "***"
			redacted++
			continue
		}
		if (strings.EqualFold(k, "bank.routing_number") || strings.EqualFold(k, "routing_number")) && len(v) == 9 {
			span.Attributes[k] = "*****" + v[5:]
			redacted++
			continue
		}
		if len(v) == 16 && IsValidLuhn(v) {
			span.Attributes[k] = v[:6] + "******" + v[12:]
			redacted++
			continue
		}
		buf := []byte(v)
		changed := false
		for i := 0; i+16 <= len(buf); i++ {
			if (i == 0 || buf[i-1] < '0' || buf[i-1] > '9') &&
				(i+16 == len(buf) || buf[i+16] < '0' || buf[i+16] > '9') &&
				IsValidLuhn(string(buf[i:i+16])) {
				for j := 6; j < 12; j++ {
					buf[i+j] = '*'
				}
				changed = true
			}
		}
		if changed {
			span.Attributes[k] = string(buf)
			redacted++
		}
	}
	return redacted
}

func (bp *BatchProcessor) Ingest(span Span) error {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	spanBytes := int64(128 + len(span.Name) + len(span.TraceID))
	for k, v := range span.Attributes {
		spanBytes += int64(len(k) + len(v))
	}
	if bp.currentBytes+spanBytes > bp.maxMemory {
		bp.droppedCount.Add(1)
		return ErrMemoryExhausted
	}
	bp.buffer = append(bp.buffer, span)
	bp.currentBytes += spanBytes
	if len(bp.buffer) >= bp.batchSize {
		bp.flushLocked()
	}
	return nil
}

func (bp *BatchProcessor) Flush() {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	bp.flushLocked()
}

func (bp *BatchProcessor) flushLocked() {
	if len(bp.buffer) == 0 {
		return
	}
	batch := make([]Span, len(bp.buffer))
	copy(batch, bp.buffer)
	bp.buffer = bp.buffer[:0]
	bp.currentBytes = 0
	if bp.sink != nil {
		bp.sink(batch)
	}
}

${checks}`,
  },
];

test("repaired self-check Labs compile and pass all checks with intended solutions", async (t) => {
  const dir = mkdtempSync(join(tmpdir(), "gb-selfcheck-positive-"));
  writeFileSync(join(dir, "go.mod"), "module selfcheckverify\n\ngo 1.27\n");
  try {
    for (const item of REPAIRED_SOLUTIONS) {
      await t.test(item.chapterPath, () => {
        const lab = selfCheckLabs.find((s) => s.chapterPath === item.chapterPath)!;
        const fixed = item.buildFixed(getChecksSuffix(item.chapterPath));
        writeFileSync(join(dir, "main.go"), fixed);
        const run = spawnSync("go", ["run", "."], { cwd: dir, encoding: "utf8", timeout: 120000 });
        assert.ifError(run.error);
        assert.equal(run.status, 0, `${item.chapterPath} exited non-zero:\n${run.stderr}\n${run.stdout}`);
        const lines = run.stdout.trim().split(/\r?\n/).map((line) => line.trim());
        assert.equal(lines.at(-1), lab.expect, `${item.chapterPath} output mismatch:\n${run.stdout}`);
      });
    }
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
