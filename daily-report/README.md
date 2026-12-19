# Daily Report

봇이 올린 일일보고 질문 글의 버튼을 누르면 칸이 나뉜 입력 창이 열리고, 제출한 내용을 날짜·사람별로 저장하는 Mattermost 플러그인입니다. 서버 쪽만 있고 웹앱 번들은 없습니다.

## 질문 글 올리기

봇 계정이 채널에 버튼 달린 글을 올립니다. 버튼의 `url` 은 이 플러그인의 `/open` 경로이고, `context` 에 회차·날짜·보고할 사람을 넣습니다.

```json
{
  "channel_id": "<채널 ID>",
  "message": "@alice 오늘 할 일을 적어 주세요.",
  "props": {
    "attachments": [
      {
        "actions": [
          {
            "id": "report",
            "name": "보고 쓰기",
            "type": "button",
            "integration": {
              "url": "/plugins/io.github.sn-kinos.daily-report/open",
              "context": {"kind": "morning", "date": "2026-12-19", "user": "alice"}
            }
          }
        ]
      }
    ]
  }
}
```

- `kind`: `morning`(아침) 또는 `evening`(저녁)
- `date`: 보고하는 날, `YYYY-MM-DD`
- `user`: 보고할 사람의 사용자 이름(`@` 없이)

## 쓰는 법

- 아침 창: 할 일을 한 줄에 하나씩 `[프로젝트] 할 일, 기한` 꼴로 적고, 막힌 것이 있으면 적습니다.
- 저녁 창: 그날 아침에 적은 할 일마다 완료·진행 중·대기 중을 고릅니다. 대기 중이면 누구에게서 무엇을 기다리는지 적습니다. 늦어지는 일(`[프로젝트] 할 일, 원래 기한 → 새 기한`), 고객에게 나간 것(한 줄에 하나), 내일 할 일(`[프로젝트] 할 일, 기한`)도 적습니다. 아침 보고가 없는 날에는 할 일별 칸 없이 열립니다.
- 제출하면 질문 글의 스레드에 보고한 사람 이름으로 답글이 달립니다. 버튼을 다시 누르면 그날 쓴 내용이 채워진 창이 열리고, 고쳐 제출하면 그 답글을 고칩니다. 답글을 손으로 고친 내용은 다음 제출 때 덮어씁니다. 저장된 내용이 기준입니다.

저녁 창은 아침 할 일마다 고르기 칸과 기다리는 것 칸을 미리 만들어 둡니다. 할 일마다 버튼을 다는 방식보다 창을 한 번만 열면 되고, 상태는 한 번 눌러 고르면 되기 때문입니다.

## 권한

- 질문 글은 봇 계정이 쓴 맨 위 글이고, 이 플러그인 버튼이 하나만 있어야 합니다. 회차·날짜·사람은 요청이 아니라 저장된 질문 글의 버튼에서 읽습니다.
- 버튼을 누른 사람이 그 채널에 글을 쓸 수 있고 `context` 의 `user` 본인이어야 창이 열립니다. 아니면 그 사람에게만 보이는 안내가 뜹니다.
- 창을 제출할 때 같은 확인을 다시 합니다. 창의 내용은 클라이언트를 거쳐 오기 때문입니다.
- 제출은 한 번에 하나씩 처리합니다. Team Edition 서버는 한 대라 플러그인 안의 잠금으로 충분합니다.

## 읽기 API

```
GET /plugins/io.github.sn-kinos.daily-report/reports?from=2026-12-01&to=2026-12-19&user=alice
Authorization: Bearer <봇 또는 시스템 관리자의 토큰>
```

- `from`·`to`: 기간(`YYYY-MM-DD`, 둘 다 포함, 92일까지). 하루만 볼 때는 `date=2026-12-19` 를 씁니다.
- `user`: 사용자 이름. 빼면 모든 사람.
- 시스템 관리자는 모든 보고를 읽습니다. 봇은 시스템 관리자 역할이 있어도 자기가 올린 질문 글에 답한 보고만 읽습니다. 그 밖의 계정은 403 을 받습니다.

```json
{
  "reports": [
    {
      "date": "2026-12-19",
      "user_id": "5x1y…",
      "username": "alice",
      "morning": {
        "question_id": "p9k…",
        "reply_id": "r3m…",
        "asked_by": "b0t…",
        "updated_at": 1766102400000,
        "tasks": [{"project": "Shop", "task": "결제 화면 수정", "due": "12/20"}],
        "blocked": ""
      },
      "evening": {
        "question_id": "q2n…",
        "reply_id": "r8t…",
        "asked_by": "b0t…",
        "updated_at": 1766134800000,
        "tasks": [
          {"project": "Shop", "task": "결제 화면 수정", "due": "12/20", "status": "waiting", "waiting_for": "디자이너 시안"}
        ],
        "delays": [{"project": "Shop", "task": "결제 화면 수정", "from": "12/20", "to": "12/23"}],
        "sent_to_clients": ["주간 일정표"],
        "tomorrow": [{"project": "Shop", "task": "결제 화면 마무리", "due": "12/23"}]
      }
    }
  ]
}
```

`status` 는 `done`(완료), `in_progress`(진행 중), `waiting`(대기 중) 중 하나입니다. 저녁 보고의 `tasks` 는 제출할 때의 아침 할 일을 그대로 담습니다.

## 빌드와 설치

```sh
make verify   # 검사와 dist/io.github.sn-kinos.daily-report-0.1.0.tar.gz
```

System Console → Plugin Management에서 위 파일을 올리고 켭니다. Mattermost 12.1.0에서 확인했습니다.
