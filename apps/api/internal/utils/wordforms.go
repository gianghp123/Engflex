package utils

import (
	"sort"
	"strings"
)

// irregular maps a surface form to its base-form candidates. Only forms the
// suffix rules cannot derive (suppletive verbs, irregular plurals, irregular
// comparatives). Ambiguous forms keep multiple bases; the lookup's
// exact-key-first order is what resolves them safely.
var irregular = map[string][]string{
	"am": {"be"}, "is": {"be"}, "are": {"be"}, "was": {"be"}, "were": {"be"}, "been": {"be"},
	"has": {"have"}, "had": {"have"},
	"does": {"do"}, "did": {"do"}, "done": {"do"},
	"went": {"go"}, "gone": {"go"},
	"made": {"make"}, "said": {"say"}, "saw": {"see"}, "seen": {"see"},
	"took": {"take"}, "taken": {"take"}, "came": {"come"}, "got": {"get"},
	"gave": {"give"}, "given": {"give"}, "knew": {"know"}, "known": {"know"},
	"thought": {"think"}, "found": {"find"}, "told": {"tell"}, "felt": {"feel"},
	"left": {"leave"}, "kept": {"keep"}, "held": {"hold"}, "brought": {"bring"},
	"bought": {"buy"}, "wrote": {"write"}, "written": {"write"}, "ran": {"run"},
	"sat": {"sit"}, "stood": {"stand"}, "spoke": {"speak"}, "spoken": {"speak"},
	"ate": {"eat"}, "eaten": {"eat"},
	"children": {"child"}, "men": {"man"}, "women": {"woman"}, "people": {"person"},
	"feet": {"foot"}, "teeth": {"tooth"}, "mice": {"mouse"},
	"better": {"good", "well"}, "best": {"good", "well"},
	"worse": {"bad"}, "worst": {"bad"},
	// Additional high-frequency irregulars the suffix rules cannot derive.
	"spent": {"spend"}, "sent": {"send"}, "paid": {"pay"}, "met": {"meet"},
	"won": {"win"}, "sold": {"sell"}, "lost": {"lose"}, "built": {"build"},
	"caught": {"catch"}, "taught": {"teach"}, "fought": {"fight"},
	"drove": {"drive"}, "driven": {"drive"}, "broke": {"break"}, "broken": {"break"},
	"fell": {"fall"}, "fallen": {"fall"}, "grew": {"grow"}, "grown": {"grow"},
	"began": {"begin"}, "begun": {"begin"}, "drank": {"drink"}, "drunk": {"drink"},
	"sang": {"sing"}, "sung": {"sing"}, "rang": {"ring"}, "rung": {"ring"},
	"swam": {"swim"}, "swum": {"swim"}, "threw": {"throw"}, "thrown": {"throw"},
	"flew": {"fly"}, "flown": {"fly"}, "drew": {"draw"}, "drawn": {"draw"},
	"wore": {"wear"}, "worn": {"wear"}, "chose": {"choose"}, "chosen": {"choose"},
	"forgot": {"forget"}, "forgotten": {"forget"}, "hid": {"hide"}, "hidden": {"hide"},
	"rose": {"rise"}, "risen": {"rise"}, "shook": {"shake"}, "shaken": {"shake"},
	"bit": {"bite"}, "bitten": {"bite"}, "bled": {"bleed"}, "dealt": {"deal"},
	"dug": {"dig"}, "fed": {"feed"}, "hung": {"hang"}, "led": {"lead"},
	"rode": {"ride"}, "ridden": {"ride"}, "sought": {"seek"}, "shot": {"shoot"},
	"slept": {"sleep"}, "slid": {"slide"}, "stole": {"steal"}, "stolen": {"steal"},
	"stuck": {"stick"}, "struck": {"strike"}, "swept": {"sweep"},
	"swung": {"swing"}, "wept": {"weep"}, "woke": {"wake"}, "woken": {"wake"},
}

// endsDoubledConsonant reports whether s ends in the same consonant twice
// ("stop" + "ped" → "stopp"). Go's regexp has no backreferences, so this is a
// plain scan; the consonant set is engclaw's [b-df-hj-np-tv-z].
func endsDoubledConsonant(s string) bool {
	if len(s) < 2 {
		return false
	}
	last := s[len(s)-1]
	return last == s[len(s)-2] && strings.ContainsRune("bcdfghjklmnpqrstvwxyz", rune(last))
}

// BaseFormCandidates returns base-form candidates for an inflected English
// term, most likely first. It is a lookup aid only: the caller tries the exact
// term key first, so a surface form that is itself a headword ("found",
// "left") never resolves to a different entry.
func BaseFormCandidates(term string) []string {
	word := strings.ToLower(strings.TrimSpace(term))
	if word == "" {
		return nil
	}
	if bases, ok := irregular[word]; ok {
		return append([]string(nil), bases...)
	}
	var out []string
	strip := func(suffix string, endings ...string) {
		if !strings.HasSuffix(word, suffix) {
			return
		}
		stem := strings.TrimSuffix(word, suffix)
		if len(stem) < 2 {
			return
		}
		for _, e := range endings {
			out = append(out, stem+e)
		}
	}
	undouble := func(suffix string) {
		if !strings.HasSuffix(word, suffix) {
			return
		}
		stem := strings.TrimSuffix(word, suffix)
		if len(stem) > 2 && endsDoubledConsonant(stem) {
			out = append(out, stem[:len(stem)-1])
		}
	}
	// Order matters: most-likely derivations first.
	strip("'s", "")
	strip("ies", "y", "ie")
	strip("ves", "f", "fe")
	strip("es", "e", "")
	strip("s", "")
	strip("ied", "y")
	undouble("ed")
	strip("ed", "e", "")
	undouble("ing")
	// "lying"/"dying"/"tying" have a one-letter stem before "ying"; the
	// generic strip() drops it, so restore "-ie" explicitly.
	if strings.HasSuffix(word, "ying") {
		stem := strings.TrimSuffix(word, "ying")
		if len(stem) >= 1 {
			out = append(out, stem+"ie")
		}
	}
	strip("ing", "e", "")
	strip("ier", "y")
	strip("iest", "y")
	undouble("er")
	strip("er", "e", "")
	undouble("est")
	strip("est", "e", "")

	seen := make(map[string]bool)
	var dedup []string
	for _, c := range out {
		if c == word || seen[c] || len(c) < 2 {
			continue
		}
		seen[c] = true
		dedup = append(dedup, c)
	}
	return dedup
}

// WordFormGroup is one labelled morphology row for a headword. Labels are
// English learning content ("past tense", "plural"), not UI chrome.
type WordFormGroup struct {
	FormType string
	Forms    []string
}

// irregularVerbForms holds the tenses suffix rules cannot derive. A verb not
// listed here falls back to the regular -s/-ing/-ed rules.
var irregularVerbForms = map[string]struct {
	third      []string
	past       []string
	participle []string
}{
	"be":         {third: []string{"am", "is", "are"}, past: []string{"was", "were"}, participle: []string{"been"}},
	"have":       {third: []string{"has"}, past: []string{"had"}, participle: []string{"had"}},
	"do":         {third: []string{"does"}, past: []string{"did"}, participle: []string{"done"}},
	"go":         {third: []string{"goes"}, past: []string{"went"}, participle: []string{"gone"}},
	"make":       {past: []string{"made"}, participle: []string{"made"}},
	"say":        {past: []string{"said"}, participle: []string{"said"}},
	"see":        {past: []string{"saw"}, participle: []string{"seen"}},
	"take":       {past: []string{"took"}, participle: []string{"taken"}},
	"come":       {past: []string{"came"}, participle: []string{"come"}},
	"become":     {past: []string{"became"}, participle: []string{"become"}},
	"get":        {past: []string{"got"}, participle: []string{"got"}},
	"give":       {past: []string{"gave"}, participle: []string{"given"}},
	"know":       {past: []string{"knew"}, participle: []string{"known"}},
	"think":      {past: []string{"thought"}, participle: []string{"thought"}},
	"find":       {past: []string{"found"}, participle: []string{"found"}},
	"tell":       {past: []string{"told"}, participle: []string{"told"}},
	"feel":       {past: []string{"felt"}, participle: []string{"felt"}},
	"leave":      {past: []string{"left"}, participle: []string{"left"}},
	"keep":       {past: []string{"kept"}, participle: []string{"kept"}},
	"hold":       {past: []string{"held"}, participle: []string{"held"}},
	"bring":      {past: []string{"brought"}, participle: []string{"brought"}},
	"buy":        {past: []string{"bought"}, participle: []string{"bought"}},
	"write":      {past: []string{"wrote"}, participle: []string{"written"}},
	"run":        {past: []string{"ran"}, participle: []string{"run"}},
	"sit":        {past: []string{"sat"}, participle: []string{"sat"}},
	"stand":      {past: []string{"stood"}, participle: []string{"stood"}},
	"understand": {past: []string{"understood"}, participle: []string{"understood"}},
	"speak":      {past: []string{"spoke"}, participle: []string{"spoken"}},
	"eat":        {past: []string{"ate"}, participle: []string{"eaten"}},
	"spend":      {past: []string{"spent"}, participle: []string{"spent"}},
	"send":       {past: []string{"sent"}, participle: []string{"sent"}},
	"pay":        {past: []string{"paid"}, participle: []string{"paid"}},
	"meet":       {past: []string{"met"}, participle: []string{"met"}},
	"win":        {past: []string{"won"}, participle: []string{"won"}},
	"sell":       {past: []string{"sold"}, participle: []string{"sold"}},
	"lose":       {past: []string{"lost"}, participle: []string{"lost"}},
	"build":      {past: []string{"built"}, participle: []string{"built"}},
	"catch":      {past: []string{"caught"}, participle: []string{"caught"}},
	"teach":      {past: []string{"taught"}, participle: []string{"taught"}},
	"fight":      {past: []string{"fought"}, participle: []string{"fought"}},
	"drive":      {past: []string{"drove"}, participle: []string{"driven"}},
	"break":      {past: []string{"broke"}, participle: []string{"broken"}},
	"fall":       {past: []string{"fell"}, participle: []string{"fallen"}},
	"grow":       {past: []string{"grew"}, participle: []string{"grown"}},
	"begin":      {past: []string{"began"}, participle: []string{"begun"}},
	"drink":      {past: []string{"drank"}, participle: []string{"drunk"}},
	"sing":       {past: []string{"sang"}, participle: []string{"sung"}},
	"ring":       {past: []string{"rang"}, participle: []string{"rung"}},
	"swim":       {past: []string{"swam"}, participle: []string{"swum"}},
	"throw":      {past: []string{"threw"}, participle: []string{"thrown"}},
	"fly":        {past: []string{"flew"}, participle: []string{"flown"}},
	"draw":       {past: []string{"drew"}, participle: []string{"drawn"}},
	"wear":       {past: []string{"wore"}, participle: []string{"worn"}},
	"choose":     {past: []string{"chose"}, participle: []string{"chosen"}},
	"forget":     {past: []string{"forgot"}, participle: []string{"forgotten"}},
	"hide":       {past: []string{"hid"}, participle: []string{"hidden"}},
	"rise":       {past: []string{"rose"}, participle: []string{"risen"}},
	"shake":      {past: []string{"shook"}, participle: []string{"shaken"}},
	"bite":       {past: []string{"bit"}, participle: []string{"bitten"}},
	"bleed":      {past: []string{"bled"}, participle: []string{"bled"}},
	"deal":       {past: []string{"dealt"}, participle: []string{"dealt"}},
	"dig":        {past: []string{"dug"}, participle: []string{"dug"}},
	"feed":       {past: []string{"fed"}, participle: []string{"fed"}},
	"hang":       {past: []string{"hung"}, participle: []string{"hung"}},
	"lead":       {past: []string{"led"}, participle: []string{"led"}},
	"ride":       {past: []string{"rode"}, participle: []string{"ridden"}},
	"seek":       {past: []string{"sought"}, participle: []string{"sought"}},
	"shoot":      {past: []string{"shot"}, participle: []string{"shot"}},
	"sleep":      {past: []string{"slept"}, participle: []string{"slept"}},
	"slide":      {past: []string{"slid"}, participle: []string{"slid"}},
	"steal":      {past: []string{"stole"}, participle: []string{"stolen"}},
	"stick":      {past: []string{"stuck"}, participle: []string{"stuck"}},
	"strike":     {past: []string{"struck"}, participle: []string{"struck"}},
	"sweep":      {past: []string{"swept"}, participle: []string{"swept"}},
	"swing":      {past: []string{"swung"}, participle: []string{"swung"}},
	"weep":       {past: []string{"wept"}, participle: []string{"wept"}},
	"wake":       {past: []string{"woke"}, participle: []string{"woken"}},
	"read":       {past: []string{"read"}, participle: []string{"read"}},
}

// irregularPlurals covers the common nouns suffix rules get wrong, including
// the f/fe words that become -ves. Words not listed follow the regular rules.
var irregularPlurals = map[string]string{
	"child": "children", "man": "men", "woman": "women", "person": "people",
	"foot": "feet", "tooth": "teeth", "mouse": "mice", "goose": "geese",
	"ox": "oxen", "datum": "data", "criterion": "criteria", "phenomenon": "phenomena",
	"crisis": "crises", "analysis": "analyses", "basis": "bases", "thesis": "theses",
	"index": "indices", "matrix": "matrices", "vertex": "vertices",
	"leaf": "leaves", "life": "lives", "knife": "knives", "wife": "wives",
	"wolf": "wolves", "shelf": "shelves", "half": "halves", "calf": "calves",
	"loaf": "loaves", "thief": "thieves", "self": "selves", "elf": "elves",
	"scarf": "scarves", "potato": "potatoes", "tomato": "tomatoes", "hero": "heroes",
	"echo": "echoes",
}

type irregularComparison struct {
	comparative []string
	superlative []string
}

var irregularComparisons = map[string]irregularComparison{
	"good":   {comparative: []string{"better"}, superlative: []string{"best"}},
	"well":   {comparative: []string{"better"}, superlative: []string{"best"}},
	"bad":    {comparative: []string{"worse"}, superlative: []string{"worst"}},
	"far":    {comparative: []string{"farther", "further"}, superlative: []string{"farthest", "furthest"}},
	"little": {comparative: []string{"less"}, superlative: []string{"least"}},
	"many":   {comparative: []string{"more"}, superlative: []string{"most"}},
	"much":   {comparative: []string{"more"}, superlative: []string{"most"}},
}

var doubleFinalConsonant = map[string]bool{
	"admit": true, "begin": true, "commit": true, "control": true, "forget": true,
	"occur": true, "patrol": true, "prefer": true, "refer": true, "regret": true,
}

// WordFormGroups returns the labelled forms a learner expects under a
// headword. It is deliberately conservative: a word with no reliable form
// (a phrase, an unknown POS, a long adjective) returns nil instead of a guess.
func WordFormGroups(term, pos string) []WordFormGroup {
	word := strings.ToLower(strings.TrimSpace(term))
	if !isPlainWord(word) {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(pos)) {
	case "verb":
		return verbFormGroups(word)
	case "noun":
		return nounFormGroups(word)
	case "adjective":
		return adjectiveFormGroups(word)
	case "adverb":
		if comparison, ok := irregularComparisons[word]; ok {
			return comparisonGroups(comparison)
		}
	}
	return nil
}

// FormTypeFor labels the surface form that resolved a lookup ("past tense"
// for ran under run). An exact headword hit has no form type.
func FormTypeFor(term, pos, surface string) string {
	needle := strings.ToLower(strings.TrimSpace(surface))
	if needle == "" {
		return ""
	}
	for _, group := range WordFormGroups(term, pos) {
		for _, form := range group.Forms {
			if strings.EqualFold(form, needle) {
				return group.FormType
			}
		}
	}
	return ""
}

func verbFormGroups(word string) []WordFormGroup {
	if word == "be" {
		return []WordFormGroup{
			{FormType: "present", Forms: []string{"am", "is", "are"}},
			{FormType: "present participle", Forms: []string{"being"}},
			{FormType: "past tense", Forms: []string{"was", "were"}},
			{FormType: "past participle", Forms: []string{"been"}},
		}
	}
	groups := make([]WordFormGroup, 0, 3)
	third := []string{thirdPerson(word)}
	past := []string{}
	participle := []string{}
	if irregular, ok := irregularVerbForms[word]; ok {
		if len(irregular.third) > 0 {
			third = irregular.third
		}
		past = irregular.past
		participle = irregular.participle
	} else if surfaces := irregularSurfacesByBase[word]; len(surfaces) > 0 {
		// An irregular we have not labelled: show the known surfaces instead of
		// inventing a regular past ("teached").
		groups = append(groups, WordFormGroup{FormType: "irregular forms", Forms: surfaces})
		past = nil
		participle = nil
	} else {
		past = []string{edForm(word)}
		participle = past
	}
	groups = append([]WordFormGroup{
		{FormType: "third-person singular", Forms: third},
		{FormType: "present participle", Forms: []string{ingForm(word)}},
	}, groups...)
	return appendTenseGroups(groups, past, participle)
}

func nounFormGroups(word string) []WordFormGroup {
	if plural, ok := irregularPlurals[word]; ok {
		return []WordFormGroup{{FormType: "plural", Forms: []string{plural}}}
	}
	return []WordFormGroup{{FormType: "plural", Forms: []string{pluralForm(word)}}}
}

func adjectiveFormGroups(word string) []WordFormGroup {
	if comparison, ok := irregularComparisons[word]; ok {
		return comparisonGroups(comparison)
	}
	if syllableCount(word) > 1 && !(strings.HasSuffix(word, "y") && syllableCount(word) <= 2) {
		return nil
	}
	return []WordFormGroup{
		{FormType: "comparative", Forms: []string{comparativeForm(word)}},
		{FormType: "superlative", Forms: []string{superlativeForm(word)}},
	}
}

func comparisonGroups(comparison irregularComparison) []WordFormGroup {
	groups := make([]WordFormGroup, 0, 2)
	if len(comparison.comparative) > 0 {
		groups = append(groups, WordFormGroup{FormType: "comparative", Forms: comparison.comparative})
	}
	if len(comparison.superlative) > 0 {
		groups = append(groups, WordFormGroup{FormType: "superlative", Forms: comparison.superlative})
	}
	return groups
}

func appendTenseGroups(groups []WordFormGroup, past, participle []string) []WordFormGroup {
	if len(past) == 0 && len(participle) == 0 {
		return groups
	}
	if sameStrings(past, participle) {
		return append(groups, WordFormGroup{FormType: "past / past participle", Forms: past})
	}
	if len(past) > 0 {
		groups = append(groups, WordFormGroup{FormType: "past tense", Forms: past})
	}
	if len(participle) > 0 {
		groups = append(groups, WordFormGroup{FormType: "past participle", Forms: participle})
	}
	return groups
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isPlainWord(word string) bool {
	if len(word) < 2 {
		return false
	}
	for i := 0; i < len(word); i++ {
		if word[i] < 'a' || word[i] > 'z' {
			return false
		}
	}
	return true
}

func isVowel(letter byte) bool {
	return strings.ContainsRune("aeiou", rune(letter))
}

func syllableCount(word string) int {
	count := 0
	inVowel := false
	for i := 0; i < len(word); i++ {
		vowel := isVowel(word[i]) || word[i] == 'y'
		if vowel && !inVowel {
			count++
		}
		inVowel = vowel
	}
	return count
}

func thirdPerson(word string) string {
	if strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") ||
		strings.HasSuffix(word, "z") || strings.HasSuffix(word, "ch") ||
		strings.HasSuffix(word, "sh") || strings.HasSuffix(word, "o") {
		return word + "es"
	}
	if strings.HasSuffix(word, "y") && len(word) > 1 && !isVowel(word[len(word)-2]) {
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}

func ingForm(word string) string {
	if strings.HasSuffix(word, "ie") {
		return word[:len(word)-2] + "ying"
	}
	if strings.HasSuffix(word, "e") && !strings.HasSuffix(word, "ee") {
		return word[:len(word)-1] + "ing"
	}
	if shouldDouble(word) {
		return word + word[len(word)-1:] + "ing"
	}
	return word + "ing"
}

func edForm(word string) string {
	if strings.HasSuffix(word, "e") {
		return word + "d"
	}
	if strings.HasSuffix(word, "y") && len(word) > 1 && !isVowel(word[len(word)-2]) {
		return word[:len(word)-1] + "ied"
	}
	if shouldDouble(word) {
		return word + word[len(word)-1:] + "ed"
	}
	return word + "ed"
}

func comparativeForm(word string) string {
	if strings.HasSuffix(word, "y") && len(word) > 1 && !isVowel(word[len(word)-2]) {
		return word[:len(word)-1] + "ier"
	}
	if strings.HasSuffix(word, "e") {
		return word + "r"
	}
	if shouldDouble(word) {
		return word + word[len(word)-1:] + "er"
	}
	return word + "er"
}

func superlativeForm(word string) string {
	if strings.HasSuffix(word, "y") && len(word) > 1 && !isVowel(word[len(word)-2]) {
		return word[:len(word)-1] + "iest"
	}
	if strings.HasSuffix(word, "e") {
		return word + "st"
	}
	if shouldDouble(word) {
		return word + word[len(word)-1:] + "est"
	}
	return word + "est"
}

func shouldDouble(word string) bool {
	if len(word) < 3 {
		return false
	}
	last := word[len(word)-1]
	previous := word[len(word)-2]
	before := word[len(word)-3]
	if !isVowel(previous) || isVowel(last) || isVowel(before) {
		return false
	}
	if last == 'w' || last == 'x' || last == 'y' {
		return false
	}
	return syllableCount(word) == 1 || doubleFinalConsonant[word]
}

func pluralForm(word string) string {
	if strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") ||
		strings.HasSuffix(word, "z") || strings.HasSuffix(word, "ch") ||
		strings.HasSuffix(word, "sh") {
		return word + "es"
	}
	if strings.HasSuffix(word, "y") && len(word) > 1 && !isVowel(word[len(word)-2]) {
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}

// irregularSurfacesByBase is a deterministic reverse of the lookup table. It is
// used only for verbs whose parts are not in irregularVerbForms.
var irregularSurfacesByBase = func() map[string][]string {
	out := make(map[string][]string)
	for surface, bases := range irregular {
		for _, base := range bases {
			out[base] = append(out[base], surface)
		}
	}
	for base := range out {
		sort.Strings(out[base])
	}
	return out
}()
