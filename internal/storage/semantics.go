package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
)

var stopWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "but": true,
	"is": true, "are": true, "was": true, "were": true, "be": true, "been": true,
	"in": true, "on": true, "at": true, "to": true, "for": true, "of": true,
	"with": true, "by": true, "it": true, "its": true, "that": true, "this": true,
	"which": true, "from": true, "as": true, "has": true, "have": true,
	"your": true, "more": true, "into": true, "than": true, "then": true, "them": true,
	"they": true, "their": true, "youre": true, "lets": true, "make": true, "made": true,
	"will": true, "can": true, "could": true, "should": true, "would": true, "using": true,
}

type Processor struct {
	store Store
}

func NewProcessor(store Store) *Processor {
	return &Processor{store: store}
}

func (p *Processor) ExtractKeywords(text string) []string {
	reg, _ := regexp.Compile("[^a-zA-Z0-9\\s]+")
	normalized := strings.NewReplacer("-", " ", "_", " ").Replace(text)
	cleanText := reg.ReplaceAllString(strings.ToLower(normalized), " ")
	words := strings.Fields(cleanText)
	counts := make(map[string]int)
	for _, w := range words {
		if len(w) < 3 || stopWords[w] {
			continue
		}
		counts[w]++
	}
	var keywords []string
	for w, count := range counts {
		if count >= 1 && len(w) > 3 && !stopWords[w] {
			keywords = append(keywords, w)
		}
	}
	sort.Strings(keywords)
	return keywords
}

func (p *Processor) MergeKeywords(existing []string, newKeywords []string) []string {
	kMap := make(map[string]bool)
	for _, k := range existing {
		kMap[strings.ToLower(k)] = true
	}
	for _, k := range newKeywords {
		kMap[strings.ToLower(k)] = true
	}
	var result []string
	for k := range kMap {
		result = append(result, k)
	}
	sort.Strings(result)
	return result
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	aa := append([]string(nil), a...)
	bb := append([]string(nil), b...)
	sort.Strings(aa)
	sort.Strings(bb)
	for i := range aa {
		if !strings.EqualFold(aa[i], bb[i]) {
			return false
		}
	}
	return true
}

func (p *Processor) persistFact(ctx context.Context, relPath string, entity *models.GlobalEntity, fact models.Fact, metadataChanged bool, message string) error {
	entity.Facts = append(entity.Facts, fact)
	if metadataChanged {
		data, err := entity.Serialize()
		if err != nil {
			return err
		}
		return p.store.Save(ctx, relPath, data, message)
	}

	factBytes, err := json.Marshal(fact)
	if err != nil {
		return err
	}
	factBytes = append(factBytes, '\n')
	return p.store.Append(ctx, relPath, factBytes, message)
}

func (p *Processor) factReference(entityName string, idx int, fact models.Fact) string {
	if strings.TrimSpace(fact.ID) != "" {
		return fact.ID
	}

	slug := strings.ToLower(strings.TrimSpace(fact.Observation))
	if len(slug) > 48 {
		slug = slug[:48]
	}
	slug = strings.NewReplacer(" ", "-", "\"", "", "'", "", ",", "", ".", "", ":", "", "/", "-", "\\", "-", "|", "-", "?", "").Replace(slug)
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "legacy"
	}
	return fmt.Sprintf("legacy-%s-%d-%s", entityName, idx, slug)
}

func (p *Processor) findFact(entity *models.GlobalEntity, targetFactID, targetObservation string) (models.Fact, int, bool) {
	trimmedID := strings.TrimSpace(targetFactID)
	trimmedObservation := strings.TrimSpace(targetObservation)

	for i := len(entity.Facts) - 1; i >= 0; i-- {
		fact := entity.Facts[i]
		if trimmedID != "" && strings.EqualFold(fact.ID, trimmedID) {
			return fact, i, true
		}
		if trimmedObservation != "" && strings.EqualFold(strings.TrimSpace(fact.Observation), trimmedObservation) {
			return fact, i, true
		}
	}

	if trimmedObservation == "" {
		return models.Fact{}, -1, false
	}

	for i := len(entity.Facts) - 1; i >= 0; i-- {
		fact := entity.Facts[i]
		if strings.Contains(strings.ToLower(fact.Observation), strings.ToLower(trimmedObservation)) {
			return fact, i, true
		}
	}

	return models.Fact{}, -1, false
}

func (p *Processor) ProcessAndSave(ctx context.Context, name, observation, entityType string, obsType models.ObservationType, author, profile, source string) error {
	entity, err := p.store.LoadEntity(name)
	existing := err == nil
	if err != nil {
		entity = &models.GlobalEntity{
			Name:     name,
			Metadata: models.NewMetadata(name, entityType),
		}
	}

	if entityType != "" {
		entity.Metadata.EntityType = entityType
	}
	existingName := entity.Metadata.Name
	entity.Metadata.Name = name
	entity.Metadata.LastUpdated = time.Now().Format(time.RFC3339)

	// 1. Update keywords
	newKeywords := p.ExtractKeywords(observation)
	nextKeywords := p.MergeKeywords(entity.Metadata.Keywords, newKeywords)

	// 2. Automated linking
	suggested, _ := p.SuggestLinks(ctx, observation, name)
	nextRelated := p.MergeKeywords(entity.Metadata.RelatedEntities, suggested)

	// 3. Add fact
	fact := models.NewFact(obsType, observation, source, author, profile)

	// 4. Persistence
	metadataChanged := existingName != name || !sameStringSet(entity.Metadata.Keywords, nextKeywords) || !sameStringSet(entity.Metadata.RelatedEntities, nextRelated)
	entity.Metadata.Keywords = nextKeywords
	entity.Metadata.RelatedEntities = nextRelated

	relPath := filepath.Join("global", name+".jsonl")
	if !existing || metadataChanged {
		return p.persistFact(ctx, relPath, entity, fact, true, fmt.Sprintf("Store global %s: %s", string(obsType), name))
	}

	return p.persistFact(ctx, relPath, entity, fact, false, fmt.Sprintf("Append global %s: %s", string(obsType), name))
}

func (p *Processor) SupersedeFact(ctx context.Context, name, targetFactID, targetObservation, correction, replacement, entityType, author, profile, source string, obsType models.ObservationType) error {
	entity, err := p.store.LoadEntity(name)
	existing := err == nil
	if err != nil {
		entity = &models.GlobalEntity{
			Name:     name,
			Metadata: models.NewMetadata(name, entityType),
		}
	}

	if entityType != "" {
		entity.Metadata.EntityType = entityType
	}
	entity.Metadata.Name = name
	entity.Metadata.LastUpdated = time.Now().Format(time.RFC3339)

	target, targetIndex, ok := p.findFact(entity, targetFactID, targetObservation)
	if !ok {
		return fmt.Errorf("could not find a memory to supersede")
	}

	ref := p.factReference(name, targetIndex, target)
	statement := strings.TrimSpace(correction)
	if statement == "" {
		statement = "No replacement text was provided."
	}
	if replacement != "" {
		statement = fmt.Sprintf("%s Replacement: %s", statement, replacement)
	}
	observed := fmt.Sprintf("Correction: supersedes %s. %s", ref, statement)

	fact := models.NewFact(obsType, observed, source, author, profile)
	fact.Supersedes = ref

	newKeywords := p.ExtractKeywords(target.Observation + " " + observed)
	if replacement != "" {
		newKeywords = p.MergeKeywords(newKeywords, p.ExtractKeywords(replacement))
	}
	nextKeywords := p.MergeKeywords(entity.Metadata.Keywords, newKeywords)
	suggested, _ := p.SuggestLinks(ctx, target.Observation+" "+observed, name)
	nextRelated := p.MergeKeywords(entity.Metadata.RelatedEntities, suggested)

	metadataChanged := !existing || !sameStringSet(entity.Metadata.Keywords, nextKeywords) || !sameStringSet(entity.Metadata.RelatedEntities, nextRelated)
	entity.Metadata.Keywords = nextKeywords
	entity.Metadata.RelatedEntities = nextRelated

	relPath := filepath.Join("global", name+".jsonl")
	return p.persistFact(ctx, relPath, entity, fact, metadataChanged, fmt.Sprintf("Supersede global memory: %s", name))
}

func (p *Processor) SuggestLinks(ctx context.Context, content string, exclude string) ([]string, error) {
	var related []string
	entities, err := p.store.List("global")
	if err != nil {
		return nil, err
	}
	newKeywords := p.ExtractKeywords(content)
	type scoredLink struct {
		name  string
		score int
	}
	var scored []scoredLink
	for _, e := range entities {
		name := strings.TrimSuffix(e, ".jsonl")
		if name == exclude {
			continue
		}
		other, err := p.store.LoadEntity(name)
		if err != nil {
			continue
		}
		score := 0
		for _, nk := range newKeywords {
			for _, ek := range other.Metadata.Keywords {
				if strings.EqualFold(nk, ek) {
					score++
					break
				}
			}
		}
		if strings.EqualFold(name, exclude) {
			continue
		}
		if score > 0 {
			scored = append(scored, scoredLink{name: name, score: score})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].name < scored[j].name
		}
		return scored[i].score > scored[j].score
	})
	for _, s := range scored {
		related = append(related, s.name)
	}
	return related, nil
}

func LoadEntityCommon(store Store, name string) (*models.GlobalEntity, error) {
	relPath := filepath.Join("global", name+".jsonl")
	data, err := store.Read(relPath)
	if err != nil {
		return nil, err
	}
	entity := &models.GlobalEntity{Name: name}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	lineNum := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if lineNum == 0 {
			if err := json.Unmarshal([]byte(line), &entity.Metadata); err != nil {
				return nil, err
			}
		} else {
			var fact models.Fact
			if err := json.Unmarshal([]byte(line), &fact); err == nil {
				entity.Facts = append(entity.Facts, fact)
			}
		}
		lineNum++
	}
	return entity, nil
}
