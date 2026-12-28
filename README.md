# Precious-Material Issue-&-Return Weight Ledger

Records gold, silver and zari issued to karigars and what comes back, and works out what is short on each job and with each karigar after the agreed wastage. One program, one data file, no internet needed.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free open-source tools for micro and small businesses in India and the Philippines. Explainer with a worked example: <https://sreenivas-sadhu-prabhakara.github.io/precious-material-issue-return-weight/>

## What it does

- **Jobs**: karigar, material, wastage agreed, what the percentage is taken on, and how finely your scales read.
- **Issues and returns**: weight on the scales, stones, lac or cloth in it, purity, and whether that purity was tested or only stated. Returns are finished work, scrap or unused material.
- **Result per job**: once a job is closed, the shortage or excess after the wastage allowed.
- **Result per karigar**: material still out, shortages and excess, for each material separately.
- **Settlements**: a shortage made good in metal, money or wages, or let go. It lowers what is left to settle and leaves the original shortage on record.
- **Statement**: every entry with a running balance, to print with places for both signatures, or download as CSV. All jobs also download as CSV.

## Who it's for

Jewellery karkhanas, goldsmith and silversmith units, and zari and zardozi workshops that hand material to karigars by weight.

## How the figures are worked out

- **Gold and silver are compared as fine metal**: (weight − stones, lac or cloth) × purity ÷ 1000. Alloy the karigar adds makes a piece heavier, so plain weight would hide missing gold.
- **Zari is compared by weight**, with a separate balance for each quality you name.
- **Lost** = issued − finished − scrap − unused.
- **Wastage allowed** = the agreed percentage of either the finished weight, or the material issued less unused material returned. You choose for each job. Both are taken as fine metal for gold and silver.
- **Short or excess** = lost − wastage allowed. It is given only when you close the job.
- **Out with the karigar** = what is not back on open jobs + shortages on closed jobs not yet settled. One job is never set off against another.
- **Rounding**: weights are whole milligrams. Each entry's fine weight, and the wastage allowed, is rounded half up to a milligram, so a printed statement adds up by hand.
- **Scale rounding**: half of the smallest step of your scales for each weighing, plus half a milligram for each fine weight, all added up. A shortage no larger than that is marked as one the scales could explain. It still counts.
- **Order**: entries count in the order things happened, not the order they were typed.

## Rules and conventions

No law sets the wastage on a karigar's job, and the catalog entry names none. The tool applies no legal rule. Two are worth knowing about:

| Rule | What it says | Source |
| --- | --- | --- |
| Code on Wages, 2019 (India), sections 18(2)(c) and 21 | An employee's wages may be cut for lost goods only where the goods were expressly entrusted to them, the loss is directly due to their neglect or default, and they have had a chance to show cause. The cut may not exceed the loss. **A shortage here proves none of that.** | Unofficial copies of [section 18](https://indiankanoon.org/doc/38150456/) and [section 21](https://indiankanoon.org/doc/92428066/). In force since 21 November 2025: [Press Information Bureau](https://www.pib.gov.in/PressReleasePage.aspx?PRID=2192463). All read 22 December 2026 |
| CGST Act, 2017 (India), section 143 | A GST-registered business that sends inputs to a job worker without tax must get them back, or supply them from there, within one year. Otherwise they count as supplied on the day they were sent. The Commissioner may extend the year. **This tool does not track it.** | [CBIC text of section 143](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/acts/2017_CGST_act/active/chapter21/section143_v1.00.html), read 22 December 2026 |

State rules under the Code on Wages, and whether your karigar is an employee or a contractor, were not looked into.

These are this tool's own conventions, not anyone's rule:

| Convention | Value |
| --- | --- |
| The two bases for wastage | Finished weight, or issued less unused. No published source for trade practice was found or used, so go by what you agreed |
| Purity | Parts in 1000. 22 carat is 22 ÷ 24 = 916.67, and many people use 916. The tool uses what you type |
| "Is this right?" | A wastage over 20%, the same weight and purity twice in a day, more back than was issued, metal purer than any issued on the job, a zari piece with no cloth weight, anything that changes the result of a closed job, and new wastage terms after material has moved |
| Refused | A purity of 100 or less, which is usually carats or a percentage typed by mistake. A karigar name or job number that is already in use once case, spaces and punctuation are ignored ("R. Kumar" and "R Kumar", "J-1" and "j 1") |
| One spelling | A zari quality typed with other case, spaces or punctuation joins the balance of the quality already in use, under its first spelling |

## Install and run

You need Go 1.25 or later and nothing else.

```sh
go build -o precious-material-issue-return-weight .
./precious-material-issue-return-weight

# another port or data file
./precious-material-issue-return-weight -addr 127.0.0.1:8137 -data ~/karigars.json
```

Open <http://127.0.0.1:8080/>. Tests: `go vet ./... && go test ./...`.

## Your data

Everything is in the one file named by `-data`. It holds karigars' names, what each of them holds and is short, and the names of the people who made entries. The file is readable only by the computer account that runs the program, and by anyone you give a copy or a backup. There is no password: anyone who can use that account, or open the page on that computer, can read and add entries. The program makes no outbound connection.

If the file is damaged, or another copy of the program changed it, the program says so and refuses to open it, or to save over it.

## Scope and accuracy

- It knows only what is typed in. A wrong weight, a stone weight left out or a wrong purity gives a wrong result.
- It cannot test purity. Metal marked "not tested" is pointed out, and a job resting on it is never shown green.
- It cannot tell whether zari that comes back is the thread that went out.
- A shortage is a difference in weight. It does not say who caused it or why.
- Entries are never overwritten: corrections, removals, changed wastage terms and the result at closing stay on the statement. A closed job whose shortage was reduced afterwards is never shown green. Names are typed, not checked, and the file can be edited outside the program without a trace. A statement signed by both sides is stronger evidence than the file.
- Whether excess belongs to the karigar or the shop depends on your agreement. The tool does not decide.
- Weights are in grams, up to 100 kg on one line. Tola and carat are not converted.
- Not included: gold rates or the value of a shortage, making charges and wages, stock in the shop's own safe, stones by piece, GST challans, and several users over a network.

MIT licensed.
