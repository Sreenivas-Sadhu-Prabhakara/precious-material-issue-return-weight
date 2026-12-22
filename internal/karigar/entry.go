// Package karigar holds the rules of the weight ledger: what a job's issues and
// returns come to in fine weight, what wastage was allowed, what is short, and
// what each karigar still holds.
//
// Everything is one append-only list of entries. Nothing is edited in place: a
// correction is a new entry naming the one it replaces, and every figure is
// worked out by replaying the list.
package karigar

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Version is the layout of the data file.
const Version = 1

// The kinds of entry.
const (
	KindKarigar = "karigar" // a worker
	KindJob     = "job"     // what is to be made, and the wastage agreed
	KindIssue   = "issue"   // material handed to the karigar
	KindReturn  = "return"  // material that came back
	KindClose   = "close"   // everything is back: judge the job
	KindSettle  = "settle"  // a shortage or an excess made good or let go
)

// Materials.
const (
	Gold   = "gold"
	Silver = "silver"
	Zari   = "zari" // by weight alone, one balance per quality
)

// What the agreed wastage is a percentage of.
const (
	OnFinished = "finished" // the finished pieces, stones and cloth taken off
	OnIssued   = "issued"   // the material issued, less any brought back unused
)

// What came back.
const (
	Finished = "finished"
	Scrap    = "scrap"
	Unused   = "unused"
)

// Entry is one line of the ledger. Exactly one of the pointers is set, by Kind,
// except on an entry that removes another, where none is.
type Entry struct {
	Seq        int    `json:"seq"`           // position in the list, never reused
	ID         int    `json:"id"`            // the entry this is a version of; its own Seq when new
	Job        int    `json:"job,omitempty"` // ID of the job; 0 for a karigar
	Kind       string `json:"kind"`
	At         string `json:"at"`         // when it happened, as the user says
	RecordedAt string `json:"recordedAt"` // when it was typed in, by this computer's clock
	By         string `json:"by"`
	Void       bool   `json:"void,omitempty"`
	Reason     string `json:"reason,omitempty"`

	Person *Person `json:"person,omitempty"`
	Terms  *Terms  `json:"terms,omitempty"`
	Move   *Move   `json:"move,omitempty"` // an issue or a return
	Close  *Close  `json:"close,omitempty"`
	Settle *Settle `json:"settle,omitempty"`
}

// Person is a karigar.
type Person struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// Terms is a job as agreed.
type Terms struct {
	Karigar  int    `json:"karigar"`
	Code     string `json:"code"`
	What     string `json:"what"`
	Material string `json:"material"`
	Quality  string `json:"quality,omitempty"` // zari only
	Wastage  int64  `json:"wastage"`           // thousandths of a percent
	Basis    string `json:"basis"`
	Step     int64  `json:"step"` // smallest weight the scales show, in mg
}

// Move is one weighing out or in. Weights are in milligrams.
type Move struct {
	Part   string `json:"part,omitempty"` // on a return: finished, scrap or unused
	Gross  int64  `json:"gross"`
	Other  int64  `json:"other"`            // stones, lac, cloth: in the gross weight but not the material
	Purity int64  `json:"purity,omitempty"` // 0 for zari
	Tested bool   `json:"tested,omitempty"` // somebody tested the purity, rather than stated it
	Note   string `json:"note,omitempty"`
}

// Close keeps the result as it stood, so a later correction cannot quietly
// turn a job that closed short into one that did not.
type Close struct {
	Result int64  `json:"result"` // mg; above zero is short
	Note   string `json:"note,omitempty"`
}

// Settle makes good a shortage (From the karigar) or gives up an excess.
type Settle struct {
	From   bool   `json:"from"` // true: settles a shortage; false: settles an excess
	How    string `json:"how"`  // material, money or letgo
	Gross  int64  `json:"gross,omitempty"`
	Purity int64  `json:"purity,omitempty"`
	Weight int64  `json:"weight"` // what it settles, in mg of fine metal, or of zari
	Note   string `json:"note,omitempty"`
}

// Ledger is everything, as saved.
type Ledger struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Input is an entry as typed. Fields hold the text of the form, so numbers are
// read in one place and by one set of rules.
type Input struct {
	Kind    string            `json:"kind"`
	Job     int               `json:"job"`
	Replace int               `json:"replace"` // ID of the entry being corrected or removed
	Void    bool              `json:"void"`
	Reason  string            `json:"reason"`
	By      string            `json:"by"`
	At      string            `json:"at"`
	Confirm bool              `json:"confirm"`
	Fields  map[string]string `json:"fields"`
}

// NeedsConfirm is a refusal the user may overrule.
type NeedsConfirm struct{ Msg string }

func (e NeedsConfirm) Error() string { return e.Msg }

// latest returns the newest version of every entry, by ID.
func latest(entries []Entry) map[int]Entry {
	out := map[int]Entry{}
	for _, e := range entries {
		out[e.ID] = e
	}
	return out
}

// Add checks an entry and returns the ledger with it appended. The receiver is
// not changed, so a refused or unsaved entry leaves nothing behind.
func (l Ledger) Add(in Input, now time.Time) (Ledger, Entry, error) {
	now = wall(now)
	fail := func(err error) (Ledger, Entry, error) { return l, Entry{}, err }
	e := Entry{
		Seq: len(l.Entries) + 1, Job: in.Job, Kind: in.Kind, Void: in.Void,
		RecordedAt: now.Format(recordLayout), By: tidy(in.By), Reason: tidy(in.Reason),
	}
	e.ID = e.Seq
	if e.By == "" {
		return fail(errors.New("enter your name at the top of the page first: every entry says who recorded it"))
	}

	live := latest(l.Entries)
	var old Entry
	switch {
	case in.Replace != 0:
		old = live[in.Replace]
		switch {
		case old.Seq == 0:
			return fail(fmt.Errorf("there is no entry #%d to correct", in.Replace))
		case old.Void:
			return fail(fmt.Errorf("entry #%d has been removed already: record a new one", in.Replace))
		case old.Kind != in.Kind || (in.Kind != KindJob && in.Kind != KindKarigar && old.Job != in.Job):
			return fail(errors.New("a correction must be the same kind of entry on the same job: remove this one and record it afresh"))
		case e.Reason == "":
			return fail(errors.New("say why the entry is being changed"))
		case in.Kind == KindClose && !in.Void:
			return fail(errors.New("a closing cannot be corrected: reopen the job, then close it again"))
		}
		e.ID, e.Job = old.ID, old.Job
	case in.Void:
		return fail(errors.New("nothing was named to remove"))
	case in.Kind == KindJob:
		e.Job = e.Seq
	case in.Kind == KindKarigar:
		e.Job = 0
	}

	if in.Kind != KindJob && in.Kind != KindKarigar {
		if job := live[e.Job]; job.Kind != KindJob || job.Void {
			return fail(errors.New("choose a job"))
		}
	}
	before := l.job(e.Job, now)
	if in.Replace == 0 && before.Closed && (in.Kind == KindIssue || in.Kind == KindReturn || in.Kind == KindClose) {
		return fail(fmt.Errorf("job %s is closed. Reopen it to add an entry, or record metal handed over since under Close and settle", before.Terms.Code))
	}

	if in.Void {
		e.At = old.At
		for _, other := range live {
			if other.Void || other.ID == e.ID {
				continue
			}
			if in.Kind == KindJob && other.Job == e.ID {
				return fail(errors.New("this job has entries against it: remove those first, so nothing disappears unseen"))
			}
			if in.Kind == KindKarigar && other.Kind == KindJob && other.Terms.Karigar == e.ID {
				return fail(errors.New("this karigar has jobs, so the name has to stay"))
			}
		}
	} else {
		at, err := parseStamp(in.At)
		if err != nil {
			return fail(err)
		}
		if at.After(now.Add(5 * time.Minute)) {
			return fail(fmt.Errorf("%s is in the future: record it once it has happened", showStamp(in.At)))
		}
		e.At = at.Format(stampLayout)
		if err := e.fill(in.Fields, l, live, before); err != nil {
			return fail(err)
		}
	}

	next := Ledger{Version: Version, Entries: append(slices.Clip(l.Entries), e)}
	if err := next.checkJob(e.Job); err != nil {
		return fail(err)
	}
	if doubts := next.doubts(e, live, before, next.job(e.Job, now)); len(doubts) > 0 && !in.Confirm {
		return fail(NeedsConfirm{strings.Join(doubts, ". Also, ")})
	}
	return next, e, nil
}

// fill reads the typed fields into the entry.
func (e *Entry) fill(f map[string]string, l Ledger, live map[int]Entry, before JobView) error {
	text := func(k string) string { return tidy(f[k]) }
	need := func(k, what string) (string, error) {
		if v := text(k); v != "" {
			return v, nil
		}
		return "", fmt.Errorf("enter %s", what)
	}
	oneOf := func(k, what string, allowed ...string) (string, error) {
		if v := f[k]; slices.Contains(allowed, v) {
			return v, nil
		}
		return "", fmt.Errorf("choose %s", what)
	}
	var err error
	switch e.Kind {
	case KindKarigar:
		p := Person{Note: text("note")}
		if p.Name, err = need("name", "the karigar's name"); err != nil {
			return err
		}
		for _, o := range live {
			if o.Kind == KindKarigar && !o.Void && o.ID != e.ID && strings.EqualFold(o.Person.Name, p.Name) {
				return fmt.Errorf("%s is on the list already. If this is another person, add something to tell them apart", o.Person.Name)
			}
		}
		e.Person = &p

	case KindJob:
		t := Terms{}
		if _, err := fmt.Sscan(f["karigar"], &t.Karigar); err != nil || live[t.Karigar].Kind != KindKarigar || live[t.Karigar].Void {
			return errors.New("choose a karigar")
		}
		if t.Code, err = need("code", "a job number"); err != nil {
			return err
		}
		if t.What, err = need("what", "what is being made"); err != nil {
			return err
		}
		if t.Material, err = oneOf("material", "the material", Gold, Silver, Zari); err != nil {
			return err
		}
		if t.Material == Zari {
			if t.Quality, err = need("quality", "the quality of the zari: each quality has its own balance"); err != nil {
				return err
			}
		}
		if t.Wastage, err = parseDecimal(f["wastage"], "the wastage agreed, in percent (0 if none)", 3); err != nil {
			return err
		}
		if t.Wastage >= hundredPct {
			return errors.New("a wastage of 100% or more would allow everything to go missing")
		}
		if t.Basis, err = oneOf("basis", "what the wastage is a percentage of", OnFinished, OnIssued); err != nil {
			return err
		}
		step, err := oneOf("step", "what your scales read to", "1", "10", "100", "1000")
		if err != nil {
			return err
		}
		t.Step, _ = parseDecimal(step, "", 0)
		for _, o := range live {
			if o.Kind != KindJob || o.ID == e.ID {
				continue
			}
			if !o.Void && strings.EqualFold(o.Terms.Code, t.Code) {
				return fmt.Errorf("job number %s is in use already", o.Terms.Code)
			}
			if !o.Void && strings.EqualFold(o.Terms.Quality, t.Quality) {
				t.Quality = o.Terms.Quality // one spelling, one balance
			}
		}
		if was := live[e.ID]; was.Seq != 0 && (was.Terms.Karigar != t.Karigar || was.Terms.Material != t.Material || was.Terms.Quality != t.Quality) {
			for _, o := range l.Entries {
				if o.Job == e.ID && o.Kind != KindJob {
					return errors.New("the karigar and the material cannot be changed once anything is recorded on the job: remove the entries and start a new job")
				}
			}
		}
		e.Terms = &t

	case KindIssue, KindReturn:
		m := Move{Note: text("note")}
		if e.Kind == KindReturn {
			if m.Part, err = oneOf("part", "what came back", Finished, Scrap, Unused); err != nil {
				return err
			}
		}
		if m.Gross, err = parseWeight(f["gross"], "the weight in grams"); err != nil {
			return err
		}
		if m.Other, err = parseWeight(f["other"], "the weight of stones, lac or cloth in it (0 if none)"); err != nil {
			return err
		}
		if m.Gross <= m.Other {
			return errors.New("nothing is left once the stones, lac or cloth are taken off: check both weights")
		}
		if before.Terms.Material != Zari {
			if m.Purity, err = parseFineness(f["purity"]); err != nil {
				return err
			}
			how, err := oneOf("tested", "how the purity is known", "tested", "stated")
			if err != nil {
				return err
			}
			m.Tested = how == "tested"
		}
		e.Move = &m

	case KindClose:
		e.Close = &Close{Result: before.Result, Note: text("note")}

	case KindSettle:
		s := Settle{Note: text("note")}
		which, err := oneOf("which", "what is being settled", "short", "excess")
		if err != nil {
			return err
		}
		s.From = which == "short"
		if s.How, err = oneOf("how", "how it was settled", "material", "money", "letgo"); err != nil {
			return err
		}
		if s.How != "material" && s.Note == "" {
			return errors.New("write a note: the amount paid and the rate used, or who agreed to let it go and why")
		}
		if s.Weight, err = parseWeight(f["weight"], "the weight in grams"); err != nil {
			return err
		}
		if s.How == "material" && before.Terms.Material != Zari {
			if s.Purity, err = parseFineness(f["purity"]); err != nil {
				return err
			}
			s.Gross = s.Weight
			s.Weight = divRound(s.Gross*s.Purity, Pure)
		}
		if s.Weight == 0 {
			return errors.New("enter a weight above zero")
		}
		if before.Closed && live[e.ID].Seq == 0 && ((s.From && before.Unsettled <= 0) || (!s.From && before.Unsettled >= 0)) {
			return fmt.Errorf("job %s has no %s left to settle", before.Terms.Code, map[bool]string{true: "shortage", false: "excess"}[s.From])
		}
		e.Settle = &s

	default:
		return fmt.Errorf("%q is not a kind of entry", e.Kind)
	}
	return nil
}

// doubts lists what is possible but looks like a slip, or needs a second look.
func (l Ledger) doubts(e Entry, live map[int]Entry, before, after JobView) []string {
	var out []string
	say := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	unit := after.Unit
	if e.Kind == KindJob && !e.Void && e.Terms.Wastage > 20_000 {
		say("a wastage of %s is very high", showPercent(e.Terms.Wastage))
	}
	if e.Kind == KindJob && !e.Void && before.Moved && (e.Terms.Wastage != before.Terms.Wastage || e.Terms.Basis != before.Terms.Basis || e.Terms.Step != before.Terms.Step) {
		say("material has already moved on this job. The change of terms, and the result under the old ones, will stay on record")
	}
	if (e.Kind == KindIssue || e.Kind == KindReturn) && !e.Void {
		for _, o := range live {
			if o.ID != e.ID && !o.Void && o.Job == e.Job && o.Kind == e.Kind && o.At[:10] == e.At[:10] &&
				o.Move.Part == e.Move.Part && o.Move.Gross == e.Move.Gross && o.Move.Purity == e.Move.Purity {
				say("entry #%d on the same day has the same weight. Is this the same one typed twice", o.ID)
				break
			}
		}
	}
	if e.Kind == KindReturn && !e.Void {
		if after.Terms.Material == Zari && e.Move.Part == Finished && e.Move.Other == 0 {
			say("no cloth weight was entered for the finished piece, so the cloth would count as zari")
		}
		top := int64(0)
		for _, o := range live {
			if o.Kind == KindIssue && !o.Void && o.Job == e.Job {
				top = max(top, o.Move.Purity)
			}
		}
		if e.Move.Purity > top {
			say("%s is purer than anything issued on this job (%s at most)", showFineness(e.Move.Purity), showFineness(top))
		}
	}
	if after.Loss < 0 && after.Loss < before.Loss {
		say("more would have come back than was issued, by %s %s. Check the purity, the stones or cloth, and the job number", Grams(-after.Loss), unit)
	}
	switch {
	case e.Kind == KindClose && !e.Void:
		say("this closes job %s with %s. Close it only when everything has come back", after.Terms.Code, outcome(after.Result, unit))
		if after.Untested > 0 {
			say("%s %s of what came back rests on a purity nobody tested", Grams(after.Untested), unit)
		}
	case e.Kind == KindClose:
		say("job %s goes back to open, and all %s %s not yet returned counts as out with the karigar", after.Terms.Code, Grams(max(0, after.Loss)), unit)
	case before.Closed && after.Result != before.Result:
		say("this job is closed. Its result changes from %s to %s, and both will stay on record", outcome(before.Result, unit), outcome(after.Result, unit))
	}
	if e.Kind == KindSettle && !e.Void && ((e.Settle.From && after.Unsettled < 0) || (!e.Settle.From && after.Unsettled > 0)) {
		say("this settles more than was open. It would leave %s", outcome(after.Unsettled, unit))
	}
	return out
}

func outcome(result int64, unit string) string {
	switch {
	case result > 0:
		return Grams(result) + " " + unit + " short"
	case result < 0:
		return Grams(-result) + " " + unit + " excess"
	}
	return "nothing short and nothing over"
}
