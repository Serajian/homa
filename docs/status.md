# Current state: version 2 complete

v0.2.0 is out: the full-screen interface, commands offered as they are typed,
and the bell. Android was weighed and set aside, unplaced; `/store` moved to
version 3. The open front is version 3, in [todo.md](todo.md). Working today:

- first-run setup, saved settings, a saved identity with a stable address
- an address book: add, list, call by name, keys learned on first contact, and
  a screen of its own for renaming, forgetting and calling. A rename keeps the
  key, so somebody renamed still arrives under the name you gave them
- listening and dialing at the same time, an incoming call greeted as it
  arrives and put through only when you agree to take it, a refused or busy
  caller told why, and a call nobody answers hung up on inside a minute with
  both sides told
- a caller who waits to be let in rather than being told they are talking
  before anyone agreed, can give up on the wait with a keypress without
  leaving homa, and still works against a peer speaking version 1 of the
  protocol
- a caller you have saved shown by your name for them, one you have not shown
  by the name they chose, marked so the two cannot be confused
- text chat with slash commands, and a way to wipe the screen from either
  the menu or a conversation
- file transfer in both directions, with confirmation, progress, a digest check,
  no overwriting, and cleanup of partial files
- a file picked by listing a directory and choosing a number, rather than by
  typing a path exactly right with no help
- a reset that throws away the identity, address book and settings, guarded by
  having to type the word rather than a letter
- a help page at the menu, saying what the menu cannot say for itself: which
  quit leaves the program and which leaves a conversation, what the marks on a
  name mean, and that the address is a secret
- graceful shutdown from either screen
- a welcome screen: the logo drawn in block characters and color when the
  output is a terminal that can show them, one plain line when it is a pipe, a
  file, a narrow terminal or a locale without UTF-8
- an interface with one meaning per color — cream is you, green is them, grey
  is homa, the terminal's yellow is a warning — that reads the same with color
  off, menus in groups with the people first, a status line at the top of every
  conversation, a next step under every warning, and no escape sequence ever
  written to anything that is not a terminal. The logo's 24-bit palette on a
  terminal that declares it, the sixteen ANSI colors everywhere else, and "you"
  in the terminal's own foreground so a light theme reads too. `NO_COLOR`,
  `TERM=dumb` and `-no-color` turn color off
- documentation with the four diagrams that matter drawn in mermaid, which
  GitHub renders, and the call-setup one also as a pannable page
- `make lint` clean, hooks wired, Makefile covering build, format, lint, test,
  cross-compile
- a release, v0.1.0: `brew install --cask Serajian/homa/homa` on macOS, a `.deb`
  on the release page for Debian and Ubuntu, archives for the rest, and
  `homa -version` naming the tag — all of it built by GoReleaser from a tag,
  the cask pushed to the tap by the same run
- an apt repository at https://serajian.github.io/homa, signed, rebuilt from the
  release's `.deb`s by a workflow on every release and served by GitHub Pages
  from the `gh-pages` branch, so `apt install homa` works on Debian and Ubuntu

- a full-screen interface: the screen drawn whole, so a message arriving while
  you type lands in the pane and never on your line, and a line not yet sent
  when the far side leaves stays where it was; up and down walk what you sent;
  PgUp/PgDn scroll what was said. Version 1's two warts, and the arrow keys
  that did nothing, went with the line-based interface they came from

- the folder received files arrive in can be opened from homa: `f` at the menu
  and `/open` in a conversation hand it to the machine's file manager. A folder
  and never a file, because a file that arrived was chosen by somebody else;
  refused over ssh, where the window would open on the wrong machine, and where
  there is no opener it says where the folder is instead

- Tab completes a path after `/send` and `/files`, against the directory being
  typed in, with the candidates in the row above the input, directories first
  and their separator included, so the next Tab looks inside

- a transfer that says how fast it is going and roughly how much longer, once
  there has been enough of it to measure, and `/cancel`, which stops whatever
  is moving in either direction and tells the far side so their end stops too;
  the partial file goes with it

- an address handed over inside a conversation: `/me send` gives the far side
  yours, and `/add` keeps what they gave you under a name you choose, so the
  person who answered a call is no longer stuck with a key and nothing to
  dial. Nothing is saved until `/add`, and a peer running an older homa is
  told rather than left believing it arrived. A contact whose address has
  changed takes the new one when they are named, `/add bob`, because that
  replaces what is on disk and the tunnel has already proved they are bob

- a meeting, for two people who have no way to send each other an address at
  all: `p` at the menu, one side makes a six-digit code and the other types
  it, both derive the same temporary identity from those digits and meet at
  the relay homa already uses. No server, and nothing of ours in the middle.
  The code only finds; what makes it safe is a six-symbol fingerprint of both
  public keys, the same on both screens, that the two people read to each
  other — and a check that the address which arrives belongs to the key they
  confirmed. Nothing is exchanged until both have said yes, and a contact met
  this way has the key from the start, so their first call arrives by name.
  Three minutes, once, then the derived identity is thrown away

- a message wider than the terminal wraps under the name column instead of
  being cut, so a pasted paragraph can be read; making the window wider or
  narrower wraps again what is already on the screen

- commands offered as they are typed: a `/` shows every command in the row
  above the input, each letter narrows the row, left and right walk it, Tab or
  Enter take the one marked, and a word that is no command is warned about
  before Enter. `/help` and the hint read one table, so they cannot disagree

- `m` at the menu is a page about you (`a`, which named it when it was only
  the address, still works unlisted), and `/me` says the same thing inside a
  conversation, `/me copy` copying the address: the address, the relay you sit behind
  (region, name, connected), and the start of your key, which is what a
  contact's book records; `c` there sends the address to the clipboard
  through the terminal (OSC 52, which crosses ssh and tmux) and through a
  local tool when one is present. `/who` in a conversation names the far
  side's key and whether it matched the book, and — on the side that
  called — whether the line is direct or through which relay, the latency,
  how long it has been open. The side that answered cannot see the path:
  the transport's status table stays empty there, and the screen says so

- `u` at the menu: asks GitHub whether a newer release is out and says the
  command that upgrades for the way homa was installed. Nothing is downloaded,
  and nothing is asked unless the key is pressed

- a bell when something arrives from the far side — a call, which keeps ringing
  every ten seconds until answered, your call's outcome, a message, a file
  offered, finished or failed, the peer leaving, and a file of yours that
  finished sending — so homa can be left in a window nobody is watching. On by
  default; the settings screen turns it off. Since most terminals keep the
  bell silent, a short system sound is played too, through a tool the machine
  has (`afplay`, `paplay`, `pw-play`, `canberra-gtk-play`), never over ssh; a
  machine with none of them gets the bell alone

Tests: `make test` runs them, with the race detector, and they are hermetic —
no network, no relay, nothing outside a temporary directory. `make test-live`
runs the other kind: whole homa processes reaching each other through a relay,
behind the `live` build tag so the ordinary run stays quick.
