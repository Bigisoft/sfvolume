# sfvolume - finer volume steps

**Made for Jolla phones running Sailfish OS.** Tested on the Jolla Phone (2026) with Sailfish OS 5.2.

## What it does for you

Out of the box, Sailfish OS has only a handful of volume levels (around 12 to 20, depending on the output), so each press of a volume button jumps by a big step and it is hard to find a comfortable level, especially with headphones.

sfvolume gives you **64 volume levels**, about 1.6% each, for the speaker, wired headphones and Bluetooth. Both the volume slider and the volume buttons move in these finer steps. The loudest level stays exactly as loud as before; only the steps in between get finer.

## Install

You need a Jolla phone with Sailfish OS 5.x and **Developer mode** turned on (Settings > Developer tools) with a root password set. Then, in the Terminal app:

```sh
cd ~/Downloads
curl -LO https://github.com/Bigisoft/sfvolume/releases/latest/download/sfvolume-aarch64.tar.gz
tar xzf sfvolume-aarch64.tar.gz
devel-su sh sfvolume/install.sh
```

At the end the sound and the home screen restart once (a second of silence, open apps close). Your current loudness is kept.

**After a Sailfish OS update**, the update may put back the original coarse steps. Just run `devel-su /usr/local/sbin/sfvolume-apply` again.

## How it works (technical)

- Sailfish's PulseAudio volume module (`module-meego-mainvolume` from pulseaudio-modules-nemo) reads its volume curves from `/var/lib/nemo-pulseaudio-parameters/algs/mainvolume/{ihf,hp,bta2dp,btmono,lineout}`: one line per stream type with `step,mB` pairs.
- `sfvolume-apply` rewrites the media curves with 64 levels by interpolating the stock curve in millibels, so the loudness at each position follows the original curve and the top level is unchanged. Tables that start with a mute step keep it. The `high-volume-step` (hearing safety warning) is scaled to the same position.
- 64 is the module's hard limit (`MAX_STEPS`). Asking for more makes the module reject the table and fall back to its default of 20 steps.
- The `modes/*/mainvolume` entries are **symlinks** into `algs/`; the parameter module resolves them with readlink, so the script only edits the targets and never replaces a link with a file.
- Before the first change, the originals are saved to `/root/sfvolume-backup`. `sfvolume-apply restore` puts them back.
- It restarts PulseAudio (to load the tables) and lipstick (whose volume bar caches the step count), and carries the current volume position over to the new step count. `sfvolume-apply norestart` applies without restarting.

### Requirements

Sailfish OS 5.x with the nemo PulseAudio modules (standard on Jolla devices). Root (Developer mode).

## Uninstall

```sh
devel-su /usr/local/sbin/sfvolume-apply restore
devel-su rm /usr/local/sbin/sfvolume-apply
```

## License

MIT, see [LICENSE](LICENSE). Not affiliated with Jolla.
