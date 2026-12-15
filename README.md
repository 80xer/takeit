# takeit

Claude Code 세션이 사용량 한도로 멈췄을 때, 하던 일을 Codex 같은 다른 에이전트로 바로 넘기는 CLI 입니다.

멈춘 세션의 기록과 현재 git 상태에서 필요한 것만 뽑아 인계 문서를 만들고, 그 문서를 첫 프롬프트로 다음 에이전트를 띄웁니다. 멈춘 에이전트는 더 답할 수 없으므로 요약에 LLM 을 쓰지 않고 규칙으로 뽑습니다.

## 설치 (macOS)

```sh
curl -fsSL https://raw.githubusercontent.com/80xer/takeit/main/install.sh | sh && takeit setup
```

`~/.local/bin/takeit` 에 설치됩니다. `takeit setup` 은 Codex 용 스킬을 `~/.agents/skills/takeit` 에 넣습니다.

## 사용

Claude Code 를 쓰던 그 폴더에서 실행합니다.

```sh
takeit codex        # 인계 문서를 첫 프롬프트로 codex 실행
takeit              # 문서만 출력 (미리보기, takeit | pbcopy)
takeit claude       # 다른 에이전트도 같은 방식
takeit gemini -i    # 뒤 인자는 그대로 전달하고 문서를 마지막 인자로 붙임
```

이미 켜 둔 Codex 안에서는 `$takeit` 로 같은 일을 합니다.

## 인계 문서에 들어가는 것

- git: 브랜치, `git status`, `git diff --stat`, 최근 커밋 5개
- 세션: 제목, 첫 요청, Claude Code 가 남긴 마지막 자동 요약, 최근 요청 3개
- 마지막 동작: 에이전트의 마지막 발화 3개, 마지막 도구 호출 12개, 수정한 파일
- 중단 사유 (예: 한도 도달 메시지)
- 원본 기록 파일 경로 (다음 에이전트가 더 필요하면 직접 읽음)

diff 전문은 넣지 않습니다. 다음 에이전트가 `git diff` 로 직접 확인합니다.

## 알아 둘 점

- 인계 문서는 다음 에이전트의 제공사로 전송됩니다. 흔한 형태의 토큰·비밀번호는 가리지만 전부 잡지는 못합니다. 먼저 `takeit` 로 내용을 확인할 수 있습니다.
- 같은 폴더에 세션이 여러 개면 가장 최근에 기록된 세션을 고릅니다. 고른 세션의 제목과 기록 경로가 문서 머리에 나옵니다.
- 지금은 Claude Code 세션만 읽습니다. Codex 에서 Claude Code 로 넘기는 방향은 아직 없습니다.
- Claude Code 기록 형식은 버전에 따라 바뀝니다. v2.1 기준으로 확인했습니다.

## 개발

```sh
go test ./...
go build -o takeit .
```

`v0.1.0` 같은 태그를 push 하면 GitHub Actions 가 macOS 바이너리와 체크섬을 릴리스에 올립니다.

## 라이선스

[Apache-2.0](LICENSE)
