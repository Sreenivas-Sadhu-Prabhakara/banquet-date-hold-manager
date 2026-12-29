# Banquet Date-Hold Manager

A free, single-binary tool for banquet halls, resorts and event venues in **India** and the **Philippines**. It keeps every date enquiry in one register on the venue's own machine: **tentative holds that expire on their own** unless a deposit confirms them, **deposit tracking** that confirms a date only when the money is actually in, and a **public availability view** that shows open / held / booked and never an enquirer's name — so a date is never double-booked and never parked forever by a hold nobody cleared.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. Nothing is sent anywhere. Part of **Open MSME** — free, open-source tools for micro and small businesses.

## What it does

Wedding and function venues field date enquiries by phone and WhatsApp, say "we'll hold it for you", and then lose dates two ways: two staff promise the same slot to two parties, or a tentative hold sits on a date for months because nobody cleared it. This is the booking diary that closes both gaps.

- **Tentative holds that expire.** Place a hold on a space, slot and date for the enquirer who asked. It stands for the days you set — a week by default — then lapses and frees the date, unless a deposit confirms it first. A hold is live through the whole of its hold-until day and expires the day after.
- **No double-booking.** A hold on a slot already held or confirmed is refused and names who holds it. Spaces and slots are chosen from the lists you set up, and look-alike spellings ("Grand Hall" / "grand&nbsp;&nbsp;hall.") are matched as one place, so a clash is never missed on a typo.
- **Deposits confirm; part payments do not.** Record each deposit with the day it came in. A booking is confirmed only when the money held reaches the deposit you require; ₹20,000 against ₹50,000 leaves it tentative, and the tool says so. A confirmed booking never expires and never frees its slot.
- **A public availability view with no personal data.** For a space across a date range, every slot reads open, held or booked — and nothing else. No name, no number, no figure. Safe to show, screenshot or print for an enquirer.
- **Append-only, replayed totals, tamper-evident.** Nothing is edited or deleted; a mistake is a new entry that supersedes the old one, kept visibly. Every status and every rupee held is replayed from the log, never read from a stored total that could drift. A SHA-256 hash chain makes a hand-edit detectable, and a verify button names the first broken entry.
- **CSV export** of the whole register, your own backup alongside the live JSON file.

## Who it's for

Banquet halls, marriage and function halls, kalyana mandapams, resorts, clubhouses, rooftop and lawn venues, and small caterers who hold dates — the venues where the person who answers the enquiry also runs the event, and "we'll hold it" is said a dozen times a week with nothing written down. Two currencies are built in: the Indian rupee and the Philippine peso.

## The rules it implements

**Holding a date for an event is a private commercial arrangement, not a regulated activity.** There is no statute, no prescribed form, no official register and no filing deadline behind a date hold. This tool therefore **cites no regulation and invents none** — doing otherwise would be a fabricated section number, which this project forbids. Every figure it uses is a working convention you set and change, and the tool's arithmetic always follows your figure once it is set.

| Figure | Default | What it is | You change it? |
| --- | --- | --- | --- |
| Default hold period | 7 days | A common "we'll hold it for a week" courtesy — **not a rule** | Yes, per venue, 1–730 days |
| Deposit to confirm | none (you set it) | The amount that must be held before a date is confirmed — your own booking terms | Yes, per venue and per hold |
| Currencies | INR, PHP | A label on the venue; both have two minor digits, arithmetic identical | Pick one |
| Money precision | whole paise / centavos (`int64`) | Integer minor units, never a binary float; the decimal mark is a point, a comma is only a thousands separator | — |

The deposit is money your venue takes under your own terms; this tool **records** it and settles nothing and refunds nothing on anyone's behalf. If you issue a GST tax invoice for hall hire or catering, that is a separate job with its own current rate — a different Open MSME tool does it (see below). This tool is the diary, not the billing system.

## Install and run

One binary, nothing outside the Go standard library. With **Go 1.25 or later**:

```sh
# build it once, then run the binary anywhere
go build -o banquet-date-hold-manager .
./banquet-date-hold-manager

# or run it straight from the source directory
go run .

# choose a different port or data file
./banquet-date-hold-manager -addr 127.0.0.1:8322 -data ~/bookings.json
```

Then open <http://127.0.0.1:8080/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./banquet-date-hold-manager-data.json` | Path to the local data file. |

Run the tests with `go test ./...`.

Start under **Settings & data**: pick your currency, type your spaces (one hall or lawn per line) and the slots a date splits into ("Whole day", or "Morning" and "Evening"), and set the default hold period and the deposit that confirms a date. Then place holds as enquiries arrive.

## Where your data is stored

In the single JSON file named by `-data`, holding your venue settings and every booking event — including enquirers' names, their phone numbers and their deposits. The path is printed at startup and shown in the interface.

It is written with **owner-only permissions** (readable by the account that runs the tool and nobody else), and written atomically — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had. An empty, truncated or hand-edited file is **refused on startup**, with a message telling you to restore your backup, rather than opened as an empty ledger. An identifier never appears in a log line or an exported filename. Back it up by copying that one file.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font. It sends no message to any enquirer on your behalf.

## Scope and accuracy — what it does *not* do

- **It is not legal or tax advice, and not a payment service.** It records a deposit figure you type; it moves no money and issues no invoice.
- **It knows only what you typed in.** A hold you did not add cannot appear, and a date typed wrongly stays wrong. The availability view is honest only to the extent the register is kept up to date.
- **The hold period and deposit are conventions, not rules.** Set them to your own venue's booking terms.
- **No cross-device sync.** Syncing separate devices is impossible without a server, and this tool has none. It keeps one register on one machine; it does not pretend two phones at two desks will see each other's holds. Use one machine as the book, and the CSV export or the JSON file to back it up or move it.
- **A deposit once recorded cannot be "unrecorded".** You cancel the booking (recording any refund) and, if needed, place a fresh hold. This keeps the money trail attached to the date it belongs to.
- **"Tamper-evident" is a detection, not a prevention.** The hash chain lets you *detect* that the file was changed outside the tool; it cannot stop someone with access to the file from reading or replacing it. Keep the file where only you can reach it.

MIT licensed. Part of Open MSME.
