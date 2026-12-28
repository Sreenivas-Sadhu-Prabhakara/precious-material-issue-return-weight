package karigar

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 31, 18, 0, 0, 0, time.UTC)

// book builds a ledger one typed entry at a time.
type book struct {
	t *testing.T
	l Ledger
}

type fields = map[string]string

func (b *book) try(in Input) (Entry, error) {
	b.t.Helper()
	in.By = "Asha"
	if in.At == "" {
		in.At = "2026-03-01T10:00"
	}
	next, e, err := b.l.Add(in, now)
	b.l = next
	return e, err
}

func (b *book) must(in Input) int {
	b.t.Helper()
	in.Confirm = true
	e, err := b.try(in)
	if err != nil {
		b.t.Fatalf("%s: %v", in.Kind, err)
	}
	return e.ID
}

func (b *book) refuse(in Input, want string) {
	b.t.Helper()
	in.Confirm = true
	if _, err := b.try(in); err == nil || !strings.Contains(err.Error(), want) {
		b.t.Fatalf("want a refusal with %q, got %v", want, err)
	}
}

func (b *book) asks(in Input, want string) {
	b.t.Helper()
	_, err := b.try(in)
	var ask NeedsConfirm
	if !errors.As(err, &ask) || !strings.Contains(ask.Msg, want) {
		b.t.Fatalf("want a question with %q, got %v", want, err)
	}
}

func (b *book) job(id int) JobView { return b.l.job(id, now) }

func (b *book) account(i int) Account {
	b.t.Helper()
	all := b.l.Accounts(now)
	if len(all) <= i {
		b.t.Fatalf("only %d accounts", len(all))
	}
	return all[i]
}

func start(t *testing.T) *book {
	b := &book{t: t, l: Ledger{Version: Version}}
	b.must(Input{Kind: KindKarigar, Fields: fields{"name": "Karigar A"}})
	return b
}

func goldJob(code string, change ...string) Input {
	f := fields{"karigar": "1", "code": code, "what": "rings", "material": Gold, "wastage": "2.5", "basis": OnFinished, "step": "10"}
	for i := 0; i+1 < len(change); i += 2 {
		f[change[i]] = change[i+1]
	}
	return Input{Kind: KindJob, Fields: f}
}

func issue(job int, gross, purity, at string) Input {
	return Input{Kind: KindIssue, Job: job, At: at, Fields: fields{"gross": gross, "other": "0", "purity": purity, "tested": "tested"}}
}

func back(job int, part, gross, other, purity, at string) Input {
	return Input{Kind: KindReturn, Job: job, At: at, Fields: fields{"part": part, "gross": gross, "other": other, "purity": purity, "tested": "tested"}}
}

func closeJob(job int, at string) Input { return Input{Kind: KindClose, Job: job, At: at} }

// worked is the example on the docs page and in the README, worked by hand:
//
//	issued    50.000 at 995                     = 49.750
//	finished  48.620 - 2.400 = 46.220 at 916    = 42.33752 -> 42.338
//	scrap      6.150 at 900                     =  5.535
//	unused     0.500 at 995                     =  0.4975  ->  0.498
//	lost      49.750 - 42.338 - 5.535 - 0.498   =  1.379
//	allowed   2.5% of 42.338 = 1.05845          =  1.058
//	short     1.379 - 1.058                     =  0.321
func worked(b *book, change ...string) int {
	b.t.Helper()
	id := b.must(goldJob("J-1", change...))
	b.must(issue(id, "50.000", "995", "2026-03-02T10:00"))
	b.must(back(id, Finished, "48.620", "2.4", "916", "2026-03-10T17:00"))
	b.must(back(id, Scrap, "6.150", "0", "900", "2026-03-10T17:05"))
	b.must(back(id, Unused, "0.500", "0", "995", "2026-03-10T17:10"))
	return id
}

func TestWorkedExample(t *testing.T) {
	b := start(t)
	id := worked(b)
	b.must(closeJob(id, "2026-03-11T10:00"))
	v := b.job(id)
	want := Sum{Issued: 49750, Finished: 42338, Scrap: 5535, Unused: 498, Base: 42338, Allowed: 1058, Loss: 1379, Result: 321, Doubt: 26}
	if v.Sum != want {
		t.Fatalf("got  %+v\nwant %+v", v.Sum, want)
	}
	if v.Level != "red" || v.Words != "Short 0.321 g fine" || v.Rate != "3.26%" {
		t.Fatalf("%s %q %s", v.Level, v.Words, v.Rate)
	}
	if a := b.account(0); a.Out != 321 || a.Short != 321 || a.Open != 0 || a.JobsShort != 1 {
		t.Fatalf("%+v", a)
	}
}

// Hazard: the same percentage means two different weights, and an allowance on
// metal that was handed back untouched would hide a real loss.
func TestWastageBasis(t *testing.T) {
	b := start(t)
	v := b.job(worked(b, "basis", OnIssued))
	// 49.750 - 0.498 = 49.252, and 2.5% of it is 1.2313.
	if v.Base != 49252 || v.Allowed != 1231 || v.Result != 148 {
		t.Fatalf("%+v", v.Sum)
	}
	b.refuse(goldJob("J-9", "basis", ""), "what the wastage is a percentage of")
	b.refuse(goldJob("J-9", "wastage", ""), "wastage agreed")
	b.refuse(goldJob("J-9", "wastage", "100"), "100%")
	b.asks(goldJob("J-9", "wastage", "25"), "very high")
}

// Hazard: weighed as metal alone, alloy the karigar added hides missing gold.
func TestAlloyAddedDoesNotHideLoss(t *testing.T) {
	b := start(t)
	id := b.must(goldJob("J-1", "wastage", "0"))
	b.must(issue(id, "100", "1000", "2026-03-02T10:00"))
	b.must(back(id, Finished, "105", "0", "916", "2026-03-03T10:00")) // 5 g heavier, 96.180 g fine
	if v := b.job(id); v.Loss != 3820 {
		t.Fatalf("loss %d", v.Loss)
	}
}

// Hazard: gold too many on one job hiding gold missing on another, and gold
// standing in for silver or one zari for another.
func TestNothingIsNettedOff(t *testing.T) {
	b := start(t)
	short := b.must(goldJob("J-1", "wastage", "0"))
	b.must(issue(short, "10", "1000", "2026-03-02T10:00"))
	b.must(back(short, Finished, "8", "0", "1000", "2026-03-03T10:00"))
	b.must(closeJob(short, "2026-03-04T10:00"))
	over := b.must(goldJob("J-2", "wastage", "0"))
	b.must(issue(over, "10", "1000", "2026-03-02T10:00"))
	b.asks(back(over, Finished, "12", "0", "1000", "2026-03-03T10:00"), "more would have come back")
	b.must(back(over, Finished, "12", "0", "1000", "2026-03-03T10:00"))
	a := b.account(0)
	if a.Out != 2000 || a.Short != 2000 || a.Over != 2000 {
		t.Fatalf("open job: %+v", a)
	}
	if v := b.job(over); v.Level != "amber" {
		t.Fatalf("more back than issued shows %s", v.Level)
	}
	b.must(closeJob(over, "2026-03-04T10:00"))
	if a = b.account(0); a.Out != 2000 || a.Excess != 2000 || a.EverShort != 2000 || a.EverExcess != 2000 {
		t.Fatalf("closed job: %+v", a)
	}
	if v := b.job(over); v.Level != "amber" || v.Words != "More back than issued" {
		t.Fatalf("%s %s", v.Level, v.Words)
	}

	b.must(goldJob("S-1", "material", Silver))
	b.must(goldJob("Z-1", "material", Zari, "quality", "Real, tested"))
	b.must(goldJob("Z-2", "material", Zari, "quality", "real,  TESTED"))
	b.must(goldJob("Z-3", "material", Zari, "quality", "Imitation"))
	if n := len(b.l.Accounts(now)); n != 4 {
		t.Fatalf("%d accounts, want gold, silver and two zaris", n)
	}
	b.refuse(goldJob("Z-4", "material", Zari), "quality of the zari")
}

// Hazard: stones or cloth counted as metal.
func TestStonesAndClothComeOff(t *testing.T) {
	b := start(t)
	id := b.must(goldJob("J-1"))
	b.must(issue(id, "50", "916", "2026-03-02T10:00"))
	b.refuse(back(id, Finished, "48", "", "916", "2026-03-03T10:00"), "0 if none")
	b.refuse(back(id, Finished, "48", "48", "916", "2026-03-03T10:00"), "nothing is left")

	z := b.must(goldJob("Z-1", "material", Zari, "quality", "Real", "wastage", "5", "basis", OnIssued))
	b.must(Input{Kind: KindIssue, Job: z, At: "2026-03-02T10:00", Fields: fields{"gross": "250", "other": "0"}})
	work := Input{Kind: KindReturn, Job: z, At: "2026-03-09T10:00", Fields: fields{"part": Finished, "gross": "780", "other": "0"}}
	b.asks(work, "cloth would count as zari")
	work.Fields["other"] = "560.5"
	b.must(work)
	b.must(Input{Kind: KindReturn, Job: z, At: "2026-03-09T10:00", Fields: fields{"part": Unused, "gross": "10", "other": "0"}})
	// 250 - 219.5 - 10 = 20.5 lost; 5% of the 240 used is 12.
	if v := b.job(z); v.Loss != 20500 || v.Allowed != 12000 || v.Result != 8500 || v.Unit != "g" || v.Untested != 0 {
		t.Fatalf("%+v", v.Sum)
	}
}

// Hazard: a green tick resting on a purity nobody tested, or a karigar blamed
// for what the scales cannot see.
func TestUntestedPurityAndScaleRounding(t *testing.T) {
	b := start(t)
	id := b.must(goldJob("J-1"))
	b.must(issue(id, "50", "916", "2026-03-02T10:00"))
	in := back(id, Finished, "49", "0", "916", "2026-03-03T10:00")
	in.Fields["tested"] = ""
	b.refuse(in, "how the purity is known")
	in.Fields["tested"] = "stated"
	b.must(in)
	b.asks(closeJob(id, "2026-03-04T10:00"), "44.884 g fine of the metal on this job rests on a purity nobody tested")
	b.must(closeJob(id, "2026-03-04T10:00"))
	if v := b.job(id); v.Result >= 0 || v.Level != "amber" || !strings.Contains(v.Words, "not tested") {
		t.Fatalf("%d %s %s", v.Result, v.Level, v.Words)
	}

	near := b.must(goldJob("J-2", "wastage", "0"))
	b.must(issue(near, "50", "1000", "2026-03-02T10:00"))
	b.must(back(near, Finished, "49.99", "0", "1000", "2026-03-03T10:00"))
	b.must(closeJob(near, "2026-03-04T10:00"))
	// Two weighings at half of 10 mg, and half a milligram each: 11 mg.
	if v := b.job(near); v.Result != 10 || v.Doubt != 11 || v.Level != "amber" {
		t.Fatalf("%+v %s", v.Sum, v.Level)
	}
	if a := b.account(0); a.Short != 10 {
		t.Fatal("a small shortage still has to count, or many of them vanish")
	}
	b.refuse(back(id, Finished, "1", "0", "916", "2026-03-03T10:00"), "is closed")
	fine := b.must(goldJob("J-3"))
	b.refuse(issue(fine, "10.123", "916", "2026-03-02T10:00"), "scales read to 0.010 g")
}

// Hazard (review): a bar issued at a purity only stated, say 999 that was really
// 995, makes the karigar look short or hides a loss, yet the job showed green.
func TestUntestedIssuePurityIsNeverGreen(t *testing.T) {
	b := start(t)
	id := b.must(goldJob("J-1", "wastage", "3", "step", "1"))
	in := issue(id, "10.000", "999", "2026-03-02T10:00")
	in.Fields["tested"] = "stated"
	b.must(in) // 9.990 g fine, not tested
	b.must(back(id, Finished, "10.800", "0", "916", "2026-03-03T10:00"))
	// 10.800 at 916 = 9.893; lost 0.097; allowed 3% of 9.893 = 0.297: within the wastage.
	b.asks(closeJob(id, "2026-03-04T10:00"), "9.990 g fine of the metal on this job rests on a purity nobody tested")
	b.must(closeJob(id, "2026-03-04T10:00"))
	if v := b.job(id); v.Result != -200 || v.Untested != 9990 || v.Level != "amber" || !strings.Contains(v.Words, "not tested") {
		t.Fatalf("%+v %s %q", v.Sum, v.Level, v.Words)
	}
}

// Hazard (review): "4% of finished weight" read as 4% of the piece, when the
// tool takes it on the fine metal in it. The words must say which.
func TestWastageWordsSayFineMetal(t *testing.T) {
	b := start(t)
	gold := b.job(b.must(goldJob("J-1", "wastage", "4")))
	silver := b.job(b.must(goldJob("J-2", "wastage", "4", "material", Silver, "basis", OnIssued)))
	zari := b.job(b.must(goldJob("J-3", "wastage", "4", "material", Zari, "quality", "Kasab")))
	for _, c := range [][2]string{{gold.Wastage, "4% of the fine metal in the finished work"}, {silver.Wastage, "4% of the fine metal issued less unused"}, {zari.Wastage, "4% of finished weight"}} {
		if c[0] != c[1] {
			t.Fatalf("got %q, want %q", c[0], c[1])
		}
	}
}

// Hazard: an open job read as settled, or as a shortage.
func TestOpenJobIsNeitherGreenNorShort(t *testing.T) {
	b := start(t)
	id := worked(b)
	v := b.job(id)
	if v.Closed || v.Level != "off" || v.Words != "Open" || v.Days != 29 {
		t.Fatalf("%s %s %d", v.Level, v.Words, v.Days)
	}
	// All of the loss is still out until somebody says everything is back.
	if a := b.account(0); a.Out != 1379 || a.Short != 0 || a.JobsShort != 0 {
		t.Fatalf("%+v", a)
	}
	b.asks(closeJob(id, "2026-03-11T10:00"), "0.321 g fine short")
}

// Hazard: raising the wastage, or correcting a weight, after the shortage shows.
func TestShortageCannotBeQuietlyRemoved(t *testing.T) {
	b := start(t)
	id := worked(b)
	b.must(closeJob(id, "2026-03-11T10:00"))
	easier := goldJob("J-1", "wastage", "4")
	easier.Replace, easier.Reason = id, "owner agreed"
	b.asks(easier, "already moved")
	b.must(easier)
	v := b.job(id)
	notes := strings.Join(v.Notes, "\n")
	if !v.Eased || v.Level != "amber" || !strings.Contains(v.Words, "later changes") {
		t.Fatalf("a shortage changed away shows as %s %q", v.Level, v.Words)
	}
	if v.Result != 1379-1694 { // 4% of 42.338 is 1.69352
		t.Fatalf("result %d", v.Result)
	}
	for _, want := range []string{"agreed as 2.5% of the fine metal in the finished work and changed to 4%", "Under the first terms: 0.321 g fine short", "When it was closed the result was 0.321 g fine short", "owner agreed"} {
		if !strings.Contains(notes, want) {
			t.Errorf("missing %q in\n%s", want, notes)
		}
	}
	// Nor does giving the karigar another name.
	b.must(Input{Kind: KindKarigar, Replace: 1, Reason: "spelling", Fields: fields{"name": "Karigar B"}})
	if a := b.account(0); a.Karigar != "Karigar B" || !reflect.DeepEqual(a.Before, []string{"Karigar A"}) {
		t.Fatalf("%s, before %v", a.Karigar, a.Before)
	}
	// Reopening does not lose it either.
	b.must(Input{Kind: KindClose, Job: id, Replace: v.CloseID, Void: true, Reason: "scrap found"})
	if notes = strings.Join(b.job(id).Notes, "\n"); !strings.Contains(notes, "with 0.321 g fine short, then reopened") {
		t.Fatal(notes)
	}
	// Terms corrected before anything moves are a typing slip, not a change.
	fresh := b.must(goldJob("J-2"))
	slip := goldJob("J-2", "wastage", "3")
	slip.Replace, slip.Reason = fresh, "typed wrong"
	b.must(slip)
	b.must(issue(fresh, "10", "916", "2026-03-05T10:00"))
	b.must(back(fresh, Finished, "10", "0", "916", "2026-03-05T11:00"))
	b.must(closeJob(fresh, "2026-03-05T12:00"))
	if v := b.job(fresh); len(v.Notes) != 0 || v.Eased || v.Level != "green" {
		t.Fatalf("%s %v", v.Level, v.Notes)
	}
	other := goldJob("J-2", "material", Silver)
	other.Replace, other.Reason = fresh, "x"
	b.refuse(other, "cannot be changed")
	b.refuse(Input{Kind: KindJob, Replace: fresh, Void: true, Reason: "x"}, "entries against it")
}

func TestSettling(t *testing.T) {
	b := start(t)
	id := worked(b)
	settle := func(f fields) Input {
		return Input{Kind: KindSettle, Job: id, At: "2026-03-12T10:00", Fields: f}
	}
	b.refuse(settle(fields{"which": "short", "how": "letgo", "weight": "0.1", "note": "x"}), "has to be closed")
	b.must(closeJob(id, "2026-03-11T10:00"))
	b.refuse(settle(fields{"which": "excess", "how": "letgo", "weight": "0.1", "note": "x"}), "no excess")
	b.refuse(settle(fields{"which": "short", "how": "money", "weight": "0.1"}), "write a note")
	part := b.must(settle(fields{"which": "short", "how": "material", "weight": "0.2", "purity": "916"})) // 0.1832
	if a := b.account(0); a.Out != 321-183 {
		t.Fatalf("out %d", a.Out)
	}
	b.asks(settle(fields{"which": "short", "how": "money", "weight": "0.2", "note": "wages"}), "more than was open")
	b.must(settle(fields{"which": "short", "how": "money", "weight": "0.138", "note": "wages"}))
	a, v := b.account(0), b.job(id)
	if a.Out != 0 || a.EverShort != 321 || a.JobsShort != 1 {
		t.Fatalf("a settled shortage has to stay on record: %+v", a)
	}
	if v.Words != "Short 0.321 g fine, settled" {
		t.Fatal(v.Words)
	}
	b.refuse(Input{Kind: KindClose, Job: id, Replace: v.CloseID, Void: true, Reason: "x"}, "remove the settlement")
	b.must(Input{Kind: KindSettle, Job: id, Replace: part, Void: true, Reason: "never handed over"})
	if a = b.account(0); a.Out != 183 {
		t.Fatalf("out %d", a.Out)
	}
}

// Hazard: a late or corrected entry giving a different balance from one typed
// in order.
func TestOrderOfTypingDoesNotMatter(t *testing.T) {
	inputs := func(id int) []Input {
		return []Input{
			issue(id, "50", "995", "2026-03-02T10:00"), issue(id, "20", "916", "2026-03-05T10:00"),
			back(id, Finished, "30", "1.5", "916", "2026-03-06T10:00"), back(id, Scrap, "6.15", "0", "900", "2026-03-07T10:00"),
			back(id, Unused, "2", "0", "995", "2026-03-08T10:00"),
		}
	}
	balances := func(a Account) (out []int64) {
		for _, line := range a.Lines {
			if line.Balance != nil {
				out = append(out, *line.Balance)
			}
		}
		return out
	}
	var wantSum Sum
	var want []int64
	for round := range 40 {
		b := start(t)
		id := b.must(goldJob("J-1"))
		moves := inputs(id)
		if round > 0 {
			rest := moves[1:] // something has to be issued first
			rand.New(rand.NewSource(int64(round))).Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		}
		ids := map[string]int{}
		for _, m := range moves {
			gross := m.Fields["gross"]
			if round%2 == 1 && gross == "6.15" { // typed wrong, corrected at the end
				m.Fields["gross"] = "61.5"
			}
			ids[gross] = b.must(m)
		}
		if round%2 == 1 {
			fix := back(id, Scrap, "6.15", "0", "900", "2026-03-07T10:00")
			fix.Replace, fix.Reason = ids["6.15"], "point in the wrong place"
			b.must(fix)
		}
		b.must(closeJob(id, "2026-03-09T10:00"))
		a := b.account(0)
		if round == 0 {
			wantSum, want = b.job(id).Sum, balances(a)
			// 49.750, +18.320, -26.106, -5.535, -1.990, then 0.653 of wastage written off.
			if !reflect.DeepEqual(want, []int64{0, 49750, 68070, 41964, 36429, 34439, 33786}) {
				t.Fatalf("balances %v", want)
			}
			continue
		}
		if got := b.job(id).Sum; got != wantSum || !reflect.DeepEqual(balances(a), want) {
			t.Fatalf("round %d: %+v %v", round, got, balances(a))
		}
		if last := balances(a); last[len(last)-1] != a.Out {
			t.Fatal("the statement does not end at the balance")
		}
	}
}

func TestSlipsAreCaught(t *testing.T) {
	b := start(t)
	id := b.must(goldJob("J-1"))
	for purity, want := range map[string]string{"22": "carats", "24": "carats", "91.6": "percentage", "1001": "more than 1000", "": "purity", "22K": "plain number", "916.667": "decimals"} {
		b.refuse(issue(id, "10", purity, "2026-03-02T10:00"), want)
	}
	for gross, want := range map[string]string{"12,345": "no commas", "1.2345": "decimals", "-5": "plain number", "0": "nothing is left", "100001": "over 100 kg", "1e3": "plain number"} {
		b.refuse(issue(id, gross, "916", "2026-03-02T10:00"), want)
	}
	b.refuse(issue(id, "10", "916", "2026-04-02T10:00"), "in the future")
	b.refuse(back(id, Finished, "5", "0", "916", "2026-03-02T10:00"), "before any material was issued")
	b.refuse(closeJob(id, "2026-03-02T10:00"), "nothing to close")
	b.must(issue(id, "10", "916", "2026-03-05T10:00"))
	b.asks(issue(id, "10", "916", "2026-03-05T16:00"), "typed twice")
	b.refuse(back(id, Finished, "5", "0", "916", "2026-03-04T10:00"), "before any material was issued")
	b.asks(back(id, Finished, "5", "0", "995", "2026-03-06T10:00"), "purer than anything issued")
	b.must(back(id, Finished, "5", "0", "916", "2026-03-06T10:00"))
	b.refuse(closeJob(id, "2026-03-05T12:00"), "before its last entry")
	b.refuse(goldJob("j-1"), "in use already")
	b.refuse(Input{Kind: KindKarigar, Fields: fields{"name": " karigar  a "}}, "on the list already")
	b.refuse(Input{Kind: KindKarigar, Replace: 1, Void: true, Reason: "x"}, "has jobs")
	b.refuse(Input{Kind: "stock", Job: id}, "not a kind of entry")
	if _, _, err := b.l.Add(issue(id, "1", "916", "2026-03-05T10:00"), now); err == nil || !strings.Contains(err.Error(), "your name") {
		t.Fatal(err)
	}
}

func TestDamagedLedgerIsRefused(t *testing.T) {
	b := start(t)
	id := worked(b)
	b.must(closeJob(id, "2026-03-11T10:00"))
	raw, _ := json.Marshal(b.l)
	read := func(raw string) error {
		var l Ledger
		if err := json.Unmarshal([]byte(raw), &l); err != nil {
			return err
		}
		return l.Check()
	}
	if err := read(string(raw)); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{`"seq":4`, `"seq":5`}, {`"gross":50000`, `"gross":-1`}, {`"part":"scrap"`, `"part":"dust"`}, {`"purity":99500`, `"purity":0`},
		{`"karigar":1`, `"karigar":3`}, {`"version":1`, `"version":2`}, {`"kind":"close"`, `"kind":"end"`}, {`"step":10`, `"step":0`}} {
		bad := strings.Replace(string(raw), change[0], change[1], 1)
		if bad == string(raw) {
			t.Fatalf("%s is not in the file", change[0])
		}
		if read(bad) == nil {
			t.Errorf("%s changed to %s was accepted", change[0], change[1])
		}
	}
}

func TestRoundingIsHalfUp(t *testing.T) {
	for _, c := range []struct{ mg, purity, want int64 }{{500, 99500, 498}, {1, 50000, 1}, {1, 49999, 0}, {maxWeight, Pure, maxWeight}, {46220, 91600, 42338}} {
		if got := (Move{Gross: c.mg, Purity: c.purity}).Weight(); got != c.want {
			t.Errorf("%d at %d: %d, want %d", c.mg, c.purity, got, c.want)
		}
	}
	if Grams(-321) != "-0.321" || showFineness(91667) != "916.67" || showPercent(2500) != "2.5%" || showPercent(0) != "0%" {
		t.Error(Grams(-321), showFineness(91667), showPercent(2500), showPercent(0))
	}
}

// Trap 20: the same name typed with other spaces, case or punctuation must not
// become a second karigar, a second job or a second zari balance.
func TestOneThingTypedTwoWays(t *testing.T) {
	b := start(t)
	b.refuse(Input{Kind: KindKarigar, Fields: fields{"name": "Karigar-A."}}, "on the list already")
	b.must(goldJob("J-1"))
	b.refuse(goldJob("j 1"), "in use already")
	zari := func(code, quality string) Input {
		return Input{Kind: KindJob, Fields: fields{"karigar": "1", "code": code, "what": "border", "material": Zari, "quality": quality, "wastage": "5", "basis": OnIssued, "step": "100"}}
	}
	b.must(zari("Z-1", "Silver-Gilt"))
	z2 := b.must(zari("Z-2", "silver gilt"))
	if q := b.job(z2).Terms.Quality; q != "Silver-Gilt" {
		t.Fatalf("quality kept as %q, want the first spelling", q)
	}
	if n := len(b.l.Accounts(now)); n != 2 { // gold and one zari balance
		t.Fatalf("%d balances, want 2", n)
	}
}

func TestPunctuationOnlyQualityStaysItsOwn(t *testing.T) {
	b := start(t)
	b.must(goldJob("J-1"))
	z := b.must(Input{Kind: KindJob, Fields: fields{"karigar": "1", "code": "Z-1", "what": "border", "material": Zari, "quality": "-", "wastage": "5", "basis": OnIssued, "step": "100"}})
	if q := b.job(z).Terms.Quality; q != "-" {
		t.Fatalf("quality became %q", q)
	}
}
