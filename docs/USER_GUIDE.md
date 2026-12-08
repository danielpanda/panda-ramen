# panda-ramen: Panduan Pengguna

Panduan praktis untuk memakai `panda` (fork dari `panda-ramen`) di Windows 11 dan macOS/Linux. Semua contoh
Windows memakai PowerShell 7 (`pwsh`). Contoh macOS/Linux memakai `bash`/`zsh`.

Referensi teknis lengkap: [`docs/specs/panda-ramen-v1.md`](specs/panda-ramen-v1.md). Contoh profil:
[`configs/panda.example.toml`](../configs/panda.example.toml).

> Catatan nama: binary, teks bantuan CLI, banner, dashboard web, dan folder data (`~/.panda`) memakai nama
> `panda`. Yang tetap `panda` (supaya merge dari upstream tetap bersih): path modul Go, folder `cmd/panda`, nama
> server MCP (`mcp__panda__*`), nama env internal (`PANDA_LOG`, ...), dan nama file data (`panda.db`, `panda.log`).
>
> Migrasi dari `~/.panda`: selama `~/.panda` belum ada dan `~/.panda` ada, panda memakai `~/.panda` dan mencetak satu
> baris pemberitahuan. Pindahkan foldernya (daemon dalam keadaan mati) untuk beralih:
> `Move-Item "$HOME\.panda" "$HOME\.panda"` (Windows) atau `mv ~/.panda ~/.panda` (macOS/Linux).

---

## 1. Gambaran Singkat

### 1.1 Arsitektur

| Peran | Agent (`config.toml`) | Model | Jalur |
|---|---|---|---|
| **Brain** | `default` | `claude-code/claude-opus-5-5`, `reasoning_effort = "high"` | Claude Code CLI (`claude`, login Anda sendiri) |
| **Executor** | `glm` | combo `panda`: `glm/glm-5.3-flash`, lalu `glm/glm-5.3` | provider `openai_compat` ke z.ai (`https://api.z.ai/api/coding/paas/v4`) |
| **Reviewer** | `grok` | `cursor/grok-4.7-medium-fast` | Cursor CLI (`agent -p --mode ask`), tanpa tools |
| **Judge** (layer 3) | (bukan agent) | `grok-4.7-medium-fast` (`PANDA_JUDGE_MODEL`) | Cursor CLI, read-only |

Alur kerja:

- **Brain** merencanakan, me-review, dan mendelegasikan pekerjaan lewat tool `task` (di Claude Code terlihat
  sebagai `mcp__panda__task`) ke agent di `subagents = ["glm", "grok"]`.
- **`glm`** mengedit file dan menjalankan command. Tools-nya: `read_file`, `write_file`, `edit_file`, `glob`,
  `grep`, `bash`. Semua tool call lewat tools native panda, jadi semuanya melewati permission funnel.
- **`grok`** hanya menjawab dari prompt (reasoning, code review). Tidak punya tools dan tidak menulis memory.
- **Fallback:** kalau Claude Code tidak tersedia (belum login, kuota habis), turn Brain pindah ke `glm/glm-5.3`.
  Kalau `glm-5.3-flash` gagal (rate limit, server error), router pindah ke `glm-5.3`. Kalau Grok gagal, `grok`
  pindah ke `glm/glm-5.3`.
- **Background model** (judul sesi, memory capture): `glm/glm-5.3-flash`.

DeepSeek, Command Code, dan Antigravity **tidak** aktif di profil panda.

### 1.2 3-Layer Permission Funnel

Setiap tool call non-read melewati funnel ini, berurutan:

```
tool call
   │
   ▼
Layer 1: BLOCK  ── deterministik, 0 token, tidak bisa di-override (bahkan --yolo / trust)
   │  lolos
   ▼
Layer 2: ALLOW  ── deterministik, 0 token; hanya jalan saat engine akan bertanya ke owner
   │  tidak diputuskan
   ▼
Layer 3: JUDGE  ── Grok via Cursor CLI, untuk bash / write_file / edit_file
   │  error / timeout 90 s
   ▼
Owner (Anda) ditanya, seperti upstream
```

**Layer 1 memblokir:**

- `rm` dengan flag recursive + force, `git push --force` / `-f` / `--force-with-lease` / `+refspec`,
  `git reset --hard`, `git clean -f`, `mkfs*`, `dd`.
- Nama file rahasia: `.env*` (kecuali `*.example`, `*.sample`, `*.template`), `.secrets*`, `*.pem`, `*.key`, dan
  apa pun di bawah `.ssh`, `.aws`, `.gnupg`.
- Path di luar workspace: path absolut, `~`, `$HOME`, segmen `..`, termasuk path drive Git Bash seperti
  `/c/Users/...`. Pengecualian: `/dev/null`, `/dev/stdout`, `/dev/stderr`, `/dev/stdin`, dan `$PANDA_HOME/spill` (juga `~/.panda/spill` lama).
  `read_file` dan `glob` juga boleh membaca folder di `PANDA_READ_ROOTS`, kecuali `.credentials.json`, `auth.json`,
  `session-env/`, `shell-snapshots/`, dan nama rahasia di atas. `grep`, `bash`, dan tool tulis tetap di workspace.
- Bentuk yang disamarkan juga dianalisis: `&&`, `;`, `|`, quote, `sudo`/`env`/`xargs`/`find -exec`,
  `bash -c` / `eval` bersarang (sampai 3 level), `$(...)`, dan backtick.

**Layer 2 mengizinkan** (tanpa bertanya) bash yang setiap command-nya adalah `git status`, `git diff`, `git log`,
`ls`, `rg`, `grep` (non-recursive), `go test`, `go vet`, `bun test`, `npm test`, atau `pnpm test`, tanpa `$`,
backtick, atau flag yang menulis file / menjalankan program lain. Delegasi subagent (`task`, `task_continue`)
juga diizinkan.

**Layer 3** mengirim call, workspace, dan pesan terakhir owner ke Grok. Grok membalas `allow` atau menolak dengan
alasan. Alasan penolakan dikembalikan ke model supaya bisa memperbaiki diri.

Tool read-only (`read_file`, `glob`, `grep`, `memory_read`, ...) langsung diizinkan, tapi path-nya tetap dicek
layer 1. `web_fetch`, `web_search`, `job_kill`, `skill_write`, dan tool MCP selalu bertanya ke owner.

---

## 2. Setup & File Konfigurasi

### 2.1 Prasyarat

| Kebutuhan | Windows 11 | macOS / Linux |
|---|---|---|
| Go (sesuai `go.mod`) | untuk build `panda.exe` | untuk build `panda` |
| Git Bash | **wajib** (satu-satunya shell yang dipakai panda) | tidak perlu |
| Claude Code (`claude`) | login sekali: `claude` | login sekali: `claude` |
| Cursor CLI (`agent`) | login sekali: `agent login` | login sekali: `agent login` |
| GLM Coding Plan key | `GLM_API_KEY` | `GLM_API_KEY` |

### 2.2 Build

**Windows (PowerShell 7):**

```powershell
cd E:\path\to\panda-ramen
$env:CGO_ENABLED = "0"
go build -trimpath -o panda.exe ./cmd/panda
.\panda.exe --version

# Opsional: taruh di PATH user
New-Item -ItemType Directory -Force "$HOME\bin" | Out-Null
Copy-Item .\panda.exe "$HOME\bin\panda.exe" -Force
[Environment]::SetEnvironmentVariable("Path", "$([Environment]::GetEnvironmentVariable('Path','User'));$HOME\bin", "User")
```

**macOS / Linux:**

```sh
make panda            # = CGO_ENABLED=0 go build -trimpath -o panda ./cmd/panda
./panda --version
install -m 0755 panda ~/.local/bin/panda
```

Cross-build semua target: `make panda-release` (hasil di `dist/panda-<os>-<arch>[.exe]`).

### 2.3 Lokasi File

Folder data default-nya `~/.panda`. Di Windows, `~` adalah `%USERPROFILE%`. Bisa di-override dengan env
`PANDA_HOME` (lalu `PANDA_HOME` sebagai fallback). Kalau `~/.panda` belum ada tapi `~/.panda` ada, panda memakai
`~/.panda` dan mencetak pemberitahuan.

| File / folder | Windows 11 | macOS / Linux |
|---|---|---|
| Config utama | `%USERPROFILE%\.panda\config.toml` | `~/.panda/config.toml` |
| Secrets | `%USERPROFILE%\.panda\secrets.env` | `~/.panda/secrets.env` (mode `0600`) |
| Database sesi | `%USERPROFILE%\.panda\panda.db` | `~/.panda/panda.db` |
| Log | `%USERPROFILE%\.panda\logs\panda.log` | `~/.panda/logs/panda.log` |
| Data agent (persona, memory) | `%USERPROFILE%\.panda\agents\<nama>\` | `~/.panda/agents/<nama>/` |
| Profil user bersama | `%USERPROFILE%\.panda\USER.md` | `~/.panda/USER.md` |
| Skill global | `%USERPROFILE%\.panda\skills\<nama>\SKILL.md` | `~/.panda/skills/<nama>/SKILL.md` |
| Output tool besar | `%USERPROFILE%\.panda\spill\` | `~/.panda/spill/` |

Cek path aktual: `panda config path`.

### 2.4 Pasang Profil Panda

Jangan pakai `panda init` untuk profil ini: `init` menulis profil panda generik. Salin contoh profil:

**Windows:**

```powershell
New-Item -ItemType Directory -Force "$HOME\.panda" | Out-Null
Copy-Item .\configs\panda.example.toml "$HOME\.panda\config.toml"
```

**macOS / Linux:**

```sh
mkdir -p ~/.panda
cp configs/panda.example.toml ~/.panda/config.toml
```

### 2.5 Secrets

`secrets.env` berisi baris `NAMA=nilai`; baris kosong dan baris `#` diabaikan. Env variable di shell **menang**
atas isi file. File dibaca ulang otomatis saat berubah, jadi daemon tidak perlu restart.

Buat file-nya lalu isi sendiri di editor (jangan tempel key di riwayat shell):

```powershell
# Windows
notepad "$HOME\.panda\secrets.env"
#   GLM_API_KEY=<key z.ai Anda>
```

```sh
# macOS / Linux
touch ~/.panda/secrets.env && chmod 600 ~/.panda/secrets.env
"${EDITOR:-nano}" ~/.panda/secrets.env
```

Lalu validasi:

```powershell
panda config check
# ✓ config valid (... layers, 3 agents, ... providers)
# · GLM_API_KEY set (provider glm)
```

`panda config check` hanya menampilkan **apakah** key ada, tidak pernah nilainya.

### 2.6 Environment Variables

Ini variabel environment proses (shell atau service), **bukan** key di `config.toml`.

| Variabel | Fungsi | Default |
|---|---|---|
| `PANDA_GIT_BASH` | (Windows) path ke `bash.exe` Git Bash | `bash` di `PATH` yang bukan launcher WSL, lalu `%ProgramFiles%\Git\bin\bash.exe`, `%LOCALAPPDATA%\Programs\Git\...` |
| `PANDA_CURSOR_BIN` | binary Cursor CLI | `agent`, lalu `cursor-agent` di `PATH` |
| `PANDA_JUDGE_BIN` | override binary khusus judge | `PANDA_CURSOR_BIN` |
| `PANDA_JUDGE_MODEL` | model judge layer 3 | `grok-4.7-medium-fast` |
| `PANDA_JUDGE=off` | matikan judge; call yang tidak diputuskan layer 2 langsung ke owner | on |
| `PANDA_ENV_ALLOW` | daftar (dipisah koma) variabel berbau rahasia yang boleh diwarisi child CLI (Claude Code, Cursor CLI) | kosong |
| `PANDA_READ_ROOTS` | folder tambahan yang boleh dibaca `read_file`/`glob` (read-only). Pemisah `;` di Windows, `:` di macOS/Linux. Contoh: `C:\Users\<you>\.claude;C:\Users\<you>\.agents` | kosong |
| `PANDA_HOME` | lokasi folder data (fallback: `PANDA_HOME`) | `~/.panda` |
| `PANDA_LOG` | level log daemon: `debug`, `warn`, `error` | `info` |

Tentang `PANDA_ENV_ALLOW`: setiap child CLI menerima env yang sudah dibersihkan. Variabel yang namanya punya
segmen `KEY`, `APIKEY`, `TOKEN`, `SECRET`, `PASSWORD`, `PASSWD`, `CREDENTIAL(S)`, atau `PAT`, plus `AWS_*`, `*_DSN`,
`DATABASE_URL`, `SSH_AUTH_SOCK`, `GPG_AGENT_INFO`, dibuang. Variabel `ANTHROPIC_*`, `CLAUDE_*`, dan `CURSOR_*`
(termasuk `CURSOR_API_KEY`) selalu diteruskan karena itu auth milik CLI itu sendiri. Privacy switch
(`DISABLE_TELEMETRY=1`, `DO_NOT_TRACK=1`, `DISABLE_ERROR_REPORTING=1`, `CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY=1`)
selalu dipasang.

**Windows, sesi saat ini:**

```powershell
$env:PANDA_GIT_BASH  = "C:\Program Files\Git\bin\bash.exe"
$env:PANDA_ENV_ALLOW = "GH_TOKEN,GITHUB_TOKEN"
```

**Windows, permanen (user scope; buka terminal baru setelahnya):**

```powershell
[Environment]::SetEnvironmentVariable("PANDA_GIT_BASH", "C:\Program Files\Git\bin\bash.exe", "User")
[Environment]::SetEnvironmentVariable("PANDA_CURSOR_BIN", "agent", "User")
```

**macOS / Linux** (`~/.bashrc` / `~/.zshrc`):

```sh
export PANDA_ENV_ALLOW=GH_TOKEN,GITHUB_TOKEN
export PANDA_CURSOR_BIN=agent
```

Cek Git Bash yang terdeteksi tidak berasal dari WSL:

```powershell
Get-Command bash -All | Select-Object Source
# Hindari C:\Windows\System32\bash.exe dan ...\WindowsApps\bash.exe (itu WSL)
```

---

## 3. Command Reference

Semua contoh di bawah PowerShell 7. Di macOS/Linux, command-nya sama persis (ganti `panda.exe` dengan `panda`).

### 3.1 `chat`: sesi interaktif (TUI)

```
panda chat [--agent <name>] [--yolo] [--continue] [--resume <id>] [--verbose]
```

| Flag | Arti |
|---|---|
| `--agent <name>` | agent yang dipakai (default: route channel `cli`, yaitu `default`) |
| `--continue` | lanjutkan sesi terakhir untuk direktori ini |
| `--resume <id>` | lanjutkan sesi berdasarkan ID atau prefix-nya |
| `--yolo` | policy `trust`: tidak ada prompt approval (lihat peringatan di bawah) |
| `--verbose` | tampilkan detail lebih banyak |

```powershell
cd E:\code\my-app
panda chat                       # Brain (Opus 5.5)
panda chat --agent glm           # langsung ke executor GLM
panda chat --continue            # lanjut sesi terakhir di folder ini
panda chat --resume 01JF3K       # lanjut sesi dengan prefix ID
```

> **Peringatan `--yolo`:** di bawah policy `trust`, engine tidak pernah bertanya, sehingga layer 2 dan layer 3
> (judge) tidak jalan. Hanya layer 1 dan hardline upstream yang tersisa. Pakai hanya di repo sekali pakai.

### 3.2 `run`: one-shot (non-interaktif)

```
panda run [--agent <name>] [--output text|json|stream-json] [--ask] [prompt...]
```

Prompt diambil dari argumen, dari stdin, atau gabungan keduanya (argumen dulu, lalu stdin).

```powershell
panda run "Jelaskan struktur folder repo ini dalam 5 poin"
panda run --agent glm "Jalankan go test ./... dan perbaiki test yang gagal"
panda run --agent grok -o json "Review desain API berikut: ..."
Get-Content .\notes\task.md -Raw | panda run --agent glm
git diff | panda run --agent grok "Review diff ini, fokus ke bug"
```

`-o json` mengembalikan satu objek berisi `session_id`, `agent`, `model`, `text`, `usage`, `duration_ms`,
`exit_code`. Exit code: `0` sukses, `1` runtime error, `2` error argumen/config, `3` provider error, `4` batas step
tercapai, `130` dibatalkan.

`--ask` memasang approver berbasis baris di terminal, jadi call yang butuh approval owner ditanyakan lewat stdin.
Jangan pipe prompt lewat stdin bersamaan dengan `--ask`.

### 3.3 `config`

```powershell
panda config check     # validasi config + cek key (tanpa menampilkan nilai)
panda config path      # tampilkan PANDA_HOME dan file penting
$env:EDITOR = "code --wait"
panda config edit      # buka config.toml dengan $VISUAL / $EDITOR
```

### 3.4 `agent`

```
panda agent new <name> [--template assistant|worker|coder] [--model provider:model] [--yes]
panda agent list
panda agent edit <name> [persona|user|memory]
panda agent show <name> [--prompt]
```

```powershell
panda agent list
panda agent show glm                   # model, permission, tools, path persona & memory
panda agent show default --prompt      # system prompt yang dirakit (lihat §5.3)
panda agent edit default memory        # edit MEMORY.md agent default
panda agent edit default user          # edit USER.md bersama
```

### 3.5 `skill`

```
panda skill list
panda skill new <name>
panda skill show <name> [--agent <name>]
```

```powershell
panda skill new go-review
# created C:\Users\<you>\.panda\skills\go-review\SKILL.md
# add "go-review" to skills = [...] of an agent to use it
panda skill show go-review --agent default
```

Setelah `skill new`, edit `SKILL.md`, lalu tambahkan nama skill ke `skills = [...]` di `[agents.<nama>]`.

### 3.6 `mcp`

```powershell
panda mcp list                 # daftar MCP server yang dikonfigurasi
panda mcp tools <server>       # daftar tool sebuah server
```

Tool MCP selalu meminta approval owner, jadi pakai di `panda chat` atau Web UI.

### 3.7 `daemon`

```powershell
panda daemon
# web: listening on http://127.0.0.1:18300
```

Berjalan di foreground. `Ctrl+C` pertama memulai drain (menunggu turn yang berjalan); `Ctrl+C` kedua memaksa
berhenti. Log detail: `$env:PANDA_LOG = "debug"; panda daemon`.

### 3.8 `web`

```powershell
panda web reset-login
# Open this link to sign in: <link>
```

Membuat link sign-in baru ke Web UI. Daemon harus sedang berjalan.

### 3.9 Command Lain

| Command | Status di panda |
|---|---|
| `panda --version` | aman |
| `panda init` | jangan untuk profil panda; salin `configs/panda.example.toml` (§2.4) |
| `panda claude mcp-sync --account <name>` | fitur upstream, tidak diubah panda |
| `panda update`, `panda update rollback` | **jangan dipakai** (lihat §5.1) |
| `panda workbench serve \| stop` | **tidak tersedia di Windows** (lihat §5.1) |

---

## 4. Daily Workflows

### 4.1 Coding Interaktif & Delegasi dari Brain

```powershell
cd E:\code\my-app
panda chat
```

Contoh instruksi ke Brain:

```
Rencanakan refactor modul auth. Delegasikan implementasi ke glm,
lalu minta grok me-review hasil diff-nya sebelum kamu rangkum.
```

Yang terjadi:

1. Brain (Opus 5.5) menyusun rencana.
2. Brain memanggil `task` ke `glm`. Delegasi lolos layer 2 tanpa prompt.
3. `glm` mengedit dan menjalankan command. Setiap call-nya lewat funnel: test command lolos layer 2, edit file
   dan bash lain dinilai judge Grok, perintah berbahaya diblokir layer 1.
4. Brain memanggil `task` ke `grok` untuk review read-only.
5. Brain merangkum.

Hanya agent di `subagents` yang bisa dipanggil. Panggilan ke agent lain ditolak oleh subagent runner.

### 4.2 Run Langsung Tanpa Claude (`--agent glm` / `--agent grok`)

Berguna saat kuota Claude habis, atau untuk tugas mekanis.

```powershell
# Executor: edit + command, tanpa Brain
panda run --agent glm "Tambahkan unit test untuk fungsi ParseDate di internal/dates"

# Reviewer: jawaban dari prompt saja, tanpa tools
git diff main...HEAD | panda run --agent grok "Cari bug dan edge case di diff ini"

# Eskalasi manual ke glm-5.3 penuh: pilih model glm/glm-5.3 sebagai model sesi di chat / Web UI
panda chat --agent glm
```

Catatan:

- "Tanpa Claude" artinya tanpa Opus. Judge layer 3 tetap memakai Cursor CLI (Grok).
- `grok` tidak bisa membaca file. Kirim isinya lewat stdin atau di dalam prompt.
- Di `run` tanpa `--ask`, call yang jatuh ke owner (judge error, `web_fetch`, MCP, ...) ditolak dengan
  `approval unavailable`.

### 4.3 Skills, Memory & Resume Sesi

**Skills:**

```powershell
panda skill list
panda skill new release-notes
code "$HOME\.panda\skills\release-notes\SKILL.md"
panda config edit        # tambahkan "release-notes" ke skills = [...] agent yang relevan
panda config check
```

**Memory:**

- Memory capture berjalan otomatis setelah setiap turn (pass GLM di background). Agent `grok` tidak
  menulis memory (`memory_capture = false`).
- Memory per agent: `~/.panda/agents/<nama>/MEMORY.md`. Profil user bersama: `~/.panda/USER.md`.
- Edit manual: `panda agent edit default memory` / `panda agent edit default user`.
- `panda config check` memberi warning kalau file memory melewati batas ukuran (prompt akan dipotong).

**Resume sesi:**

```powershell
panda chat --continue                                    # sesi terakhir di folder ini
(panda run -o json "halo" | ConvertFrom-Json).session_id # ambil ID sesi dari run
panda chat --resume <id-atau-prefix>
```

### 4.4 Daemon & Web UI

```powershell
panda daemon
```

1. Daemon membuka listener di `http://127.0.0.1:18300` (hanya loopback).
2. Saat pertama kali, browser terbuka untuk membuat password.
3. Lupa password: biarkan daemon jalan, lalu di terminal lain jalankan `panda web reset-login`.

Ubah alamat atau matikan auto-open browser di `config.toml`:

```toml
[web]
addr = "127.0.0.1:18300"
open_browser = false
```

Jalankan di background (Windows, jendela terpisah):

```powershell
Start-Process pwsh -ArgumentList "-NoExit", "-Command", "panda daemon"
```

Di Windows, daemon restart tanpa `exec`: daemon melepas `daemon.lock`, menyalakan proses pengganti dengan argumen
dan env yang sama, lalu keluar.

#### Auto-start saat login Windows (Task Scheduler)

Panda tidak punya service Windows (`service install` hanya macOS/Linux). Pakai task yang jalan saat login. Daftarkan
sekali di PowerShell (kalau "Access is denied", ulangi sebagai Administrator):

```powershell
$panda = (Get-Command panda).Source          # mis. C:\Users\<you>\bin\panda.exe
$log   = "$HOME\.panda\daemon.log"

$action = New-ScheduledTaskAction -Execute "powershell.exe" `
  -Argument "-WindowStyle Hidden -Command `"& '$panda' daemon *>> '$log'`"" `
  -WorkingDirectory $HOME
$trigger  = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) `
  -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) `
  -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable

Register-ScheduledTask -TaskName "panda-daemon" -Action $action -Trigger $trigger -Settings $settings
```

- `ExecutionTimeLimit` wajib `0`. Default-nya 72 jam, setelah itu Task Scheduler membunuh daemon.
- `GLM_API_KEY` dan `CURSOR_API_KEY` harus ada di User environment variables atau `$PROFILE`, bukan hanya di satu
  sesi terminal.
- Trigger-nya login, bukan boot. Daemon menyala setelah user masuk Windows.
- Task menyimpan path absolut `panda.exe`. Rebuild ke path yang sama tidak butuh daftar ulang (lihat §5.4). Kalau
  path berubah, jalankan ulang skrip di atas dengan `Register-ScheduledTask ... -Force`.

Cek dan kelola:

```powershell
Start-ScheduledTask panda-daemon
Get-Content $HOME\.panda\daemon.log -Tail 5   # harus ada: web: listening on http://127.0.0.1:18300
Unregister-ScheduledTask panda-daemon -Confirm:$false   # hapus task
```

---

## 5. Windows 11: Batasan & Aturan Keamanan

### 5.1 Jangan Pakai `panda update` dan `panda workbench`

- **`panda update`** dimatikan. Panda Ramen dibangun dari source, jadi binary panda menolak self-update (CLI dan
  dashboard) dan menampilkan cara update: `git pull` lalu build ulang (§5.4).
- **`panda workbench`** butuh PTY. Di Windows bagian itu hanya stub (`pty_other.go`), jadi terminal Workbench
  mati.

### 5.2 Batasan One-Shot `panda run`

- Setelah jawaban tercetak, log berikut muncul:

  ```
  memory capture stream failed ... context canceled
  ```

  Ini **tidak berbahaya**. Memory capture adalah pass GLM di background yang mulai saat turn selesai, dan `run`
  langsung keluar setelah jawaban tercetak. Hanya memory capture turn itu yang hilang. Jawaban dan sesi sudah
  tersimpan. Daemon dan TUI tidak terkena masalah ini.
- `web_fetch`, `web_search`, `skill_write`, `job_kill`, dan tool MCP selalu butuh approval owner. Di `run` biasa
  tool ini gagal. Pakai `panda chat` (atau Web UI) untuk tugas yang butuh tool ini.

### 5.3 Batas Command Line ~32K Karakter

Di Windows, Claude Code menerima system prompt tambahan panda sebagai argumen command line
(`--append-system-prompt` untuk turn, `--system-prompt` untuk prompt run). Satu command line Windows maksimal
**32767 karakter**. Kalau lebih, run Brain gagal start.

Cek ukuran prompt yang dirakit (persona + USER.md + MEMORY.md + konteks):

```powershell
cd E:\code\my-app        # workspace ikut masuk ke prompt
(panda agent show default --prompt | Out-String).Length
```

```sh
# macOS / Linux
panda agent show default --prompt | wc -m
```

Ini perkiraan bagian terbesar, bukan seluruh command line. Jaga jauh di bawah ~30.000 karakter. Kalau terlalu
besar:

- Pangkas `MEMORY.md` (`panda agent edit default memory`) dan `USER.md` (`panda agent edit default user`).
- Kurangi `skills = [...]` di `[agents.default]`.
- Perhatikan warning ukuran dari `panda config check`.

Terkait: Cursor CLI (agent `grok` dan judge) menerima prompt sebagai satu argumen, dibatasi
`proc.MaxArgBytes` (30 KiB di Windows, 120 KiB di Unix). Percakapan yang lebih panjang kehilangan teks paling
lama.

### 5.4 Update & Rebuild `panda.exe`

Panda Ramen adalah hard fork (ADR 0024): tidak ada lagi `git merge upstream/development`. Jalankan di Git Bash
atau PowerShell, dari root repo:

```powershell
git status                          # harus bersih
git switch panda/main
git pull
```

Mau ambil satu perbaikan dari upstream? `git fetch upstream`, lalu `git cherry-pick <commit>`, ganti import path
dan nama lama ke panda, lalu pastikan `go test ./internal/panda/brand -run TestNoLegacyName` lolos.

**Upgrade pertama ke 2.0:** hentikan daemon lama dulu (Ctrl+C di jendelanya, atau `Stop-ScheduledTask panda-daemon`) sebelum menjalankan binary baru. Saat
start, panda memindahkan database lama ke `panda.db` sekali saja. Selama daemon lama masih jalan, panda menolak
start dan meminta daemon dihentikan. Setelah upgrade: login ulang ke dashboard sekali, dan tema dashboard
kembali ke default. Variabel env lama (`*_HOME`, `*_LOG`, `*_SHARE_HISTORY` dengan awalan nama lama) masih
dibaca, tapi pindahkan ke `PANDA_*`.

Verifikasi, lalu rebuild:

```powershell
$env:CGO_ENABLED = "0"
go test ./internal/panda/... ./providers/cursorcli/
docker run --rm -v "${PWD}:/src" -v panda-gomod:/go/pkg/mod -w /src -e CGO_ENABLED=0 golang:1.26 go test ./...
$env:GOOS = "windows"; go vet ./...; Remove-Item Env:GOOS

go build -trimpath -o panda.exe ./cmd/panda
.\panda.exe --version

# Hentikan daemon dulu: Windows mengunci .exe yang sedang berjalan
Stop-ScheduledTask panda-daemon -ErrorAction SilentlyContinue
Get-Process panda -ErrorAction SilentlyContinue | Stop-Process -Force
Copy-Item .\panda.exe "$HOME\bin\panda.exe" -Force
panda config check

# Jalankan lagi daemon (task auto-start §4.4), lalu cek log
Start-ScheduledTask panda-daemon
Get-Content $HOME\.panda\daemon.log -Tail 5   # harus ada: web: listening on http://127.0.0.1:18300
```

`Stop-Process` juga menutup sesi `panda chat` atau `panda run` yang sedang terbuka, jadi tutup sesi itu dulu. Tanpa
task auto-start, ganti `Start-ScheduledTask` dengan `panda daemon` di jendela terpisah. Tailscale Serve tidak perlu
diaktifkan ulang. Konfigurasinya tetap tersimpan di tailscaled.

Aturan keamanan saat update:

- Jangan pernah `git reset --hard`, `git push --force`, `git clean -fdx`, atau `rm -rf`.
- Jangan update via `panda update` (§5.1).
- Setelah update Cursor CLI versi mayor, ulangi canary test host-read (lihat "Known limits" di spec).

### 5.5 Aturan Keamanan Umum

- Panda tidak pernah membaca `.env`. Simpan key hanya di `secrets.env` atau env shell, dan rujuk dengan nama
  variabel (`GLM_API_KEY`, `CURSOR_API_KEY`).
- Pastikan `.env` ada di `.gitignore`: `rg` melewati file yang di-ignore, tapi bisa membaca `.env` yang tidak
  di-ignore. `grep` recursive selalu jatuh ke judge.
- Symlink di dalam workspace tidak di-resolve oleh layer 1. Jangan simpan symlink ke folder rahasia di repo.
- Shell hanya Git Bash. Tidak ada fallback ke `cmd.exe` atau PowerShell. Kalau Git Bash tidak ketemu, command gagal
  dengan error yang jelas: set `PANDA_GIT_BASH`.
- Di Windows, hardline upstream tidak mengenali path POSIX seperti `/etc` sebagai absolut. Layer 1 panda tetap
  memblokirnya, jadi jangan matikan funnel atau pakai binary panda upstream.
- Windows tidak punya sinyal graceful: membatalkan tool berarti proses tree-nya langsung dimatikan (Job Object /
  `taskkill /T /F`).
