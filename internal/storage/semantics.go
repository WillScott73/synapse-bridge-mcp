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

	"github.com/WillScott73/synapse-bridge-mcp/internal/embeddings"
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

var (
	wordSplitRE = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	nonWordRE   = regexp.MustCompile(`[^a-z0-9\s]+`)
)

type Processor struct {
	store    Store
	embedder embeddings.Embedder
}

func NewProcessor(store Store) *Processor {
	return &Processor{
		store:    store,
		embedder: embeddings.NewFromEnv(),
	}
}

func NewProcessorWithEmbedder(store Store, embedder embeddings.Embedder) *Processor {
	return &Processor{store: store, embedder: embedder}
}

func normalizeMergeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func normalizeSemanticText(s string) string {
	s = wordSplitRE.ReplaceAllString(s, `${1} ${2}`)
	s = strings.NewReplacer("-", " ", "_", " ", "/", " ", ".", " ").Replace(s)
	s = nonWordRE.ReplaceAllString(strings.ToLower(s), " ")
	return strings.Join(strings.Fields(s), " ")
}

func semanticTokens(text string) []string {
	normalized := normalizeSemanticText(text)
	if normalized == "" {
		return nil
	}
	words := strings.Fields(normalized)
	tokens := make([]string, 0, len(words))
	for _, w := range words {
		if len(w) < 3 || stopWords[w] {
			continue
		}
		tokens = append(tokens, w)
	}
	return tokens
}

func semanticTokenSet(text string) map[string]struct{} {
	result := make(map[string]struct{})
	for _, token := range semanticTokens(text) {
		result[token] = struct{}{}
	}
	return result
}

func semanticPhraseSet(text string) map[string]struct{} {
	tokens := semanticTokens(text)
	result := make(map[string]struct{})
	for i := 0; i < len(tokens)-1; i++ {
		result[tokens[i]+" "+tokens[i+1]] = struct{}{}
	}
	for i := 0; i < len(tokens)-2; i++ {
		result[tokens[i]+" "+tokens[i+1]+" "+tokens[i+2]] = struct{}{}
	}
	return result
}

func nameTokenSet(name string) map[string]struct{} {
	return semanticTokenSet(name)
}

func mergeSets(a, b map[string]struct{}) map[string]struct{} {
	result := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		result[k] = struct{}{}
	}
	for k := range b {
		result[k] = struct{}{}
	}
	return result
}

func overlapCount(a, b map[string]struct{}) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	score := 0
	for k := range a {
		if _, ok := b[k]; ok {
			score++
		}
	}
	return score
}

func containsAnyToken(text string, tokens map[string]struct{}) bool {
	if len(tokens) == 0 {
		return false
	}
	normalized := normalizeSemanticText(text)
	if normalized == "" {
		return false
	}
	for token := range tokens {
		if strings.Contains(normalized, token) {
			return true
		}
	}
	return false
}

func mergeUniqueStrings(existing []string, newItems []string) []string {
	seen := make(map[string]string)
	for _, item := range existing {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			key := normalizeMergeKey(trimmed)
			if _, ok := seen[key]; !ok {
				seen[key] = trimmed
			}
		}
	}
	for _, item := range newItems {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			key := normalizeMergeKey(trimmed)
			if _, ok := seen[key]; !ok {
				seen[key] = trimmed
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, seen[key])
	}
	return result
}

func (p *Processor) ExtractKeywords(text string) []string {
	tokens := semanticTokens(text)
	if len(tokens) == 0 {
		return nil
	}
	counts := make(map[string]int)
	for _, token := range tokens {
		counts[token]++
	}
	var keywords []string
	for token, count := range counts {
		if count >= 1 && len(token) > 3 {
			keywords = append(keywords, token)
		}
	}
	sort.Strings(keywords)
	return keywords
}

func (p *Processor) MergeKeywords(existing []string, newKeywords []string) []string {
	return mergeUniqueStrings(existing, newKeywords)
}

func (p *Processor) MergeEntities(existing []string, newEntities []string) []string {
	return mergeUniqueStrings(existing, newEntities)
}

func EntitySemanticText(entity *models.GlobalEntity) string {
	if entity == nil {
		return ""
	}
	parts := make([]string, 0, 4+len(entity.Facts))
	parts = append(parts, entity.Name, entity.Metadata.EntityType, strings.Join(entity.Metadata.Keywords, " "), strings.Join(entity.Metadata.RelatedEntities, " "))
	for _, fact := range entity.Facts {
		parts = append(parts, FactSemanticText(fact))
	}
	return strings.Join(parts, " ")
}

func (p *Processor) SemanticSimilarityScores(ctx context.Context, query string, candidates []string) ([]float64, error) {
	if p == nil || p.embedder == nil {
		return nil, embeddings.ErrUnavailable
	}
	if strings.TrimSpace(query) == "" || len(candidates) == 0 {
		return nil, nil
	}
	inputs := make([]string, 0, len(candidates)+1)
	inputs = append(inputs, query)
	inputs = append(inputs, candidates...)
	vectors, err := p.embedder.EmbedMany(ctx, inputs)
	if err != nil {
		return nil, err
	}
	if len(vectors) == 0 {
		return nil, nil
	}

	queryVec := vectors[0]
	scores := make([]float64, 0, len(candidates))
	for _, vec := range vectors[1:] {
		scores = append(scores, embeddings.CosineSimilarity(queryVec, vec))
	}
	return scores, nil
}

func (p *Processor) WarmEmbeddingTexts(ctx context.Context, texts []string) (int, error) {
	if p == nil || p.embedder == nil {
		return 0, embeddings.ErrUnavailable
	}
	unique := make([]string, 0, len(texts))
	seen := make(map[string]struct{}, len(texts))
	for _, text := range texts {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			continue
		}
		key := normalizeSemanticText(trimmed)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, trimmed)
	}
	if len(unique) == 0 {
		return 0, nil
	}
	if _, err := p.embedder.EmbedMany(ctx, unique); err != nil {
		return 0, err
	}
	return len(unique), nil
}

func entitySemanticSet(entity *models.GlobalEntity) map[string]struct{} {
	if entity == nil {
		return nil
	}
	result := make(map[string]struct{})
	for token := range nameTokenSet(entity.Name) {
		result[token] = struct{}{}
	}
	for token := range semanticTokenSet(entity.Metadata.EntityType) {
		result[token] = struct{}{}
	}
	for _, keyword := range entity.Metadata.Keywords {
		for token := range semanticTokenSet(keyword) {
			result[token] = struct{}{}
		}
	}
	for _, related := range entity.Metadata.RelatedEntities {
		for token := range nameTokenSet(related) {
			result[token] = struct{}{}
		}
	}
	for _, fact := range entity.Facts {
		for token := range semanticTokenSet(fact.Observation) {
			result[token] = struct{}{}
		}
		for token := range semanticTokenSet(string(fact.Type)) {
			result[token] = struct{}{}
		}
	}
	return result
}

func FactSemanticText(fact models.Fact) string {
	parts := []string{
		fact.Observation,
		string(fact.Type),
		fact.Source,
		fact.Author,
		fact.Profile,
	}
	return strings.Join(parts, " ")
}

func TextSemanticScore(query string, text string) int {
	queryTokens := semanticTokenSet(query)
	if len(queryTokens) == 0 {
		return 0
	}
	textTokens := semanticTokenSet(text)
	score := overlapCount(queryTokens, textTokens) * 2
	queryPhrases := semanticPhraseSet(query)
	if len(queryPhrases) > 0 {
		score += overlapCount(queryPhrases, semanticPhraseSet(text)) * 3
	}
	if strings.Contains(normalizeSemanticText(text), normalizeSemanticText(query)) {
		score += 4
	}
	if containsAnyToken(text, queryTokens) {
		score++
	}
	return score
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

func overlapScore(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	lookup := make(map[string]struct{}, len(a))
	for _, item := range a {
		lookup[normalizeMergeKey(item)] = struct{}{}
	}
	score := 0
	for _, item := range b {
		if _, ok := lookup[normalizeMergeKey(item)]; ok {
			score++
		}
	}
	return score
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

func (p *Processor) findFact(entity *models.GlobalEntity, targetFactID, targetObservation, query string) (models.Fact, int, bool) {
	trimmedID := strings.TrimSpace(targetFactID)
	trimmedObservation := strings.TrimSpace(targetObservation)
	trimmedQuery := strings.TrimSpace(query)

	for i := len(entity.Facts) - 1; i >= 0; i-- {
		fact := entity.Facts[i]
		if trimmedID != "" && strings.EqualFold(fact.ID, trimmedID) {
			return fact, i, true
		}
		if trimmedObservation != "" && strings.EqualFold(strings.TrimSpace(fact.Observation), trimmedObservation) {
			return fact, i, true
		}
	}

	if trimmedObservation == "" && trimmedQuery == "" {
		return models.Fact{}, -1, false
	}

	queryText := trimmedObservation
	if queryText == "" {
		queryText = trimmedQuery
	} else if trimmedQuery != "" {
		queryText = queryText + " " + trimmedQuery
	}
	queryTokens := semanticTokenSet(queryText)
	queryPhrases := semanticPhraseSet(queryText)
	bestScore := 0
	bestIndex := -1
	for i := len(entity.Facts) - 1; i >= 0; i-- {
		fact := entity.Facts[i]
		score := overlapCount(queryTokens, semanticTokenSet(FactSemanticText(fact))) * 2
		score += overlapCount(queryPhrases, semanticPhraseSet(fact.Observation)) * 3
		if strings.Contains(normalizeSemanticText(fact.Observation), normalizeSemanticText(queryText)) {
			score += 8
		}
		if strings.Contains(normalizeSemanticText(queryText), normalizeSemanticText(fact.Observation)) {
			score += 6
		}
		if strings.Contains(strings.ToLower(fact.Observation), "supersede") || strings.Contains(strings.ToLower(fact.Observation), "correction") {
			score--
		}
		if score > bestScore {
			bestScore = score
			bestIndex = i
		}
	}

	if bestIndex >= 0 && bestScore > 0 {
		return entity.Facts[bestIndex], bestIndex, true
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
	nextRelated := p.MergeEntities(entity.Metadata.RelatedEntities, suggested)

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

	target, targetIndex, ok := p.findFact(entity, targetFactID, targetObservation, correction+" "+replacement)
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
	nextRelated := p.MergeEntities(entity.Metadata.RelatedEntities, suggested)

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
	type scoredLink struct {
		name  string
		score float64
	}
	scored := make([]scoredLink, 0, len(entities))
	texts := make([]string, 0, len(entities))
	for _, e := range entities {
		name := strings.TrimSuffix(e, ".jsonl")
		if name == exclude {
			continue
		}
		other, err := p.store.LoadEntity(name)
		if err != nil {
			continue
		}
		if strings.EqualFold(name, exclude) {
			continue
		}
		texts = append(texts, EntitySemanticText(other))
		base := float64(TextSemanticScore(content, EntitySemanticText(other)))
		if overlapCount(semanticTokenSet(content), nameTokenSet(name)) > 0 {
			base += 2
		}
		for _, rel := range other.Metadata.RelatedEntities {
			if strings.EqualFold(rel, exclude) {
				base += 1
			}
		}
		scored = append(scored, scoredLink{name: name, score: base})
	}

	if len(scored) == 0 {
		return nil, nil
	}

	if scores, err := p.SemanticSimilarityScores(ctx, content, texts); err == nil && len(scores) == len(scored) {
		for i := range scored {
			scored[i].score = scored[i].score*0.7 + scores[i]*4
		}
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].name < scored[j].name
		}
		return scored[i].score > scored[j].score
	})
	for _, s := range scored {
		if s.score > 0 {
			related = append(related, s.name)
		}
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
