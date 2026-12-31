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
- 봇이 그날 할 일 목록을 넘겨 두었으면(아래 「저녁 할 일 넘기기」), 저녁 창은 아침 할 일 대신 그 목록으로 열립니다. 봇이 완료로 본 일은 「완료」가 골라져 있고 그 옆에 까닭이 보입니다(`완료 · 14:20 카톡방에 답 나감`). 할 일은 번호를 단 굵은 제목으로 고르기 칸 바로 위에 보입니다. 맞으면 그대로 두고, 틀린 것만 진행 중·대기 중으로 바꿉니다. 봇이 모른다고 한 일은 아무것도 골라져 있지 않아서 직접 골라야 제출됩니다.
- 제출하면 질문 글의 스레드에 보고한 사람 이름으로 답글이 달립니다. 버튼을 다시 누르면 그날 쓴 내용이 채워진 창이 열리고, 고쳐 제출하면 그 답글을 고칩니다. 답글을 손으로 고친 내용은 다음 제출 때 덮어씁니다. 저장된 내용이 기준입니다.

저녁 창은 아침 할 일마다 고르기 칸과 기다리는 것 칸을 미리 만들어 둡니다. 할 일마다 버튼을 다는 방식보다 창을 한 번만 열면 되고, 상태는 한 번 눌러 고르면 되기 때문입니다.

할 일 글은 고르기 칸의 이름(`display_name`)에 넣습니다. Mattermost 모델의 이름 한도는 24바이트지만, 12.1.0 서버는 넘겨도 경고 로그(`Interactive dialog is invalid`)만 남기고 창을 그대로 엽니다. 웹앱과 폰 앱 소스도 길이를 막지 않습니다. 설명(`help_text`)은 선택지 아래에 붙어서 어느 할 일의 것인지 찾기 어렵고, 24바이트로 자르면 한글 8자라 할 일끼리 구별되지 않아서 이렇게 했습니다. Mattermost가 이 한도를 막기 시작하면 다시 봐야 합니다.

## 권한

- 질문 글은 봇 계정이 쓴 맨 위 글이고, 이 플러그인 버튼이 하나만 있어야 합니다. 회차·날짜·사람은 요청이 아니라 저장된 질문 글의 버튼에서 읽습니다.
- 버튼을 누른 사람이 그 채널에 글을 쓸 수 있고 `context` 의 `user` 본인이어야 창이 열립니다. 아니면 그 사람에게만 보이는 안내가 뜹니다.
- 창을 제출할 때 같은 확인을 다시 합니다. 창의 내용은 클라이언트를 거쳐 오기 때문입니다.
- 저녁 할 일 목록은 봇만 넘길 수 있습니다. 창은 그 질문 글을 올린 봇이 넘긴 목록만 씁니다. 다른 봇이 남의 질문에 「완료」를 미리 골라 둘 수 없게 하려는 것입니다.
- 제출과 목록 넘기기는 한 번에 하나씩 처리합니다. Team Edition 서버는 한 대라 플러그인 안의 잠금으로 충분합니다.

## 저녁 할 일 넘기기

봇이 저녁 질문 글을 올리기 전에, 사람·날짜별로 저녁 창에 띄울 할 일 목록을 넘깁니다.

```
PUT /plugins/io.github.sn-kinos.daily-report/items?date=2026-12-31&user=alice
Authorization: Bearer <봇 토큰>
Content-Type: application/json
```

```json
{
  "items": [
    {"id": "m-05", "text": "[가상물산] 견적서 보내기", "source": "morning", "suggested": "done", "evidence": "14:20 카톡방에 답 나감"},
    {"id": "m-02", "text": "[샘플몰] 주문 내역 엑셀 내려받기", "source": "morning", "suggested": "unknown"},
    {"id": "m-05", "text": "[가상물산] 견적서 보내기", "source": "checklist", "suggested": "done", "evidence": "14:20 카톡방에 답 나감"},
    {"id": "c-02", "text": "예시재단 계약서 사본 받기", "source": "checklist", "suggested": "unknown"}
  ]
}
```

- `id`: 봇이 정하는 할 일 이름(한 줄, 64바이트까지). 결과를 이 값으로 돌려줍니다.
- `text`: 할 일 한 줄(UTF-8 150바이트, 한글 50자까지). 이보다 길면 받지 않습니다.
- `source`: `morning`(아침 보고에서 온 일) 또는 `checklist`(체크리스트에서 온 일).
- `suggested`: `done`(완료로 보임) 또는 `unknown`(모름).
- `evidence`: 완료로 본 까닭 한 줄(UTF-8 90바이트, 한글 30자까지). `suggested` 가 `done` 일 때만 쓰고, 그때는 꼭 씁니다. 창의 「완료」 옆에 붙습니다.
- 한 번에 50개까지 넘깁니다. 하나라도 틀리면 아무것도 바꾸지 않고 400과 까닭(`items[0].evidence: only when suggested is "done"` 꼴)을 돌려줍니다.

목록은 이렇게 다룹니다.

- 넘길 때마다 그 사람·날짜의 목록 전체를 새 목록으로 바꿉니다. 같은 `id` 를 다시 넘기면 덮어쓰고, 새 목록에 없는 `id` 는 빠집니다. 빈 목록(`{"items": []}`)을 넘기면 목록을 지우고, 저녁 창은 아침 할 일로 다시 열립니다.
- 넘긴 목록이 저녁 창의 할 일 전체입니다. 아침 보고의 할 일도 이 목록에 넣어야 창에 나옵니다. 플러그인은 아침 보고와 목록을 글자로 맞춰 보지 않습니다.
- 한 목록 안에 같은 `id` 가 여러 번 있으면 한 줄로 합칩니다. 자리는 처음 나온 곳, 내용은 마지막 것을 따르고, `source` 는 모두 `sources` 에 모입니다. 위 예시의 `m-05` 는 창에 한 줄로 나옵니다.
- 창에는 할 일마다 「N. `text`」가 제목으로 나오고, 체크리스트에서만 왔으면(`sources` 에 `morning` 이 없으면) 뒤에 「(체크리스트)」가 붙습니다.
- 같은 봇이 내용이 같은 목록을 다시 넘기면 아무것도 바꾸지 않고 `updated_at` 도 그대로입니다. 직원이 열어 둔 창은 그대로 제출됩니다.
- 직원이 창을 연 뒤 제출하기 전에 목록의 내용이 바뀌면, 제출할 때 창을 다시 열라는 안내가 뜹니다. 제출한 뒤 목록을 바꾸면, 다음에 창을 열 때 같은 `id` 는 직원이 고른 상태로, 새 `id` 는 봇의 제안대로 채워집니다.
- 봇이 아무것도 넘기지 않은 날은 위 「쓰는 법」 그대로 아침 할 일로 열립니다.

응답은 저장한 목록입니다.

```json
{
  "set_by": "b0t…",
  "updated_at": 1798697500123,
  "items": [
    {"id": "m-05", "text": "[가상물산] 견적서 보내기", "sources": ["morning", "checklist"], "suggested": "done", "evidence": "14:20 카톡방에 답 나감"},
    {"id": "m-02", "text": "[샘플몰] 주문 내역 엑셀 내려받기", "sources": ["morning"], "suggested": "unknown"},
    {"id": "c-02", "text": "예시재단 계약서 사본 받기", "sources": ["checklist"], "suggested": "unknown"}
  ]
}
```

봇이 아닌 계정은 403, 없는 사용자는 404, 날짜·사용자 이름이 빠지면 400을 받습니다.

버튼 `context` 대신 따로 넘기는 까닭은 세 가지입니다. 직원이 아직 내지 않은 날에도 읽기 API가 「확인 안 함」을 보여 주려면 플러그인이 질문 글과 상관없이 사람·날짜별 목록을 갖고 있어야 합니다. 질문 글을 올린 뒤에도 글을 고치지 않고 목록을 바꿀 수 있습니다. 넘기는 쪽을 봇으로 막는 확인을 한 곳에서 합니다.

## 읽기 API

```
GET /plugins/io.github.sn-kinos.daily-report/reports?from=2026-12-01&to=2026-12-19&user=alice
Authorization: Bearer <봇 또는 시스템 관리자의 토큰>
```

- `from`·`to`: 기간(`YYYY-MM-DD`, 둘 다 포함, 92일까지). 하루만 볼 때는 `date=2026-12-19` 를 씁니다.
- `user`: 사용자 이름. 빼면 모든 사람.
- 시스템 관리자는 모든 보고를 읽습니다. 봇은 시스템 관리자 역할이 있어도 자기가 올린 질문 글에 답한 보고와 자기가 넘긴 할 일 목록만 읽습니다. 그 밖의 계정은 403 을 받습니다.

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

봇이 할 일 목록을 넘긴 날에는 저녁 창이 그 목록으로 열리므로 `evening.tasks` 는 `null` 이고, 결과는 날짜 줄의 `checks` 에 있습니다. 직원이 아직 내지 않았어도 목록을 넘겼으면 그날 줄이 나옵니다.

```json
{
  "reports": [
    {
      "date": "2026-12-31",
      "user_id": "5x1y…",
      "username": "alice",
      "morning": {"…": "위와 같음"},
      "evening": {"…": "위와 같음, tasks 는 null"},
      "checks": [
        {"id": "m-05", "text": "[가상물산] 견적서 보내기", "sources": ["morning", "checklist"], "suggested": "done", "evidence": "14:20 카톡방에 답 나감", "status": "in_progress"},
        {"id": "m-02", "text": "[샘플몰] 주문 내역 엑셀 내려받기", "sources": ["morning"], "suggested": "unknown", "status": "waiting", "waiting_for": "고객사 엑셀 양식"},
        {"id": "c-03", "text": "샘플몰 2월 유지보수 범위 메일", "sources": ["checklist"], "suggested": "unknown", "status": "unconfirmed"}
      ]
    }
  ]
}
```

- `suggested` 는 직원이 창을 열었을 때 본 봇의 제안이고, `status` 는 직원이 고른 상태입니다. 둘이 다르면 다른 대로 나옵니다. 위 `m-05` 는 봇이 완료로 봤지만 직원이 진행 중으로 고쳤습니다.
- `status` 가 `unconfirmed` 이면 직원이 아직 그 할 일을 확인하지 않았습니다. 저녁 보고를 아직 내지 않았거나, 낸 뒤에 봇이 새로 넣은 `id` 입니다.
- `checks` 가 없으면 그날 넘긴 목록도, 목록으로 낸 저녁 보고도 없습니다.

## 빌드와 설치

```sh
make verify   # 검사와 dist/io.github.sn-kinos.daily-report-0.2.0.tar.gz
```

System Console → Plugin Management에서 위 파일을 올리고 켭니다. Mattermost 12.1.0에서 확인했습니다.
