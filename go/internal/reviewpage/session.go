package reviewpage

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
)

// Options are the session's sampling settings.
type Options struct {
	Rate        float64 // the share of the judge-accepted items sampled (0.05)
	Minimum     int     // the least sample size (10)
	Seed        uint64  // the sample's random order; recorded in the sample id
	Scope       string  // names the sample: a store, or "review"
	Today       string  // YYYY-MM-DD, the date answers record
	MaxFailures int     // more failed sample cards than this and no bulk accept is offered (2)
}

// Session is one review: the papers, their files and the cards, guarded by one lock.
type Session struct {
	mu      sync.Mutex
	options Options
	papers  []*paperFiles
	cards   []*Card
	images  []string           // the files /img/N serves
	pools   map[string][]*Card // by kind, the judge-accepted cards in the sample's random order
}

// paperFiles are one paper and its relatex/ files as last read or written.
type paperFiles struct {
	Paper
	sidecar *figdesc.Sidecar
	judged  *judgefile.File
}

// Open reads every paper's relatex/ files and builds the queue.
func Open(papers []Paper, options Options) (*Session, error) {
	session := &Session{options: options, pools: map[string][]*Card{}}
	for index, paper := range papers {
		sidecar, err := figdesc.Read(filepath.Join(paper.Dir, figdesc.FileName))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", paper.Name, err)
		}
		judged, err := judgefile.Read(filepath.Join(paper.Dir, judgefile.FileName))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", paper.Name, err)
		}
		session.papers = append(session.papers, &paperFiles{Paper: paper, sidecar: sidecar, judged: judged})
		session.cards = append(session.cards, figureCards(index, paper, sidecar, judged)...)
		session.cards = append(session.cards, captionCards(index, paper, judged)...)
	}
	session.shufflePools()
	session.addImages()
	return session, nil
}

// poolNames are the sample pools, sorted: one per card kind and judge pair, each sampled on its own (a figure
// description and a colour caption are judged differently, and so are two pairs' accepts).
func (s *Session) poolNames() []string {
	names := make([]string, 0, len(s.pools))
	for name := range s.pools {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// shufflePools orders each kind's judge-accepted cards by the seed: the same papers, verdicts and
// seed give the same sample, also after a restart.
func (s *Session) shufflePools() {
	for _, card := range s.cards {
		if card.accept {
			s.pools[card.Pool] = append(s.pools[card.Pool], card)
		}
	}
	for _, name := range s.poolNames() {
		pool := s.pools[name]
		slices.SortFunc(pool, func(a, b *Card) int { return cmp.Compare(a.ID, b.ID) })
		// #nosec G404 -- the shuffle only orders the sample; the session token uses crypto/rand
		random := rand.New(rand.NewPCG(s.options.Seed, s.options.Seed^0x9e3779b97f4a7c15))
		random.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	}
}

// sampleSize is how many of pool cards the sample holds after failures failed cards: the base size
// (rate × pool, at least the minimum), doubled for each failure, never more than the pool.
func (s *Session) sampleSize(pool, failures int) int {
	size := max(int(math.Ceil(s.options.Rate*float64(pool))), s.options.Minimum)
	for range failures {
		if size >= pool {
			break
		}
		size *= 2
	}
	return min(size, pool)
}

// sample is a kind's current sample and its failures: the judge-accepted cards the author edited or
// rejected, in the sample or not. Each failure doubles the sample.
func (s *Session) sample(kind string) ([]*Card, int) {
	pool := s.pools[kind]
	failures := 0
	for _, card := range pool {
		failures += boolCount(card.Answer == judgefile.Rejected || card.Answer == judgefile.Edited)
	}
	return pool[:s.sampleSize(len(pool), failures)], failures
}

// KindStatus is what the page header says about one kind's sample.
type KindStatus struct {
	Kind      string `json:"kind"`
	Pool      int    `json:"pool"`
	Sample    int    `json:"sample"`
	Answered  int    `json:"answered"`
	Failures  int    `json:"failures"`
	Clean     bool   `json:"clean"`
	Withdrawn bool   `json:"withdrawn"`
	Bulk      int    `json:"bulk"`
	Bound     string `json:"bound,omitempty"`
}

// Status is the page header: the open escalations and revisions, and each kind's sample.
type Status struct {
	Escalate int                   `json:"escalate"`
	Revise   int                   `json:"revise"`
	Stale    int                   `json:"stale"`    // open cards whose verdict judged an older text
	Unjudged int                   `json:"unjudged"` // open cards the judge round never covered
	SampleID string                `json:"sample_id"`
	Kinds    map[string]KindStatus `json:"kinds"`
}

func (s *Session) status() Status {
	status := Status{SampleID: s.sampleID(), Kinds: map[string]KindStatus{}}
	for _, card := range s.cards {
		status.Escalate += boolCount(card.Group == GroupEscalate && card.Answer == "")
		status.Revise += boolCount(card.Group == GroupRevise && card.Answer == "")
		status.Stale += boolCount(card.Group == GroupStale && card.Answer == "")
		status.Unjudged += boolCount(card.Group == GroupUnjudged && card.Answer == "")
	}
	for _, name := range s.poolNames() {
		status.Kinds[name] = s.kindStatus(name)
	}
	return status
}

// kindStatus: clean when every sample card is answered and the failures stay within the limit; bulk
// counts the cards a bulk accept would close.
func (s *Session) kindStatus(kind string) KindStatus {
	cards, failures := s.sample(kind)
	status := KindStatus{Kind: poolKind(s.pools[kind]), Pool: len(s.pools[kind]), Sample: len(cards), Failures: failures, Withdrawn: failures > s.options.MaxFailures}
	for _, card := range cards {
		status.Answered += boolCount(card.Answer != "")
	}
	status.Clean = len(cards) > 0 && status.Answered == len(cards) && !status.Withdrawn
	status.Bulk = len(s.bulkTargets(kind))
	if len(cards) > 0 {
		status.Bound = fmt.Sprintf("%d failed of %d sampled; with none failed, the judges' accept is wrong for under %.1f%% "+
			"of such items (95%% confidence, rule of three)", failures, len(cards), min(100, 300.0/float64(len(cards))))
	}
	return status
}

// bulkTargets are a kind's pool cards outside its sample that nobody answered.
func (s *Session) bulkTargets(kind string) []*Card {
	cards, _ := s.sample(kind)
	targets := []*Card{}
	for _, card := range s.pools[kind][len(cards):] {
		if card.Answer == "" {
			targets = append(targets, card)
		}
	}
	return targets
}

// sampleID names the sample in what a bulk accept writes: scope, date and seed.
func (s *Session) sampleID() string {
	return s.options.Scope + "-" + s.options.Today + "-" + strconv.FormatUint(s.options.Seed, 16)
}

// queue is the cards the page shows, in its order: unanswered escalations, revisions and sample
// cards (in that order), then the answered ones; the pool outside the samples is not shown.
func (s *Session) queue() []*Card {
	sampled := map[*Card]bool{}
	for _, name := range s.poolNames() {
		cards, _ := s.sample(name)
		for _, card := range cards {
			sampled[card] = true
		}
	}
	rank := map[string]int{GroupEscalate: 0, GroupRevise: 1, GroupStale: 2, GroupUnjudged: 3, GroupSample: 4}
	queue := []*Card{}
	for _, card := range s.cards {
		if card.Group != GroupSample || sampled[card] {
			queue = append(queue, card)
		}
	}
	order := func(card *Card) int { return rank[card.Group] + 5*boolCount(card.Answer != "") }
	slices.SortStableFunc(queue, func(a, b *Card) int { return order(a) - order(b) })
	return queue
}

func cardID(paper int, kind, key string) string {
	return strconv.Itoa(paper) + "/" + kind + "/" + url.PathEscape(key)
}

// addImages gives each card's figure files an address, /img/N: only the files listed are served.
func (s *Session) addImages() {
	for _, card := range s.cards {
		card.Images = []string{}
		for _, file := range card.files {
			card.Images = append(card.Images, "/img/"+strconv.Itoa(len(s.images)))
			s.images = append(s.images, file)
		}
	}
}

func boolCount(flag bool) int {
	if flag {
		return 1
	}
	return 0
}

// poolKind is the card kind of a pool's cards.
func poolKind(pool []*Card) string {
	if len(pool) == 0 {
		return ""
	}
	return pool[0].Kind
}
