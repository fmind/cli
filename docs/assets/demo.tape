# Reproducible offline fmind CLI terminal demo (recorded with vhs 2.0.1 and system ffmpeg 7.1.6).
# Regenerate from docs/assets/: mise x vhs@2.0.1 -- vhs demo.tape
Require fmind
Require go
Require ffmpeg

Output demo.gif

Set Shell bash
Set FontFamily "GoogleSansCode Nerd Font Mono"
Set FontSize 18
Set LineHeight 1.25
Set Padding 28
Set BorderRadius 12
Set Margin 14
Set MarginFill "#F1F3F4"
Set Width 1040
Set Height 580
Set TypingSpeed 32ms
Set Framerate 15
Set CursorBlink false

Source theme.tape

# Serve the committed synthetic fixture locally on 127.0.0.1 so recording is offline and deterministic.
Hide
Type@0ms `PORT_FILE="$(mktemp)"; SRV_BIN="$(mktemp)"`
Enter
Type@0ms `go build -o "$SRV_BIN" fixture/serve.go`
Enter
Type@0ms `"$SRV_BIN" fixture/profile.json >"$PORT_FILE" & SRV=$!; trap 'kill "$SRV" 2>/dev/null || true; rm -f "$PORT_FILE" "$SRV_BIN"' EXIT`
Enter
Type@0ms `while [ ! -s "$PORT_FILE" ]; do sleep 0.05; done; export FMIND_PROFILE_URL="http://127.0.0.1:$(cat "$PORT_FILE")/api/profile"; printf '__FIX''TURE_OK__\n'`
Enter
Wait+Screen@15s /__FIXTURE_OK__/
Type@0ms "clear"
Enter
Sleep 400ms
Show

# Act 1: Profile card (default command).
Sleep 350ms
Type "fmind"
Enter
Wait+Screen@10s /lists every command/
Sleep 2.2s

# Act 2: Article search.
Hide
Type@0ms "clear"
Enter
Sleep 400ms
Show

Sleep 350ms
Type "fmind articles -q agent --limit 2"
Enter
Wait+Screen@10s /fmind read/
Sleep 2.5s

# Act 3: Categorized daily news.
Hide
Type@0ms "clear"
Enter
Sleep 400ms
Show

Sleep 350ms
Type "fmind news --category agents"
Enter
Wait+Screen@10s /1 shown/
Sleep 2.8s
