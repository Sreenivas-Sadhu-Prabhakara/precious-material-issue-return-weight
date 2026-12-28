package karigar

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Sum is what a job's weighings come to, in mg of fine metal, or of zari. Every
// line is rounded to a whole milligram first, so the figures on a printed sheet
// add up exactly by hand.
type Sum struct {
	Issued   int64 `json:"issued"`
	Finished int64 `json:"finished"`
	Scrap    int64 `json:"scrap"`
	Unused   int64 `json:"unused"`
	Base     int64 `json:"base"`     // what the wastage is a percentage of
	Allowed  int64 `json:"allowed"`  // wastage allowed
	Loss     int64 `json:"loss"`     // issued less everything back; below zero when more came back
	Result   int64 `json:"result"`   // loss less allowed: above zero is short, below is excess
	Doubt    int64 `json:"doubt"`    // the most that rounding on the scales could explain
	Untested int64 `json:"untested"` // of what was issued or came back, how much rests on a purity nobody tested
}

func (s Sum) back() int64 { return s.Finished + s.Scrap + s.Unused }

// Net is the weight of the material itself.
func (m Move) Net() int64 { return m.Gross - m.Other }

// Weight is what the line counts for: fine metal, or zari as weighed.
func (m Move) Weight() int64 {
	if m.Purity == 0 {
		return m.Net()
	}
	return divRound(m.Net()*m.Purity, Pure)
}

// add counts one more weighing and works the results out again.
func (s *Sum) add(t Terms, kind string, m Move) {
	w := m.Weight()
	switch {
	case kind == KindIssue:
		s.Issued += w
	case m.Part == Finished:
		s.Finished += w
	case m.Part == Scrap:
		s.Scrap += w
	default:
		s.Unused += w
	}
	if t.Material != Zari && !m.Tested { // an issue purity only stated can make a karigar look short, or hide a loss
		s.Untested += w
	}
	s.Base = s.Finished
	if t.Basis == OnIssued {
		// Metal handed back untouched was never worked, so it earns no wastage.
		s.Base = max(0, s.Issued-s.Unused)
	}
	s.Allowed = divRound(s.Base*t.Wastage, hundredPct)
	s.Loss = s.Issued - s.back()
	s.Result = s.Loss - s.Allowed
}

// scaleDoubt is the most that rounding could add up to: half a step of the
// scales for each weighing, and half a milligram for each fine weight.
func scaleDoubt(t Terms, moves []Entry) int64 {
	var parts int64 // in 1/(2*Pure) mg
	for _, e := range moves {
		weighings, purity := int64(1), int64(Pure)
		if e.Move.Other > 0 {
			weighings = 2
		}
		if e.Move.Purity > 0 {
			purity = e.Move.Purity
			parts += Pure
		}
		parts += weighings * t.Step * purity
	}
	return (parts + 2*Pure - 1) / (2 * Pure)
}

// JobView is a job as it stands.
type JobView struct {
	ID        int    `json:"id"`
	Terms     Terms  `json:"terms"`
	Karigar   string `json:"karigar"`
	Material  string `json:"material"`
	Unit      string `json:"unit"`
	Wastage   string `json:"wastage"` // as agreed, in words
	Moved     bool   `json:"moved"`   // some material has moved, even if the entry was removed since
	Out       string `json:"out"`     // when material first went out
	Days      int    `json:"days"`    // days since then, while the job is open
	Closed    bool   `json:"closed"`
	CloseID   int    `json:"closeId"`
	ClosedAt  string `json:"closedAt"`
	Unsettled int64  `json:"unsettled"` // what is left of the result once settlements are counted

	Sum
	Level string   `json:"level"` // red, amber, green or off
	Words string   `json:"words"`
	Rate  string   `json:"rate"`  // on a closed job, the loss as a percentage of the same base as the wastage
	Eased bool     `json:"eased"` // closed, and a larger shortage was shown before a later change
	Notes []string `json:"notes"`
}

// Label names the material the way balances are kept.
func (t Terms) Label() string {
	switch t.Material {
	case Gold:
		return "Gold"
	case Silver:
		return "Silver"
	}
	return "Zari, " + t.Quality
}

// Unit is what the weights are in. Gold and silver are compared as fine metal.
func (t Terms) Unit() string {
	if t.Material == Zari {
		return "g"
	}
	return "g fine"
}

// terms returns every version of a job's terms, oldest first.
func (l Ledger) terms(id int) []Entry {
	var out []Entry
	for _, e := range l.Entries {
		if e.ID == id && e.Terms != nil {
			out = append(out, e)
		}
	}
	return out
}

// job works a job out from its entries. An ID that is no job gives a zero view.
func (l Ledger) job(id int, now time.Time) JobView {
	versions := l.terms(id)
	if len(versions) == 0 {
		return JobView{}
	}
	live := latest(l.Entries)
	t := *versions[len(versions)-1].Terms
	v := JobView{ID: id, Terms: t, Karigar: live[t.Karigar].Person.Name, Material: t.Label(), Unit: t.Unit(), Wastage: t.wastage(), Notes: []string{}}

	var moves []Entry
	var old Sum // under the terms in force when material first moved
	settled := int64(0)
	agreed := t
	for _, e := range l.Entries {
		if e.Job != id {
			continue
		}
		if e.Move != nil && !v.Moved {
			v.Moved = true
			for _, version := range versions {
				if version.Seq < e.Seq {
					agreed = *version.Terms
				}
			}
		}
		if live[e.ID].Seq != e.Seq || e.Void {
			continue
		}
		switch e.Kind {
		case KindIssue, KindReturn:
			moves = append(moves, e)
			v.Sum.add(t, e.Kind, *e.Move)
			old.add(agreed, e.Kind, *e.Move)
			if e.Kind == KindIssue && (v.Out == "" || e.At < v.Out) {
				v.Out = e.At
			}
		case KindClose:
			v.Closed, v.CloseID, v.ClosedAt = true, e.ID, e.At
		case KindSettle:
			if e.Settle.From {
				settled -= e.Settle.Weight
			} else {
				settled += e.Settle.Weight
			}
		}
	}
	v.Doubt = scaleDoubt(t, moves)
	if v.Closed {
		v.Unsettled = v.Result + settled
	}
	if v.Closed && v.Base > 0 && v.Loss >= 0 {
		v.Rate = fmt.Sprintf("%d.%02d%%", divRound(v.Loss*10_000, v.Base)/100, divRound(v.Loss*10_000, v.Base)%100)
	}
	if first, err := parseStamp(v.Out); err == nil && !v.Closed {
		v.Days = int(now.Truncate(24*time.Hour).Sub(first.Truncate(24*time.Hour)).Hours() / 24)
	}
	v.judge(settled)

	note := func(format string, a ...any) { v.Notes = append(v.Notes, fmt.Sprintf(format, a...)) }
	worst := int64(0) // the largest shortage this job has shown
	if agreed.Wastage != t.Wastage || agreed.Basis != t.Basis {
		last := versions[len(versions)-1]
		text := fmt.Sprintf("Wastage was agreed as %s and changed to %s after material had moved (entry #%d by %s: %s)", agreed.wastage(), t.wastage(), last.Seq, last.By, last.Reason)
		if v.Closed {
			text += ". Under the first terms: " + outcome(old.Result, v.Unit)
			worst = max(worst, old.Result)
		}
		note("%s", text)
	}
	for _, e := range l.Entries {
		if e.Job != id || e.Close == nil {
			continue
		}
		worst = max(worst, e.Close.Result)
		if stands := v.Closed && v.CloseID == e.ID; !stands {
			note("Closed on %s with %s, then reopened (entry #%d)", showStamp(e.At), outcome(e.Close.Result, v.Unit), live[e.ID].Seq)
		} else if e.Close.Result != v.Result {
			note("When it was closed the result was %s. Entries were corrected since", outcome(e.Close.Result, v.Unit))
		}
	}
	if v.Eased = v.Closed && worst > max(0, v.Result); v.Eased && v.Result <= 0 && v.Loss >= 0 {
		v.Level, v.Words = "amber", "Within the wastage after later changes"
	}
	return v
}

func (t Terms) wastage() string {
	switch {
	case t.Material == Zari && t.Basis == OnIssued:
		return showPercent(t.Wastage) + " of material issued less unused"
	case t.Material == Zari:
		return showPercent(t.Wastage) + " of finished weight"
	case t.Basis == OnIssued: // say so: 4% of a 10 g piece at 916 is 0.366 g fine, not 0.400
		return showPercent(t.Wastage) + " of the fine metal issued less unused"
	}
	return showPercent(t.Wastage) + " of the fine metal in the finished work"
}

// judge says how the job stands. Only a job where everything back was tested
// and nothing is short may be green.
func (v *JobView) judge(settled int64) {
	note := func(format string, a ...any) { v.Notes = append(v.Notes, fmt.Sprintf(format, a...)) }
	if v.Untested > 0 {
		note("%s %s of the metal on this job rests on a purity nobody tested. If a purity is not what was stated, the result is wrong by the difference", Grams(v.Untested), v.Unit)
	}
	if v.Loss < 0 {
		note("More came back than was issued, by %s %s. Check the purity, the stones or cloth, and whether an entry is on the wrong job", Grams(-v.Loss), v.Unit)
	}
	switch {
	case !v.Closed && v.Loss < 0:
		v.Level, v.Words = "amber", "Open, more back than issued"
	case !v.Closed && v.Out == "":
		v.Level, v.Words = "off", "Nothing issued yet"
	case !v.Closed:
		v.Level, v.Words = "off", "Open"
	case v.Result > v.Doubt:
		v.Level, v.Words = "red", "Short "+Grams(v.Result)+" "+v.Unit
	case v.Result > 0:
		v.Level, v.Words = "amber", "Short "+Grams(v.Result)+" "+v.Unit
		note("The shortage is no more than rounding on these scales could explain (%s %s over all the weighings)", Grams(v.Doubt), v.Unit)
	case v.Loss < 0:
		v.Level, v.Words = "amber", "More back than issued"
	case v.Untested > 0:
		v.Level, v.Words = "amber", "Within the wastage, purity not tested"
	default:
		v.Level, v.Words = "green", "Within the wastage"
	}
	if v.Closed && settled != 0 {
		if v.Result > 0 && v.Unsettled <= 0 {
			v.Level, v.Words = "off", v.Words+", settled"
		}
		note("After settlements: %s", outcome(v.Unsettled, v.Unit))
	}
}

// checkJob refuses a job whose entries cannot all be true. It runs on every
// entry added and on every job when the file is opened.
func (l Ledger) checkJob(id int) error {
	versions := l.terms(id)
	if len(versions) == 0 {
		return nil
	}
	t := versions[len(versions)-1].Terms
	var firstIssue, firstReturn, lastMove, closed, firstSettle string
	for _, e := range latest(l.Entries) {
		if e.Job != id || e.Void {
			continue
		}
		switch e.Kind {
		case KindIssue, KindReturn:
			if t.Material == Zari != (e.Move.Purity == 0) {
				return fmt.Errorf("entry #%d has the wrong sort of purity for %s", e.ID, t.Label())
			}
			if e.Move.Gross%t.Step != 0 {
				return fmt.Errorf("this job's scales read to %s g, so %s g cannot be a reading from them. Check the weight, or correct the scales on the job", Grams(t.Step), Grams(e.Move.Gross))
			}
			lastMove = max(lastMove, e.At)
			first := &firstIssue
			if e.Kind == KindReturn {
				first = &firstReturn
			}
			if *first == "" || e.At < *first {
				*first = e.At
			}
		case KindClose:
			if closed != "" {
				return fmt.Errorf("job %s is closed twice", t.Code)
			}
			closed = e.At
		case KindSettle:
			if firstSettle == "" || e.At < firstSettle {
				firstSettle = e.At
			}
		}
	}
	switch {
	case firstReturn != "" && (firstIssue == "" || firstReturn < firstIssue):
		return fmt.Errorf("on job %s something would come back before any material was issued: check the dates and the job number", t.Code)
	case closed != "" && firstIssue == "":
		return fmt.Errorf("nothing was issued on job %s, so there is nothing to close", t.Code)
	case closed != "" && closed < lastMove:
		return fmt.Errorf("job %s cannot be closed before its last entry, on %s", t.Code, showStamp(lastMove))
	case firstSettle != "" && closed == "":
		return fmt.Errorf("job %s has to be closed for a settlement to stand. Close it first, or remove the settlement before reopening", t.Code)
	case firstSettle != "" && firstSettle < closed:
		return fmt.Errorf("a settlement on job %s cannot come before it was closed, on %s", t.Code, showStamp(closed))
	}
	return nil
}

// Line is one line of a karigar's statement.
type Line struct {
	Entry    Entry  `json:"entry"`
	State    string `json:"state"` // current, replaced or removed
	Code     string `json:"code"`
	Text     string `json:"text"`
	Change   *int64 `json:"change"`  // to the material out with the karigar; nil when the line does not count
	Balance  *int64 `json:"balance"` // out with the karigar after this line
	LateDays int    `json:"lateDays"`
}

// Account is what one karigar holds of one material.
type Account struct {
	Key      string   `json:"key"`
	Karigar  string   `json:"karigar"`
	Before   []string `json:"before"` // names this karigar was recorded under earlier
	Material string   `json:"material"`
	Unit     string   `json:"unit"`
	Zari     bool     `json:"zari"`

	Out    int64 `json:"out"`    // Open + Short: with the karigar, or not accounted for
	Open   int64 `json:"open"`   // on open jobs
	Over   int64 `json:"over"`   // came back above what was issued, on open jobs
	Short  int64 `json:"short"`  // closed jobs, not settled
	Excess int64 `json:"excess"` // closed jobs, not settled

	JobsOpen    int   `json:"jobsOpen"`
	JobsClosed  int   `json:"jobsClosed"`
	JobsShort   int   `json:"jobsShort"`
	EverShort   int64 `json:"everShort"` // over all closed jobs, settled or not
	EverExcess  int64 `json:"everExcess"`
	EverLost    int64 `json:"everLost"`
	EverAllowed int64 `json:"everAllowed"`

	Lines []Line `json:"lines"`
}

// held is what a job adds to the material out with its karigar. A job is never
// allowed below zero: metal too many on one job must not hide metal missing on
// another.
func (v JobView) held() int64 {
	if v.Closed {
		return max(0, v.Unsettled)
	}
	return max(0, v.Loss)
}

// split gives each job a ledger of its own entries and the karigars, so that
// years of jobs are not read through again for every one of them.
func (l Ledger) split() (ids []int, byJob map[int]*Ledger) {
	byJob = map[int]*Ledger{}
	var people []Entry
	for _, e := range l.Entries {
		if e.Kind == KindKarigar {
			people = append(people, e)
		}
	}
	for _, e := range l.Entries {
		if e.Kind == KindKarigar {
			continue
		}
		if byJob[e.Job] == nil {
			ids = append(ids, e.Job)
			byJob[e.Job] = &Ledger{Entries: slices.Clone(people)}
		}
		byJob[e.Job].Entries = append(byJob[e.Job].Entries, e)
	}
	return ids, byJob
}

// Jobs lists every job not removed, in the order they were made.
func (l Ledger) Jobs(now time.Time) []JobView {
	out := []JobView{}
	ids, byJob := l.split()
	for _, id := range ids {
		if !latest(byJob[id].Entries)[id].Void {
			out = append(out, byJob[id].job(id, wall(now)))
		}
	}
	return out
}

// Karigars lists the latest entry of every karigar not removed, by name.
func (l Ledger) Karigars() []Entry {
	out := []Entry{}
	for _, e := range latest(l.Entries) {
		if e.Kind == KindKarigar && !e.Void {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b Entry) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Person.Name), strings.ToLower(b.Person.Name)), a.ID-b.ID)
	})
	return out
}

// Accounts works out each karigar's balance of each material.
func (l Ledger) Accounts(now time.Time) []Account {
	byKey := map[string]*Account{}
	out := []*Account{}
	jobs := map[string][]int{} // IDs, removed ones too, so their lines stay on the statement
	ids, byJob := l.split()
	for _, id := range ids {
		v := byJob[id].job(id, wall(now))
		key := fmt.Sprintf("%d|%s|%s", v.Terms.Karigar, v.Terms.Material, squash(v.Terms.Quality))
		a := byKey[key]
		if a == nil {
			a = &Account{Key: key, Karigar: v.Karigar, Before: []string{}, Material: v.Material, Unit: v.Unit, Zari: v.Terms.Material == Zari}
			for _, e := range l.Entries {
				if e.ID == v.Terms.Karigar && e.Person.Name != v.Karigar && !slices.Contains(a.Before, e.Person.Name) {
					a.Before = append(a.Before, e.Person.Name)
				}
			}
			byKey[key] = a
			out = append(out, a)
		}
		jobs[key] = append(jobs[key], id)
		if latest(byJob[id].Entries)[id].Void {
			continue
		}
		if !v.Closed {
			a.JobsOpen++
			a.Open += v.held()
			a.Over += max(0, -v.Loss)
			continue
		}
		a.JobsClosed++
		a.Short += v.held()
		a.Excess += max(0, -v.Unsettled)
		a.EverLost += v.Loss
		a.EverAllowed += v.Allowed
		a.EverShort += max(0, v.Result)
		a.EverExcess += max(0, -v.Result)
		if v.Result > 0 {
			a.JobsShort++
		}
	}
	result := []Account{}
	for _, a := range out {
		a.Out = a.Open + a.Short
		a.Lines = lines(jobs[a.Key], byJob, a.Unit, wall(now))
		result = append(result, *a)
	}
	slices.SortStableFunc(result, func(a, b Account) int {
		return cmp.Or(cmp.Compare(b.Short, a.Short), cmp.Compare(b.Out, a.Out), strings.Compare(a.Karigar, b.Karigar))
	})
	return result
}

// lines replays the entries of some jobs in the order things happened, however
// late they were typed, with the balance after each.
func lines(jobs []int, byJob map[int]*Ledger, unit string, now time.Time) []Line {
	var entries []Entry
	current := map[int]Entry{}
	counted := map[int]*Ledger{} // by job: its terms from the start, then each entry as it is reached
	for _, id := range jobs {
		counted[id] = &Ledger{}
		for _, e := range byJob[id].Entries {
			if e.Kind == KindKarigar || e.Terms != nil {
				counted[id].Entries = append(counted[id].Entries, e)
			}
			if e.Kind != KindKarigar {
				entries = append(entries, e)
				current[e.ID] = e
			}
		}
	}
	slices.SortStableFunc(entries, func(a, b Entry) int {
		return cmp.Or(strings.Compare(a.At, b.At), order(a)-order(b), a.ID-b.ID, a.Seq-b.Seq)
	})

	out := []Line{}
	held := map[int]int64{}
	balance := int64(0)
	for _, e := range entries {
		versions := byJob[e.Job].terms(e.Job)
		line := Line{Entry: e, Code: versions[len(versions)-1].Terms.Code, State: "current", Text: byJob[e.Job].text(e, unit, now)}
		switch {
		case current[e.ID].Void:
			line.State = "removed"
		case current[e.ID].Seq != e.Seq:
			line.State = "replaced"
		}
		at, _ := parseStamp(e.At)
		if typed, err := time.Parse(recordLayout, e.RecordedAt); err == nil && !e.Void {
			line.LateDays = int(typed.Truncate(24*time.Hour).Sub(at.Truncate(24*time.Hour)).Hours() / 24)
		}
		if line.State == "current" {
			if e.Kind != KindJob {
				counted[e.Job].Entries = append(counted[e.Job].Entries, e)
			}
			after := counted[e.Job].job(e.Job, now).held()
			change := after - held[e.Job]
			held[e.Job] = after
			balance += change
			total := balance
			line.Change, line.Balance = &change, &total
		}
		out = append(out, line)
	}
	return out
}

// order puts entries of the same minute in the order they must have happened.
func order(e Entry) int {
	return slices.Index([]string{KindKarigar, KindJob, KindIssue, KindReturn, KindClose, KindSettle}, e.Kind)
}

// text says what an entry records.
func (l Ledger) text(e Entry, unit string, now time.Time) string {
	note := func(s, n string) string {
		if n != "" {
			s += ". " + n
		}
		return s
	}
	switch {
	case e.Void:
		if e.Kind == KindClose {
			return fmt.Sprintf("Job reopened, closing #%d no longer counts", e.ID)
		}
		return fmt.Sprintf("Entry #%d removed", e.ID)
	case e.Terms != nil:
		return fmt.Sprintf("Job agreed: %s. Wastage %s. Scales read to %s g", e.Terms.What, e.Terms.wastage(), Grams(e.Terms.Step))
	case e.Move != nil:
		m := e.Move
		s := map[string]string{"": "Issued ", Finished: "Finished work back, ", Scrap: "Scrap back, ", Unused: "Unused material back, "}[m.Part] + Grams(m.Gross) + " g"
		if m.Other > 0 {
			s += fmt.Sprintf(" less %s g stones, lac or cloth", Grams(m.Other))
		}
		if m.Purity > 0 {
			s += fmt.Sprintf(" at %s = %s g fine, purity ", showFineness(m.Purity), Grams(m.Weight()))
			if m.Tested {
				s += "tested"
			} else {
				s += "not tested"
			}
		} else if m.Other > 0 {
			s += fmt.Sprintf(" = %s g", Grams(m.Weight()))
		}
		return note(s, m.Note)
	case e.Close != nil:
		s := "Job closed with " + outcome(e.Close.Result, unit)
		if v := l.job(e.Job, now); v.Closed && v.CloseID == e.ID && v.Result != e.Close.Result {
			s += ", now " + outcome(v.Result, unit) + " after corrections"
		}
		return note(s, e.Close.Note)
	case e.Settle != nil:
		s := e.Settle
		what := "Excess"
		if s.From {
			what = "Shortage"
		}
		how := map[string]string{"money": "settled in money or wages", "letgo": "let go", "material": "settled in material"}[s.How]
		line := fmt.Sprintf("%s %s: %s %s", what, how, Grams(s.Weight), unit)
		if s.Purity > 0 {
			line += fmt.Sprintf(" (%s g at %s)", Grams(s.Gross), showFineness(s.Purity))
		}
		return note(line, s.Note)
	}
	return ""
}

// Check goes over the whole file, so a damaged one stops the program at the
// door instead of showing figures that are quietly wrong.
func (l Ledger) Check() error {
	if l.Version != Version {
		return fmt.Errorf("it is layout version %d and this program reads version %d", l.Version, Version)
	}
	if len(l.Entries) == 0 { // a file is only ever written with an entry in it
		return errors.New("it holds no entries")
	}
	for i, e := range l.Entries {
		if e.Seq != i+1 {
			return fmt.Errorf("entry %d is out of sequence (numbered %d): lines are missing or were moved", i+1, e.Seq)
		}
		if !l.wellFormed(e) {
			return fmt.Errorf("entry %d is not a complete %q entry", e.Seq, e.Kind)
		}
	}
	ids, byJob := l.split()
	for _, id := range ids {
		if err := byJob[id].checkJob(id); err != nil {
			return err
		}
	}
	return nil
}

func (l Ledger) wellFormed(e Entry) bool {
	if _, err := parseStamp(e.At); err != nil {
		return false
	}
	if _, err := time.Parse(recordLayout, e.RecordedAt); err != nil {
		return false
	}
	if e.ID != e.Seq && (e.ID < 1 || e.ID > e.Seq || l.Entries[e.ID-1].ID != e.ID || l.Entries[e.ID-1].Kind != e.Kind || l.Entries[e.ID-1].Job != e.Job) {
		return false
	}
	is := func(id int, kind string) bool { return id > 0 && id < e.Seq && l.Entries[id-1].Kind == kind }
	switch e.Kind {
	case KindKarigar:
		if e.Job != 0 {
			return false
		}
	case KindJob:
		if e.Job != e.ID {
			return false
		}
	default:
		if !is(e.Job, KindJob) {
			return false
		}
	}
	if e.Void {
		return e.ID != e.Seq
	}
	weight := func(mg int64) bool { return mg >= 0 && mg <= maxWeight }
	switch e.Kind {
	case KindKarigar:
		return e.Person != nil && e.Person.Name != ""
	case KindJob:
		t := e.Terms
		return t != nil && is(t.Karigar, KindKarigar) && t.Wastage >= 0 && t.Wastage < hundredPct && t.Step > 0 &&
			slices.Contains([]string{Gold, Silver, Zari}, t.Material) && slices.Contains([]string{OnFinished, OnIssued}, t.Basis)
	case KindIssue, KindReturn:
		m := e.Move
		return m != nil && weight(m.Gross) && weight(m.Other) && m.Net() > 0 && m.Purity >= 0 && m.Purity <= Pure &&
			(e.Kind == KindIssue) == (m.Part == "") && slices.Contains([]string{"", Finished, Scrap, Unused}, m.Part)
	case KindClose:
		return e.Close != nil
	case KindSettle:
		return e.Settle != nil && e.Settle.Weight > 0 && weight(e.Settle.Weight)
	}
	return false
}
