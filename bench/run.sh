#!/bin/sh
# The same work with this package, client-go and kube, against the same pretend API
# server (server/, plain Go without any Kubernetes library): seven turns, one program
# after the other, the best and the middle of each. Needs Go, Rust and python3.
# BINX=another-binx ./run.sh builds with another compiler; TURNS=3 is a shorter run.
set -eu
cd "$(dirname "$0")"

binx=${BINX:-binx}
dir=$(mktemp -d)
target=${CARGO_TARGET_DIR:-$dir/target}
server=
trap 'exec 9>&- 2>/dev/null; [ -z "$server" ] || kill "$server" 2>/dev/null; rm -rf "$dir"' EXIT

$binx build speed.bx -o "$dir/speed" >/dev/null
$binx build --unchecked speed.bx -o "$dir/tuned" >/dev/null
(cd server && nice go build -o "$dir/server" .)
(cd go && nice go build -o "$dir/go" .)
(cd rust && nice cargo build -j2 --release --quiet --target-dir "$target")

# The server ends when what it reads does.
mkfifo "$dir/open"
"$dir/server" < "$dir/open" > "$dir/port" &
server=$!
exec 9> "$dir/open"
until [ -s "$dir/port" ]; do sleep 0.1; done
address="http://127.0.0.1:$(cat "$dir/port")"

# Building made the machine busy: up to three minutes for it to calm down.
python3 - <<'P'
import os, time
end = time.time() + 180
while os.getloadavg()[0] > 3 and time.time() < end:
    time.sleep(3)
P

uptime
turn=0
while [ $turn -lt "${TURNS:-7}" ]; do
  "$dir/speed" "$address" >> "$dir/all.txt"
  "$dir/tuned" "$address" | sed 's/|kubernetes|/|kubernetes (tuned)|/' >> "$dir/all.txt"
  "$target/release/kubernetesbench" "$address" >> "$dir/all.txt"
  "$dir/go" "$address" >> "$dir/all.txt"
  turn=$((turn + 1))
done
uptime

python3 - "$dir/all.txt" <<'P'
import statistics, sys
times, answers = {}, {}
for line in open(sys.argv[1]):
    what, who, ms, answer = line.strip().split("|")
    times.setdefault((what, who), []).append(float(ms))
    answers.setdefault(what, set()).add(answer)
names = ["kubernetes", "kubernetes (tuned)", "Rust", "Go"]
print("| ms, best / middle | " + " | ".join(names) + " |")
print("|---" * (len(names) + 1) + "|")
for what in dict.fromkeys(w for w, _ in times):
    cells = [f"{min(times[what, n]):,.0f} / {statistics.median(times[what, n]):,.0f}" for n in names]
    print(f"| {what} | " + " | ".join(cells) + " |")
    if len(answers[what]) > 1:
        print(f"!! {what}: not the same answers: {answers[what]}")
P
