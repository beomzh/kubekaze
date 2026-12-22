# 변경 이력

[English](CHANGELOG.md) | 한국어

주요 변경 사항을 여기에 기록합니다. 형식은 [Keep a Changelog](https://keepachangelog.com/ko/), 버전은 [SemVer](https://semver.org/lang/ko/)를 따릅니다.

## [Unreleased]

## [0.7.2] - 2026-12-22 (미배포, 태그 없음. 다음 마이너 0.8.0에 포함)

영향도: required. 전에는 보이던 비밀값이 이제 가려집니다.

### 보안
- `DB_PASS=...`, `--password 값`과 `--token 값`, 공백이 든 따옴표 값, 사용자 이름이 비었거나 비밀번호에 `@`가 든 URL, `Authorization: Token ...`, OpenShift(`sha256~`)·GitHub fine-grained·Slack·`sk-` 토큰도 가립니다.
- 로그 줄뿐 아니라 `events`, `why`, `status`, `changes`의 이벤트·상태 메시지도 가립니다(텍스트와 JSON). `events`, `status`, `changes`에 `--no-redact`가 생겼습니다.
- 패턴 비교 방식이라 모든 비밀값을 알아보지는 못합니다.

## [0.7.1] - 2026-12-15 (미배포, 태그 없음. 다음 마이너 0.8.0에 포함)

영향도: required. 읽지 못한 클러스터를 더 이상 정상이라고 하지 않습니다.

### 수정
- 로그인이 만료된 경우처럼 아무것도 읽지 못했는데도 `status`가 "Everything looks healthy"라며 종료 코드 0을 냈습니다. 이제 종료 코드 1과 함께 다시 로그인하라고 알려 줍니다. 같은 문제가 있던 `why ns/x`와 "No changes found"라고 하던 `changes`도 실패로 끝납니다. 종료 코드 0을 정상으로 보던 스크립트는 이 경우 1을 받게 됩니다.
- 일부 종류만 권한이 없고 나머지에 문제가 없으면, `status`와 `why ns`는 모두 정상이라고 하지 않고 "No problems found in what could be read"라고 합니다(종료 코드는 0). `why ns -o json`은 읽지 못한 종류를 `skipped`에 담습니다.
- `why`: 모든 `CreateContainerConfigError`를 ConfigMap/Secret 누락으로 설명했습니다. 이제 `runAsNonRoot` 설정에 걸린 경우(이미지가 root로 실행되거나 사용자가 이름인 경우)는 원인과 해결 방법을 알려 주고, 그 밖의 메시지는 ConfigMap 탓으로 돌리지 않습니다.

## [0.7.0] - 2026-12-14

핵심: `why`가 워크로드의 파드가 만들어지지 않는 이유를 알려 주고, 컨텍스트 선택 화면에 서버 주소가 보이며, 값은 대소문자를 가리지 않고 입력할 수 있습니다. 미배포였던 0.6.1~0.6.3의 내용을 모두 포함합니다.

### 보안
- `golang.org/x/net`을 v0.64.0으로 올려 GO-2026-7051을 해결했습니다(`kubekaze update`의 HTTP 클라이언트에서 도달 가능했습니다).

### 변경
- `ctx`: 선택 화면이 컨텍스트 이름 옆에 API 서버 주소(`api.ocp.beom.zh:6443`)를 보여 줍니다. 이름이 `default`나 `admin`뿐인 컨텍스트도 구분할 수 있습니다. 스킴, 경로, URL에 든 인증 정보는 보여 주지 않으며, 주소 일부를 입력해도 목록이 걸러집니다.

### 수정
- 파드가 아예 만들어지지 않았을 때 `why deploy/x`(`sts`, `ds`, `rs`, `job`도)가 "All 0 pod(s) look healthy"라며 종료 코드 0으로 끝났습니다. 이제 `FailedCreate` 이벤트와 `ReplicaFailure` 상태를 읽어 원인(ResourceQuota, 없는 ServiceAccount, admission webhook, 보안 정책, LimitRange)을 알려 주고 종료 코드 3을 냅니다. replicas가 0인 워크로드는 0으로 줄어 있다고 말합니다. `-o json`에서 이런 항목은 `pod` 대신 `workload`를 가집니다.
- 상태가 `ContainerStatusUnknown`이나 `Error`로 보이는 축출(Evicted) 파드: `rm pods --status Evicted`가 이제 선택하고, `why`는 이벤트가 만료된 뒤에도 축출 사유를 말합니다. 종료 시각이 기록되지 않은 컨테이너가 `106751d ago`에 끝난 것처럼 나오지 않습니다.
- 문구: `No node has enough cpu.`의 불필요한 마침표를 없앴고, exit 137 안내가 가리키는 이벤트 위치를 "아래"에서 "위"로 고쳤습니다.
- 문서: README의 깨진 `why` / `logs` 설명 문장을 고쳤고, SECURITY에서 "릴리즈 전"이라는 말과 아직 없는 명령별 RBAC 목록이 있다는 설명을 바로잡았습니다.
- 값을 입력할 때 대소문자를 구분하지 않습니다. `--type warn`, `--status crash`, `--reason back`에서 탭 완성이 아무것도 보여 주지 않던 문제(셸이 대소문자를 구분)를 고쳤고, 쉼표 뒤(`--reason BackOff,fail`)도 완성합니다. `--reason`에는 자주 쓰는 사유의 완성이 생겼습니다. `--sort`, `-o`, `pods` / `rm PODS` 단어도 대소문자를 가리지 않습니다. `--type`, `--reason`, `--status`로 거르는 동작은 이전부터 대소문자를 구분하지 않았습니다.

## [0.6.0] - 2026-12-03

대표 내용: `sh`, `logs pods`, `why pods`에서 목록으로 파드 고르기, 붙여 넣는 별칭 설정 안내, WebSocket 연결이 거절되는 환경에서 `sh`가 다시 동작하도록 한 수정. 미배포였던 0.5.1~0.5.5를 모두 포함합니다.

### 추가
- `kubekaze logs pods`와 `kubekaze why pods`(대상 없이 `logs` / `why`만 써도)가 터미널에서 `rm pods`처럼 네임스페이스의 파드 목록을 열어 줍니다. Tab으로 표시하고 Enter로 확정합니다. `why`는 비정상 파드, 재시작한 파드 순으로 보여 주고, `logs`는 표시한 파드를 함께 tail합니다. 터미널이 아니면 이전처럼 대상을 요구합니다. 탭 완성이 `pods`를 제안합니다.
- 터미널에서 대상 없이 `kubekaze sh`를 실행하면 네임스페이스의 실행 중인 파드(이름, 상태, 경과 시간)를 목록으로 보여 주고, `rm`의 목록처럼 방향키와 Enter로 고를 수 있습니다. 실행 중이 아니거나 삭제 중인 파드는 보여 주지 않습니다. 터미널이 아니면 이전처럼 대상을 요구합니다.
- `why`와 `logs`가 kubectl처럼 종류와 이름을 띄어 써도 받습니다: `kubekaze why pod api-7d9f`는 `pod/api-7d9f`와 같고(`deploy api`, `ns shop`도 가능), 종류 단어 뒤에서도 이름을 탭으로 완성합니다. 그 밖의 인자 두 개는 동작하는 형식을 알려 주며 거부합니다.

### 변경
- `ns`: 파드 수와 경고 수를 동시에 읽고 8초까지만 기다립니다. 느린 클러스터에서 선택 화면이 최대 1분을 기다리던 것을, 시간 안에 읽은 만큼(경고 수는 끝까지 읽은 네임스페이스만)만 보여 주고 그 사실을 알린 채 최대 8초 안에 보여 줍니다(`--no-summary`는 조회를 건너뜁니다).
- `completion install --alias kk`가 별칭을 정의해야 한다고만 말하지 않고, 사용 중인 셸에 맞춰 그대로 붙여 넣을 명령(`echo 'alias kk=kubekaze' >> ~/.bashrc`, `source ~/.bashrc`, zsh·fish·PowerShell 해당 명령)을 출력합니다. `completion --help`, `completion install --help`, README에도 같은 명령을 넣었습니다.

### 수정
- `sh <파드> -- <명령>`(과 셸 열기)이 WebSocket 연결이 거절되는 환경(API 서버 앞의 프록시·로드밸런서, 또는 `pods/exec`에 `create`만 있고 `get`이 없는 RBAC)에서 "unable to upgrade streaming request: websocket: bad handshake (403 Forbidden)"로 실패하던 문제를 고쳤습니다. client-go 0.37에서 오류 타입의 패키지가 바뀐 탓에 `kubectl exec`처럼 SPDY로 다시 시도하는 확인이 항상 거짓이 되어 재시도가 일어나지 않았습니다(0.4.2의 회귀). 이제 다시 동작하며, 거절된 연결은 명령을 실행하지 않으므로 명령은 여전히 한 번만 실행됩니다.
- `pod/` 뒤에서 탭 완성이 동작하지 않던 문제(`ns/`도 이름을 제안하지 않았음)를 고쳤습니다. 이제 `pod/`를 제안하고 파드 이름을 완성하며, `why ns/<TAB>`은 네임스페이스를 완성합니다.

### 테스트
- `rm --status`는 0.1.0부터 대소문자를 구분하지 않았습니다(`crashloopbackoff`, `CRASHLOOPBACKOFF`, `CrashLoopBackOff`가 같은 파드를 고릅니다). 이를 지키는 테스트를 추가했습니다.

## [0.5.0] - 2026-12-03

대표 내용: Terminating에서 끝나지 않는 네임스페이스를 설명하는 `why ns`, Helm 릴리스 상태, 실패한 명령을 `sh`가 두 번 실행하던 버그 수정. 미배포였던 0.4.1~0.4.3을 모두 포함합니다.

### 추가
- `why ns/<이름>`(`namespace/`, `project/`도 가능)이 네임스페이스가 Terminating에서 끝나지 않는 이유를 설명합니다: 응답하지 않는 API 그룹(고장 난 APIService), 아무도 제거하지 않는 finalizer를 기다리는 객체, 삭제 실패, 죽은 노드에 걸린 파드, 자체 finalizer만 남은 빈 네임스페이스. `why ns`는 Terminating인 모든 네임스페이스를, 활성 네임스페이스는 그 안의 비정상 항목을 보여 줍니다. `status`는 2분 넘게 삭제 중인 네임스페이스를 표시합니다.
- `status`: 최신 revision이 실패했거나(성공한 적이 없으면 critical, 아니면 마지막 정상 revision을 알려 주는 warning) 15분 넘게 pending인 Helm 릴리스를 보고합니다. 릴리스는 Secret의 라벨과 시각만 읽으며, 차트 values가 들어 있는 릴리스 본문은 가져오지 않습니다.
- `why <pod>`: 워크로드를 관리하는 Helm 릴리스(revision, 상태, 경과 시간)를 보여 주고, 그 릴리스가 실패했거나 멈췄으면 보조 원인으로 추가합니다.

### 수정
- `changes`: 조회 기간 안에 만들어진 뒤 수정된 ConfigMap·Secret·Service·Ingress가 생성으로만 보고되던 문제를 고쳤습니다. 이후 수정도 함께 보여 줍니다.
- 프로그램이 종료 코드 0으로 끝나 다시 시작되는 파드(명령이 곧바로 반환하는 Deployment 파드)가 재시작 사이에 `Completed`로 보여 `status`에서 빠지고 `why`가 "문제 없음"이라고 하던 문제를 고쳤습니다. 이제 스스로 끝나서 다시 시작되는 파드로 보고합니다. Job의 파드는 영향이 없습니다.
- `sh <pod> -- <명령>`: 0이 아닌 종료 코드로 끝난 명령이 한 번 더 실행되던 문제를 고쳤습니다(WebSocket 시도의 종료 상태를 연결 실패로 보고 SPDY로 다시 시도했습니다). 출력과 부작용이 두 번 일어났습니다. 이제 한 번만 실행하며, 연결에 실패한 경우에만 다른 방식으로 바꿉니다. 같은 실행기를 쓰는 셸 탐색과 스트림에도 해당됐습니다.

## [0.4.0] - 2026-12-01

대표 내용: 실제 OpenShift 클러스터에서 찾은 문제를 바탕으로, 죽은 파드와 느려진 클러스터의 진단 정확도를 높였습니다. 미배포였던 0.3.1~0.3.5를 모두 포함합니다.

### 추가
- `why node` / `why nodes`: 10분 넘게 승인되지 않은 kubelet serving 인증서 요청을, 해당 노드의 logs·exec·metrics 실패 원인으로 보고합니다.

### 변경
- `why <pod>`: 근거로 인용하는 로그를 마지막 3줄이 아니라, 최근 200줄에서 문제를 알리는 줄(error, fatal, panic, denied 등)로 고릅니다. 긴 줄은 자릅니다. "Last log lines"는 그대로 `--log-lines`만큼 보여 줍니다.
- `why <pod>`: 종료 코드 126, 127, 128, 134, 139, 143, 255/Unknown은 "애플리케이션이 스스로 실패한다" 대신 보통의 의미와 확인할 것을 알려 줍니다. 종료 코드 0 후 재시작을 반복하면 프로그램이 스스로 끝나는 것으로 보고합니다. 런타임의 종료 메시지가 있으면 인용합니다.
- 이벤트를 한 번에 받지 않고 500개씩 나눠 받습니다. 이벤트가 매우 많은 클러스터에서 차이가 납니다. `ns` 요약은 경고만 요청하고 50000개에서 멈추며, 멈춘 경우 끝까지 읽은 네임스페이스에만 경고 수를 표시하고 안내합니다.
- `events --type Warning`(또는 `Normal`)은 API 서버에서 걸러 받습니다.
- 느린 클러스터에서 서버가 이어받기를 만료시키면, 실패하지 않고 받은 만큼 보여 주며 알립니다.

### 수정
- `why <pod>`: 에러로 끝난 init 컨테이너(`Init:Error`)에는 의심 원인이 하나도 나오지 않았고, crash loop 중인 init 컨테이너는 종료 코드가 보이지 않았습니다. 이제 둘 다 init 컨테이너의 로그와 함께 설명합니다.
- `why <pod>`: 리더 lease를 잃어 종료한 컨테이너를 애플리케이션 오류라고 하던 문제를 고쳤습니다. 이제 컨테이너 로그를 근거로 리더 선출 실패로 보고하고, 확인할 API 서버와 etcd를 안내합니다.
- `why <pod>`: 컨테이너가 여러 개인 파드에서, 재시작한 적 있는 첫 번째 컨테이너의 로그를 읽던 문제를 고쳤습니다. 이제 실패 중인 컨테이너(Ready 아님, 그다음 가장 최근에 종료)의 로그를 읽습니다.
- `why node`: 오퍼레이터·컨트롤러가 함께 재시작한 경우(OpenShift 등)에도 "서로 관계없는 파드" 대신 API 서버·etcd 안내를 보여 줍니다.
- `top`: metrics API가 지표를 주지 않는 노드가 표에서 말없이 빠지던 문제를 고쳤습니다. 이제 `<unknown>`으로 맨 위에 표시하고 다음에 확인할 것을 알려 줍니다(`-o json`에는 `"noMetrics": true`).

## [0.3.0] - 2026-11-27

대표 기능: 깨지기 직전에 무엇이 바뀌었는지 보여 주는 `kubekaze changes`. 미배포였던 0.2.1~0.2.5를 모두 포함합니다.

### 추가
- `kubekaze changes [--since 1h] [-n|-A]`: 깨지기 직전에 무엇이 바뀌었는지 오래된 순으로 보여 줍니다. Deployment·StatefulSet·DaemonSet 롤아웃(Deployment는 이미지와 env·리소스·명령·probe 차이, 환경 변수 값은 출력하지 않음), 생성된 객체, ConfigMap·Secret·Service·Ingress·워크로드 spec의 수정과 수정한 field manager, Helm 릴리스 revision, 오토스케일링, 노드의 재부팅·NotReady·cordon 이벤트. `-o json`과 `--since` 탭 완성을 지원합니다. 삭제된 객체와 이전 값은 보여 줄 수 없습니다.
- `why node` / `why nodes`: 노드의 컨테이너 스토리지 장애(파드 상태의 I/O 에러 또는 overlay 마운트 실패)를 노드 문제로 보고합니다.
- README, 보안 정책, 컨셉 문서의 중국어(간체)·일본어판을 추가하고 모든 언어판에서 서로 링크했으며, README는 릴리즈 아카이브에도 포함합니다. CHANGELOG와 릴리즈 가이드는 영어·한국어로 유지하고, 명령 출력과 `--help`는 영어입니다.

### 변경
- `events` / `why`: 일회성 ID(컨테이너·레이어 ID, 재시작 시도 번호)만 다른 이벤트는 한 줄로 합치고 최신 메시지를 보여 줍니다. 컨테이너가 다르거나 이미지 digest가 다르면 합치지 않습니다.
- `why node`: 재시작 몰림에서 생략한 수가 *컨테이너* 수임을 표시합니다.
- `why node`: 재시작 몰림에 마지막 종료 시각(날짜·시간·시간대)과 컨테이너별 exit code·사유·시각을 보여 주어, `kubectl`을 더 치지 않고 해당 시각의 노드 로그를 찾을 수 있습니다.
- `why node`: 24시간 넘게 반복이 없는 재시작 몰림이나 재부팅은 "Past events"에 따로 보여 주고 현재 문제로 치지 않습니다(노드는 정상이고 종료 코드 3이 아닙니다). `why nodes`는 정상 노드의 지난 사건을 한 줄씩 알려 주며, `-o json`에는 `"past": true`가 붙습니다.
- `why node`: 컨트롤 플레인 구성요소가 함께 재시작한 경우, 서로 관계없는 파드라는 말 대신 API 서버와 etcd를 가리키는 안내를 보여 줍니다.
- `completion install --alias kk`와 도움말이 `--alias`는 이미 있는 이름에 대해 탭 완성만 연결할 뿐 `kk` 명령을 만들지는 않는다는 점과, 정의하는 방법(`alias kk=kubekaze` 또는 심볼릭 링크)을 알려줍니다. 루트 도움말의 "also for an alias" 문구가 별칭을 만들어 주는 것처럼 읽히던 점을 고쳤습니다.

## [0.2.0] - 2026-11-20

미배포였던 0.1.3~0.1.8을 모두 포함합니다: `ns` 요약, `ls`, `top`, 노드 재시작 신호, 실제 OpenShift 클러스터 테스트에서 찾은 수정.

### 추가
- `why node`: 컨테이너 재시작 이력을 진단에 반영합니다. 서로 관계없는 여러 파드의 컨테이너가 10분 안에 함께 재시작했으면(최근 7일) 노드 수준 사건으로 보고하고, 노드 안에서 볼 것(`last -x reboot`, `journalctl --list-boots`, `coredumpctl list`, `dmesg -T`)을 안내합니다. 쿠버네티스는 커널·런타임 크래시나 코어 덤프를 볼 수 없기 때문입니다. 노드에 이미 문제가 있을 때는 최근 7일에 재시작이 10회 이상인 컨테이너를 많은 순으로 보여 주며, 정상 노드를 비정상으로 만들지는 않습니다.
- `kubekaze top`: metrics API(metrics-server)를 읽는 읽기 전용 사용량 스냅샷. 노드의 CPU·메모리 사용량과 allocatable 대비 비율(높은 순, 80% 초과는 빨강), 현재 네임스페이스(`-A`면 전체)의 `--sort cpu|memory` 상위 파드(`--limit`, 기본 10)를 limit 대비 비율과 함께 보여 주어 스로틀링·OOM 직전 파드가 눈에 띕니다. `top ns`(또는 `--by-namespace`)는 네임스페이스별로 합산합니다. `-w/--watch [--interval 5s]`는 터미널에서는 제자리에서 다시 그리고, 아니면 스냅샷을 순서대로 출력합니다. Ctrl-C는 종료 코드 130입니다. `-o json`과 `--sort`, `--limit`, `--interval` 탭 완성을 지원합니다.
- metrics-server가 없거나 metrics API 권한이 없으면 무엇을 설치하거나 어떤 RBAC가 필요한지 한 줄로 알리고 종료 코드 1로 끝납니다.
- `kubekaze ls`: 현재 네임스페이스(`-n`, `-A`)를 한 화면으로 요약합니다. Deployment·StatefulSet·DaemonSet(준비/원하는 수), Job, CronJob, Service, Ingress, OpenShift Route(클러스터에 있을 때만), PVC 상태, ConfigMap·Secret 이름. 비정상이 먼저 나오고, 많은 정상 항목은 개수로 요약하며, 읽을 권한이 없는 종류는 건너뛴 것으로 표시합니다.
- `kubekaze ls <종류> [이름...]`은 한 종류만 자세히 보여줍니다(`deploy`, `sts`, `ds`, `job`, `cronjob`, `svc`, `ingress`, `route`, `pvc`, `cm`, `secret`). 탭 완성으로 종류와 객체 이름을 제안하며 `-o json`을 지원합니다.
- Secret은 이름, 타입, 키 개수만 표시하고 데이터는 절대 출력하지 않습니다.
- `ns`: 대화형 선택기가 각 네임스페이스(또는 OpenShift 프로젝트) 옆에 파드 수, 비정상 파드 수(`status`와 같은 기준), 최근 1시간의 Warning 이벤트 수를 보여 줍니다. 파드와 이벤트는 네임스페이스마다가 아니라 클러스터 전체를 한 번씩만 조회하며, 필터링은 계속 이름에 대해 동작합니다. 클러스터 전체 조회 권한이 없으면 안내 메시지와 함께 이름만 있는 목록을 보여 줍니다(`--no-summary`는 조회를 건너뜁니다).
- `ns --list`(`-l`), `ns -o json`: 같은 요약을 비대화형으로 출력해 파이프와 스크립트에서 쓸 수 있습니다. 파이프로 연결한 평범한 `ns`는 계속 이름만 출력합니다.
- `why node`: 노드의 네트워크 에이전트(ovnkube-node, calico-node, cilium, aws-node, flannel, multus 등) 장애를 `ContainerCreating`에 멈춘 파드들의 원인으로 보고하고 다음에 볼 파드를 안내합니다. 5분 넘게 멈춘 파드가 여러 개면 노드 수준 문제로 보고합니다.

### 변경
- 정상 노드에 대한 `why node`는 쿠버네티스 API만 확인했다는 점과 노드 안에서 볼 곳(`coredumpctl list`, `dmesg -T`)을 알려줍니다.
- `why node`: `Rebooted` 이벤트를 2시간이 아니라 7일 동안 보여 줍니다(2시간이 지나면 순위는 낮춤). 재부팅은 저절로 사라지는 상태가 아니라 노드의 과거 사실이기 때문입니다.
- `-A` 없는 `status`는 현재 네임스페이스와 노드만 점검했다고 알려줍니다. 거기서의 "정상"은 클러스터 나머지에 대해 아무것도 말해 주지 않기 때문입니다.

### 수정
- `sh --debug -- <명령>`: `--debug`가 조용히 무시되고 명령이 애플리케이션 컨테이너에서 실행되던 문제를 고쳤습니다. 디버그 컨테이너는 대화형이라서 이제 메시지와 함께 거부합니다.
- `why <pod>`: 노드의 컨테이너 스토리지 문제(예: `creating overlay mount ... input/output error`)로 생긴 `CreateContainerError`를 "ConfigMap/Secret 없음"으로 안내하던 문제를 고쳤습니다. 이제 노드 파일시스템 장애로 보고하고 노드에서 확인할 것을 안내합니다. 실제로 ConfigMap/Secret이 없는 경우는 그대로 안내합니다.
- `why` / `events`: 1000자가 넘기도 하는 긴 이벤트·근거 메시지는 표에서 240자로 줄입니다. `-o json`에는 전체가 남습니다.
- `why <pod>`: 로그 줄은 읽어 온 컨테이너의 근거로만 인용하고, 같은 파드의 다른 컨테이너 근거로는 인용하지 않습니다.
- `completion --alias`(bash): `kk`가 셸 alias로도 정의돼 있지 않으면 스크립트가 `kk __complete`를 실행하다 실패해 파일 이름 완성으로 떨어지던 문제를 고쳤습니다. 이제 `kubekaze`를 직접 호출합니다.
- `why node` / `status`: heartbeat가 몇 분 지난 Ready 노드를 "응답 없음"으로 보고하던 문제를 고쳤습니다. kubelet은 노드 상태를 약 5분마다만 갱신하므로(생존 여부는 Lease로 확인) 기준을 10분으로 늘렸습니다.
- `why node`: 2시간보다 오래된 경고(OpenShift는 이벤트를 며칠 보관)는 더 이상 원인으로 보지 않고, `ImageGCFailed`의 "container not found" 메시지는 디스크 문제가 아니라 무해한 잡음으로 분류합니다.

## [0.1.2] - 2026-11-19

### 추가
- `why node`(또는 `nodes`)가 모든 노드를 점검해 문제 있는 노드만 보여주고 정상 노드는 한 줄로 요약합니다. 이전에는 "node"라는 이름의 파드로 해석했습니다.
- `why`의 탭 완성이 `node/`, `nodes`, 노드 이름을 제안하고, `why`·`sh`·`logs`는 `job/`과 job 이름도 제안합니다.

### 수정
- `completion install --alias kk`가 새 bash·fish 셸에서 동작하지 않던 문제를 고쳤습니다. 두 셸은 입력한 이름으로 자동완성 파일을 찾기 때문에, 이제 별칭 이름의 파일(bash: `.../completions/kk`, fish: `kk.fish`)도 함께 씁니다.
- `completion install --help`와 README에 셸별로 어떤 파일이 써지는지 적었습니다.

## [0.1.1] - 2026-11-19

### 추가
- `kubekaze update`: 온라인(`--check`, `--version`), 사내 미러(`--url`, `KUBEKAZE_UPDATE_URL`), 네트워크 없이 받아 둔 아카이브(`--from`)로 바이너리를 업데이트합니다. 체크섬 검증, 교체 전 실행 확인, 원자적 교체를 하고 Homebrew/krew 설치와 평문 http는 거부합니다. 자동 업데이트 확인은 하지 않습니다.
- `why node/<이름>`: 노드 상태 조건, heartbeat, taint, 이벤트, 노드 위 비정상 파드를 보여주고 원인(kubelet 중단, 디스크·메모리·PID 압박, CNI·런타임 문제, cordon)에 순위를 매깁니다.
- `completion --alias <이름>`, `completion install --alias <이름>`: `kk` 같은 셸 alias에서도 자동완성이 동작합니다.
- `ctx`가 전환 직후 API 서버와 로그인을 확인해 만료된 로그인이나 접속 불가를 바로 경고합니다(`--no-check`로 생략).
- `ctx` 선택 화면이 클러스터와 사용자가 같은 컨텍스트(`oc project`가 네임스페이스마다 만드는 것)를 묶어 보여줍니다. `--all`로 전체를 봅니다.
- 모든 명령의 상세한 `--help`: 점검 항목, 대상 지정 방법, 안전 규칙, 다양한 예시, 종료 코드와 환경 변수.

### 변경
- `status`가 `-A` 없이도 노드를 항상 점검하고, heartbeat가 끊기면 `Unknown`으로 표시하며, NotReady의 kubelet 사유를 보여줍니다.

## [0.1.0] - 2026-11-19

첫 릴리즈입니다.

### 추가
- client-go와 사용자의 kubeconfig 기반 CLI: `status`, `why`, `events`, `sh`, `logs`, `rm`, `ctx`, `ns` 명령.
- `status`: 비정상인 것만 표시하며 문제가 있으면 종료 코드 3.
- `why`: 타임라인, owner 체인, 최근 롤아웃, 규칙 기반으로 순위를 매긴 의심 원인(OOMKilled, 이미지 풀, 스케줄링, probe, 볼륨 등).
- `events`: 네임스페이스를 가로지르는 시간순 이벤트, 반복 합치기, 필터, 네임스페이스별 요약.
- `sh`: 셸 탐색(bash/sh/ash/busybox), 워크로드 대상, 단발 명령, 다이제스트로 고정된 권한 없는 임시 디버그 컨테이너.
- `logs`: 멀티 파드 tail, 이전 실행 로그 자동 포함, 에러 강조, 시크릿 마스킹.
- `rm`: 미리보기, UID 조건, 확인, 운영 가드, `--max` 상한이 있는 일괄 파드 삭제.
- `ctx` / `ns`: 이전 값(`-`)을 지원하는 컨텍스트·네임스페이스 전환, OpenShift 프로젝트.
- bash, zsh, fish, PowerShell 셸 자동완성(`kubekaze completion`, `kubekaze completion install`): 컨텍스트, 네임스페이스, 파드, 워크로드, 플래그 값을 실시간으로 완성.
- 그룹으로 나뉜 `--help`와 모든 명령의 예시, 명령·플래그 오타에 대한 "Did you mean" 힌트, 잘못된 명령줄에 대한 종료 코드 2와 사용법 안내.
- `kubekaze version` 명령.
- 클러스터가 제공한 문자열의 터미널 이스케이프 시퀀스 제거.
- 빌드·릴리즈 설정: GoReleaser(linux/macOS/windows x amd64/arm64), CI 매트릭스, govulncheck, Dependabot, 커밋 SHA로 고정한 GitHub Actions.
- 프로젝트 컨셉·설계 문서, 영어/한글 README, 보안 정책, Apache-2.0 라이선스와 NOTICE.
