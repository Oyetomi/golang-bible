package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	kindExercises = "exercises" // separate small Go packages under exercises/
	kindProject   = "project"   // one growing multi-file Go service (e.g. disputes)
	kindLab       = "lab"       // self-contained runnable <Lab> extracted from chapter MDX
)

// Track groups related exercises (either a native exercises/ track or a chapter-lab track).
type Track struct {
	ID    string `json:"-"`
	Dir   string `json:"-"`
	Group string `json:"-"` // "Projects", "Interview Core", "Drills", "Chapter Labs"
	Title string `json:"title"`
	Order int    `json:"order"`
	Kind  string `json:"kind"`
	About string `json:"about"`

	Exercises []*Exercise `json:"-"`
}

// Exercise represents either a multi-file exercises/ step or an MDX <Lab> challenge.
type Exercise struct {
	Track *Track `json:"-"`
	Slug  string `json:"-"`
	Dir   string `json:"-"` // folder under exercises/<track>/<slug>, or empty for kindLab
	Index int    `json:"-"`

	Title   string   `json:"title"`
	Lesson  string   `json:"lesson"`
	Task    string   `json:"task"`
	Example string   `json:"example,omitempty"`
	Edit    []string `json:"edit"`
	Race    bool     `json:"race,omitempty"`
	Remove  []string `json:"remove,omitempty"`
	Hints   []string `json:"hints"`
	Explain string   `json:"explain"`

	// Lab-specific fields (populated when Track.Kind == kindLab).
	LabRel        string `json:"-"` // e.g. "part-1/01-go-fundamentals"
	LabStarter    string `json:"-"`
	LabReference  string `json:"-"`
	LabExpect     string `json:"-"`
	LabFlag       string `json:"-"`
	LabDifficulty string `json:"-"`
	LabSourceMDX  string `json:"-"`
}

func (e *Exercise) ID() string { return e.Track.ID + "/" + e.Slug }

func (e *Exercise) starterDir() string   { return filepath.Join(e.Dir, "starter") }
func (e *Exercise) givenDir() string     { return filepath.Join(e.Dir, "given") }
func (e *Exercise) testsDir() string     { return filepath.Join(e.Dir, "tests") }
func (e *Exercise) referenceDir() string { return filepath.Join(e.Dir, "reference") }

func (e *Exercise) hasReference() bool {
	if e.Track.Kind == kindLab {
		return e.LabReference != ""
	}
	names, err := listFiles(e.referenceDir())
	return err == nil && len(names) > 0
}

func (e *Exercise) upTo() []*Exercise {
	if e.Track.Kind == kindProject {
		return e.Track.Exercises[:e.Index+1]
	}
	return []*Exercise{e}
}

// acceptance maps every active test file at this step to its source path.
func (e *Exercise) acceptance() (map[string]string, error) {
	if e.Track.Kind == kindLab {
		return nil, nil
	}
	files := map[string]string{}
	for _, step := range e.upTo() {
		for _, name := range step.Remove {
			delete(files, filepath.FromSlash(name))
		}
		names, err := listFiles(step.testsDir())
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			files[name] = filepath.Join(step.testsDir(), name)
		}
	}
	return files, nil
}

// Catalog holds all tracks (native exercises/ tracks + curated & full chapter <Lab> tracks).
type Catalog struct {
	BibleRoot string
	Tracks    []*Track
}

func (c *Catalog) all() []*Exercise {
	var out []*Exercise
	for _, t := range c.Tracks {
		out = append(out, t.Exercises...)
	}
	return out
}

func (c *Catalog) track(id string) *Track {
	for _, t := range c.Tracks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (c *Catalog) next(e *Exercise) *Exercise {
	if e.Index+1 < len(e.Track.Exercises) {
		return e.Track.Exercises[e.Index+1]
	}
	return nil
}

type guidedStage struct {
	Name   string
	Why    string
	Tracks []string
}

// guidedPath is the zero-decision-fatigue sequence from absolute Go syntax basics
// all the way to production backend & systems mastery.
var guidedPath = []guidedStage{
	{
		Name:   "Stage 1 · Go Syntax & Core Fluency",
		Why:    "Tiny 5–10 minute drills: variables, strings, slices, maps, structs, interfaces, basic concurrency.",
		Tracks: []string{"basics", "collections", "types", "functions", "together"},
	},
	{
		Name:   "Stage 2 · Small Real Go Programs",
		Why:    "CLI tools, HTTP handlers, middleware, and Go modules.",
		Tracks: []string{"disk-usage", "shift-board", "workshops"},
	},
	{
		Name:   "Stage 3 · Production Go & Interview Core",
		Why:    "18 real-world bug fixes: concurrency, -race, context, SQL, HTTP, errors, profiling, ledgers, idempotency.",
		Tracks: []string{"interview-core"},
	},
	{
		Name:   "Stage 4 · Full Backend Service (DDD + Postgres + NATS)",
		Why:    "Step-by-step, multi-file Disputes backend with real PostgreSQL and event-driven architecture.",
		Tracks: []string{"disputes"},
	},
	{
		Name:   "Stage 5 · Systems Deep Dive (Build Your Own Redis)",
		Why:    "TCP server, RESP protocol, sharded locks, TTLs, pub/sub, and AOF crash recovery.",
		Tracks: []string{"labs-redis"},
	},
}

func guidedTrackOrder() []string {
	var ids []string
	for _, s := range guidedPath {
		ids = append(ids, s.Tracks...)
	}
	return ids
}

// nextGuidedOpen returns the first unfinished exercise along guidedPath (or the first step if all done).
func (c *Catalog) nextGuidedOpen(st *State) *Exercise {
	var first *Exercise
	for _, id := range guidedTrackOrder() {
		t := c.track(id)
		if t == nil {
			continue
		}
		for _, e := range t.Exercises {
			if first == nil {
				first = e
			}
			if !st.done(e) {
				return e
			}
		}
	}
	return first
}

// nextAuto advances to the next exercise in the current track, or automatically
// rolls into the next track along guidedPath when the current track finishes.
func (c *Catalog) nextAuto(e *Exercise, st *State) (nextEx *Exercise, switchedTrack bool) {
	if nx := c.next(e); nx != nil {
		return nx, false
	}
	order := guidedTrackOrder()
	idx := slices.Index(order, e.Track.ID)
	if idx < 0 {
		return nil, false
	}
	for _, nextID := range order[idx+1:] {
		t := c.track(nextID)
		if t == nil || len(t.Exercises) == 0 {
			continue
		}
		return nextOpen(t, st), true
	}
	return nil, false
}

// guidedPosition returns the stage and 1-based overall step index/total if e is on guidedPath.
func (c *Catalog) guidedPosition(e *Exercise) (stage guidedStage, pos, total int, ok bool) {
	seen := 0
	for _, s := range guidedPath {
		for _, id := range s.Tracks {
			t := c.track(id)
			if t == nil {
				continue
			}
			for _, ex := range t.Exercises {
				seen++
				if ex == e {
					stage = s
					pos = seen
					ok = true
				}
			}
		}
	}
	return stage, pos, seen, ok
}

var numberPrefix = regexp.MustCompile(`^\d+-(\d+-)?`)

// find resolves a track ID ("disputes"), chapter prefix ("disputes/08"),
// slug ("01-1-open-a-dispute"), short slug ("open-a-dispute"), or full ID.
func (c *Catalog) find(query string, st *State) (*Exercise, error) {
	query = strings.Trim(strings.TrimSpace(query), "/")
	if query == "" {
		return nil, fmt.Errorf("empty track or exercise name")
	}
	// 1. Exact track match -> next unfinished exercise in that track.
	for _, t := range c.Tracks {
		if t.ID == query {
			return nextOpen(t, st), nil
		}
	}
	// 2. Exact exercise ID / slug / short-slug match.
	var exact []*Exercise
	for _, e := range c.all() {
		short := numberPrefix.ReplaceAllString(e.Slug, "")
		if slices.Contains([]string{e.ID(), e.Slug, short, e.Track.ID + "/" + short}, query) {
			exact = append(exact, e)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		var ids []string
		for _, e := range exact {
			ids = append(ids, e.ID())
		}
		return nil, fmt.Errorf("%q matches more than one exercise: %s", query, strings.Join(ids, ", "))
	}
	// 3. Chapter/prefix match inside a track, e.g. "disputes/08" or "interview-core/09".
	if trackID, sub, ok := strings.Cut(query, "/"); ok {
		if t := c.track(trackID); t != nil {
			var pref []*Exercise
			for _, e := range t.Exercises {
				if strings.HasPrefix(e.Slug, sub+"-") || strings.HasPrefix(e.Slug, sub) || strings.Contains(e.Slug, sub) {
					pref = append(pref, e)
				}
			}
			if len(pref) > 0 {
				for _, e := range pref {
					if !st.done(e) {
						return e, nil
					}
				}
				return pref[0], nil
			}
		}
	}
	return nil, fmt.Errorf("no track or exercise named %q (try `dojo tracks` or `dojo list`)", query)
}

func nextOpen(t *Track, st *State) *Exercise {
	for _, e := range t.Exercises {
		if !st.done(e) {
			return e
		}
	}
	return t.Exercises[0]
}

// loadCatalog reads native exercises/ tracks and parses all chapter <Lab> tracks from content/.
func loadCatalog(bibleRoot string) (*Catalog, error) {
	cat := &Catalog{BibleRoot: bibleRoot}

	// 1. Native exercises/ tracks (multi-file / project / drill exercises).
	exDir := filepath.Join(bibleRoot, "exercises")
	paths, err := filepath.Glob(filepath.Join(exDir, "*", "track.json"))
	if err != nil {
		return nil, err
	}
	var native []*Track
	for _, p := range paths {
		t, err := loadNativeTrack(filepath.Dir(p))
		if err != nil {
			return nil, err
		}
		if t.Kind == kindProject {
			t.Group = "Projects (Multi-file Go)"
		} else {
			t.Group = "Core Go Drills"
		}
		native = append(native, t)
	}
	slices.SortFunc(native, func(a, b *Track) int {
		// Put disputes first among projects, then by declared order.
		if a.ID == "disputes" && b.ID != "disputes" {
			return -1
		}
		if b.ID == "disputes" && a.ID != "disputes" {
			return 1
		}
		return cmp.Compare(a.Order, b.Order)
	})
	cat.Tracks = append(cat.Tracks, native...)

	// 2. Chapter <Lab> tracks parsed directly from content/.
	contentDir := filepath.Join(bibleRoot, "content")
	if exists(contentDir) {
		labTracks, err := loadLabTracks(contentDir)
		if err != nil {
			return nil, err
		}
		cat.Tracks = append(cat.Tracks, labTracks...)
	}

	if len(cat.Tracks) == 0 {
		return nil, fmt.Errorf("no tracks found under %s", bibleRoot)
	}
	return cat, nil
}

func loadNativeTrack(dir string) (*Track, error) {
	t := &Track{ID: filepath.Base(dir), Dir: dir}
	if err := readJSON(filepath.Join(dir, "track.json"), t); err != nil {
		return nil, err
	}
	if t.Kind != kindExercises && t.Kind != kindProject {
		return nil, fmt.Errorf("%s: invalid track kind %q", dir, t.Kind)
	}
	exPaths, err := filepath.Glob(filepath.Join(dir, "*", "exercise.json"))
	if err != nil {
		return nil, err
	}
	slices.Sort(exPaths)
	for i, p := range exPaths {
		e := &Exercise{
			Track: t,
			Dir:   filepath.Dir(p),
			Slug:  filepath.Base(filepath.Dir(p)),
			Index: i,
		}
		if err := readJSON(p, e); err != nil {
			return nil, err
		}
		t.Exercises = append(t.Exercises, e)
	}
	if len(t.Exercises) == 0 {
		return nil, fmt.Errorf("%s has no exercises", dir)
	}
	return t, nil
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// interviewCoreOrder defines the 18 highest-ROI Go chapters for senior backend / fintech jobs.
var interviewCoreOrder = []string{
	"part-1/02-intermediate-go.mdx",
	"part-1/03-data-semantics.mdx",
	"part-1/04-concurrency.mdx",
	"part-1/05-generics.mdx",
	"part-1/07-context-package.mdx",
	"part-1/09-testing.mdx",
	"part-1/18-sql-databases.mdx",
	"part-1/19-http-servers.mdx",
	"part-2/01-idiomatic-go-mindset.mdx",
	"part-2/02-error-handling-at-scale.mdx",
	"part-2/03-context-in-production.mdx",
	"part-2/06-concurrency-patterns.mdx",
	"part-2/09-debugging-go.mdx",
	"part-2/10-performance-engineering.mdx",
	"part-2/12-reliability-patterns.mdx",
	"part-2/17-production-project-architecture.mdx",
	"part-3/02-double-entry-ledgers.mdx",
	"part-3/04-idempotency-exactly-once.mdx",
}

type labSectionSpec struct {
	dir   string
	id    string
	title string
	about string
	route string
	order int
}

var labSections = []labSectionSpec{
	{"part-1", "labs-part-1", "Part 1 Chapter Labs", "Core Go fundamentals, concurrency, testing, SQL, HTTP, and Docker.", "/part-1", 101},
	{"part-2", "labs-part-2", "Part 2 Chapter Labs", "Production Go, errors, concurrency patterns, profiling, reliability, distributed systems.", "/part-2", 102},
	{"part-3", "labs-part-3", "Part 3 Fintech Labs", "Money, double-entry ledgers, transactions, idempotency, Kafka, Watermill, resilience.", "/part-3", 103},
	{"part-4", "labs-part-4", "Part 4 Infrastructure Labs", "Containers from scratch, Linux, cloud networking, IaC, Kubernetes, AWS.", "/part-4", 104},
	{"track-redis", "labs-redis", "Build Your Own Redis Labs", "RESP protocol, in-memory store, TTLs, sharded locks, AOF durability.", "/track-redis", 105},
	{"track-disputes", "labs-disputes", "Disputes Chapter Labs", "Standalone self-check labs for every chapter of the Disputes DDD track.", "/track-disputes", 106},
	{"appendix", "labs-appendix", "Appendix Specialist Labs", "DSA, Go mistakes, TLS/uTLS, CORS, OAuth/OIDC, eBPF, Temporal, NATS, LLM production.", "/appendix", 107},
}

func loadLabTracks(contentDir string) ([]*Track, error) {
	byRel := map[string]*Exercise{}
	var sectionTracks []*Track

	for _, sec := range labSections {
		secDir := filepath.Join(contentDir, sec.dir)
		mdxFiles, err := filepath.Glob(filepath.Join(secDir, "*.mdx"))
		if err != nil {
			return nil, err
		}
		slices.Sort(mdxFiles)
		t := &Track{
			ID:    sec.id,
			Dir:   secDir,
			Group: "Chapter Labs (One per Chapter)",
			Title: sec.title,
			Order: sec.order,
			Kind:  kindLab,
			About: sec.about,
		}
		for _, mdxPath := range mdxFiles {
			data, err := os.ReadFile(mdxPath)
			if err != nil {
				return nil, err
			}
			lab, ok := parseLabMDX(string(data))
			if !ok {
				continue
			}
			base := strings.TrimSuffix(filepath.Base(mdxPath), ".mdx")
			slug := base
			routeSlug := numberPrefix.ReplaceAllString(base, "")
			labRel := sec.dir + "/" + base
			starterCode := lab.starter
			refCode := lookupLabSolution(labRel)
			if labRel == "appendix/46-embedded-ssh-servers-subprocess-pipelines" {
				starterCode = appendix46Starter
				if refCode == "" {
					refCode = lab.starter
				}
			}
			ex := &Exercise{
				Track:         t,
				Slug:          slug,
				Index:         len(t.Exercises),
				Title:         lab.title,
				Lesson:        sec.route + "/" + routeSlug,
				Task:          lab.objective,
				Edit:          []string{"main.go"},
				Race:          strings.Contains(starterCode, "sync.") || strings.Contains(starterCode, "go func") || labRel == "appendix/46-embedded-ssh-servers-subprocess-pipelines",
				Hints:         lab.hints,
				Explain:       lab.explain,
				LabRel:        labRel,
				LabStarter:    starterCode,
				LabReference:  refCode,
				LabExpect:     cmp.Or(lab.expect, "ALL CHECKS PASS"),
				LabFlag:       lab.flag,
				LabDifficulty: lab.difficulty,
				LabSourceMDX:  mdxPath,
			}
			t.Exercises = append(t.Exercises, ex)
			rel := sec.dir + "/" + filepath.Base(mdxPath)
			byRel[rel] = ex
		}
		if len(t.Exercises) > 0 {
			sectionTracks = append(sectionTracks, t)
		}
	}

	// Build curated high-paying interview-core track from the parsed chapter labs.
	core := &Track{
		ID:    "interview-core",
		Dir:   contentDir,
		Group: "Curated Career Track",
		Title: "High-Paying Go Interview Core",
		Order: 50,
		Kind:  kindLab,
		About: "The 18 highest-ROI labs for senior Go backend & fintech interviews: concurrency, memory, testing, HTTP, SQL, errors, profiling, ledgers, idempotency.",
	}
	for _, rel := range interviewCoreOrder {
		src, ok := byRel[rel]
		if !ok {
			continue
		}
		cp := *src
		cp.Track = core
		cp.Index = len(core.Exercises)
		cp.Slug = fmt.Sprintf("%02d-%s", cp.Index+1, numberPrefix.ReplaceAllString(src.Slug, ""))
		core.Exercises = append(core.Exercises, &cp)
	}

	var out []*Track
	if len(core.Exercises) > 0 {
		out = append(out, core)
	}
	out = append(out, sectionTracks...)
	return out, nil
}

type parsedLab struct {
	title      string
	objective  string
	starter    string
	expect     string
	flag       string
	difficulty string
	hints      []string
	explain    string
}

// parseLabMDX parses the <Lab ...> opening tag attributes from an MDX chapter file.
func parseLabMDX(mdx string) (parsedLab, bool) {
	start := strings.Index(mdx, "<Lab")
	if start < 0 {
		return parsedLab{}, false
	}
	// Ensure <Lab is followed by whitespace or newline (not <Label).
	for start >= 0 {
		nextIdx := start + 4
		if nextIdx < len(mdx) && (mdx[nextIdx] == ' ' || mdx[nextIdx] == '\n' || mdx[nextIdx] == '\t' || mdx[nextIdx] == '\r') {
			break
		}
		off := strings.Index(mdx[start+4:], "<Lab")
		if off < 0 {
			return parsedLab{}, false
		}
		start = start + 4 + off
	}

	i := start + 4
	n := len(mdx)
	var out parsedLab

	skipWS := func() {
		for i < n && (mdx[i] == ' ' || mdx[i] == '\t' || mdx[i] == '\n' || mdx[i] == '\r') {
			i++
		}
	}

	for i < n {
		skipWS()
		if i >= n {
			break
		}
		if mdx[i] == '>' {
			i++
			break
		}
		if mdx[i] == '/' && i+1 < n && mdx[i+1] == '>' {
			i += 2
			break
		}

		// Read prop name.
		nameStart := i
		for i < n && ((mdx[i] >= 'a' && mdx[i] <= 'z') || (mdx[i] >= 'A' && mdx[i] <= 'Z') || (mdx[i] >= '0' && mdx[i] <= '9') || mdx[i] == '_' || mdx[i] == '-') {
			i++
		}
		if i == nameStart {
			i++
			continue
		}
		propName := mdx[nameStart:i]
		skipWS()
		if i >= n || mdx[i] != '=' {
			continue
		}
		i++ // skip '='
		skipWS()
		if i >= n {
			break
		}

		var strVal string
		var arrVal []string
		switch mdx[i] {
		case '"', '\'':
			s, next := scanJSString(mdx, i)
			strVal = s
			i = next
		case '{':
			val, arr, next := scanJSXExpr(mdx, i)
			strVal = val
			arrVal = arr
			i = next
		default:
			for i < n && mdx[i] != ' ' && mdx[i] != '\n' && mdx[i] != '>' {
				i++
			}
		}

		switch propName {
		case "title":
			out.title = strVal
		case "objective":
			out.objective = strVal
		case "starter":
			out.starter = strVal
		case "expect":
			out.expect = strVal
		case "flag":
			out.flag = strVal
		case "difficulty":
			out.difficulty = strVal
		case "hints":
			out.hints = arrVal
		}
	}

	// Capture concise intro body between <Lab ...> and </Lab>, plus fenced Go fallback
	// for local-reference labs (such as subprocess labs that cannot run in the browser).
	if end := strings.Index(mdx[i:], "</Lab>"); end > 0 {
		body := strings.TrimSpace(mdx[i : i+end])
		if out.starter == "" {
			if fence := strings.Index(body, "```go\n"); fence >= 0 {
				rest := body[fence+6:]
				if closeFence := strings.Index(rest, "\n```"); closeFence >= 0 {
					out.starter = rest[:closeFence]
				}
			}
		}
		if body != "" && len(body) < 420 && !strings.Contains(body, "```") {
			out.explain = body
		}
	}

	if out.starter == "" || out.title == "" {
		return parsedLab{}, false
	}
	return out, true
}

func scanJSString(s string, start int) (string, int) {
	quote := s[start]
	i := start + 1
	var b strings.Builder
	for i < len(s) {
		ch := s[i]
		if ch == '\\' && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '\\', '"', '\'', '`':
				b.WriteByte(next)
			default:
				b.WriteByte('\\')
				b.WriteByte(next)
			}
			i += 2
			continue
		}
		if ch == quote {
			return b.String(), i + 1
		}
		b.WriteByte(ch)
		i++
	}
	return b.String(), i
}

func scanJSTemplate(s string, start int) (string, int) {
	i := start + 1 // skip opening backtick
	var b strings.Builder
	for i < len(s) {
		ch := s[i]
		if ch == '\\' && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case '`', '\\', '$', '"', '\'':
				b.WriteByte(next)
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte('\\')
				b.WriteByte(next)
			}
			i += 2
			continue
		}
		if ch == '`' {
			return b.String(), i + 1
		}
		b.WriteByte(ch)
		i++
	}
	return b.String(), i
}

func scanJSXExpr(s string, start int) (string, []string, int) {
	i := start + 1 // skip '{'
	n := len(s)
	for i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	if i >= n {
		return "", nil, i
	}
	switch s[i] {
	case '`':
		val, next := scanJSTemplate(s, i)
		i = next
		for i < n && s[i] != '}' {
			i++
		}
		if i < n {
			i++
		}
		return val, nil, i
	case '"', '\'':
		val, next := scanJSString(s, i)
		i = next
		for i < n && s[i] != '}' {
			i++
		}
		if i < n {
			i++
		}
		return val, nil, i
	case '[':
		i++ // skip '['
		var items []string
		for i < n {
			for i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == ',') {
				i++
			}
			if i >= n || s[i] == ']' {
				if i < n {
					i++
				}
				break
			}
			switch s[i] {
			case '"', '\'':
				v, next := scanJSString(s, i)
				items = append(items, v)
				i = next
			case '`':
				v, next := scanJSTemplate(s, i)
				items = append(items, v)
				i = next
			default:
				i++
			}
		}
		for i < n && s[i] != '}' {
			i++
		}
		if i < n {
			i++
		}
		return "", items, i
	default:
		// Numbers or other simple expressions like points={100}.
		numStart := i
		depth := 1
		for i < n && depth > 0 {
			if s[i] == '{' {
				depth++
			} else if s[i] == '}' {
				depth--
				if depth == 0 {
					val := strings.TrimSpace(s[numStart:i])
					_, _ = strconv.Atoi(val)
					return val, nil, i + 1
				}
			}
			i++
		}
		return "", nil, i
	}
}
