package wrapped

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	// FilmVersion identifies the data contract consumed by the Wrapped film
	// template and renderer. Bump it when film beats, copy or layout change.
	FilmVersion = 1

	FilmScopePersonal = "personal"
	FilmScopePublic   = "public"

	FilmVariantFull  = "full"
	FilmVariantLight = "light"
	FilmVariantEmpty = "empty"
)

// FilmModel is the versioned, preformatted input for the Wrapped film
// template. It contains only display-ready copy and numbers so the renderer
// remains a dumb, deterministic layout pass. Every beat carries fallback copy
// so sparse or privacy-filtered shares still produce a coherent film.
type FilmModel struct {
	FilmVersion        int           `json:"film_version"`
	CalculationVersion int           `json:"calculation_version,omitempty"`
	Year               int           `json:"year"`
	Scope              string        `json:"scope"`
	Variant            string        `json:"variant"`
	Eligibility        string        `json:"eligibility,omitempty"`
	Eligible           bool          `json:"eligible"`
	IsPartialYear      bool          `json:"is_partial_year,omitempty"`
	Title              FilmTitle     `json:"title"`
	ShowingUp          FilmShowingUp `json:"showing_up"`
	Work               FilmWork      `json:"work"`
	Rhythm             FilmRhythm    `json:"rhythm"`
	Style              FilmStyle     `json:"style"`
	Standout           FilmStandout  `json:"standout"`
	Frontier           FilmFrontier  `json:"frontier"`
	Close              FilmClose     `json:"close"`
}

type FilmTitle struct {
	Kicker   string `json:"kicker"`
	Headline string `json:"headline"`
	Product  string `json:"product"`
	Identity string `json:"identity"`
}

type FilmShowingUp struct {
	Available       bool     `json:"available"`
	Eyebrow         string   `json:"eyebrow"`
	ActiveDays      int      `json:"active_days,omitempty"`
	ActiveDaysText  string   `json:"active_days_text,omitempty"`
	Caption         string   `json:"caption,omitempty"`
	GoalDays        int      `json:"goal_days,omitempty"`
	GoalDaysLabel   string   `json:"goal_days_label,omitempty"`
	GoalDaysCaption string   `json:"goal_days_caption,omitempty"`
	StreakDays      int      `json:"streak_days,omitempty"`
	ProofsSolved    int      `json:"proofs_solved,omitempty"`
	ConsistencyPct  float64  `json:"consistency_pct,omitempty"`
	Chips           []string `json:"chips,omitempty"`
	ShowGrid        bool     `json:"show_grid,omitempty"`
	FallbackTitle   string   `json:"fallback_title"`
	FallbackCaption string   `json:"fallback_caption"`
}

type FilmDomainBar struct {
	Label    string  `json:"label"`
	Value    int     `json:"value"`
	WidthPct float64 `json:"width_pct"`
}

type FilmWork struct {
	Available       bool            `json:"available"`
	XpEyebrow       string          `json:"xp_eyebrow"`
	Xp              int             `json:"xp,omitempty"`
	XpText          string          `json:"xp_text,omitempty"`
	XpCaption       string          `json:"xp_caption,omitempty"`
	Pills           []string        `json:"pills,omitempty"`
	DomainsEyebrow  string          `json:"domains_eyebrow"`
	Headline        string          `json:"headline,omitempty"`
	Subline         string          `json:"subline,omitempty"`
	Domains         []FilmDomainBar `json:"domains,omitempty"`
	DomainsNote     string          `json:"domains_note,omitempty"`
	FallbackTitle   string          `json:"fallback_title"`
	FallbackCaption string          `json:"fallback_caption"`
}

type FilmRhythm struct {
	Available        bool   `json:"available"`
	Eyebrow          string `json:"eyebrow"`
	Chronotype       string `json:"chronotype,omitempty"`
	Pct              int    `json:"pct,omitempty"`
	PctText          string `json:"pct_text,omitempty"`
	PctCaption       string `json:"pct_caption,omitempty"`
	WindowLabel      string `json:"window_label,omitempty"`
	WindowStartHour  int    `json:"window_start_hour,omitempty"`
	WindowEndHour    int    `json:"window_end_hour,omitempty"`
	PeakWeekday      string `json:"peak_weekday,omitempty"`
	PeakPill         string `json:"peak_pill,omitempty"`
	FallbackHeadline string `json:"fallback_headline"`
	FallbackCaption  string `json:"fallback_caption"`
}

type FilmStyle struct {
	Available      bool     `json:"available"`
	Eyebrow        string   `json:"eyebrow"`
	Title          string   `json:"title"`
	Tagline        string   `json:"tagline"`
	Evidence       string   `json:"evidence"`
	SecondaryLabel string   `json:"secondary_label,omitempty"`
	Secondary      []string `json:"secondary,omitempty"`
}

type FilmStandout struct {
	Available        bool     `json:"available"`
	Eyebrow          string   `json:"eyebrow"`
	Rank             int      `json:"rank,omitempty"`
	RankText         string   `json:"rank_text,omitempty"`
	CohortLabel      string   `json:"cohort_label,omitempty"`
	Badge            string   `json:"badge,omitempty"`
	TitlesLabel      string   `json:"titles_label,omitempty"`
	Titles           []string `json:"titles,omitempty"`
	FallbackHeading1 string   `json:"fallback_heading_1"`
	FallbackHeading2 string   `json:"fallback_heading_2"`
	FallbackLine     string   `json:"fallback_line"`
}

type FilmFrontier struct {
	Available       bool     `json:"available"`
	Eyebrow         string   `json:"eyebrow"`
	Title           string   `json:"title,omitempty"`
	TitleLines      []string `json:"title_lines,omitempty"`
	PrereqPill      string   `json:"prereq_pill,omitempty"`
	ReadyLine       string   `json:"ready_line,omitempty"`
	SupportingLine  string   `json:"supporting_line,omitempty"`
	FallbackTitle   string   `json:"fallback_title"`
	FallbackCaption string   `json:"fallback_caption"`
}

type FilmClose struct {
	Headline string `json:"headline"`
	Caption  string `json:"caption"`
	Brand    string `json:"brand"`
	Legal    string `json:"legal"`
	URL      string `json:"url"`
}

type filmInputs struct {
	year               int
	calculationVersion int
	scope              string
	eligibility        string
	isPartialYear      bool
	displayName        string
	username           string
	headline           HeadlineStats
	haveHeadline       bool
	rhythm             *StudyRhythm
	domains            *DomainSummary
	mastery            *MasterySummary
	archetype          *Archetype
	frontier           *FrontierRecommendation
	competitive        *CompetitiveSummary
	proofsSolved       int
}

// BuildFilmModel derives the personal film model from a frozen Wrapped payload.
func BuildFilmModel(p Payload) FilmModel {
	eligibility := normalizeFilmEligibility(string(p.Eligibility), p.Headline.TotalAttempts, p.Headline.ActiveDays)
	comp := &p.Competitive
	if strings.EqualFold(strings.TrimSpace(p.Identity.LeaderboardPrivacy), "hidden") {
		comp = nil
	}
	proofsSolved := 0
	if p.Transformation != nil && p.Transformation.ProofsSolvedYear > 0 {
		proofsSolved = p.Transformation.ProofsSolvedYear
	} else if p.Proofs.ReasoningSolved > 0 {
		proofsSolved = p.Proofs.ReasoningSolved
	}
	return buildFilmModel(filmInputs{
		year:               p.Year,
		calculationVersion: int(p.CalculationVersion),
		scope:              FilmScopePersonal,
		eligibility:        eligibility,
		isPartialYear:      p.IsPartialYear,
		displayName:        p.Identity.DisplayName,
		username:           p.Identity.Username,
		headline:           p.Headline,
		haveHeadline:       true,
		rhythm:             p.StudyRhythm,
		domains:            &p.Domains,
		mastery:            &p.Mastery,
		archetype:          p.Archetype,
		frontier:           p.Frontier,
		competitive:        comp,
		proofsSolved:       proofsSolved,
	})
}

// BuildPublicFilmModel derives the film model for a public share payload. It
// only reads sections that BuildPublicSharePayload has already approved and
// scrubbed, so unapproved sections cannot leak into a shared film.
func BuildPublicFilmModel(pub PublicSharePayload) FilmModel {
	attempts := 0
	activeDays := 0
	headline := HeadlineStats{}
	if pub.Headline != nil {
		headline = *pub.Headline
		attempts = headline.TotalAttempts
		activeDays = headline.ActiveDays
	}
	eligibility := normalizeFilmEligibility(string(pub.Eligibility), attempts, activeDays)
	proofsSolved := 0
	if pub.Proofs != nil {
		proofsSolved = pub.Proofs.ReasoningSolved
	} else if pub.Transformation != nil {
		proofsSolved = pub.Transformation.ProofsSolvedYear
	}
	return buildFilmModel(filmInputs{
		year:          pub.Year,
		scope:         FilmScopePublic,
		eligibility:   eligibility,
		isPartialYear: pub.IsPartialYear,
		displayName:   pub.DisplayName,
		headline:      headline,
		haveHeadline:  pub.Headline != nil,
		rhythm:        pub.StudyRhythm,
		domains:       pub.Domains,
		mastery:       pub.Mastery,
		archetype:     pub.Archetype,
		frontier:      pub.Frontier,
		competitive:   pub.Competitive,
		proofsSolved:  proofsSolved,
	})
}

func buildFilmModel(in filmInputs) FilmModel {
	eligible := in.eligibility != EligibilityIneligible
	if eligible && !in.haveHeadline && in.rhythm == nil && in.domains == nil && in.mastery == nil &&
		in.archetype == nil && in.frontier == nil && in.competitive == nil && in.proofsSolved == 0 {
		// Public shares can be approved for sections that do not include
		// headline stats. Keep the film available when the payload has any
		// shareable section, but treat a truly empty snapshot as ineligible.
		eligible = false
	}
	variant := FilmVariantFull
	if !eligible {
		variant = FilmVariantEmpty
	} else if in.eligibility == EligibilityLight {
		variant = FilmVariantLight
	}

	inputs := in
	if !eligible {
		inputs.headline = HeadlineStats{}
		inputs.rhythm = nil
		inputs.domains = nil
		inputs.mastery = nil
		inputs.archetype = nil
		inputs.frontier = nil
		inputs.competitive = nil
		inputs.proofsSolved = 0
	}

	model := FilmModel{
		FilmVersion:        FilmVersion,
		CalculationVersion: inputs.calculationVersion,
		Year:               inputs.year,
		Scope:              inputs.scope,
		Variant:            variant,
		Eligibility:        inputs.eligibility,
		Eligible:           eligible,
		IsPartialYear:      inputs.isPartialYear,
		Title:              buildFilmTitle(inputs.year, inputs.displayName, inputs.username),
		ShowingUp:          buildFilmShowingUp(inputs.headline, inputs.proofsSolved, inputs.haveHeadline),
		Work:               buildFilmWork(inputs.year, inputs.headline, inputs.domains, inputs.mastery, inputs.haveHeadline),
		Rhythm:             buildFilmRhythm(inputs.rhythm),
		Style:              buildFilmStyle(inputs.archetype, inputs.headline, inputs.haveHeadline),
		Standout:           buildFilmStandout(inputs.competitive, inputs.headline),
		Frontier:           buildFilmFrontier(inputs.frontier),
		Close:              buildFilmClose(eligible),
	}
	return model
}

func normalizeFilmEligibility(eligibility string, attempts, activeDays int) string {
	switch eligibility {
	case EligibilityFull, EligibilityLight, EligibilityIneligible:
		return eligibility
	}
	if attempts <= 0 && activeDays <= 0 {
		return EligibilityIneligible
	}
	if attempts >= FullMinAttempts && activeDays >= FullMinActiveDays {
		return EligibilityFull
	}
	return EligibilityLight
}

func buildFilmTitle(year int, displayName, username string) FilmTitle {
	display := strings.TrimSpace(displayName)
	handle := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	identity := display
	switch {
	case display == "" && handle == "":
		identity = "Mathua learner"
	case handle == "":
		identity = display
	case display == "":
		identity = "@" + handle
	default:
		identity = display + " · @" + handle
	}
	return FilmTitle{
		Kicker:   "A YEAR ON MATHUA",
		Headline: strconv.Itoa(year),
		Product:  "Mathua Wrapped",
		Identity: identity,
	}
}

func buildFilmShowingUp(h HeadlineStats, proofsSolved int, haveHeadline bool) FilmShowingUp {
	out := FilmShowingUp{
		Eyebrow:         "SHOWING UP",
		FallbackTitle:   "Your year on Mathua",
		FallbackCaption: "Every session counts.",
	}
	if !haveHeadline {
		return out
	}
	activeDays := maxInt(0, h.ActiveDays)
	attempts := maxInt(0, h.TotalAttempts)
	if activeDays == 0 && attempts == 0 {
		return out
	}
	goalDays := clampInt(h.DaysMetDailyGoal, 0, activeDays)
	streak := clampInt(h.LongestStreakDays, 0, activeDays)
	proofs := maxInt(0, proofsSolved)
	consistency := clampFloat(h.ConsistencyPct, 0, 100)

	out.Available = true
	out.ActiveDays = activeDays
	out.ActiveDaysText = strconv.Itoa(activeDays)
	out.Caption = fmt.Sprintf("%s you showed up", pluralWord(activeDays, "day", "days"))
	out.GoalDays = goalDays
	out.GoalDaysLabel = fmt.Sprintf("%d %s", goalDays, pluralWord(goalDays, "goal day", "goal days"))
	out.GoalDaysCaption = fmt.Sprintf("out of %d %s shown", activeDays, pluralWord(activeDays, "day", "days"))
	out.StreakDays = streak
	out.ProofsSolved = proofs
	out.ConsistencyPct = consistency
	out.ShowGrid = activeDays > 0

	chips := make([]string, 0, 3)
	if streak > 0 {
		chips = append(chips, fmt.Sprintf("%d-day run", streak))
	}
	if proofs > 0 {
		chips = append(chips, fmt.Sprintf("%d %s", proofs, pluralWord(proofs, "proof solved", "proofs solved")))
	}
	if consistency > 0 {
		chips = append(chips, formatFilmPct(consistency)+"% of year")
	}
	out.Chips = chips
	return out
}

func buildFilmWork(year int, h HeadlineStats, domains *DomainSummary, mastery *MasterySummary, haveHeadline bool) FilmWork {
	out := FilmWork{
		XpEyebrow:       "XP EARNED",
		DomainsEyebrow:  "YOUR PRACTICE",
		FallbackTitle:   "Every problem adds up.",
		FallbackCaption: "Each attempt builds toward mastery.",
	}
	if !haveHeadline {
		return out
	}
	xp := maxInt(0, h.NetXP)
	attempts := maxInt(0, h.TotalAttempts)
	concepts := maxInt(0, h.ConceptsMastered)
	if xp == 0 && attempts == 0 && concepts == 0 {
		return out
	}

	out.Available = true
	out.Xp = xp
	out.XpText = commaInt(xp)
	out.XpCaption = fmt.Sprintf("XP earned in %d", year)

	pills := make([]string, 0, 2)
	if concepts > 0 {
		pills = append(pills, fmt.Sprintf("%d %s", concepts, pluralWord(concepts, "concept mastered", "concepts mastered")))
	}
	if h.AccuracyPct > 0 {
		pills = append(pills, formatFilmPct(h.AccuracyPct)+"% accuracy")
	}
	out.Pills = pills

	bars := make([]FilmDomainBar, 0, 4)
	if domains != nil {
		sorted := make([]DomainStat, 0, len(domains.Breakdown))
		for _, d := range domains.Breakdown {
			if d.MasteredInYear > 0 {
				sorted = append(sorted, d)
			}
		}
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].MasteredInYear > sorted[j].MasteredInYear
		})
		maxValue := 0
		if len(sorted) > 0 {
			maxValue = sorted[0].MasteredInYear
		}
		for _, d := range sorted {
			if len(bars) >= 4 {
				break
			}
			label := strings.TrimSpace(d.Label)
			if label == "" {
				label = formatDomainLabel(d.Domain)
			}
			if label == "" {
				continue
			}
			widthPct := 0.0
			if maxValue > 0 {
				widthPct = math.Round(float64(d.MasteredInYear)/float64(maxValue)*1000) / 10
			}
			bars = append(bars, FilmDomainBar{
				Label:    label,
				Value:    d.MasteredInYear,
				WidthPct: widthPct,
			})
		}
	}
	out.Domains = bars

	if concepts > 0 {
		out.Headline = fmt.Sprintf("%d %s", concepts, pluralWord(concepts, "concept mastered", "concepts mastered"))
	} else {
		out.Headline = "Building your foundation"
	}
	subParts := make([]string, 0, 2)
	if h.AccuracyPct > 0 {
		subParts = append(subParts, formatFilmPct(h.AccuracyPct)+"% practice accuracy")
	}
	explored := 0
	if domains != nil && domains.DomainsExplored > 0 {
		explored = domains.DomainsExplored
	} else if len(bars) > 0 {
		explored = len(bars)
	}
	if explored > 0 {
		subParts = append(subParts, fmt.Sprintf("%d %s explored", explored, pluralWord(explored, "domain", "domains")))
	}
	if len(subParts) == 0 && attempts > 0 {
		subParts = append(subParts, fmt.Sprintf("%d %s", attempts, pluralWord(attempts, "attempt", "attempts")))
	}
	if len(subParts) == 0 && xp > 0 {
		subParts = append(subParts, fmt.Sprintf("%d XP earned", xp))
	}
	out.Subline = strings.Join(subParts, " · ")

	if len(bars) > 0 {
		out.DomainsEyebrow = "WHERE YOU SPENT YOUR TIME"
	}
	if mastery != nil && mastery.TotalMasteredAllTime > 0 {
		out.DomainsNote = fmt.Sprintf("%d %s mastered all time", mastery.TotalMasteredAllTime, pluralWord(mastery.TotalMasteredAllTime, "concept", "concepts"))
	} else if len(bars) == 0 {
		out.DomainsNote = "Your first concepts are within reach."
	}
	return out
}

func buildFilmRhythm(r *StudyRhythm) FilmRhythm {
	out := FilmRhythm{
		Eyebrow:          "YOUR RHYTHM",
		FallbackHeadline: "You made time for Mathua.",
		FallbackCaption:  "Every session adds up.",
	}
	if r == nil {
		return out
	}
	chronotype := strings.TrimSpace(r.Chronotype)
	if chronotype == "" {
		return out
	}

	pct := clampInt(r.PeakWindowPct, 0, 100)
	start := strings.TrimSpace(r.PeakWindowStartUTC)
	end := strings.TrimSpace(r.PeakWindowEndUTC)
	if start == "" || end == "" || pct == 0 {
		if m := rhythmProseRegex.FindStringSubmatch(r.ChronotypeDetail); len(m) == 3 {
			if start == "" {
				start = m[1]
			}
			if end == "" {
				end = m[2]
			}
		}
	}
	if pct == 0 {
		if m := rhythmPctRegex.FindStringSubmatch(r.ChronotypeDetail); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil {
				pct = clampInt(n, 0, 100)
			}
		}
	}
	if start == "" || end == "" {
		start, end = rhythmWindowForChronotype(chronotype)
	}
	startHour, okStart := parseFilmHour(start)
	endHour, okEnd := parseFilmHour(end)
	if pct == 0 || !okStart || !okEnd {
		return out
	}

	out.Available = true
	out.Eyebrow = strings.ToUpper(chronotype) + " · YOUR RHYTHM"
	out.Chronotype = chronotype
	out.Pct = pct
	out.PctText = fmt.Sprintf("%d%%", pct)
	out.PctCaption = "of attempts landed"
	out.WindowLabel = start + "–" + end + " UTC"
	out.WindowStartHour = startHour
	out.WindowEndHour = endHour
	out.PeakWeekday = strings.TrimSpace(r.PeakWeekday)
	if out.PeakWeekday != "" {
		out.PeakPill = "Peaking on " + pluralWeekday(out.PeakWeekday)
	}
	return out
}

func rhythmWindowForChronotype(chronotype string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(chronotype)) {
	case "early riser":
		return "05:00", "10:59"
	case "midday grinder":
		return "11:00", "16:59"
	case "evening builder":
		return "17:00", "22:59"
	case "night owl":
		return "23:00", "04:59"
	default:
		return "", ""
	}
}

func buildFilmStyle(arch *Archetype, h HeadlineStats, haveHeadline bool) FilmStyle {
	out := FilmStyle{
		Eyebrow:  "YOUR 2026 STYLE",
		Title:    "Your Year on Mathua",
		Tagline:  "You built understanding one session at a time.",
		Evidence: defaultFilmEvidence(h, haveHeadline),
	}
	if arch == nil {
		return out
	}
	title := strings.TrimSpace(arch.Title)
	if title == "" {
		return out
	}
	out.Available = true
	out.Title = title
	if tagline := strings.TrimSpace(arch.Tagline); tagline != "" {
		out.Tagline = tagline
	}
	if evidence := strings.TrimSpace(arch.Evidence); evidence != "" {
		out.Evidence = evidence
	}
	secondary := make([]string, 0, len(arch.SecondaryStrengths))
	for _, s := range arch.SecondaryStrengths {
		s = strings.TrimSpace(s)
		if s != "" && len(secondary) < 3 {
			secondary = append(secondary, s)
		}
	}
	if len(secondary) > 0 {
		out.Secondary = secondary
		out.SecondaryLabel = "ALSO IN YOUR MIX"
	}
	return out
}

func defaultFilmEvidence(h HeadlineStats, haveHeadline bool) string {
	if !haveHeadline {
		return "Every session counts."
	}
	activeDays := maxInt(0, h.ActiveDays)
	attempts := maxInt(0, h.TotalAttempts)
	switch {
	case activeDays > 0 && attempts > 0:
		return fmt.Sprintf("%d %s of practice with %d %s.", activeDays, pluralWord(activeDays, "day", "days"), attempts, pluralWord(attempts, "attempt", "attempts"))
	case activeDays > 0:
		return fmt.Sprintf("%d %s of practice.", activeDays, pluralWord(activeDays, "day", "days"))
	case attempts > 0:
		return fmt.Sprintf("%d %s in the books.", attempts, pluralWord(attempts, "attempt", "attempts"))
	default:
		return "Every session counts."
	}
}

func buildFilmStandout(comp *CompetitiveSummary, h HeadlineStats) FilmStandout {
	parts := make([]string, 0, 2)
	if h.ActiveDays > 0 {
		parts = append(parts, fmt.Sprintf("%d %s of practice", h.ActiveDays, pluralWord(h.ActiveDays, "day", "days")))
	}
	if h.ConceptsMastered > 0 {
		parts = append(parts, fmt.Sprintf("%d %s mastered", h.ConceptsMastered, pluralWord(h.ConceptsMastered, "concept", "concepts")))
	}
	fallbackLine := "Every step counts."
	if len(parts) > 0 {
		fallbackLine = strings.Join(parts, ". ") + "."
	}
	out := FilmStandout{
		Eyebrow:          "STANDOUT",
		FallbackHeading1: "A year of",
		FallbackHeading2: "real progress.",
		FallbackLine:     fallbackLine,
	}
	if comp == nil || comp.HiddenByPrivacy || comp.AnnualRank <= 0 || comp.CohortSize <= 0 {
		return out
	}
	out.Available = true
	out.Rank = comp.AnnualRank
	out.RankText = fmt.Sprintf("#%d", comp.AnnualRank)
	out.CohortLabel = fmt.Sprintf("of %d %s", comp.CohortSize, pluralWord(comp.CohortSize, "learner", "learners"))
	badgeParts := make([]string, 0, 2)
	if comp.TopPercentile > 0 {
		badgeParts = append(badgeParts, "Top "+formatFilmPct(comp.TopPercentile)+"%")
	}
	if tier := strings.TrimSpace(comp.PeakLeagueTier); tier != "" {
		badgeParts = append(badgeParts, titleCaseFilmWord(tier))
	}
	out.Badge = strings.Join(badgeParts, " · ")

	titles := make([]string, 0, len(comp.Titles))
	for _, t := range comp.Titles {
		label := strings.TrimSpace(t.Label)
		if label != "" && len(titles) < 3 {
			titles = append(titles, label)
		}
	}
	if len(titles) > 0 {
		out.Titles = titles
		out.TitlesLabel = "TITLES EARNED"
	}
	return out
}

func buildFilmFrontier(f *FrontierRecommendation) FilmFrontier {
	out := FilmFrontier{
		Eyebrow:         "UP NEXT · YOUR FRONTIER",
		FallbackTitle:   "Your next step is yours.",
		FallbackCaption: "Keep showing up in 2027.",
	}
	if f == nil {
		return out
	}
	label := strings.TrimSpace(f.DomainLabel)
	if label == "" {
		label = formatDomainLabel(f.Domain)
	}
	if label == "" {
		return out
	}
	out.Available = true
	out.Title = label
	out.TitleLines = splitFilmTitle(label)

	if f.MasteredPrereqCount > 0 {
		out.PrereqPill = fmt.Sprintf("%d %s mastered", f.MasteredPrereqCount, pluralWord(f.MasteredPrereqCount, "prerequisite", "prerequisites"))
	} else {
		out.PrereqPill = "Ready to start"
	}
	ready := len(f.ReadyConcepts)
	if ready > 0 {
		out.ReadyLine = fmt.Sprintf("%d %s ready to unlock", ready, pluralWord(ready, "concept", "concepts"))
	} else {
		out.ReadyLine = "New concepts are waiting"
	}
	supporting := make([]string, 0, 3)
	for _, s := range f.SupportingDomains {
		s = strings.TrimSpace(s)
		if s != "" && len(supporting) < 3 {
			supporting = append(supporting, s)
		}
	}
	if len(supporting) > 0 {
		out.SupportingLine = "Built on " + joinFilmWords(supporting)
	}
	return out
}

func buildFilmClose(eligible bool) FilmClose {
	caption := "Your next unlock is waiting."
	if !eligible {
		caption = "Your 2026 is still unwritten."
	}
	return FilmClose{
		Headline: "Keep going.",
		Caption:  caption,
		Brand:    "Mathua",
		Legal:    "Open source · MIT",
		URL:      "mathua.com/wrapped",
	}
}

func splitFilmTitle(label string) []string {
	fields := strings.Fields(label)
	if len(fields) <= 1 || len(label) <= 16 {
		return []string{label}
	}
	bestSplit := 1
	bestDiff := -1
	for i := 1; i < len(fields); i++ {
		left := strings.Join(fields[:i], " ")
		right := strings.Join(fields[i:], " ")
		diff := absInt(len(left) - len(right))
		if bestDiff == -1 || diff < bestDiff {
			bestDiff = diff
			bestSplit = i
		}
	}
	// Avoid a very unbalanced split such as one long word plus a short word
	// when a later split is nearly as balanced.
	for i := 1; i < len(fields); i++ {
		left := strings.Join(fields[:i], " ")
		right := strings.Join(fields[i:], " ")
		if maxInt(len(left), len(right)) <= 18 {
			if bestDiff == -1 || absInt(len(left)-len(right)) <= bestDiff+2 {
				bestSplit = i
				break
			}
		}
	}
	return []string{
		strings.Join(fields[:bestSplit], " "),
		strings.Join(fields[bestSplit:], " "),
	}
}

func parseFilmHour(clock string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(clock), ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	return hour, true
}

func formatFilmPct(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	if v < 0 {
		v = 0
	}
	rounded := math.Round(v*10) / 10
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func commaInt(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.Itoa(n)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

func pluralWord(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

func pluralWeekday(day string) string {
	day = strings.TrimSpace(day)
	if day == "" {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(day), "s") {
		return day
	}
	return day + "s"
}

func joinFilmWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	case 2:
		return words[0] + " and " + words[1]
	default:
		return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
	}
}

func titleCaseFilmWord(word string) string {
	word = strings.TrimSpace(word)
	if word == "" {
		return ""
	}
	r := []rune(strings.ToLower(word))
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]
	return string(r)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

var (
	rhythmPctRegex   = regexp.MustCompile(`(\d{1,3})\s*%`)
	rhythmProseRegex = regexp.MustCompile(`between\s+(\d{1,2}:\d{2})\s+(?:and|to)\s+(\d{1,2}:\d{2})`)
)
