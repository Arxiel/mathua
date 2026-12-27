package wrapped

import (
	"encoding/json"
	"strings"
	"testing"
)

func filmDemoPayload() Payload {
	return Payload{
		Year:               2026,
		CalculationVersion: 4,
		Eligibility:        EligibilityFull,
		Identity: IdentitySummary{
			DisplayName:        "Emmy Noether",
			Username:           "emmy",
			LeaderboardPrivacy: "named",
		},
		Headline: HeadlineStats{
			NetXP:               16020,
			GrossXP:             16020,
			TotalAttempts:       736,
			CorrectAttempts:     617,
			AccuracyPct:         83.8,
			ConceptsMastered:    23,
			ActiveDays:          157,
			ConsistencyPct:      43.7,
			LongestStreakDays:   16,
			DaysMetDailyGoal:    138,
			ActiveAnswerMinutes: 393,
			DailyXPGoal:         50,
		},
		StudyRhythm: &StudyRhythm{
			PeakWeekday:         "Monday",
			PeakWeekdayAttempts: 182,
			WeekdayCounts:       [7]int{182, 92, 148, 86, 124, 56, 48},
			PeakHourUTC:         20,
			Chronotype:          "Evening Builder",
			ChronotypeDetail:    "78% of your attempts landed between 17:00 and 22:59 UTC, peaking on Mondays.",
		},
		Domains: DomainSummary{
			TopDomain:       "linear_algebra",
			TopDomainLabel:  "Linear Algebra",
			DomainsExplored: 4,
			Breakdown: []DomainStat{
				{Domain: "linear_algebra", Label: "Linear Algebra", MasteredInYear: 14, Attempts: 312},
				{Domain: "calculus_1", Label: "Calculus I", MasteredInYear: 5, Attempts: 244},
				{Domain: "probability", Label: "Probability Theory", MasteredInYear: 2, Attempts: 108},
				{Domain: "algebra", Label: "Algebra", MasteredInYear: 2, Attempts: 72},
			},
		},
		Mastery: MasterySummary{
			MasteredInYear:       23,
			TotalMasteredAllTime: 107,
			FirstTryMasteries:    9,
		},
		Transformation: &TransformationSummary{
			Available:        true,
			ProofsSolvedYear: 8,
		},
		Proofs: ProofSummary{
			ReasoningAttempts:       8,
			ReasoningSolved:         8,
			DistinctExercisesSolved: 8,
			FormalProofsSolved:      4,
			BestScore:               96,
		},
		Competitive: CompetitiveSummary{
			AnnualRank:          1,
			CohortSize:          420,
			TopPercentile:       1,
			PeakLeagueTier:      "platinum",
			LeagueWeeksCompeted: 5,
			Titles: []EarnedTitle{
				{Label: "Weekly Champion"},
				{Label: "Monthly Champion"},
				{Label: "Consistent Contender"},
			},
		},
		Archetype: &Archetype{
			ID:                 "proof_builder",
			Title:              "The Proof Builder",
			Tagline:            "You test assumptions, verify arguments and build proofs from first principles.",
			Evidence:           "Solved 8 Reasoning Lab exercises (4 formal proofs) with 83.8% practice accuracy.",
			SecondaryStrengths: []string{"The Foundation Architect", "The Consistent Learner"},
		},
		Frontier: &FrontierRecommendation{
			Domain:      "differential_equations",
			DomainLabel: "Differential Equations",
			Explanation: "You built strong foundations in Linear Algebra and Calculus I. Differential Equations is your next frontier.",
			Evidence:    "12 concept(s) in Differential Equations have all prerequisites satisfied.",
			ReadyConcepts: []FrontierConcept{
				{Label: "Separable differential equations"},
				{Label: "Eigenvalue solutions of linear systems"},
				{Label: "Phase portraits and stability"},
			},
			MasteredPrereqCount: 14,
			SupportingDomains:   []string{"Linear Algebra", "Calculus I"},
		},
	}
}

func filmLightPayload() Payload {
	return Payload{
		Year:        2026,
		Eligibility: EligibilityLight,
		Identity: IdentitySummary{
			DisplayName: "Ada Lovelace",
			Username:    "ada",
		},
		Headline: HeadlineStats{
			NetXP:             80,
			TotalAttempts:     6,
			CorrectAttempts:   4,
			AccuracyPct:       66.7,
			ConceptsMastered:  1,
			ActiveDays:        2,
			ConsistencyPct:    0.5,
			LongestStreakDays: 2,
			DaysMetDailyGoal:  1,
		},
		Domains: DomainSummary{
			DomainsExplored: 1,
			Breakdown: []DomainStat{
				{Domain: "algebra", Label: "Algebra", MasteredInYear: 1},
			},
		},
		Mastery: MasterySummary{MasteredInYear: 1, TotalMasteredAllTime: 1},
		Archetype: &Archetype{
			Title:           "The Curious Starter",
			Tagline:         "You turn questions into first steps.",
			Evidence:        "Started 6 exercises across 2 days.",
			IsLightFallback: true,
		},
	}
}

func filmSparsePayload() Payload {
	return Payload{
		Year: 2026,
		Identity: IdentitySummary{
			DisplayName: "Alexandria Catherine Montgomery",
			Username:    "alexandria-montgomery",
		},
		Headline: HeadlineStats{
			NetXP:             10,
			TotalAttempts:     1,
			CorrectAttempts:   1,
			AccuracyPct:       100,
			ConceptsMastered:  0,
			ActiveDays:        1,
			ConsistencyPct:    0.3,
			LongestStreakDays: 1,
			DaysMetDailyGoal:  0,
		},
	}
}

func TestBuildFilmModelFullDemo(t *testing.T) {
	m := BuildFilmModel(filmDemoPayload())
	if m.FilmVersion != FilmVersion {
		t.Fatalf("film_version = %d, want %d", m.FilmVersion, FilmVersion)
	}
	if m.Scope != FilmScopePersonal || m.Variant != FilmVariantFull || !m.Eligible {
		t.Fatalf("scope/variant/eligible = %q/%q/%v", m.Scope, m.Variant, m.Eligible)
	}
	if m.CalculationVersion != 4 {
		t.Fatalf("calculation_version = %d, want 4", m.CalculationVersion)
	}
	if m.Title.Kicker != "A YEAR ON MATHUA" || m.Title.Headline != "2026" ||
		m.Title.Product != "Mathua Wrapped" || m.Title.Identity != "Emmy Noether · @emmy" {
		t.Fatalf("unexpected title: %+v", m.Title)
	}

	su := m.ShowingUp
	if !su.Available || su.ActiveDays != 157 || su.ActiveDaysText != "157" ||
		su.Caption != "days you showed up" || su.GoalDays != 138 ||
		su.GoalDaysLabel != "138 goal days" || su.GoalDaysCaption != "out of 157 days shown" ||
		su.StreakDays != 16 || su.ProofsSolved != 8 || !su.ShowGrid {
		t.Fatalf("unexpected showing_up: %+v", su)
	}
	wantChips := []string{"16-day run", "8 proofs solved", "43.7% of year"}
	if strings.Join(su.Chips, "|") != strings.Join(wantChips, "|") {
		t.Fatalf("chips = %v, want %v", su.Chips, wantChips)
	}

	work := m.Work
	if !work.Available || work.Xp != 16020 || work.XpText != "16,020" ||
		work.XpCaption != "XP earned in 2026" || work.XpEyebrow != "XP EARNED" {
		t.Fatalf("unexpected work summary: %+v", work)
	}
	wantPills := []string{"23 concepts mastered", "83.8% accuracy"}
	if strings.Join(work.Pills, "|") != strings.Join(wantPills, "|") {
		t.Fatalf("pills = %v, want %v", work.Pills, wantPills)
	}
	if work.Headline != "23 concepts mastered" ||
		work.Subline != "83.8% practice accuracy · 4 domains explored" ||
		work.DomainsNote != "107 concepts mastered all time" ||
		work.DomainsEyebrow != "WHERE YOU SPENT YOUR TIME" {
		t.Fatalf("unexpected work copy: %+v", work)
	}
	if len(work.Domains) != 4 {
		t.Fatalf("domains = %v, want 4 bars", work.Domains)
	}
	wantBars := []FilmDomainBar{
		{Label: "Linear Algebra", Value: 14, WidthPct: 100},
		{Label: "Calculus I", Value: 5, WidthPct: 35.7},
		{Label: "Probability Theory", Value: 2, WidthPct: 14.3},
		{Label: "Algebra", Value: 2, WidthPct: 14.3},
	}
	for i, want := range wantBars {
		if work.Domains[i] != want {
			t.Fatalf("domain bar %d = %+v, want %+v", i, work.Domains[i], want)
		}
	}

	r := m.Rhythm
	if !r.Available || r.Chronotype != "Evening Builder" || r.Eyebrow != "EVENING BUILDER · YOUR RHYTHM" ||
		r.Pct != 78 || r.PctText != "78%" || r.PctCaption != "of attempts landed" ||
		r.WindowLabel != "17:00–22:59 UTC" || r.WindowStartHour != 17 || r.WindowEndHour != 22 ||
		r.PeakPill != "Peaking on Mondays" {
		t.Fatalf("unexpected rhythm: %+v", r)
	}

	style := m.Style
	if !style.Available || style.Title != "The Proof Builder" ||
		style.Tagline != "You test assumptions, verify arguments and build proofs from first principles." ||
		style.Evidence != "Solved 8 Reasoning Lab exercises (4 formal proofs) with 83.8% practice accuracy." ||
		style.SecondaryLabel != "ALSO IN YOUR MIX" ||
		strings.Join(style.Secondary, "|") != "The Foundation Architect|The Consistent Learner" {
		t.Fatalf("unexpected style: %+v", style)
	}

	st := m.Standout
	if !st.Available || st.Rank != 1 || st.RankText != "#1" || st.CohortLabel != "of 420 learners" ||
		st.Badge != "Top 1% · Platinum" || st.TitlesLabel != "TITLES EARNED" ||
		strings.Join(st.Titles, "|") != "Weekly Champion|Monthly Champion|Consistent Contender" {
		t.Fatalf("unexpected standout: %+v", st)
	}

	f := m.Frontier
	if !f.Available || f.Title != "Differential Equations" ||
		strings.Join(f.TitleLines, "|") != "Differential|Equations" ||
		f.PrereqPill != "14 prerequisites mastered" ||
		f.ReadyLine != "3 concepts ready to unlock" ||
		f.SupportingLine != "Built on Linear Algebra and Calculus I" {
		t.Fatalf("unexpected frontier: %+v", f)
	}

	if m.Close.Headline != "Keep going." || m.Close.Caption != "Your next unlock is waiting." ||
		m.Close.Brand != "Mathua" || m.Close.Legal != "Open source · MIT" ||
		m.Close.URL != "mathua.com/wrapped" {
		t.Fatalf("unexpected close: %+v", m.Close)
	}
}

func TestBuildFilmModelStructuredRhythmAndLegacyCompatibility(t *testing.T) {
	p := filmDemoPayload()
	p.StudyRhythm = &StudyRhythm{
		Chronotype:         "Early Riser",
		PeakWeekday:        "Tuesday",
		PeakWindowStartUTC: "05:00",
		PeakWindowEndUTC:   "10:59",
		PeakWindowPct:      64,
	}
	r := BuildFilmModel(p).Rhythm
	if !r.Available || r.Pct != 64 || r.WindowLabel != "05:00–10:59 UTC" ||
		r.WindowStartHour != 5 || r.WindowEndHour != 10 ||
		r.Eyebrow != "EARLY RISER · YOUR RHYTHM" || r.PeakPill != "Peaking on Tuesdays" {
		t.Fatalf("structured rhythm not preferred: %+v", r)
	}

	p.StudyRhythm = &StudyRhythm{
		Chronotype:       "Evening Builder",
		ChronotypeDetail: "No percentage in this legacy prose.",
	}
	if got := BuildFilmModel(p).Rhythm; got.Available {
		t.Fatalf("legacy prose without pct should be unavailable, got %+v", got)
	}
}

func TestComputeStudyRhythmStructuredFields(t *testing.T) {
	var hours [24]int
	hours[10] = 10
	hours[12] = 12
	hours[18] = 40
	hours[19] = 20
	hours[20] = 18
	weekdays := [7]int{50, 10, 10, 10, 10, 5, 5}
	r := computeStudyRhythm(weekdays, hours, 100)
	if r == nil {
		t.Fatal("expected study rhythm")
	}
	if r.Chronotype != "Evening Builder" || r.PeakWeekday != "Monday" ||
		r.PeakWindowStartUTC != "17:00" || r.PeakWindowEndUTC != "22:59" ||
		r.PeakWindowPct != 78 {
		t.Fatalf("unexpected structured rhythm: %+v", r)
	}
	if !strings.Contains(r.ChronotypeDetail, "78%") {
		t.Fatalf("detail missing pct: %q", r.ChronotypeDetail)
	}
}

func TestBuildFilmModelLight(t *testing.T) {
	m := BuildFilmModel(filmLightPayload())
	if !m.Eligible || m.Variant != FilmVariantLight || m.Eligibility != EligibilityLight {
		t.Fatalf("variant/eligibility = %q/%q eligible=%v", m.Variant, m.Eligibility, m.Eligible)
	}
	if m.Title.Identity != "Ada Lovelace · @ada" {
		t.Fatalf("identity = %q", m.Title.Identity)
	}
	su := m.ShowingUp
	if !su.Available || su.ActiveDays != 2 || su.Caption != "days you showed up" ||
		su.GoalDaysLabel != "1 goal day" || su.GoalDaysCaption != "out of 2 days shown" ||
		strings.Join(su.Chips, "|") != "2-day run|0.5% of year" {
		t.Fatalf("unexpected light showing_up: %+v", su)
	}
	work := m.Work
	if !work.Available || work.XpText != "80" ||
		strings.Join(work.Pills, "|") != "1 concept mastered|66.7% accuracy" ||
		work.Subline != "66.7% practice accuracy · 1 domain explored" ||
		work.DomainsNote != "1 concept mastered all time" ||
		len(work.Domains) != 1 || work.Domains[0].WidthPct != 100 {
		t.Fatalf("unexpected light work: %+v", work)
	}
	if m.Rhythm.Available || m.Rhythm.Eyebrow != "YOUR RHYTHM" ||
		m.Rhythm.FallbackHeadline != "You made time for Mathua." ||
		m.Rhythm.FallbackCaption != "Every session adds up." {
		t.Fatalf("unexpected light rhythm fallback: %+v", m.Rhythm)
	}
	if m.Style.Title != "The Curious Starter" || !m.Style.Available {
		t.Fatalf("unexpected light style: %+v", m.Style)
	}
	if m.Standout.Available || m.Standout.FallbackLine != "2 days of practice. 1 concept mastered." {
		t.Fatalf("unexpected light standout: %+v", m.Standout)
	}
	if m.Frontier.Available || m.Frontier.FallbackTitle != "Your next step is yours." ||
		m.Frontier.FallbackCaption != "Keep showing up in 2027." {
		t.Fatalf("unexpected light frontier fallback: %+v", m.Frontier)
	}
}

func TestBuildFilmModelPrivateLeaderboardDoesNotLeak(t *testing.T) {
	p := filmDemoPayload()
	p.Competitive.HiddenByPrivacy = true
	p.Identity.LeaderboardPrivacy = "hidden"
	m := BuildFilmModel(p)
	st := m.Standout
	if st.Available || st.Rank != 0 || st.RankText != "" || st.CohortLabel != "" ||
		st.Badge != "" || len(st.Titles) != 0 || st.TitlesLabel != "" {
		t.Fatalf("hidden leaderboard leaked into standout: %+v", st)
	}
	if st.FallbackHeading1 != "A year of" || st.FallbackHeading2 != "real progress." ||
		st.FallbackLine != "157 days of practice. 23 concepts mastered." {
		t.Fatalf("unexpected standout fallback: %+v", st)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	text := string(raw)
	for _, leaked := range []string{
		"Weekly Champion", "Monthly Champion", "Consistent Contender",
		"#1", "of 420 learners", "Top 1%", "Platinum",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("hidden leaderboard JSON contains leak %q: %s", leaked, text)
		}
	}
}

func TestBuildFilmModelSparseAndLongName(t *testing.T) {
	m := BuildFilmModel(filmSparsePayload())
	if !m.Eligible || m.Variant != FilmVariantLight || m.Eligibility != EligibilityLight {
		t.Fatalf("derived variant/eligibility = %q/%q eligible=%v", m.Variant, m.Eligibility, m.Eligible)
	}
	if m.Title.Identity != "Alexandria Catherine Montgomery · @alexandria-montgomery" {
		t.Fatalf("long identity = %q", m.Title.Identity)
	}
	su := m.ShowingUp
	if !su.Available || su.ActiveDays != 1 || su.Caption != "day you showed up" ||
		su.GoalDays != 0 || su.GoalDaysLabel != "0 goal days" ||
		su.GoalDaysCaption != "out of 1 day shown" || su.StreakDays != 1 ||
		strings.Join(su.Chips, "|") != "1-day run|0.3% of year" {
		t.Fatalf("unexpected sparse showing_up: %+v", su)
	}
	work := m.Work
	if !work.Available || work.XpText != "10" ||
		strings.Join(work.Pills, "|") != "100% accuracy" ||
		work.Headline != "Building your foundation" ||
		work.Subline != "100% practice accuracy" ||
		work.DomainsEyebrow != "YOUR PRACTICE" || len(work.Domains) != 0 ||
		work.DomainsNote != "Your first concepts are within reach." ||
		work.FallbackTitle != "Every problem adds up." {
		t.Fatalf("unexpected sparse work: %+v", work)
	}
	if m.Rhythm.Available {
		t.Fatalf("sparse rhythm should be unavailable: %+v", m.Rhythm)
	}
	if m.Style.Available || m.Style.Title != "Your Year on Mathua" ||
		m.Style.Tagline != "You built understanding one session at a time." ||
		m.Style.Evidence != "1 day of practice with 1 attempt." {
		t.Fatalf("unexpected sparse style fallback: %+v", m.Style)
	}
	if m.Standout.Available || m.Standout.FallbackLine != "1 day of practice." {
		t.Fatalf("unexpected sparse standout fallback: %+v", m.Standout)
	}
	if m.Frontier.Available || m.Frontier.FallbackTitle != "Your next step is yours." {
		t.Fatalf("unexpected sparse frontier fallback: %+v", m.Frontier)
	}
	if _, err := json.Marshal(m); err != nil {
		t.Fatalf("marshal sparse model: %v", err)
	}
}

func TestBuildFilmModelEmpty(t *testing.T) {
	m := BuildFilmModel(Payload{
		Year:     2026,
		Identity: IdentitySummary{DisplayName: "New Learner"},
	})
	if m.Eligible || m.Variant != FilmVariantEmpty || m.Eligibility != EligibilityIneligible {
		t.Fatalf("variant/eligibility/eligible = %q/%q/%v", m.Variant, m.Eligibility, m.Eligible)
	}
	if m.ShowingUp.Available || m.Work.Available || m.Rhythm.Available ||
		m.Style.Available || m.Standout.Available || m.Frontier.Available {
		t.Fatalf("empty model should mark all sections unavailable: %+v", m)
	}
	if m.ShowingUp.FallbackTitle != "Your year on Mathua" ||
		m.Work.FallbackTitle != "Every problem adds up." ||
		m.Style.Title != "Your Year on Mathua" ||
		m.Frontier.FallbackTitle != "Your next step is yours." ||
		m.Close.Caption != "Your 2026 is still unwritten." {
		t.Fatalf("unexpected empty fallbacks: %+v", m)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal empty model: %v", err)
	}
	if strings.Contains(string(raw), "Weekly Champion") || strings.Contains(string(raw), "Emmy") {
		t.Fatalf("empty model leaked data: %s", raw)
	}
}

func TestBuildPublicFilmModelRespectsApprovedSections(t *testing.T) {
	demo := filmDemoPayload()
	pub := BuildPublicSharePayload(demo, []string{"headline", "archetype"}, "student-1")
	m := BuildPublicFilmModel(pub)
	if m.Scope != FilmScopePublic || !m.Eligible || m.Variant != FilmVariantFull {
		t.Fatalf("public scope/variant/eligible = %q/%q/%v", m.Scope, m.Variant, m.Eligible)
	}
	if m.Title.Identity != "Emmy Noether" || strings.Contains(m.Title.Identity, "@") {
		t.Fatalf("public identity should not include username: %q", m.Title.Identity)
	}
	if !m.ShowingUp.Available || m.ShowingUp.ProofsSolved != 0 {
		t.Fatalf("public showing_up leaked proofs: %+v", m.ShowingUp)
	}
	for _, chip := range m.ShowingUp.Chips {
		if strings.Contains(chip, "proof") {
			t.Fatalf("proof chip leaked into public model: %v", m.ShowingUp.Chips)
		}
	}
	if len(m.Work.Domains) != 0 || m.Work.Subline != "83.8% practice accuracy" {
		t.Fatalf("public work leaked domains: %+v", m.Work)
	}
	if m.Standout.Available || m.Standout.RankText != "" || len(m.Standout.Titles) != 0 {
		t.Fatalf("public standout leaked competitive data: %+v", m.Standout)
	}
	if m.Frontier.Available {
		t.Fatalf("public frontier leaked unapproved section: %+v", m.Frontier)
	}
	if !m.Style.Available || m.Style.Title != "The Proof Builder" {
		t.Fatalf("approved archetype missing: %+v", m.Style)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal public model: %v", err)
	}
	text := string(raw)
	for _, leaked := range []string{"Weekly Champion", "Monthly Champion", "Consistent Contender", "#1", "420 learners"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("public model leaked %q: %s", leaked, text)
		}
	}
}

func TestBuildPublicFilmModelAnonymousCompetitiveOnly(t *testing.T) {
	demo := filmDemoPayload()
	demo.Identity.LeaderboardPrivacy = "anonymous"
	pub := BuildPublicSharePayload(demo, []string{"competitive"}, "student-1")
	if !pub.Anonymous || pub.DisplayName == demo.Identity.DisplayName {
		t.Fatalf("expected anonymous alias, got anonymous=%v display=%q", pub.Anonymous, pub.DisplayName)
	}
	m := BuildPublicFilmModel(pub)
	if m.Title.Identity != pub.DisplayName || strings.Contains(m.Title.Identity, "Emmy") {
		t.Fatalf("anonymous public identity = %q", m.Title.Identity)
	}
	if m.ShowingUp.Available || m.Work.Available {
		t.Fatalf("unapproved headline sections should be unavailable: %+v %+v", m.ShowingUp, m.Work)
	}
	if !m.Standout.Available || m.Standout.RankText != "#1" ||
		strings.Join(m.Standout.Titles, "|") != "Weekly Champion|Monthly Champion|Consistent Contender" {
		t.Fatalf("approved competitive section missing: %+v", m.Standout)
	}
}

func TestBuildPublicFilmModelHiddenPrivacy(t *testing.T) {
	demo := filmDemoPayload()
	demo.Identity.LeaderboardPrivacy = "hidden"
	pub := BuildPublicSharePayload(demo, nil, "student-1")
	m := BuildPublicFilmModel(pub)
	if m.Standout.Available || m.Standout.RankText != "" || len(m.Standout.Titles) != 0 {
		t.Fatalf("hidden privacy leaked standout: %+v", m.Standout)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	text := string(raw)
	for _, leaked := range []string{"Emmy", "Weekly Champion", "#1", "420 learners", "Platinum"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("hidden public model leaked %q: %s", leaked, text)
		}
	}
}
