# Mattermost plugins

Mattermost 플러그인 모음입니다. 플러그인마다 폴더가 따로 있고, 각 폴더의 README에 설정과 설치 방법이 있습니다.

| 폴더 | 플러그인 ID | 하는 일 |
|---|---|---|
| [translator](translator/README.md) | `io.github.sn-kinos.translator` | 한국어·영어 메시지 번역 (`/trans`, 지정한 사용자의 메시지 자동 번역) |
| [shift-actions](shift-actions/README.md) | `io.github.sn-kinos.shift-actions` | Shift를 누르면 메시지 툴바를 더 보기 메뉴 항목으로 바꿈 |
| [move-to-thread](move-to-thread/README.md) | `io.github.sn-kinos.move-to-thread` | 여러 메시지를 골라 다른 메시지의 답글이나 다른 채널로 한 번에 옮김 |
| [scheduled-messages](scheduled-messages/README.md) | `com.mattermost.plugin-poor-mans-scheduled-messages` | `/schedule`로 예약 메시지 보내기·지우기 (원본 v1.3.1 개조, Apache-2.0) |
| [daily-report](daily-report/README.md) | `io.github.sn-kinos.daily-report` | 봇 질문 글의 버튼으로 일일보고 입력 창을 열고, 제출한 보고를 날짜·사람별로 저장하고 읽기 API로 내줌 |

```sh
make test     # 모든 플러그인 테스트
make verify   # 모든 플러그인 검사와 배포 파일 생성 (각 폴더의 dist/)
make -C translator dist   # 플러그인 하나만
```

`.github/workflows/ci.yml`이 push와 pull request마다 `make verify`를 돌립니다. 각 폴더의 `dist/`에 생긴 파일을 System Console → Plugin Management에서 올리면 됩니다.

## 라이선스

[MIT](LICENSE). 단, `scheduled-messages/`는 원본을 따라 [Apache License 2.0](scheduled-messages/LICENSE)입니다.
