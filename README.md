# sfvolume - finer volume steps

**Made for Jolla phones running Sailfish OS.** Tested on the Jolla Phone (2026) with Sailfish OS 5.2.

## What it does for you

Out of the box, Sailfish OS has only a handful of volume levels (around 12 to 20, depending on the output), so each press of a volume button jumps by a big step and it is hard to find a comfortable level, especially with headphones.

sfvolume gives you **64 volume levels**, about 1.6% each, for the speaker, wired headphones and Bluetooth. Both the volume slider and the volume buttons move in these finer steps. The loudest level stays exactly as loud as before; only the steps in between get finer.

The **ringtone volume** slider (in Settings > Sounds and in the top menu) moves in 1% steps too, instead of jumping between off, 20, 40, 60, 80 and 100%.

**Bluetooth headphones follow the volume bar.** Many Bluetooth headphones play at a volume level the phone has to send them. Sailfish OS never sends it, so they stay at whatever level they connected with, often very quiet, and the volume bar can only make them quieter still. sfvolume sends the phone's full output level to the headphones once when they connect, so the volume bar controls them from silent to full, like the speaker. It never pushes it again during that connection, so if your headphones have their own volume buttons, what you set there stays. This works right after installing, without a restart.

## Install

1. On your Jolla phone, allow apps from outside the Jolla Store: **Settings > Security > Untrusted software** and turn it on.
2. Download the latest **sfvolume-...noarch.rpm** from the [Releases page](https://github.com/Bigisoft/sfvolume/releases/latest) on the phone.
3. Tap the downloaded file (in the browser's downloads or the File Manager) and confirm **Install**.
4. **Restart the phone.** The 64 levels start from the next restart; nothing is restarted for you, so a call or your music is never cut off.

**After a Sailfish OS update** nothing needs doing: if the update puts back the original coarse steps, sfvolume applies itself again during the update, and the restart at its end loads the 64 levels.

**Updating:** download the newer RPM from the Releases page and tap it.

## How it works (technical)

- **Bluetooth volume (`sfvolume-bt`, service `sfvolume-bt.service`):** headphones with AVRCP absolute volume play at the level in the media transport's `Volume` property (0-127, BlueZ `org.bluez.MediaTransport1`). Sailfish keeps the Bluetooth sink at a fixed level and applies the volume bar to the streams, so the sink volume never changes and PulseAudio never sends a level: the headphones keep the level they connected with (seen: 24 of 127 with the sink at 100%). The service watches BlueZ (`gdbus monitor`: a new media transport, a transport state change) and the user's PulseAudio (`pactl subscribe`: a new sink, not new streams) and sets each transport's `Volume` to the Bluetooth sink's volume scaled to 0-127, once per transport (remembered in `/run/sfvolume-bt.done` until the transport goes away), so a change made on the headphones stays. A transport whose volume is not reported yet is retried at the next event. Sinks with the `HW_VOLUME_CTRL` flag are skipped: there PulseAudio sends the volume bar's level to the headphones itself (this happens when the A2DP sink is created a second time within one connection, for example after a call), and writing the sink's 100% would make playback loud whatever the bar says. Devices without absolute volume have no `Volume` property and are skipped. `sfvolume-bt show` prints both levels, `sfvolume-bt sync` sends them once.
- Sailfish's PulseAudio volume module (`module-meego-mainvolume` from pulseaudio-modules-nemo) reads its volume curves from `/var/lib/nemo-pulseaudio-parameters/algs/mainvolume/{ihf,hp,bta2dp,btmono,lineout}`: one line per stream type with `step,mB` pairs.
- `sfvolume-tables apply` rewrites the media curves with 64 levels by interpolating the stock curve in millibels, so the loudness at each position follows the original curve and the top level is unchanged. Tables that start with a mute step keep it. The `high-volume-step` (hearing safety warning) is scaled to the same position.
- 64 is the module's hard limit (`MAX_STEPS`). Asking for more makes the module reject the table and fall back to its default of 20 steps.
- The `modes/*/mainvolume` entries are **symlinks** into `algs/`; the parameter module resolves them with readlink, so the script only edits the targets and never replaces a link with a file.
- Before a table is changed, its original is kept in `/var/lib/sfvolume/original`. When an OS update brings new original tables, the kept copy is replaced by the new one.
- No restart is needed by the package and none is done: the parameter module (`module-meego-parameters`, loaded with `cache=1` and `use_voice=false`) reads each table once, when it first enters an audio mode, and keeps it. Its only reload path (the `x-maemo.tuning` sink property) is reached through the voice module, which this device does not load, so new tables take effect when the sound service next starts, normally at the next restart of the phone. Until then the old levels stay (a mode entered for the first time since the sound service started, for example headphones plugged in for the first time, may already use the new table). The volume bar in the home screen reads the step count then too.

### Packaging and building from source

sfvolume is a noarch RPM (`rpm/sfvolume.spec`) built by GitHub Actions (`.github/workflows/rpm.yml`): a pushed version tag runs `rpmbuild` on Ubuntu and attaches the RPM to the release. It installs `/usr/libexec/sfvolume/sfvolume-tables` (`apply` or `restore`), `sfvolume-ringtone` and `sfvolume-bt` with its systemd unit (enabled on first install, restarted on every update, disabled on removal) and requires `droid-config-jp2601-pulseaudio-settings`, the package that owns the tables. A `%triggerin` on that package runs `sfvolume-tables apply` after sfvolume is installed or updated and after every install or update of that package, so an OS update that replaces the tables is followed by a fresh apply. The scripts only rewrite files, are quiet and idempotent, never restart anything and never fail the update. Installing over an older script install removes `/usr/local/sbin/sfvolume-apply` and takes over its backup from `/root/sfvolume-backup` (only tables whose 64-level version matches what is on the phone), then deletes it.

To build locally on Linux, install `rpm` and follow the steps in the workflow file.

### Requirements

Sailfish OS 5.x on the Jolla Phone (2026), with the nemo PulseAudio modules and its volume tables package `droid-config-jp2601-pulseaudio-settings`.

- The ringtone volume has always been a profile value from 0 to 100 (`ringing.alert.volume`), but Jolla's shared slider code (`/usr/share/jolla-settings/pages/sounds/VolumeSliderController.qml`, used by Settings and the top menu shortcut) sets `stepSize: 20`. `sfvolume-ringtone apply` changes that one line to 1, matching the exact line and refusing to touch a changed version of the file; `%triggerin -- jolla-settings-system` applies it again whenever an update replaces the file, and removal puts the line back. Settings picks it up when it next opens, the top menu at the next start of the home screen.
- The alarm has its own volume, separate from the ringtone: the profile value `clock.alert.volume`, 100 by default, faded in over 20 seconds. Sailfish OS has no setting for it; [sfmenu](https://github.com/Bigisoft/sfmenu) adds an alarm volume slider to Settings > Sounds and feedback.

## Update notices

Once a day the phone asks GitHub whether a newer version of this add-on is out. If there is one, you get a notification; tap it to open the download page, then install the new RPM as before. Nothing is downloaded or installed on its own, and the notice goes away once the update is installed. Turn it off in a terminal on the phone with `dconf write /apps/sfupdate/enabled false` (this turns it off for all add-ons from the same author; `dconf reset /apps/sfupdate/enabled` turns it back on).

Technical: the user timer `sfvolume-update.timer` (enabled for all users with `systemctl --global enable`, runs 10 minutes after the session starts and then hourly) runs `/usr/libexec/sfvolume/sfupdate-check`. Each add-on registers itself in `/usr/share/sfupdate/repos.d/sfvolume` and ships its own copy of the script; the first run of a day checks every registered add-on in one go (`https://api.github.com/repos/<repo>/releases/latest`, no account or token, so only public repositories), the others find it done (state and lock in `~/.cache/sfupdate`). A newer version is kept in dconf `/apps/sfupdate/available/<package>` for the apps and announced once per version with a notification whose tap action opens the release page in the browser. On every run, and right after an install, notices for versions now installed are withdrawn.

## Something went wrong?

Commands below go in the **Terminal** app (turn on **Settings > Developer tools** first); `devel-su` asks for the developer password you set there. Removing the add-on (see Uninstall) always puts the phone back the way it was.

- **The volume steps or the ringtone slider look wrong after an OS update**: restart the phone; the add-on re-applies itself after updates. To go back to the stock steps: `devel-su /usr/libexec/sfvolume/sfvolume-tables restore`, then restart the phone.
- **Bluetooth headphones are too loud or too quiet when they connect**: change the volume on the headphones or in the volume bar; it is only set once per connection. To turn this part off: `devel-su systemctl disable --now sfvolume-bt`.

## Uninstall

In the Terminal: `devel-su pkcon remove sfvolume` (it has no icon in the app grid). This puts the original volume tables back; the stock steps return at the next restart of the phone. A table that an OS update has replaced in the meantime is already the original and is left alone.

## License

MIT, see [LICENSE](LICENSE). Not affiliated with Jolla.

## Timing test (`timing/`)

A package of its own, `sfvolume-timing`, that is built for testing and never released. It answers one question for a planned feature, a volume of its own for every Bluetooth device: is the sound service ready to take a volume while it still keeps the music muted after a change of output (600 ms)? It listens to the sound service's own D-Bus connection, BlueZ and the route service, reads the media volume, and writes the times to `~/.cache/sfvolume-timing.log`. It changes nothing and writes no names or addresses. It runs only when started (`systemctl --user start sfvolume-timing`) and ends by itself after 30 minutes. `devel-su rpm -e sfvolume-timing` removes it; the log stays and can be deleted by hand. Do not touch the volume in the first two seconds after a connection. The log also tells later changes of the media volume, up to ten seconds after a change of output.
