package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"obcevkostce/web/dash"
	"obcevkostce/web/export"
	"obcevkostce/web/narrative"
	"obcevkostce/web/obce"
	"obcevkostce/web/views"
)

type app struct {
	db    *pgxpool.Pool
	dir   *obce.Directory
	cache *chartCache
}

func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil {
		log.Printf("render %s: %v", r.URL.Path, err)
	}
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s: %v", r.URL.Path, err)
	http.Error(w, "Chyba serveru.", http.StatusInternalServerError)
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	render(w, r, views.Index(a.dir.Featured(), a.dir.Random(8)))
}

// search: HTMX fragment of obce matching ?q=; mode decides what a result does.
func (a *app) search(w http.ResponseWriter, r *http.Request) {
	mode := r.PathValue("mode")
	if mode != "pick" && mode != "add" && mode != "member" {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query().Get("q")
	render(w, r, views.SearchResults(mode, q, a.dir.Search(q, 20)))
}

// obec reads the {id} of the path; false = a response was written.
func (a *app) obec(w http.ResponseWriter, r *http.Request) (*obce.Info, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	info, err := obce.GetInfo(r.Context(), a.db, a.dir, id)
	if err != nil {
		serverError(w, r, err)
		return nil, false
	}
	if info == nil {
		http.Error(w, "Obec nenalezena.", http.StatusNotFound)
		return nil, false
	}
	return info, true
}

// defaultSelection: the comparison an obec starts with: its SO ORP (under 5 000
// inhabitants) or kraj (from 5 000), obce of a similar size, and ČR.
func defaultSelection(info *obce.Info) []obce.Resolved {
	region := "SO ORP"
	if info.Population >= 5000 {
		region = "kraj"
	}
	var out []obce.Resolved
	for _, typ := range []string{region, "velikost", "stát"} {
		if g, ok := info.Group(typ); ok {
			out = append(out, obce.Resolved{Item: obce.Item{Kind: 'g', ID: g.ID}, Label: g.Label(),
				Members: g.Members, GroupType: g.Type})
		}
	}
	return out
}

// start: choosing an obec opens its dashboard with the default comparison.
func (a *app) start(w http.ResponseWriter, r *http.Request) {
	info, ok := a.obec(w, r)
	if !ok {
		return
	}
	http.Redirect(w, r, string(views.ObecURL(info.ID, defaultSelection(info), "demografie")), http.StatusFound)
}

// vyber: the comparison picker. ?c=<selection> pre-fills it ("změnit" on the menu);
// otherwise the obec's kraj and SO ORP are selected.
func (a *app) vyber(w http.ResponseWriter, r *http.Request) {
	info, ok := a.obec(w, r)
	if !ok {
		return
	}
	type item struct {
		Token string `json:"token"`
		Label string `json:"label"`
	}
	items := []item{}
	if c := r.URL.Query().Get("c"); c != "" {
		if sel, err := obce.ParseSelection(c); err == nil {
			if res, err := obce.Resolve(r.Context(), a.db, a.dir, sel); err == nil {
				for _, x := range res {
					items = append(items, item{x.Token(), x.Label})
				}
			}
		}
	}
	if len(items) == 0 {
		for _, x := range defaultSelection(info) {
			items = append(items, item{x.Token(), x.Label})
		}
	}
	initial, _ := json.Marshal(items)
	render(w, r, views.Vyber(info, string(initial), obce.MaxItems))
}

// saveSet stores a named custom group: JSON {name, obce: [ids]} -> {token, label}.
func (a *app) saveSet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Obce []int  `json:"obce"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		http.Error(w, "Neplatný požadavek.", http.StatusBadRequest)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 80:
		http.Error(w, "Skupina potřebuje název (nejvýše 80 znaků).", http.StatusBadRequest)
		return
	case len(in.Obce) == 0 || len(in.Obce) > 1000:
		http.Error(w, "Skupina potřebuje 1 až 1000 obcí.", http.StatusBadRequest)
		return
	}
	id, err := obce.SaveSet(r.Context(), a.db, in.Name, in.Obce)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "22023" { // invalid_parameter_value
		http.Error(w, pgErr.Message, http.StatusBadRequest)
		return
	} else if err != nil {
		serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": "s." + id, "label": in.Name})
}

// selection reads {id} and {sel}; false = a response was written.
func (a *app) selection(w http.ResponseWriter, r *http.Request) (*obce.Info, []obce.Resolved, bool) {
	info, ok := a.obec(w, r)
	if !ok {
		return nil, nil, false
	}
	items, err := obce.ParseSelection(r.PathValue("sel"))
	if err == nil {
		var res []obce.Resolved
		res, err = obce.Resolve(r.Context(), a.db, a.dir, items)
		if err == nil {
			return info, res, true
		}
	}
	if errors.Is(err, obce.ErrSelection) {
		http.Error(w, "Neplatné srovnání: "+err.Error(), http.StatusNotFound)
	} else {
		serverError(w, r, err)
	}
	return nil, nil, false
}

func (a *app) menu(w http.ResponseWriter, r *http.Request) {
	info, sel, ok := a.selection(w, r)
	if !ok {
		return
	}
	render(w, r, views.Menu(info, sel))
}

func (a *app) dashboard(w http.ResponseWriter, r *http.Request) {
	info, sel, ok := a.selection(w, r)
	if !ok {
		return
	}
	d, err := a.demografie(r.Context(), info, sel)
	if err != nil {
		serverError(w, r, err)
		return
	}
	raw := d.hasModel && rawView(r)
	render(w, r, views.Dashboard(info, sel, d.article(raw), d.hasModel, raw))
}

// rawView: the page shows the actual values ("?pohled=surove") rather than the model's.
func rawView(r *http.Request) bool { return r.URL.Query().Get("pohled") == "surove" }

// article: the text with the model's estimates or with the actual values.
func (d *dashData) article(raw bool) narrative.Article {
	if raw && d.hasModel {
		return d.summaryRaw
	}
	return d.summary
}

// chartData serves {chart}.json and {chart}.csv for Charta.
func (a *app) chartData(w http.ResponseWriter, r *http.Request) {
	info, sel, ok := a.selection(w, r)
	if !ok {
		return
	}
	file := r.PathValue("file")
	ext := path.Ext(file)
	d, err := a.demografie(r.Context(), info, sel)
	if err != nil {
		serverError(w, r, err)
		return
	}
	c := d.charts[strings.TrimSuffix(file, ext)]
	if c == nil {
		http.NotFound(w, r)
		return
	}
	var body []byte
	switch ext {
	case ".json":
		body, err = c.JSON()
		w.Header().Set("Content-Type", "application/json")
	case ".csv":
		body, err = c.CSV()
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	w.Write(body)
}

// ---------------------------------------------------------------- charts

type dashData struct {
	charts     map[string]*dash.Chart
	summary    narrative.Article // with the model's estimates, where the obec has them
	summaryRaw narrative.Article // with the actual rates (only when the obec has estimates)
	hasModel   bool
	at         time.Time
}

// chartCache keeps computed dashboards for a while, so the page and its
// twenty JSON/CSV requests compute them once.
type chartCache struct {
	mu  sync.Mutex
	ttl time.Duration
	m   map[string]*dashData
}

func newChartCache(ttl time.Duration) *chartCache {
	return &chartCache{ttl: ttl, m: map[string]*dashData{}}
}

func (c *chartCache) get(key string) *dashData {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d := c.m[key]; d != nil && time.Since(d.at) < c.ttl {
		return d
	}
	return nil
}

func (c *chartCache) put(key string, d *dashData) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.m {
		if time.Since(v.at) >= c.ttl {
			delete(c.m, k)
		}
	}
	c.m[key] = d
}

// territoryLabels: the obec, then the selection items; labels tell lines and
// columns apart, so repeated ones get a number.
func territoryLabels(info *obce.Info, sel []obce.Resolved) []string {
	out := []string{info.Name}
	used := map[string]bool{info.Name: true}
	for _, s := range sel {
		label := s.Label
		for n := 2; used[label]; n++ {
			label = fmt.Sprintf("%s (%d)", s.Label, n)
		}
		used[label] = true
		out = append(out, label)
	}
	return out
}

func (a *app) demografie(ctx context.Context, info *obce.Info, sel []obce.Resolved) (*dashData, error) {
	items := make([]obce.Item, len(sel))
	for i, s := range sel {
		items[i] = s.Item
	}
	key := fmt.Sprintf("demografie/%d/%s", info.ID, obce.FormatSelection(items))
	if d := a.cache.get(key); d != nil {
		return d, nil
	}

	rows, err := obce.ObecRows(ctx, a.db, info.ID, dash.Indicators)
	if err != nil {
		return nil, err
	}
	in := dash.Input{Obec: dash.NewTerritory(info.Name, true, rows)}
	labels := territoryLabels(info, sel)
	var parts []string
	for i, s := range sel {
		rows, err := obce.ItemRows(ctx, a.db, s.Item, dash.Indicators)
		if err != nil {
			return nil, err
		}
		label := labels[i+1]
		in.Peers = append(in.Peers, dash.NewTerritory(label, false, rows))
		if s.Kind == 'o' {
			parts = append(parts, label)
		} else {
			parts = append(parts, fmt.Sprintf("%s (%s)", label, obce.ObceCount(s.Members)))
		}
	}
	in.CmpNote = "Srovnání: " + strings.Join(parts, "; ") + ". Hodnoty skupin jsou součty za jejich obce; " +
		"obce bez údaje se nezapočítávají."
	if in.Sources, err = obce.Sources(ctx, a.db, dash.Datasets); err != nil {
		return nil, err
	}
	model, err := obce.LatestModel(ctx, a.db)
	if err != nil {
		return nil, err
	}
	if model != nil {
		in.Model = model.Info
		if err = a.modelled(ctx, info, sel, model, in.Obec, in.Peers); err != nil {
			return nil, err
		}
	}
	charts, _ := dash.Demografie(in) // the text shows the charts it needs

	// the article compares with every group of the selection (individual obce are left out)
	nin := narrative.Input{Subject: narrative.NewSubject(info.TypeLabel(), info.Name), Obec: in.Obec,
		Model: in.Model, Sources: []dash.Source{in.Sources["OBY01B01"]}}
	taken := map[string]bool{}
	groupOf := map[*narrative.Comparator]string{}
	for i, s := range sel {
		switch s.Kind {
		case 'g':
			c := narrative.NewComparator(labels[i+1], s.GroupType, in.Peers[i], taken)
			nin.Comparators, groupOf[c] = append(nin.Comparators, c), s.ID
		case 's':
			nin.Comparators = append(nin.Comparators, narrative.NewComparator(labels[i+1], "skupina", in.Peers[i], taken))
		}
	}
	cr := func() (*narrative.Comparator, string, error) {
		g, ok := info.Group("stát")
		if !ok {
			return nil, "", nil
		}
		rows, err := obce.ItemRows(ctx, a.db, obce.Item{Kind: 'g', ID: g.ID}, dash.Indicators)
		if err != nil {
			return nil, "", err
		}
		return narrative.NewComparator(g.Label(), "stát", dash.NewTerritory(g.Label(), false, rows), taken), g.ID, nil
	}
	if len(nin.Comparators) == 0 { // always compare with something: ČR
		c, id, err := cr()
		if err != nil {
			return nil, err
		}
		if c != nil {
			nin.Comparators, groupOf[c] = append(nin.Comparators, c), id
		}
	}
	// the long-term trend needs a region or ČR; a size band alone is biased (see trendCompare)
	if !slices.ContainsFunc(nin.Comparators, func(c *narrative.Comparator) bool { return c.Type != "velikost" }) {
		if nin.TrendBase, _, err = cr(); err != nil {
			return nil, err
		}
	}
	if nin.Ranks, err = a.ranks(ctx, info, nin.Comparators, groupOf); err != nil {
		return nil, err
	}
	d := &dashData{charts: charts, hasModel: in.Obec.HasModel(), at: time.Now()}
	d.summary = narrative.Demografie(nin)
	if d.hasModel { // the same text with the actual rates; its rate charts have their own ids
		nin.Raw = true
		d.summaryRaw = narrative.Demografie(nin)
	}
	for _, s := range []*narrative.Article{&d.summary, &d.summaryRaw} {
		for id, c := range s.Charts {
			charts[id] = c
		}
	}
	d.summary.SetChartTitles(charts)
	d.summaryRaw.SetChartTitles(charts)
	a.cache.put(key, d)
	return d, nil
}

// modelled attaches the modelled rates to the obec and the obce of the selection.
func (a *app) modelled(ctx context.Context, info *obce.Info, sel []obce.Resolved, model *obce.Model,
	me *dash.Territory, peers []*dash.Territory) error {
	ids := []int{info.ID}
	for _, s := range sel {
		if s.Kind == 'o' {
			id, _ := strconv.Atoi(s.ID)
			ids = append(ids, id)
		}
	}
	rows, err := obce.ModelRows(ctx, a.db, model.RunID, ids)
	if err != nil {
		return err
	}
	me.SetModel(rows[info.ID])
	for i, s := range sel {
		if s.Kind == 'o' {
			id, _ := strconv.Atoi(s.ID)
			peers[i].SetModel(rows[id])
		}
	}
	return nil
}

// ranks: the obec's rank by population in the first region of the comparison
// (SO ORP, okres or kraj) and in ČR.
func (a *app) ranks(ctx context.Context, info *obce.Info, cmps []*narrative.Comparator,
	groupOf map[*narrative.Comparator]string) (*narrative.Ranks, error) {
	r := &narrative.Ranks{}
	for _, c := range cmps {
		if c.Type == "SO ORP" || c.Type == "okres" || c.Type == "kraj" {
			var err error
			if r.RegionRank, r.RegN, err = obce.PopRank(ctx, a.db, groupOf[c], info.ID); err != nil {
				return nil, err
			}
			if r.ChangeRank, r.ChangeN, err = obce.PopChangeRank(ctx, a.db, groupOf[c], info.ID); err != nil {
				return nil, err
			}
			r.Region = c
			break
		}
	}
	g, ok := info.Group("stát")
	if !ok {
		return r, nil
	}
	var err error
	r.CRRank, r.CRN, err = obce.PopRank(ctx, a.db, g.ID, info.ID)
	return r, err
}

// members: HTMX fragment listing the obce of a group or custom set.
func (a *app) members(w http.ResponseWriter, r *http.Request) {
	items, err := obce.ParseSelection(r.PathValue("item"))
	if err != nil || len(items) != 1 || items[0].Kind == 'o' {
		http.NotFound(w, r)
		return
	}
	list, err := obce.Members(r.Context(), a.db, a.dir, items[0])
	if err != nil {
		serverError(w, r, err)
		return
	}
	render(w, r, views.Members(list))
}

// xlsx: all indicators for the obec and its comparison, one sheet per indicator.
func (a *app) xlsx(w http.ResponseWriter, r *http.Request) {
	info, sel, ok := a.selection(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	labels := territoryLabels(info, sel)
	in := export.Input{Title: info.Name, Facts: views.FactLines(info)}
	vals, err := obce.ObecValues(ctx, a.db, info.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	in.Territories = append(in.Territories, export.Territory{Label: labels[0],
		Kind: fmt.Sprintf("vybraná obec (kód %d)", info.ID), Values: vals})
	for i, s := range sel {
		vals, err := obce.ItemValues(ctx, a.db, s.Item)
		if err != nil {
			serverError(w, r, err)
			return
		}
		kind := map[byte]string{'g': "skupina", 'o': "obec", 's': "vlastní skupina"}[s.Kind]
		if s.Kind != 'o' {
			kind += " (" + obce.ObceCount(s.Members) + ")"
		}
		in.Territories = append(in.Territories, export.Territory{Label: labels[i+1], Kind: kind, Values: vals})
	}
	if in.Indicators, err = obce.Indicators(ctx, a.db, info.ID); err != nil {
		serverError(w, r, err)
		return
	}
	if in.Series, err = obce.AllSeries(ctx, a.db); err != nil {
		serverError(w, r, err)
		return
	}
	f, err := export.Build(in)
	if err != nil {
		serverError(w, r, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="obcevkostce_%d.xlsx"`, info.ID))
	if err := f.Write(w); err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
	}
}

// textDoc: the article as Word (.docx) or PDF, with each chart under its paragraph. The page
// posts the PNGs of its charts (Charta draws them in the browser), by "paragraph/fact" key.
// chartCaption: the data note of a chart (the first one that exists), for its caption in a
// document: on the page it hides behind "Poznámka k datům", which a document cannot open.
func chartCaption(cs ...*dash.Chart) string {
	for _, c := range cs {
		if c != nil && c.Spec.DataNote != "" {
			return "Poznámka k datům: " + plainNote(c.Spec.DataNote)
		}
	}
	return ""
}

// plainNote: a note without Charta's [text::explanation] markup.
func plainNote(s string) string {
	return noteMarkup.ReplaceAllString(s, "$1")
}

var noteMarkup = regexp.MustCompile(`\[([^\]:]+)::[^\]]*\]`)

func (a *app) textDoc(w http.ResponseWriter, r *http.Request) {
	info, sel, ok := a.selection(w, r)
	if !ok {
		return
	}
	var req struct {
		Charts []struct {
			Key string
			PNG []byte // base64 in the JSON
		}
		Grafy string // "prolozene" (under their sentences, the default), "konec" (all at the end), "zadne"
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	pngs := map[string][]byte{}
	for _, c := range req.Charts {
		pngs[c.Key] = c.PNG
	}
	d, err := a.demografie(r.Context(), info, sel)
	if err != nil {
		serverError(w, r, err)
		return
	}
	raw := d.hasModel && rawView(r)
	art := d.article(raw)

	doc := export.Doc{Title: info.Name + ": demografie", Lines: []string{strings.Join(views.FactLines(info), " · ")}}
	if d.hasModel {
		doc.Lines = append(doc.Lines, "Zobrazené: "+map[bool]string{false: "modelové hodnoty", true: "surové hodnoty"}[raw])
	}
	var cmp []string
	for _, c := range art.Comparators {
		if c.Short != c.Label && c.Short != "„"+c.Label+"“" {
			cmp = append(cmp, c.Short+" = "+c.Label)
		} else {
			cmp = append(cmp, c.Short)
		}
	}
	doc.Lines = append(doc.Lines, "Srovnání v textu: "+strings.Join(cmp, " · "))
	join := func(fs []narrative.Fact) string {
		var t []string
		for _, f := range fs {
			t = append(t, f.Text)
		}
		return strings.Join(t, " ")
	}
	// charts: under their sentences, or all in a last section with the caveats about them
	// (the text then goes without those caveats), or none (the caveats stay in the text)
	atEnd := export.Section{Heading: "Grafy"}
	for _, p := range art.Paragraphs {
		s := export.Section{Heading: p.Title}
		for _, b := range p.Blocks {
			eb := export.Block{Text: b.Text(), Notes: join(b.Notes)}
			if req.Grafy != "zadne" {
				for _, f := range b.Charts {
					if png := pngs[p.ID+"/"+f.ID]; len(png) > 0 {
						eb.Images = append(eb.Images, png)
						eb.Captions = append(eb.Captions, chartCaption(art.Charts[f.ChartID()], d.charts[f.ChartID()]))
					}
				}
			}
			if req.Grafy == "konec" && len(eb.Images) > 0 {
				atEnd.Blocks = append(atEnd.Blocks, export.Block{Images: eb.Images, Captions: eb.Captions, Notes: eb.Notes})
				eb.Images, eb.Captions, eb.Notes = nil, nil, ""
			}
			s.Blocks = append(s.Blocks, eb)
		}
		doc.Sections = append(doc.Sections, s)
	}
	if len(atEnd.Blocks) > 0 {
		doc.Sections = append(doc.Sections, atEnd)
	}
	doc.Notes = join(art.Loose)
	for _, g := range art.Glossary {
		doc.Glossary = append(doc.Glossary, export.Term{Term: g.Term, Text: g.Text})
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	page := scheme + "://" + r.Host + strings.TrimSuffix(strings.TrimSuffix(r.URL.Path, ".docx"), ".pdf")
	if raw {
		page += "?pohled=surove"
	}
	now := time.Now()
	doc.Footer = fmt.Sprintf("Zdroj: ČSÚ; text a odhady: Obce v kostce. Staženo %d. %d. %d z %s", now.Day(), now.Month(), now.Year(), page)

	var buf bytes.Buffer
	ext := path.Ext(r.URL.Path)
	if ext == ".pdf" {
		err = doc.PDF(&buf)
		w.Header().Set("Content-Type", "application/pdf")
	} else {
		err = doc.Docx(&buf)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="obcevkostce_%d_demografie%s"`, info.ID, ext))
	w.Write(buf.Bytes())
}
