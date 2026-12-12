# 🚀 one-click-ai-tools (oct)

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square)](https://opensource.org/licenses/MIT)

[English](README.en.md)

> 🎯 **AI 코딩 CLI를 하나의 바이너리로 정리합니다 — 전부 업데이트, 전부 쿼터 감시, 유지보수 예약.**

oct는 흩어져 있는 AI 코딩 도구 관리를 하나로 모으는 단일 Go 바이너리 CLI입니다.

- 🔄 **전부 업데이트** — Claude Code, Codex, Copilot, Cursor 등 10개 CLI를 설치 매니저 자동 감지(brew/npm/공식 인스톨러)로 한 번에 업데이트
- 📊 **전부 쿼터 감시** — 14개 프로바이더의 구독 쿼터를 하나의 테이블 / JSON / macOS 메뉴바로 표시
- ⏰ **유지보수 예약** — 업데이트와 세션 점검을 launchd / cron / SchTasks에 예약하고, 임계값 도달 시 OS 알림

<p align="center">
  <img src="docs/images/menubar-popover.png" alt="oct 메뉴바 팝오버 — 프로바이더별 남은 쿼터" width="440">
  <br><sub>macOS 메뉴바 팝오버 — 프로바이더별 남은 쿼터와 리셋까지 남은 시간 (예시 데이터)</sub>
</p>

## 💡 왜 oct인가

사용량 조회 도구는 업데이트를 못 하고, 업데이터는 사용량을 못 봅니다. oct는 이 둘을 한 바이너리로 묶은 것이 핵심입니다.

- 📦 **단일 Go 바이너리** — Node/Python 런타임 불필요, macOS / Linux / Windows
- 🔀 **하이브리드 수집** — usage API가 있는 프로바이더는 API를 직접 조회해 남은 비율과 상태를 확인하고, API가 없는 도구(Qwen 등)는 로컬 사용 기록으로 보완
- 🔑 **자격증명 재사용** — 각 CLI가 이미 저장한 OAuth 토큰·API 키를 그대로 사용, 별도 로그인 없음
- 🔍 **매니저 자동 감지** — 도구마다 설치된 매니저를 찾아 맞는 업데이트 명령을 실행 (회귀 테스트로 고정)

## ⚡ 빠른 시작

### 🌐 설치 (GitHub Releases)

```bash
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | sh
```

OS/CPU에 맞는 바이너리를 checksum 검증 후 `~/.local/bin/oct`에 설치합니다. 터미널에서 실행하면 `oct config` → 메뉴바 헬퍼(macOS) → `oct -h` 순으로 이어지고, PATH에 `~/.local/bin`이 없으면 셸 설정 파일에 한 번만 추가합니다.

<details>
<summary><b>🔧 설치 옵션 — 특정 버전 · 경로 변경 · 재설치</b></summary>

```bash
# 특정 버전 설치
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6 sh

# 베타/prerelease 설치 — 안정판 oct를 덮지 않고 oct-beta 명령으로 함께 설치되며,
# 메뉴바 헬퍼도 별도 이름(OctMenubarApp-beta)으로 분리 실행됩니다
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6-beta.1 sh

# 설치 경로 변경
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_INSTALL_DIR=/usr/local/bin sh

# 이미 설치된 바이너리 제거 (재설치 전)
rm -f ~/.local/bin/oct ~/.local/bin/OctMenubarApp
rm -rf ~/.local/bin/OctMenubarApp.app
```

</details>

### 🍺 설치 (Homebrew)

```bash
brew install suho-han/tap/oct
```

Formula는 최신 stable GitHub Release를 추적합니다. prerelease는 install.sh 채널을 이용하세요.

### ⏱️ 빠르게 시작하기

```bash
# 1. 사용할 도구/프로바이더 선택 (인터랙티브)
oct config

# 2. 설치된 AI CLI 전부 업데이트 — 실행 전 계획 확인 가능
oct agent-update --dry-run --explain
oct agent-update

# 3. 전체 쿼터 현황 확인
oct usage            # 사람용 테이블
oct usage --json     # 스크립트/파이프용

# 4. macOS 메뉴바에 상시 표시
oct menubar
```

## 🗺️ 명령어 지도

| 단계 | 명령어 | 하는 일 |
| --- | --- | --- |
| ⚙️&nbsp;설&#8288;정 | `oct config` | 도구·프로바이더 선택, API 키 관리 (인터랙티브) |
| 🔑&nbsp;자&#8288;격&#8288;증&#8288;명 | `oct config credential list\|set\|remove\|test` | API 키 상태 확인·등록·삭제·연결 테스트 (마스킹, 숨김 입력) |
| 🔄&nbsp;업&#8288;데&#8288;이&#8288;트 | `oct agent-update` | 설치된 AI CLI 전부 업데이트 (`--dry-run --explain` 사전 점검) |
| 📊&nbsp;감&#8288;시 | `oct usage` | 전 프로바이더 쿼터 1회 조회 (`--json`, `--compact`, `--notify`) |
| 📊&nbsp;감&#8288;시 | `oct statusline` | 상태바(waybar/polybar/SwiftBar/xbar/zsh) 스니펫·플러그인 |
| 📊&nbsp;감&#8288;시 | `oct monitor` | 상시 갱신 화면 (`--interval`, `--once`) |
| 📊&nbsp;감&#8288;시 | `oct menubar` | macOS 메뉴바에 상시 표시 |
| 🔔&nbsp;알&#8288;림 | `oct alert` | 인터랙티브 알림 설정 (`config`·`test`·`snooze`) |
| ⏰&nbsp;예&#8288;약 | `oct schedule` | agent-update / session-refresh를 OS 스케줄러에 등록 |
| ⏰&nbsp;예&#8288;약 | `oct session-refresh` | 프롬프트 없이 세션·인증 상태만 점검 (`--dry-run`) |
| 🩺&nbsp;진&#8288;단 | `oct doctor` | PATH·bootstrap·자격증명 소스 진단 |
| 🩺&nbsp;진&#8288;단 | `oct update` | oct 자체 업데이트 |
| 🧪&nbsp;개&#8288;발 | `oct release-doctor` | 릴리스 전 점검 한 번에 보기 |
| 💬&nbsp;피&#8288;드&#8288;백 | `oct feedback` | 메시지와 함께 실행 로그(마스킹·압축)를 피드백 서버 또는 GitHub 이슈로 전송 |

`oct --help`는 사용 빈도 기준으로 그룹핑해 보여줍니다 (Core / Configuration & Scheduling / Update & Maintenance).

## 🔄 전부 업데이트 — `oct agent-update`

```bash
oct agent-update                      # 전체 업데이트 실행
oct agent-update --dry-run --explain  # 실행 없이 도구별 감지 매니저와 계획만 출력
```

도구마다 설치 경로와 매니저를 감지합니다. 지원 매니저: `brew`, `npm`, `pnpm`, `yarn`, `cargo`, `go-install`, `pip`, Cursor/Antigravity 공식 인스톨러 — 상세 매트릭스는 아래 [Manager Support Matrix](#-manager-support-matrix).

## 📊 전부 쿼터 감시 — `oct usage` / `oct monitor` / `oct menubar` / `oct alert`

```bash
oct usage                        # 1회 조회
oct usage --compact              # C-45% X-25% 형태 요약
oct usage --json                 # JSON 출력
oct usage --notify               # 임계값 규칙에 따라 알림 발송
oct usage --no-trend             # 소진 예측(ETA) 없이 출력
```

`oct usage`는 최근 6시간 기록으로 소진 속도와 `ETA`를 계산합니다. `--json` 출력 구조는 [docs/usage-json-schema.md](docs/usage-json-schema.md)에 정리돼 있습니다.

<details>
<summary><b>🗂️ 사용 기록 보존과 페치 타임아웃</b></summary>

라이브 조회 결과는 `~/.oct/state/usage-history.jsonl`에 쌓이며 30일/2만 줄까지 보존합니다. `--no-history` 또는 `OCT_USAGE_HISTORY=0`으로 기록을 끌 수 있습니다.

`oct usage --json`의 전체 페치 deadline(기본 15초)은 `OCT_USAGE_FETCH_TIMEOUT` 환경변수로 조정할 수 있습니다 (예: `OCT_USAGE_FETCH_TIMEOUT=8s oct usage`). 5~18초 범위로 클램프되어 menubar helper의 20초 프로세스 타임아웃 안에 항상 부분 결과가 도착합니다.

</details>

<details>
<summary><b>🖥️ 상태바 연동 — waybar / polybar / swiftbar (스크립트 작성자용)</b></summary>

리눅스/macOS 상태바 연동용 `--format` 모드 (심각도에 따라 warn 85% / crit 95% 색상):

```bash
oct usage --format waybar        # waybar custom/script 모듈용 JSON (text/tooltip/class)
oct usage --format polybar       # polybar custom script용 한 줄 (%{F#...} 색상, % 이스케이프)
oct usage --format swiftbar      # SwiftBar 플러그인 프로토콜 (타이틀 + 드롭다운 메뉴)
oct usage --format waybar --from-snapshot   # 라이브 fetch 대신 마지막 oct monitor 스냅샷 사용
```

`--from-snapshot`은 `~/.oct/state/usage-latest.json`(`oct monitor`가 매 사이클
기록)을 읽으므로, 상태바가 짧은 폴링 간격으로 재실행해도 프로바이더 전체
fan-out이 발생하지 않습니다. waybar/polybar/swiftbar와 `--compact`는 모두
remaining 기준으로 표시합니다.

설정 파일을 직접 쓰지 않고 스니펫/플러그인을 생성할 수도 있습니다:

```bash
oct statusline config            # 인자 없이 실행하면 대상 선택 피커 (install도 동일)
oct statusline config waybar     # custom/oct 모듈 JSON 스니펫 (stdout만 출력)
oct statusline config polybar    # [module/oct] INI 스니펫
oct statusline config xbar       # xbar/SwiftBar 플러그인 스크립트
oct statusline config zsh        # zsh 통합 스니펫 (완성 캐시 + 선택적 프롬프트 세그먼트)
oct statusline install xbar      # 플러그인 파일 설치 (0755, --dir/--force)
oct completion <bash|zsh|fish>   # 셸 완성 스크립트 출력
```

Oh My Zsh 설치:

```bash
oct statusline install zsh      # $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh 에 설치
# ~/.zshrc: plugins+=(oct)
# ~/.zshrc (oh-my-zsh 로드 전): export OCT_PROMPT=1   # 프롬프트 세그먼트 활성화 (선택)
# 수동 설치(fallback): oct statusline config zsh > $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh
```

statusline 포맷은 값 없는 프로바이더(미구성·데이터 없음 — `?` 토큰)는 숨기고
실패(401 등)는 유지합니다. 숨겨진 개수는 툴팁 마지막 줄에 표시됩니다.

</details>

```bash
oct monitor --interval 10s       # 10초 갱신 상시 화면
oct monitor --once --sort-by used --desc --top 5 --compact
```

<details>
<summary><b>🔔 고급 알림 설정 — oct alert config / snooze</b></summary>

서브커맨드 없이 `oct alert`를 실행하면 방향키/키 입력 기반 인터랙티브 알림 설정이 열립니다.

```bash
oct alert

# CLI로 세부 조정
oct alert config show
oct alert config set enabled true
oct alert config set threshold_percent 85
oct alert config set quiet 2h
oct alert config set-provider-threshold 5h 90 --provider codex
oct alert test --provider codex --window 5h --value 91
oct alert snooze set --duration 2h
```

</details>

## ⏰ 유지보수 예약 — `oct schedule` / `oct session-refresh`

```bash
oct schedule enable --task agent-update --interval daily --hour 9   # 매일 9시 전체 업데이트
oct schedule enable --task session-refresh --interval 6h            # 6시간마다 세션 점검
oct schedule --task agent-update                                    # 등록 상태 확인
oct session-refresh --dry-run                                       # 토큰 소모 없이 수동 점검
```

## 🤖 지원 AI 에이전트 (업데이트 대상)

- <img src="docs/images/logos/claude-code.svg" width="18" height="18" alt=""> **Claude Code** (`@anthropic-ai/claude-code`)
- <img src="docs/images/logos/commandcode.svg" width="18" height="18" alt=""> **Command Code** (`command-code`, binary: `commandcode` / `cmd`)
- <img src="docs/images/logos/codex.svg" width="18" height="18" alt=""> **OpenAI Codex** (`@openai/codex`)
- <img src="docs/images/logos/antigravity.svg" width="18" height="18" alt=""> **Antigravity CLI** (공식 인스톨러, binary: `agy`)
- <img src="docs/images/logos/copilot.svg" width="18" height="18" alt=""> **GitHub Copilot** (`@github/copilot`)
- <img src="docs/images/logos/cursor.svg" width="18" height="18" alt=""> **Cursor CLI** (공식 `agent` 설치 흐름, `cursor.com/install`)
- <img src="docs/images/logos/opencode.svg" width="18" height="18" alt=""> **OpenCode** (`opencode-ai`)
- <img src="docs/images/logos/kimi.svg" width="18" height="18" alt=""> **Kimi Code** (`@moonshot-ai/kimi-code`, binary: `kimi`) — (experimental)
- <img src="docs/images/logos/qwen.svg" width="18" height="18" alt=""> **Qwen Code** (`@qwen-code/qwen-code`, binary: `qwen`) — (experimental)
- <img src="docs/images/logos/minimax.svg" width="18" height="18" alt=""> **MiniMax** (`mmx-cli`, binary: `mmx`) — (experimental)

### 👀 사용량 전용 프로바이더 (설치 대상 아님, opt-in)

설치/업데이트 대상 CLI는 아니지만 사용량 조회만 지원합니다. `agent_order` 또는 `enabled_tools`에 이름을 넣으면 표에 나타납니다 (예: `oct config set tools zai`).

- <img src="docs/images/logos/zai.svg" width="18" height="18" alt=""> **Z.ai (GLM Coding Plan)** — `ZAI_API_KEY` / `ZHIPU_API_KEY`, 또는 opencode `zai-coding-plan` 로그인 — (experimental)
- <img src="docs/images/logos/deepseek.svg" width="18" height="18" alt=""> **DeepSeek** — `DEEPSEEK_API_KEY` — (experimental)
- <img src="docs/images/logos/openrouter.svg" width="18" height="18" alt=""> **OpenRouter** — `OPENROUTER_API_KEY`
- <img src="docs/images/logos/grok.svg" width="18" height="18" alt=""> **Grok (xAI SuperGrok)** — `grok login` 자격증명 또는 `GROK_OAUTH_TOKEN` — (experimental)

`(experimental)`는 실구독 API 응답에 대한 라이브 검증이 아직 안 된 통합이라는 뜻입니다 (라이브 검증 완료: Codex, Claude, Command Code, OpenCode, Antigravity, OpenRouter).

## 🔑 대화형 API 키 관리 — `oct config`

API 키 등록은 `commandcode`, `kimi`, `zai`, `deepseek`, `openrouter`, `minimax`, `grok`, `copilot`을 지원합니다. 키는 `~/.oct/config.yaml`의 `provider_api_keys.<provider>`에 저장되고(Copilot은 `github_api_token`), 우선순위는 **oct config → 환경 변수 → 프로바이더 파일/CLI**입니다.

```bash
oct config credential list [--json]              # 키 상태·소스 확인 (마스킹, credentials 별칭)
oct config credential set <provider> [--stdin]   # 키 등록·교체 (TTY에서는 숨김 입력)
oct config credential remove <provider>          # oct에 저장한 키만 삭제
oct config credential test <provider> [--json]   # usage API로 연결 테스트 (15초 제한)
```

`oct config` 화면에서 Command Code·Copilot·Kimi·MiniMax는 도구 행 아래 **🔑 API key** 행으로, 도구 행이 없는 deepseek·grok·openrouter·zai는 **API keys (N registered)…** 그룹으로 표시됩니다. 키 행에서 Enter를 누르면 키 등록·교체, 연결 테스트, 삭제를 할 수 있습니다.

<details>
<summary><b>🖥️ 화면 예시와 동작 상세</b></summary>

🔑 API key 행은 해당 도구가 체크되어 활성화된 경우에만 표시됩니다. **API keys (N registered)…** 그룹은 ABC순이며, 등록 개수는 이 그룹에 속한 키만 셉니다. 도구 순서는 유지됩니다.

```text
  [x] Command Code
    ▸ 🔑 ✓ API key ****dCGY source=config:commandcode · test ok 120ms
  …
  [x] MiniMax
    ▸ 🔑 — API key not registered
  ▾ API keys (1 registered)…
    ▾ 🔑 ✓ deepseek API key ****1234 source=config:deepseek
        Set / replace key…
        Test connection
        Remove key
    ▸ 🔑 — grok API key not registered
    ▸ 🔑 — openrouter API key not registered
    ▸ 🔑 — zai API key not registered
  [ ] Choose all
  [ ] Confirm
Last test — commandcode: ok 120ms

[Use ↑/↓ to move]
```

**Set / replace key…**는 화면 밖에서 키를 숨김 입력받습니다. **Test connection** 결과는 프로바이더 행의 `✓ · test ok 134ms` 또는 `✗ · test failed: 메시지`와 도움말 위 **Last test — …** 한 줄에 표시됩니다. 화면 밖에는 테스트 결과를 출력하지 않습니다. 실패 메시지는 비밀 값을 제거하며, 행 메시지는 최대 40자, Last test는 터미널 너비에 맞춰 줄임 처리합니다. Last test는 현재 세션에서 다음 테스트가 대체할 때까지 유지됩니다. 키 등록·교체·삭제는 해당 행의 테스트 표시만 초기화합니다. **Remove key**는 oct 설정에 저장된 키가 있을 때만 표시됩니다. 각 작업은 결과 화면을 표시하고 Enter를 누르면 설정으로 돌아옵니다. 작업 후 같은 프로바이더 행으로 돌아오며 도구 선택과 펼친 상태를 유지합니다. 키 관리 행은 도구 선택·전체 선택·정렬·`enabled_tools` 저장에 포함되지 않습니다. **Confirm**으로 도구 선택을 저장하고, 취소하면 선택은 저장하지 않습니다(이미 완료한 키 변경은 유지).

표시되는 키는 마스킹되며 그룹 등록 개수는 config·환경 변수·파일을 빠르게 조회한 결과입니다. Copilot의 `gh auth token` 인증은 연결 테스트나 `credential list`에서 확인합니다. stdin이 터미널이 아니면 기존 순차 키 입력·테스트 프롬프트를 사용합니다.

</details>

<details>
<summary><b>🔒 키 저장·마스킹 규칙</b></summary>

파일·임시 파일은 0600, 디렉터리는 0700으로 저장합니다. 별도 계정 home은 해당 계정의 자격증명만 사용합니다. 목록은 긴 키의 마지막 4자만 표시하고 8자 이하는 `****`로 표시합니다. 키를 삭제하면 환경 변수·프로바이더 파일의 값이 다시 사용될 수 있습니다. 일반 `config list --json`/`config update --payload`에는 secret 필드를 추가하지 않습니다.

</details>

## 👥 멀티 계정 (codex, kimi, qwen, grok)

계정이 여러 개면 각각의 자격증명 디렉터리를 등록해서 사용량을 함께 볼 수 있습니다.

<details>
<summary><b>🧭 인터랙티브 화면으로 계정 관리하기</b></summary>

가장 간단한 방법은 대화형 화면입니다. codex 행 아래의 **"➕ Add codex account…"** 항목을 고르면 브라우저 로그인이 바로 열리고, 로그인이 끝나면 계정 이메일에서 이름을 자동 만들어 등록합니다(예: `hansuho36@...` → `codex:han***o36`, 홈은 `~/.codex-hansuho36`) — 입력 없이 로그인만 하면 됩니다.

계정이 등록되면 codex 행 아래에 **"Manage existing accounts (N)"** 행이 나타납니다. Enter로 펼치면 마스킹된 계정 이름(`codex:han***o36`)이 표시되고, 계정 행에서 다시 Enter를 누르면 **🔄 Reconnect**(토큰 재로그인)와 **❌ Disconnect**(oct 설정에서만 제거; 저장된 자격증명 파일은 유지) 액션이 나타납니다.

</details>

```bash
oct config                                              # ➕ Add codex account… → 이름 입력 → 로그인
oct config --device-auth                                # 같은 화면, codex 로그인만 device auth로 강제
oct config account add codex work                       # CLI: 이름만 쓰면 ~/.codex-work로 자동 파생
oct config account add kimi personal ~/.kimi-code-alt   # 경로를 직접 지정할 수도 있음
oct config account list                                 # 등록 목록 확인
oct config account remove codex work                    # 등록 해제
```

SSH·원격 환경처럼 브라우저 로그인 콜백이 닿지 않으면 `oct config --device-auth`로 기기 코드 로그인을 쓰세요. 등록한 계정은 `oct usage` 표에 `codex:work`처럼 별도 행으로 표시되고, 알림 대상으로도 지정할 수 있습니다.

<details>
<summary><b>🔐 codex 로그인 방식과 계정 행 표시</b></summary>

codex 계정을 추가할 때 oct는 기본값인 브라우저 로그인(`codex login`)과 기기 코드 로그인(`codex login --device-auth`) 중 하나를 고르게 합니다. 브라우저 콜백이 이 머신에 닿지 않는 SSH/원격 환경에서는 `oct config --device-auth`로 실행하면 선택 프롬프트 없이 `codex login --device-auth`를 쓰고, 다른 기기에서 코드를 입력하면 됩니다. 같은 플래그가 재연결(Reconnect)에도 적용되며, `oct config account add`는 그대로이고 안내 문구가 선택한 방식에 맞는 명령을 알려줍니다.

등록하면 `oct usage` 표에서 해당 프로바이더 행 바로 아래에 `codex:work`, `kimi:personal` 같은 행이 생기고, 컴팩트/스테이터스라인 표기는 `XW`, `KP`처럼 별칭 첫 글자가 붙습니다. 계정 행은 기본 행이 표시될 때 함께 표시되며, `oct alert config set-provider-threshold ... --provider codex:work`처럼 알림 대상으로도 쓸 수 있습니다.

</details>

## 🍎 메뉴바 헬퍼 (macOS)

macOS 릴리즈 tarball(`oct` 설치 스크립트, `oct update`)에는 Swift menubar helper가 함께 들어 있어 `oct`와 같은 디렉터리(기본 `~/.local/bin`)에 자동 설치됩니다. 소스에서 직접 빌드할 수도 있습니다.

```bash
oct menubar                # 메뉴바 앱 실행
oct menubar doctor         # helper 탐색/launch 상태 점검
oct menubar build-helper   # Swift helper build
oct menubar install-helper # ~/.local/bin/OctMenubarApp.app 로 설치
```

<table>
  <tr>
    <td><img src="docs/images/settings-providers.png" alt="Settings — Providers" width="400"></td>
    <td><img src="docs/images/settings-display.png" alt="Settings — Display" width="400"></td>
  </tr>
  <tr>
    <td><img src="docs/images/settings-alerts.png" alt="Settings — Alerts" width="400"></td>
    <td><img src="docs/images/settings-automation.png" alt="Settings — Automation" width="400"></td>
  </tr>
</table>
<p align="center"><sub>메뉴바 Settings — Providers · Display · Alerts · Automation 탭 (예시 데이터)</sub></p>

<details>
<summary><b>⚙️ Settings 화면 구성</b></summary>

Settings는 Providers(도구 선택·업데이트), Display(외형·사용량 표시), Alerts(전역 알림), Automation(세션 갱신·로그인 시 실행·사용 분석), About(버전·업데이트 확인·프로젝트 링크) 탭으로 나뉘며, 변경한 설정은 창 하단의 **Save changes**로 저장합니다. Alerts 탭은 전역 설정만 다루므로 프로바이더별 임계값과 snooze는 `oct alert config ...` / `oct alert snooze ...`를 사용하세요. 탭별 세부 동작은 [docs/menubar-settings.md](docs/menubar-settings.md)를 참고하세요.

</details>

## 🧰 Manager Support Matrix

<details>
<summary><b>펼쳐서 보기 — 감지 기준 · 설치 명령 · built-in 사용처</b></summary>

| Manager | 감지 기준 | 설치 경로 | built-in 사용처 |
| --- | --- | --- | --- |
| `brew` | `brew --prefix` 하위 binary 또는 `brew list` | `brew upgrade <formula>` | Homebrew로 설치된 Claude/Cursor/OpenCode/Codex |
| `npm` | `npm prefix -g` 또는 `npm list -g` | `npm install -g <package>` | Claude/Command Code/OpenCode/Codex/Copilot 기본 fallback |
| `pnpm` | `pnpm bin -g` 또는 `pnpm list -g` | `pnpm add -g <package>` | provenance 기반 감지만 지원 |
| `yarn` | `yarn global bin` 또는 `yarn global list` | `yarn global add <package>` | provenance 기반 감지만 지원 |
| `cargo` | `cargo:` package prefix 또는 cargo bin path | `cargo install <crate> --locked` | explicit package override |
| `go-install` | `go:` package prefix 또는 `go env GOPATH` bin path | `go install <package>@latest` | explicit package override |
| `pip` | `pip:` package prefix 또는 `python3 -m site --user-base` bin path | `python3 -m pip install --upgrade <package>` | explicit package override |
| `cursor-agent` | tool identity (`cursor-agent` / `cursor` / `agent`) | `curl https://cursor.com/install -fsS \| bash` | Cursor CLI |
| `antigravity-installer` | tool identity (`agy` / `antigravity`, legacy `gemini*`) | `curl -fsSL https://antigravity.google/cli/install.sh \| bash` | Antigravity CLI |

이 built-in support matrix는 `internal/update/manager_test.go`에서 회귀 테스트로 고정합니다.

</details>

## ✅ Requirements

- **사용자**: macOS agent-update 지원에는 Homebrew (Linux/Windows는 CLI 기능만)
- **개발자 (소스 빌드/테스트)**: **Go >= 1.25**

## 🚢 Release

- 기본 배포 채널: GitHub Releases + `scripts/install.sh`
- 로컬 릴리스 래퍼: `bash scripts/release-package.sh vX.Y.Z`

## 📄 License

MIT © Suho Han

## 📈 사용 분석 및 수집 거부

배포판은 기본적으로 **가명 기반 사용 분석**을 켭니다. 명령 이름·실행 방식·버전·OS·성공 여부와 무작위 설치 ID를 보내며, 프롬프트·자격증명·계정·명령 인자·사용량·파일 경로는 보내지 않습니다. 끄려면 `oct config set telemetry-enabled false`를 실행하거나 메뉴바 Settings → Automation → General에서 **Share usage analytics**를 끄고 **Save**를 누르세요.

<details>
<summary><b>🔍 수집 항목·보관 기간·피드백 상세</b></summary>

배포판은 기본적으로 사용 분석을 켭니다. 명령 이름, 실행 방식(CLI·메뉴바·비대화형), 버전·OS·기기 제품군, 성공 여부·실행 시간, 명시적으로 선택한 프로바이더와 무작위 설치 ID를 전송합니다. 설치별 재방문도 집계하므로 **완전 익명이 아닌 가명 기반 분석**입니다. 프롬프트, 자격증명, 계정, 명령 인자·옵션 값, 오류 내용, 사용량·비용 및 파일 경로는 전송하지 않습니다. 주기적인 메뉴바 조회와 백그라운드 점검은 제외합니다.

`DO_NOT_TRACK=1` 또는 `OCT_TELEMETRY_ENABLED=false`로 일시적으로 끌 수도 있습니다. 수집 거부는 이미 보관된 기록이나 로컬 설치 ID를 삭제하지 않습니다. ID는 `~/.oct/telemetry/installation-id`에 있으며, 파일을 삭제하면 다음 활성 실행에서 새 ID가 만들어집니다. 분석 기록은 90일간 보관합니다. IP 주소는 분석 기록에 저장하거나 위치 추정에 사용하지 않지만, 네트워크 사업자는 전송 중 발신 IP를 볼 수 있습니다.

`oct feedback`(Windows·macOS·Linux)은 `~/.oct/logs`의 로그(실행 기록 `oct-run.log`, 예약 작업 로그, 메뉴바 로그)에서 최근 부분만 잘라 홈 경로·사용자 이름·이메일·API 키·토큰을 가린 뒤 `~/.oct/feedback/oct-feedback-*.zip`으로 압축합니다. 전송 전에 포함 파일 목록을 보여주고 확인을 받으며(`-y`로 생략), 목적지는 피드백 서버(비공개, `--to server`), GitHub 이슈(**공개**, `--to github`; `gh`에 로그인되어 있으면 이슈를 바로 만들고, 아니면 미리 채운 이슈 페이지를 열어 zip을 끌어다 붙이게 안내), 로컬 저장만(`--to file`) 중에서 고릅니다. 메시지는 인자·`-m`·표준입력으로 넣을 수 있고, `--no-logs`면 메시지만 보냅니다. 서버에 보낸 메시지와 zip은 90일간 보관합니다.

```bash
oct feedback                                         # 메시지 입력 → 목적지 선택 → 확인
oct feedback -m "agent-update가 npm에서 실패" --to server
oct feedback -m "codex 사용량이 0%로 보임" --to github
oct feedback --to file                               # zip만 만들고 전송하지 않음
```

`oct-run.log`는 각 oct 실행의 명령 이름·종료 코드·소요 시간·오류 메시지만 로컬에 기록하며(인자·출력 제외, 최대 약 2MB), 어디에도 자동 전송하지 않습니다. 메뉴바·상태바가 주기적으로 호출하는 성공 실행은 기록하지 않습니다. `OCT_RUN_LOG=0`으로 끌 수 있습니다.

메뉴바 **Settings → About → Project → Feedback**에서 **Send feedback**을 눌렀을 때만 작성한 텍스트와 수신 시각이 전송·저장됩니다. 설치 ID나 계정과 연결하지 않으며, 90일간 보관합니다. 사용 분석 수집 거부와 별개이고 전송 실패 시 자동 재전송하지 않습니다. 비밀번호·API 키·개인정보는 입력하지 마세요.

</details>
