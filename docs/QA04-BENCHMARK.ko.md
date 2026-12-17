# QA-04 로컬 벤치마크와 제작 과업 측정

QA-04 도구는 지정한 프로젝트·레벨·입력 경로를 반복 재생하고 시뮬레이션 초기화 시간, 경로 실행 시간, 초당 시뮬레이션 프레임, 샘플링 RSS, 완주율과 오류를 JSON으로 남긴다. 프로젝트 파일 읽기 시간과 편집기 시작 시간은 포함하지 않는다. 기본 경로는 `examples/Generic-Collect.vibereal.json`의 세 수정 수집 후 관문 도착이며 `benchmarks/qa04/collect-exit-v1.json`에서 입력과 기대 결과를 고정한다.

## 같은 장치에서 성능 기준 만들기

루트에서 Node.js 20 이상으로 실행한다. 새로운 의존성이나 네트워크 연결은 필요하지 않다.

```sh
npm run qa04:benchmark -- --runs 20 --warmups 3 --output build/verification/qa04-benchmark/baseline.json
npm run qa04:benchmark -- --runs 20 --warmups 3 --compare build/verification/qa04-benchmark/baseline.json --output build/verification/qa04-benchmark/followup.json
```

기본 측정은 20회이며 p95 비교에는 최소 20회가 필요하다. 비교는 하드웨어 서명(CPU 모델·코어 수·메모리·OS 계열·Node 주 버전), 프로젝트 SHA-256, 경로 프로필 SHA-256이 모두 같을 때만 실행한다. 공유 Linux 실행기의 지연 변동을 고려해 기준 p95보다 시뮬레이션 초기화·경로 지연 50%와 5ms, 샘플링 RSS 20%와 16 MiB를 허용한다. 비교 실패는 명령의 실패 종료 코드로 표시된다. 하드웨어·프로젝트·경로가 다르면 먼저 해당 조합의 기준 보고서를 만든다. 이는 같은 장치에서의 회귀 예산이며 Mac·Windows·GPU 간 비교나 엔진 간 우위를 뜻하지 않는다.

RSS는 Node 프로세스 전체에서 경로 중 12 frame마다 읽은 표본의 최댓값이다. 짧은 순간의 메모리 최고점, 별도 앱 프로세스·GPU 메모리 또는 실제 기기의 전체 메모리 사용량을 뜻하지 않는다. 경로 실행 시간에는 가상 입력 계산과 상태 확인도 포함된다. 기본 시나리오의 완주율은 반복 자동 입력의 재현성 지표이며, 사람 제작 성공률로 해석하지 않는다.

보고서에는 프로젝트 이름·파일명·본문·객체 ID 대신 프로젝트 해시와 장면 객체 수만 저장한다. 경로 프로필도 해시로 기록하며 원본 입력은 복사하지 않는다. `--output` 경로를 생략하면 JSON을 표준 출력에 쓴다. 같은 빌드와 입력으로 여러 번 실행하고, 장치가 유휴 상태이며 전원·성능 모드가 일정한지 함께 기록한다.

## 제작자 세션 측정

사람이 프로젝트를 제작하는 실험에서는 먼저 [고정 참가자 과업 카드와 채점 규칙](QA04-CREATOR-TASK.ko.md)을 사용한다. 평가자는 완료 파일의 자동 채점과 저장 후 재열기를 확인한 뒤 과업 완료 여부·도움 사용·시간·수동 수정·오류/막힘 횟수를 입력한다.

고정 과업은 600초를 넘긴 세션을 거부한다. 시간 초과 실패는 600초와 `completed=false`로 기록한다. 결과 검증 JSON은 과업 설정과 참가자 안내문을 별도 `taskConfigSha256`·`taskInstructionsSha256` 값으로 식별한다.

```sh
npm run qa04:capture-session
npm run qa04:summarize-sessions -- --input build/verification/qa04-benchmark/sessions.jsonl --output build/verification/qa04-benchmark/study-summary.json
```

세션 경로를 생략하면 `build/verification/qa04-benchmark/sessions.jsonl`에 추가한다. 벤치마크 보고서, 참가자 입력, 원시 JSONL은 모두 이 무시 경로 아래에 둔다. 원본 세션과 stdout/stderr는 Git에 커밋하지 않는다. PR에는 `verification/<작업>/summary.json`, `commands.txt`, `environment.txt`, `source-hashes.txt`처럼 요약·실행 메타데이터만 명시적으로 추가하고, 스테이징된 파일 목록과 `git check-ignore --no-index` 결과를 확인한다.

각 세션은 참가자 이름 대신 `P01` 같은 가명 코드를 사용하고, 기기는 `Mac/OS 버전`처럼 일반 라벨로 기록한다. 이름·이메일·기기 일련번호·프로젝트 본문은 입력하지 않는다. JSONL 파일은 지정한 로컬 경로에만 기록되며 도구는 세션을 전송하지 않는다. 요약은 시나리오·기기·빌드 조합별 표본 수, 완수율, 도움 없이 완수한 비율, 성공 세션 완료 시간, 전체 경과 시간·수동 수정·오류의 중앙값을 계산한다. 서로 다른 기기나 빌드를 한 그룹으로 합치지 않는다.

참가자 과업과 채점 기준은 [QA-04 제작 과업 카드](QA04-CREATOR-TASK.ko.md)에 고정했다. 과업 제출 파일의 객체 위치·ID는 자동 채점할 수 있다.

```sh
npm run qa04:verify-creator-output -- --project build/participant-result.vibereal
```

완료 응답은 자동 채점 통과와 저장 후 재열기를 모두 확인한 뒤 입력한다. 도움 사용 여부는 별도로 집계해 목표 성공률과 도움 없이 완수한 비율을 구분한다.

현재 Cloud Linux 기준 측정은 기계적 실행과 회귀 예산을 확인한다. 과업 참가자는 Browser Studio가 여는 휴대용 `.vibereal` 프로젝트를 사용한다. 검증기는 Browser Studio가 저장하는 동일한 압축 프로젝트 형식을 읽고, 장면을 편집기와 같은 방식으로 정규화한 뒤 목표 위치 외 전체 프로젝트 데이터가 기준과 같은지 확인한다. 실제 제작자 성공률·수동 수정 횟수·완성 시간은 참가자가 있는 Mac·Windows 사용성 시험을 마친 뒤에만 보고할 수 있다. 제품 담당자는 대표 장치에서 동일 과업을 실행하고 세션을 기록해 QA-04의 외부 인수 자료로 보관해야 한다.
