# tsdo

Local-first todo list with a CLI, terminal UI and embedded web UI. Each device
keeps an append-only operation log. The T23 release candidate syncs paired
replicas over Tailcat without a login.

[中文](docs/README.zh-CN.md) · [Architecture](docs/architecture.md) · [Protocol](docs/protocol.md) · [Changelog](CHANGELOG.md)

## Release candidate · T23

The development build runs offline on this machine. Before switching, stop
the old daemon with its original binary. Use a separate loopback port for
each state directory. The new daemon keeps your operation log, node ID and
old `tsnet/` directory. It never opens the old login data. The candidate has
one full program per platform and uses Tailcat. The local API stays bound to
loopback. The historical v0.1.4 instructions are retained below for migration
reference only.

```sh
go build -o tsdo .
./tsdo add "Buy milk"
./tsdo devices          # inspect without joining or creating anything
./tsdo devices create   # this replica becomes the sole administrator
./tsdo devices invite   # share only the invitation through a private channel
./tsdo status
# On a second replica with its own state directory and port
second="$HOME/.tsdo-second"
./tsdo --state-dir "$second" --local-port 8423 devices join
./tsdo --state-dir "$second" --local-port 8423 devices recover  # only if interrupted
```

### Install or check a candidate

[v0.2.0-rc.3](https://github.com/Tao31415/tsdo/releases/tag/v0.2.0-rc.3) is a public prerelease. S50 acceptance is still open. GitHub Latest remains v0.1.4. To try the candidate, pin its tag and use the [installer from the same commit](https://github.com/Tao31415/tsdo/blob/70212b2a6ea8490502e4639c6fd5151841d7c4a5/install.sh). First installation needs Python 3 and curl or wget. Set `TSDO_INSTALL_DIR` to an absolute path to choose the installation directory. For existing v0.1.4 replicas, follow the [migration steps](#move-a-v014-replica-to-tailcat).

```sh
sh install.sh --version v0.2.0-rc.3
tsdo update --check --version v0.2.0-rc.3
```

An omitted version or `latest` selects an eligible stable release. Pin each RC explicitly. Only the installer reads `TSDO_VERSION`, with command-line options taking precedence. Metadata checks show the source, version direction and local installation status. They do not download or validate the candidate. A same-version reinstall or downgrade within this release family requires an exact tag and `--force`.

The CLI checks the executable again just before starting a background service. If another file has replaced it, verify the installation before trying again.

For replacement, specify the existing replica and port with `--state-dir DIR --local-port PORT`. Stop other instances sharing the program. The selected service is checked before download and again before shutdown. The installer records the source and coordination locks next to the program in `tsdo.install/` (on Windows, `tsdo.exe.install/`). Keep that directory separate from all replicas and reminder storage.

Managed updates default to the recorded source. Changing it with `TSDO_UPDATE_REPO=owner/repo` requires confirmation before contacting the new source, even with `--force`. A check authorizes only that query. A replacement must preserve all capabilities declared by the installed program, including support for unfinished conversions.

Development builds and unrecognized binaries cannot replace themselves. To adopt a recognized unmanaged full build, pause automatic startup, stop all instances and use `sh install.sh --manage` with the same explicit options and target.

#### Resume an interrupted installation

Stop all services sharing the program. Run `tsdo update --resume --state-dir DIR --local-port PORT` with the original replica and port. The updater checks its saved copy offline first.

- **Missing or damaged copy.** Keep any damaged files. If the installation record is intact, add either `--original FILE` for an exact match or `--refetch` to retrieve the recorded tag from the recorded source. The manifest and program must match the original task. Changing `TSDO_UPDATE_REPO` cannot redirect it. If a matching original completes the installation but a damaged copy remains, keep it for inspection. That warning can return a nonzero exit code even after the installation has completed.
- **Different file at the saved path.** Stop and preserve the files. Even a byte-for-byte copy has a different file identity. The updater refuses to use or delete it. Neither option overrides an ownership conflict.
- **Installation complete, cleanup pending.** Run the same resume command without extra options. It checks the installed program and removes only its verified private copy. If the copy has already been removed, it clears just the cleanup marker. `Installation cleanup complete` means the program stayed in place. Your original file is preserved.

### Move a v0.1.4 replica to Tailcat

Keep a backup of the old program and data. Disable automatic restarts and stop every old instance. Check each replica's original directory and port. Keep the legacy `tsnet/` directory in place.

- **Old full** uses the same platform filename. Use the old program to run `tsdo --state-dir DIR --local-port PORT update --version v0.2.0-rc.3 --check` with the original directory and port. Verify the target, then omit `--check` to update in place. The old updater may continue after a failed stop or a missing checksum. Confirm shutdown yourself, verify the source and binary digest independently, and stop the migration if verification was skipped.
- **Old lite** has no matching new asset. Install the verified full executable manually in a separate program location. Point it at the original data directory and port. Do not create a lite alias.

Changing the program leaves the data format unchanged. The new server opens the old directory offline and read-only. Only verified history is shown and the roster may be stale. CLI `ls --all`, the TUI **B** panel and Web **History** let you inspect data before deciding. In protection mode the panel shows deleted items without restore controls. On a healthy legacy replica, the first offline `doctor` should exit 0, report a healthy log and suggest `upgrade-format` even when `server.lock` is absent. Leave the lock file to the service.

The [rc.3 upgrade tests](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-rc3) exercised both paths on Windows 11 and Ubuntu 24.04. Each machine paired two disposable replicas locally. The tests preserved unsynced edits and deletions and verified new writes in both directions after restart.

Use the original directory and port explicitly once per command. Replace the sample values before running commands. For a complete offline inspection, run `doctor` with the service stopped.

```sh
tsdo doctor --state-dir /path/to/replica --local-port 8420
tsdo upgrade-format --state-dir /path/to/replica --local-port 8420
```

Check the node, creation time and history before confirming. Once the program publishes `prepared`, you cannot cancel the upgrade. If it stops midway, keep the original files and run `doctor` with the service stopped. It reports the recorded phase when it can verify it. `info` shows configuration and the recorded phase without a full history check. To continue that task, use the same directory and port.

```sh
tsdo upgrade-format --resume --state-dir /path/to/replica --local-port 8420
```

The command rechecks the original grant, identity and history. From `sealed` until activation, any change to the approved history blocks the upgrade, even an identical duplicate or a new source. Keep the evidence intact and seek trusted originals. Never truncate a log or replace the identity. A successful conversion leaves the service stopped and keeps any maintenance hold in effect. See the [interruption scenarios](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-conversion).

After conversion start the new program on each original directory. Check local edits and deleted items before pairing. On one device explicitly create the group, then use a fresh invitation on the other. Compare both histories and restart each service. Never reopen the converted directory with an old program or replace its identity to force a downgrade.

For repair, run `maintenance enter` with both flags. Repeat it if `maintenance status` shows `pending`. Wait for `active` and preserve all originals. Use `maintenance recover` only for a missing or torn marker with intact independent evidence. In active maintenance, `maintenance accept-history` can authorize reviewed additions only before sealing. It does not perform the upgrade. Use `maintenance recover-submissions` only for a verified interrupted intent with unchanged original history. No operation found after recovery does not prove it never ran. Neither command resends a request. Run `doctor` offline, then `maintenance exit` with both flags. Exit checks again and never starts a service. Doctor returns 0 for a successful check including warnings, 1 for an incomplete check and 2 for a confirmed integrity problem or unfinished conversion. An online report cannot establish offline integrity. Keep conflicting files and seek trusted original material. Never reuse a stale backup as a live replica.

If the current submission journal is damaged, first look for trusted, up-to-date originals. If restoration and intent recovery are unavailable, an activated replica with independently verifiable history may qualify for a generation change. Keep external restarts disabled. In active maintenance, use the same directory and port and review the separate loss prompt.

```sh
tsdo maintenance reset-submissions --state-dir DIR --local-port PORT
# Only after an interruption of that authorized change
tsdo maintenance reset-submissions --resume --state-dir DIR --local-port PORT
```

This preserves the original files in place. It permanently disables retry and end for all older generations. An interrupted initial format upgrade must be completed separately. A verified step may survive even when the overall outcome is unknown. Never repeat an uncertain action based on an empty search result. Finish with an offline check and explicit maintenance exit. If a running service detects a storage fault, it disconnects and keeps local reads available until stopped.

Press `v` in the TUI or select **Add device** on the Web. In the TUI use
`c` to create, `j` to paste an invitation, `i` to issue one and `x` to cancel
unused invitations. `e` then `y` ends a sole-member group, while `n` cancels.
Joining displays the full merge warning before import. The CLI reads an
invitation only from standard input and never writes the clipboard. Use only
the invitation itself as input. In a terminal on macOS or Linux, paste it,
press Enter, then press `Ctrl+D` to finish.

<a id="nearby-pairing"></a>

**To pair nearby**, use two devices you fully trust. Pairing shares all lists,
todos, deletions, relayed history and machine information in both directions.
You cannot recall data already delivered.

1. On the administrator run `tsdo devices nearby` to open a five-minute
   window. If neither device has a group, first run `tsdo devices create`
   on the one you want to administer the group.
2. On the independent device run `tsdo devices nearby` and select the
   number beside the temporary ID shown by the administrator. Browsing
   alone leaves the device independent.
3. On the administrator run `tsdo devices approve`. Compare all eight digits
   on both screens before answering yes. A mismatch, unexpected applicant or
   expired window calls for cancellation. Use `tsdo devices cancel-nearby`
   on either device. Check the resulting roster with `tsdo devices`.

In the TUI press `v`, then `n` on each device. Use the arrow keys and Enter
to select the target, then `a` and `y` on the administrator to approve.
Use `z` to cancel. On the Web open **Add device → Nearby devices** and
check the match before approving. Closing a view leaves the daemon's
window running until cancellation, success, shutdown or expiry.

Discovery uses IPv4 mDNS. If the list is empty, try a private invitation
with `devices invite` and `devices join`. Issuing and cancelling invitations
is independent of opening and cancelling a window. A change of roster
invalidates outstanding approvals and unused invitations for the old version.
Discovery alone says nothing about relay reachability or group membership.

**After pairing**, the devices verify their signed rosters before exchanging
all lists and history. Check `tsdo status`, the TUI device panel or **Add
device** for online peers. To request a cycle use `tsdo sync`, `Ctrl+R` in
the TUI or **Sync now** on the Web. Local edits work offline. Initial setup
and new tunnels require a reachable DERP relay. After an outage, leave both
daemons running. They catch up automatically without another invitation.
The default cycle runs every five seconds. Repeated failures delay automatic
retries for that peer, with the delay capped at 30 seconds. A manual sync
requests an earlier attempt. The daemon persists the initial tunnel port (`--sync-port`,
default 8421) and relay region. `TSDO_TAILCAT_DERP_MAP_URL` selects a
trusted map for first setup. Old peer host, port and prefix overrides
have no effect. The tests use a private loopback DERP/STUN relay.
Pre-T05 development groups without signed connection data remain local.

<a id="remove-device"></a>

**Remove a device.** On the administrator, run `tsdo devices` and check
the member ID beside the intended device. Use a unique prefix of at least
eight characters. Run `tsdo devices remove <member-id>` and confirm the
displayed ID. In the TUI, press `v`, select the member with ↑/↓ and press
`d`, then `y` to confirm or `n` to cancel. On the Web, choose **Add device**
and **Remove** beside the member. A roster change invalidates a pending
confirmation.

Each replica cuts off direct access when it learns of the removal. Until
then an offline member can still exchange edits with that device. Delivered
history stays on every recipient. A remaining member may relay it later
with its original source.

<a id="roster-confirmations"></a>

**Check removal progress.** On the administrator, run `tsdo devices` or
open **Add device → Roster confirmations** on the Web. Expand an event to
see the removed ID, the roster version and each remaining peer's response.
In the TUI, press `v`, then `h`. Use ←/→ to change events, ↑/↓ to scroll
members, `r` to refresh and Esc to return.

If a peer goes straight from v5 to v8, **Confirmed (v8)** for a v6
removal means the peer signed a receipt after applying that change in v8.
Another member can relay the receipt even while todo sync is paused.
**No confirmation received** leaves the outcome unknown. Online status and
successful sync cannot confirm a removal. Each event tracks only peers
who were members at the time and still have the same membership ID.

**Leave on this device.** A failed connection shows **Membership unconfirmed**.
Only a verified proof changes this to **Removed from the group**. In either
case you can keep editing or run `tsdo devices leave`. In the TUI press
`v`, then `l` and confirm. On the Web choose **Leave on this device**.
Leaving stops all contact, including roster updates. It preserves your
history and replica proof and leaves the administrator’s roster unchanged.

**Leaving as administrator.** Check the roster in `tsdo devices`. Offline
members still count. If anyone else is listed, transfer administration
and wait for the matching receipt before leaving. If only your device
remains, confirm `tsdo devices end`, press `e` in the TUI device panel,
or choose **End group** on the Web. Your local history stays on disk.

<a id="rejoin"></a>

**Rejoin the original group.** After leaving locally or receiving a verified
removal, keep using the same state directory. Pairing again merges both
histories, including edits, deletions and restorations made while apart.

1. Check `tsdo devices` on the administrator. If the old ID is still listed,
   [replace that exact member](#replace-device). If it has already been
   removed, use an ordinary invitation or [nearby pairing](#nearby-pairing).
2. On the returning device, run `tsdo devices join` and paste the invitation
   on standard input. In the TUI use `v`, then `j`. On the Web choose
   **Rejoin the original group**. You can also pair nearby.
3. Check the new member ID with `tsdo devices`. The source node and operation
   sequence continue. Old roster confirmations stay with their original
   signer. Check [pause settings](#pause-sync) if sync is still paused.

If interrupted, use `tsdo devices recover`. Cancelling the request locally
keeps the original group restriction. Ask the administrator to check for
a registration before trying again. For a different group, a missing
replica proof or a detected source conflict, **keep the original directory**
and pair from a new empty directory with its own local port.

<a id="transfer-admin"></a>

**Transfer group administration.** Upgrade all replicas first. Keep both devices online. On the administrator, run `tsdo devices transfer <member-id>`. In the terminal device panel select the member and press `t`, or choose **Transfer admin** beside that member on the Web. Confirm the exact device. This closes nearby pairing, invalidates unused invitations and freezes membership changes. Existing members keep syncing.

On the selected device confirm `tsdo devices accept-transfer` or use `decline-transfer`. The terminal keys are `t` and `f`, followed by `y`. The Web offers **Accept** and **Decline**. Before release the original administrator can confirm `tsdo devices cancel-transfer`, press `t` then `y`, or choose **Cancel transfer**. Canceled requests stay invalid.

After release, keep both directories and reconnect to finish automatically. The old administrator cannot take control back. An interrupted join can still use `devices recover` with the original issuer until its original 24-hour deadline. If the issuer has left or cannot be reached, compare the pending member ID with the successor’s roster before discarding the application. If the registration is still there, have the successor [replace that exact member](#replace-device) from the original directory. An ordinary invitation cannot replace it.

**Check the handoff history.** Another member can relay a lost receipt. The old administrator can leave once it verifies the matching receipt, even if the successor is offline. A returning device can verify several transfers in order without pairing again.

Run `tsdo devices`, press `v` in the terminal UI or open the Web device panel. **Awaiting records** marks the affected peer. Keep the directory and let a member with the full history reconnect. Verification continues automatically and preserves both global and per-device pauses. **Handoff conflict** means two verified successors for the same handoff. The group stops exchanging todos and accepting membership changes. You can still edit locally. Keep the directory. Use the [rebuild procedure](#rebuild-group) to start a separate group.

<a id="rebuild-group"></a>

**Rebuild after losing the administrator.** If the outage is temporary, keep
the directories and reconnect. Other members can still sync. They cannot
remove the administrator or take over automatically. If a handoff cannot
finish or two verified successors conflict, you can also rebuild.

1. Choose a trusted member that holds the edits you want to keep. Run
   `tsdo devices rebuild`, press `v` then `w` in the TUI or choose **Rebuild group**
   in the Web device panel. A device that already released control can rebuild.
   A working administrator should [transfer control](#transfer-admin).
2. Check the group ID. **The old group still exists.** Devices that stay in
   it may still sync with the lost device. A delayed handoff can still take
   effect there. Cancel to keep the existing membership, or confirm with
   `y` or **Rebuild group**.
3. This replica disconnects and becomes the sole administrator of a new
   group. Check `tsdo devices` for the new ID, roster v1 and a single member.
   Local lists, todos, unsynced edits, history and pause settings stay here.
   Subsequent edits stay within each group.

Keep the other devices' original directories. Use an empty directory for
ordinary pairing, or follow the migration steps below to include offline edits.

<a id="migrate-group"></a>

**Move a member from the immediately preceding group.** Keep C in the old
group until the last step. B is the administrator that rebuilt the group.
Both must be online. Use a private channel for the entry. Keep it out of
command arguments, chat logs and screenshots.

| On | Command | What to check |
| --- | --- | --- |
| B | `tsdo devices open-migration` | Send the private entry to C. Verify and approve within five minutes. |
| C | `tsdo devices migrate` | Paste the entry into standard input. C remains in the old group while the devices compare their signed records. |
| B | `tsdo devices approve-migration` | Match both group IDs and the original member ID on both devices. Read the merge warning and confirm only if they match. |
| C | `tsdo devices confirm-migration` | Recheck the same IDs and confirm within five minutes of approval. C disconnects first, then obtains a new membership. |

In the TUI, press `v`, then `m` on each side. Use `a` to review and `y` to
confirm, first on B and then on C. In the Web device panel, use **Move to
a rebuilt group**. To cancel before cutover, run `tsdo devices cancel-migration`,
press `z` or choose **Cancel migration**. Dismissing a confirmation only
closes that prompt.

**Across networks, share just the entry.** The devices exchange evidence
and the invitation privately. This does not start nearby discovery. No
files, extra codes or second approval on B are needed. Run `tsdo devices`
to check the deadline in local time. If B opens at 10:00 and approves at
10:04, C must redeem **before 10:09**. If registration succeeds at 10:08,
B keeps the receipt until C acknowledges it or 10:08 the next day.

Start verification again if the window expires, either side cancels, the
service restarts before approval or B starts a handoff. If either device
learns of removal, conflicting evidence or a changed destination, the
attempt stops. If C already disconnected, it remains independent.

**If B transfers management to D**, discard the old entry and any unused
grant. Ask D to open a new migration window and verify C again. D can do
this while B is offline. D receives signed records for the previous group
without its connection details. If B already registered C, recover the
result from B within the original deadline. D cannot extend it.

Only known removals can be ruled out. **The old group still exists.** Once
authorized, both sides merge all lists, todos, deletions, offline edits,
machine information and relayed history, subject to the existing pauses.
Shared data cannot be recalled. If the evidence conflicts, is incomplete
or belongs to an earlier generation, keep the directory and use an empty
one to join separately.

**If migration stops after disconnection**, keep the directory and edit
offline. Restarting C does not reconnect it to the old group. Open Devices
to see **Migration incomplete**.

| On C | CLI | TUI | Web |
| --- | --- | --- | --- |
| Resume the same request | `tsdo devices recover` | `v`, then `u` | **Resume migration** |
| Stop locally, even while B is offline | `tsdo devices cancel-join` | `v`, then `x`, `y` | **Cancel migration**, then confirm |

Resume uses the original approval while it is valid. If B already registered
C, resume retrieves that result without registering C again. If no result
can be recovered after expiry, cancel locally and start verification again.
Canceling leaves C independent. **The new group may still list this device.**
Share the displayed member ID with the administrator to check or remove it.
Local cancellation cannot revoke a remote registration.

**Replace a remaining registration.** After the original result expires,
open a fresh migration window and apply from the same directory. Check
both group IDs, the original member and the exact new-group registration
on both screens. On the administrator run
`tsdo devices approve-migration <member-id>`, press `x` then `y` in the
migration panel, or choose **Replace this registration** and confirm.
Finish on C with `tsdo devices confirm-migration`, `a` then `y`, or
**Disconnect and migrate**. Replacement retires the listed identity in
one roster change. A missing or changed target stops the request. Ordinary
replacement invitations cannot move the old history. Once C has joined the
new group, use a separate directory to return to the old group.

<a id="replace-device"></a>

**Replace a listed member.** Use the original directory on the returning
device. Check the old member ID on the administrator, even if you recognize
the hostname. Choose one of the following paths.

| Path | On the administrator |
| --- | --- |
| Remote | Run `tsdo devices replace <member-id>` and confirm the displayed ID. In the TUI press `v`, select the member and press `b`, then `y`. On the Web choose **Replace** beside the member and confirm. Send the five-minute invitation privately. Redemption from the original directory completes the replacement without another approval. |
| Nearby | [Open a window and select it on the returning device](#nearby-pairing). Compare both screens, then run `tsdo devices approve-replacement <member-id>`. In the TUI use ↑/↓ to select the old member, then `b` and `y`. On the Web select the old member, check that the codes match and confirm **Approve replacement**. |

Cancel unused invitations with `tsdo devices cancel-invite` or close the
window with `tsdo devices cancel-nearby`. An ordinary invitation or ordinary
approval cannot create a duplicate. If the directory differs or the old ID
has changed, check the roster again. A successful replacement advances it
once without changing the member count. Each peer cuts off the old identity
on receipt. Pauses follow the verified directory. Resume manually when ready.

<a id="pause-sync"></a>

**To pause sync**, run `tsdo devices` and copy the member ID shown next
to the intended peer. The CLI accepts a unique prefix of at least eight
characters. Run these commands in the same state directory.

```sh
tsdo devices pause <member-id>    # stop direct exchange with this peer
tsdo devices pause all            # stop all todo exchange here
tsdo devices resume all           # keep the individual pause
tsdo devices resume <member-id>   # clear that individual pause
```

Both settings survive restarts. In the TUI press `v`, select another
member with ↑/↓ and press `p` to pause or resume that peer. Press `g`
for the global switch. On the Web open **Add device** and use the buttons
under **Current members**.

Pausing a peer still lets another member relay that peer's changes. A
global pause stops all todo transfers on this replica, including manual
sync. You can still edit locally and receive roster updates. Clearing an
individual pause during a global pause takes effect once you lift the
global pause. Only eligible peers catch up.

**When the administrator is offline**, existing members can sync directly.
If a device was approved while your machine was offline, it can bring the
new signed roster when you reconnect. Only the administrator can issue an
invitation. Use `tsdo devices` or `tsdo status` to check member IDs and
direct connections. A member may have no edits yet. An operation origin
may have been relayed by another member. In the TUI use `v` for members
and `n` from the main screen for current operation origins. Press `o` to inspect each operation's historical machine snapshot. The CLI equivalent is `tsdo origins [id]`. The Web origin marker is clickable.

**If you see a source conflict**, keep the original directory for local use.
Join from a new, empty directory and review unsynced edits separately.
Upgrades keep the current node ID. Copying a directory or rolling it back
can reuse operation numbers. Conflict checks cannot detect every clone.

**If joining is interrupted**, keep the original directories and restart the
issuer with its original state directory. On the applicant run `tsdo devices recover`,
press `u` on the TUI device screen or select **Recover join result** on the Web.
If already joined, the action only retries receipt confirmation. Recovery
does not require the original invitation.

Unused invitations expire after five minutes or when the issuer restarts.
A successful result survives restarts until confirmed or 24 hours after
redemption. If it is gone, have the administrator check registration before
pairing again. To abandon an unresolved application, confirm
`tsdo devices cancel-join`, press `x` then `y` while recovery is pending or
select **Discard pending application**. This leaves the issuer's registration
intact.

Keep `group.json`, `group/replica.key` and `tailcat.json` private and together. If a file
is damaged, local edits still work. Keep the directory and use a compatible
version to check the records before retrying. Do not delete these files to
reset the group.

### Uninstall or reinstall

Use `tsdo uninstall --keep-data` to stop only this replica. Reinstall with
the same `--state-dir` to keep local edits, identity and pending handoffs.
The signed roster still determines access. Reinstalling cannot undo removal.

**`tsdo uninstall` deletes local todos, unsynced changes and the original
replica proof.** Use `tsdo devices` to check the group first.

- Ordinary members leave locally. Other devices keep their roster entry.
  Ask the administrator to remove it separately if needed.
- If you manage other members, even offline ones, use
  `tsdo devices transfer <member-id>` and wait for the signed receipt.
  If only this device remains, confirm `tsdo devices end` first.
- If a handoff was interrupted, reconnect to finish it. Another member
  can relay the matching receipt. If completion is permanently impossible,
  review `tsdo devices rebuild` before deciding to start a separate group.

The command checks the real directory before and after confirmation and under the stopped replica’s exclusive lease. Unknown files or directories, nested replicas, links, installation files, overlapping reminder storage and legacy `tsnet/` prevent deletion. Use `--keep-data` to stop only the selected service. Keep the original files if any check fails.

`--yes` skips only the ordinary prompt. Pending server steps, unresolved local actions (including muted ones and old generations), or unknown reminder scope require a separate answer. A verified refusal with no steps executed and no newer action only loses its retry option. A changed action requires a new review. Changing only the mute setting does not. External client records remain. Use `tsdo pending --all` and review each `tsdo pending forget <local-action-id>` separately. Clearing a reminder cannot cancel an in-flight request or remove records from browsers or other users.

### Choosing a list and keeping your draft

Use `tsdo list ls` to see full list IDs and open counts. `add --list NAME` and `edit ID --list NAME` use a unique exact name or request creation if it is absent. If a name has multiple matches or only differs in case, select a full ID. An empty list argument resolves Inbox. A deleted list leaves the original references on its todos.

```sh
tsdo ls --unassigned --all
tsdo add --title-file title.txt --notes-file notes.txt --list-file list.txt --preview
tsdo edit FULL_TODO_ID --list FULL_LIST_ID
```

Use one input per field. File input requires valid UTF-8 and preserves the BOM and line endings. Titles and list names lose surrounding Unicode whitespace. Notes keep their original text. Review the escaped preview before confirming with `y`. For scripts, repeat the previewed command with `--expect-digest DIGEST` in place of `--preview`. A changed digest stops the request. The preview and its digest are local checks. Neither proves that a previous action succeeded.

In the TUI, `u` opens Unassigned, `f` cycles the completion filter, `/` searches, and `m` moves a todo. Use `Tab` to choose a destination, then `Enter` to confirm. While entering a title or list name, `Ctrl+F` reads a text file. Use `Ctrl+N` for notes. On the Web, open **Notes & files** or **Edit todo**. An invalidated target keeps your draft in memory for review. Reloading or quitting discards it. Undo applies only to the original deletion on the same running replica.

The limit is 1 MiB for normalized business fields encoded as compact UTF-8 JSON and 2 MiB for the entire request body. A file just under 1 MiB can still exceed the first limit once field names, quotes and escapes are included. If the TUI rejects the size before sending, replace the file in the same draft and confirm again. Check an uncertain submission in history first.

### Verify an interrupted write

If a save times out, look up the original submission before doing anything else. A missing result does not prove that the request failed. Both history and deleted todos are local to this replica. Use full IDs.

```sh
tsdo submissions
tsdo submissions --cursor CURSOR
tsdo submissions show SUBMISSION_ID
tsdo submissions show SUBMISSION_ID --generation GENERATION
tsdo submissions retry SUBMISSION_ID --title-file title.txt --notes-file notes.txt --priority 2
tsdo submissions end SUBMISSION_ID
tsdo pending --all
tsdo deleted
tsdo show TODO_ID
tsdo restore TODO_ID --list LIST_ID
```

History lists the generation and the last verified control sequence before each gap. Select a row or use the full ID with @generation in CLI, TUI or Web. A duplicate ID requires a generation. Full removal requires separate loss confirmation even for a gap with no known IDs.

Supply exactly the fields shown for the original request. For a list name or a planned new list, use `--list` or `--list-file`. Review the inputs and confirm explicitly. A retry resumes the remaining steps. Ending keeps completed steps and blocks the rest. Use `restore` without `--list` if the original list is still active. Otherwise select a valid list by full ID or explicitly name a new list. A move can complete while the todo is still hidden.

CLI and TUI share a private `tsdo-reminders` directory under the user configuration directory. Keep it separate from all replicas. Web uses IndexedDB for the current browser origin. Changing browsers or ports can hide earlier reminders. History contains metadata only. If neither the server nor the original client has a record, the request cannot be reconstructed from an ID.

Use `pending mute LOCAL_ACTION_ID`, `pending unmute LOCAL_ACTION_ID` and `pending forget LOCAL_ACTION_ID` offline. Forgetting may erase your only lead and cannot cancel delivery. With the original replica running, `pending end LOCAL_ACTION_ID` can stop an outstanding request even when the server has no result yet.

If another window clears a reminder or changes its action while you are reviewing it, refresh before confirming again. A mute change alone is harmless. In the TUI, enlarge the window if you cannot see the action states and the full loss warning. A request marked **Possibly sent** can still arrive after you clear its reminder.

After requesting an end, check the original result before retrying. Other browser profiles and the CLI may have different reminders. A retry that received no reply stays pending even if history still shows the previous attempt as unexecuted.

Muted checks stay in local storage. Use `pending --all`, press `a` in the TUI reminder panel, or choose **Show muted** on the Web to see them again. Clearing a reminder requires a separate confirmation, even if it is muted.

In the TUI press `b`, then `h` for history, `p` for reminders, `d` for deleted items, or `/` for exact lookup. Use `[` and `]` to page, `g` to refresh, Enter for details and `Ctrl+F` for field files. In Web open **History**. Refresh from page one if the displayed results change.

## Legacy v0.1.4

The following section describes the historical release only. Do not use its
login or lite commands for the T23 candidate.

### Features

- CLI, Bubble Tea TUI and embedded web UI. A background **server** owns state;
  UIs attach to its local API.
- Offline-first: changes merge automatically; deletes are tombstones and can
  be restored.
- Append-only op log with HLC field-level last-writer-wins and vector-clock
  anti-entropy — no conflict dialogs.
- **full** variant embeds a `tsnet` node (no system Tailscale needed);
  **lite** uses an installed `tailscaled` and is much smaller.
- Every op records the producing machine's local and tunnel addresses, hostname, account,
  platform and local user. TUI (`n`) and web UI show known machines, each
  todo's last writer and peer RTT.
- Bilingual (English / 中文) CLI, TUI and web UI. Language follows the system
  locale (`LANG`/`LC_*`) or can be forced with `--lang` / `TSDO_LANG`; the web
  UI detects `navigator.language` and offers an in-app switch. Timestamps are
  stored in UTC and rendered in each device's local timezone.

### Install

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

This historical installer accepted full and lite variants. The T23 installer
above publishes one full asset per platform. Old lite installations need a
manual replacement with the same state directory.

To build the candidate from source, use `make build` or `make release-local`.

### Quick start

```sh
tsdo login                 # full build: open the printed URL
tsdo add "Buy milk" -p 1 --due 2026-12-20
tsdo ls                    # open todos
tsdo done <id>             # use -u to undo
tsdo                       # TUI (alias: tsdo tui)
tsdo web                   # print/open the web UI
```

On the second device, join the same tailnet with `tsdo login` (full) or
the system Tailscale client (lite), then run `tsdo`. Sync runs every 5 seconds
by default. Large histories can take several cycles. No separate tsdo account
is required.

### Commands

| Command | Description |
| --- | --- |
| `tsdo` / `tsdo tui` | interactive TUI with live updates |
| `add`, `ls`, `done`, `edit`, `rm`, `restore` | todo CRUD (`done -u` undoes) |
| `list {ls,create,rename,rm}` | manage lists |
| `login`, `status`, `sync` | tailnet login, peer status, force a sync |
| `web` | open the web UI (`--no-open` prints the URL) |
| `server` | run the state-owning server in the foreground |
| `doctor` | validate the local op log (read-only) |
| `version`, `info` | build info; local config and paths |
| `stop`, `update`, `uninstall` | daemon and lifecycle management |

Global flags: `--state-dir`, `--hostname`, `--local-port`, `--sync-port`,
`--sync-interval`, `--lang`, `-v/--verbose`.

TUI keys: `j/k` move, `space` done, `a` add todo, `A` add list, `e` edit,
`d` delete, `0`–`3` priority, `h/l` switch list, `/` filter, `n` machines,
`ctrl+r` sync, `q` quit. The TUI language is chosen at startup via `--lang` /
`TSDO_LANG`; the web UI has an in-app 中/EN switch.

### Configuration

Environment variables (CLI flags take precedence):

| Variable | Default | Purpose |
| --- | --- | --- |
| `TSDO_STATE_DIR` | `<user config dir>/tsdo` | state, op log, tsnet keys |
| `TSDO_LOCAL_PORT` | `8420` | loopback API port |
| `TSDO_SYNC_PORT` | `8421` | tailnet sync port |
| `TSDO_SYNC_INTERVAL` | `5s` | anti-entropy interval |
| `TSDO_HOSTNAME` | `tsdo-<machine>` | tailnet hostname |
| `TSDO_LANG` | — | output language `en`/`zh` (else detected from `LANG`/`LC_*`); `--lang` overrides |
| `TSDO_UPDATE_REPO` | build-time `Repo` | repo used by `update` / `install.sh` |
| `TS_AUTHKEY` | — | optional auth key for the full build |

For machines sharing a host (e.g. WSL mirrored networking), override peer
discovery with `TSDO_PEER_PREFIX`, `TSDO_PEER_HOST`, `TSDO_PEER_PORT` and
`TSDO_SYNC_BIND`.

### How sync works

Each mutation appends an op (`node:seq`, HLC, target, fields). Peers pull
vector-clock diffs and push missing ops; local changes also push immediately.
Fields merge by HLC, so concurrent edits converge. Details: [Protocol](docs/protocol.md).

#### First sync on a new device

Pair with a reachable group member that has the history you need. Open **Devices** or use `tsdo status` to check the member and any missing ranges. A device can be online while records are still arriving.

A new sender fits up to 500 complete operations into an 8 MiB JSON message. The size includes the vector, prefixes and envelope where applicable. If one old operation cannot fit, the status shows its source and the outstanding range. Keep the original history intact. For example, if operation 2 of 3 is too large, the receiver keeps operation 1 and reports 2–3 as outstanding. Other verified sources can still sync. Upgrade both legacy installations and explicitly pair them before syncing.

The receiver defers operations more than five minutes ahead of its clock. Exactly five minutes is allowed. A blocked source keeps its last continuous position while other verified sources and reverse transfers can proceed. If local history is too far ahead, check the original submission after the clock recovers and explicitly retry if eligible. The service never changes the system clock.

### Date & time

- `--due` accepts `YYYY-MM-DD` (treated as **midnight UTC**) or any RFC3339
  timestamp (e.g. `2026-12-20T09:30:00+08:00`). Values are normalized and
  **stored as UTC** RFC3339, so every device holds the same absolute instant.
- Timestamps (`due`, `created_at`) are rendered in the **viewer's local
  timezone**: the web UI uses the browser timezone, CLI/TUI use the host
  timezone. The `Inbox` list name stays canonical in storage and is only
  translated for display (`收件箱` in Chinese).
- Locale and timezone are presentation-only and never stored in the replicated
  op log, so different device languages/timezones cannot cause sync conflicts.

## Development

After a restart, reopen the TUI or run `tsdo web` again. Local HTTP scripts
must use the [instance prefix](docs/protocol.md#local-instance-binding)
for all writes and group requests. See the [architecture](docs/architecture.md),
[protocol](docs/protocol.md) and [Tailcat design](docs/tailcat.md).

```sh
make check          # fmt + vet + tests + both builds
make test
make release-local  # cross-build 3 full assets + checksums into dist/
```

CI runs on push/PR; tag push builds and publishes a release (configurable via
workflow dispatch).

## License

MIT — see [LICENSE](LICENSE).
